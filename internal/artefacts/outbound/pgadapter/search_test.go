package pgadapter_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/JLugagne/capsilo/internal/pkg/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

const (
	hlStart = "oaHLsTESTNONCE"
	hlStop  = "oaHLeTESTNONCE"
)

type searchEnv struct {
	pool   *pgxpool.Pool
	search searchrepo.SearchRepository
}

func (e searchEnv) artefact(t *testing.T, owner domain.UserID, title, desc, content string) *domain.Artefact {
	t.Helper()
	art, err := domain.NewArtefact(owner, nil, title, desc, "index.html", false, 0, time.Now())
	require.NoError(t, err)
	require.NoError(t, pgadapter.NewArtefactRepository(e.pool).Create(context.Background(), art))
	require.NoError(t, e.search.Index(context.Background(), art.ID(), content))
	return art
}

func (e searchEnv) find(t *testing.T, user domain.UserID, groups []string, text string) []searchrepo.Hit {
	t.Helper()
	hits, err := e.search.Search(context.Background(), searchrepo.Query{
		Text: text, UserID: user, Groups: groups, Limit: 50,
		HeadlineStart: hlStart, HeadlineStop: hlStop,
	})
	require.NoError(t, err)
	return hits
}

func hitIDs(hits []searchrepo.Hit) []domain.ArtefactID {
	out := make([]domain.ArtefactID, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.Artefact.ID())
	}
	return out
}

func TestSearchOnlyReturnsArtefactsTheCallerCanRead(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	env := searchEnv{pool: pool, search: pgadapter.NewSearchRepository(pool)}
	repo := pgadapter.NewArtefactRepository(pool)
	shares := pgadapter.NewShareRepository(pool)
	alice, bob := domain.UserID(domain.NewID()), domain.UserID(domain.NewID())
	now := time.Now()

	owned := env.artefact(t, alice, "Alice roadmap", "", "")
	private := env.artefact(t, bob, "Bob roadmap", "", "")
	userShared := env.artefact(t, bob, "Shared roadmap", "", "")
	groupShared := env.artefact(t, bob, "Group roadmap", "", "")
	otherGroup := env.artefact(t, bob, "Other group roadmap", "", "")
	orgWide := env.artefact(t, bob, "Org roadmap", "", "")
	publicOnly := env.artefact(t, bob, "Public roadmap", "", "")
	trashed := env.artefact(t, alice, "Trashed roadmap", "", "")

	for _, s := range []struct {
		art  *domain.Artefact
		typ  domain.PrincipalType
		who  string
		role domain.Role
	}{
		{userShared, domain.PrincipalUser, string(alice), domain.RoleRead},
		{groupShared, domain.PrincipalGroup, "design", domain.RoleEditor},
		{otherGroup, domain.PrincipalGroup, "finance", domain.RoleOwner},
	} {
		sh, err := domain.NewShare(s.art.ID(), s.typ, s.who, s.who, s.role, bob, now)
		require.NoError(t, err)
		require.NoError(t, shares.Upsert(ctx, sh))
	}
	require.NoError(t, orgWide.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessNone, Org: domain.AccessRead}, now))
	require.NoError(t, repo.Update(ctx, orgWide))
	require.NoError(t, publicOnly.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead, Org: domain.AccessNone}, now))
	require.NoError(t, repo.Update(ctx, publicOnly))
	require.NoError(t, repo.Trash(ctx, trashed.ID(), now))

	hits := env.find(t, alice, []string{"design"}, "roadmap")
	assert.ElementsMatch(t, []domain.ArtefactID{owned.ID(), userShared.ID(), groupShared.ID(), orgWide.ID()}, hitIDs(hits))
	roles := map[domain.ArtefactID]domain.Role{}
	for _, h := range hits {
		roles[h.Artefact.ID()] = h.ShareRole
	}
	assert.Equal(t, domain.RoleRead, roles[userShared.ID()])
	assert.Equal(t, domain.RoleEditor, roles[groupShared.ID()])
	assert.Equal(t, domain.RoleNone, roles[orgWide.ID()])
	assert.Equal(t, domain.RoleNone, roles[owned.ID()])

	assert.NotContains(t, hitIDs(env.find(t, alice, nil, "roadmap")), groupShared.ID(), "group shares need the group")
	stranger := env.find(t, domain.UserID(domain.NewID()), nil, "roadmap")
	assert.Equal(t, []domain.ArtefactID{orgWide.ID()}, hitIDs(stranger), "a stranger only finds organization-wide artefacts")
	assert.NotContains(t, hitIDs(env.find(t, bob, nil, "roadmap")), trashed.ID())
	assert.Contains(t, hitIDs(env.find(t, bob, nil, "roadmap")), private.ID())
}

func TestSearchRanksTitlesFirstIgnoresAccentsAndHighlights(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	env := searchEnv{pool: pool, search: pgadapter.NewSearchRepository(pool)}
	alice := domain.UserID(domain.NewID())

	inBody := env.artefact(t, alice, "Desserts", "", "The famous Crème brûlée recipe, with a caramel crust.")
	inTitle := env.artefact(t, alice, "Creme brulee", "French classics", "Eggs, sugar and cream.")
	_ = env.artefact(t, alice, "Unrelated", "", "Nothing to see here.")

	for _, q := range []string{"creme", "CRÈME", "crème brûlée", `"creme brulee"`} {
		assert.Equal(t, []domain.ArtefactID{inTitle.ID(), inBody.ID()}, hitIDs(env.find(t, alice, nil, q)), "query %q", q)
	}
	hits := env.find(t, alice, nil, "brulee")
	require.Len(t, hits, 2)
	assert.Greater(t, hits[0].Rank, hits[1].Rank, "title matches (weight A) rank above content matches (weight C)")
	assert.Contains(t, hits[1].Headline, hlStart+"brûlée"+hlStop, "snippets keep the original accents")
	assert.Contains(t, hits[1].Headline, "caramel")

	assert.Equal(t, []domain.ArtefactID{inBody.ID()}, hitIDs(env.find(t, alice, nil, "creme -cream")), "websearch syntax excludes words")
	assert.Equal(t, []domain.ArtefactID{inBody.ID()}, hitIDs(env.find(t, alice, nil, "caramel")))

	page, err := env.search.Search(ctx, searchrepo.Query{Text: "creme", UserID: alice, Limit: 1, Offset: 1, HeadlineStart: hlStart, HeadlineStop: hlStop})
	require.NoError(t, err)
	assert.Equal(t, []domain.ArtefactID{inBody.ID()}, hitIDs(page))

	_, err = env.search.Search(ctx, searchrepo.Query{Text: "creme", UserID: alice, Limit: 1, HeadlineStart: "x, StartSel=<b>", HeadlineStop: hlStop})
	require.Error(t, err, "headline markers never carry ts_headline options or markup")
}

func TestSearchIndexRefreshAndBackfill(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	env := searchEnv{pool: pool, search: pgadapter.NewSearchRepository(pool)}
	repo := pgadapter.NewArtefactRepository(pool)
	alice := domain.UserID(domain.NewID())

	art := env.artefact(t, alice, "Budget", "", "first draft")
	require.NoError(t, env.search.Index(ctx, art.ID(), "second draft"))
	assert.Empty(t, env.find(t, alice, nil, "first"), "Index replaces the indexed content")
	assert.Len(t, env.find(t, alice, nil, "second"), 1)

	require.NoError(t, art.UpdateMetadata("Gazpacho", "Summer soups", nil, "", time.Now()))
	require.NoError(t, repo.Update(ctx, art))
	assert.Empty(t, env.find(t, alice, nil, "gazpacho"), "the index follows metadata only once refreshed")
	require.NoError(t, env.search.RefreshMetadata(ctx, art.ID()))
	assert.Len(t, env.find(t, alice, nil, "gazpacho soups"), 1)
	assert.Empty(t, env.find(t, alice, nil, "budget"))
	assert.Len(t, env.find(t, alice, nil, "second"), 1, "refreshing metadata keeps the content")

	assert.ErrorIs(t, env.search.Index(ctx, domain.NewArtefactID(), "x"), domain.ErrArtefactNotFound)

	legacy, err := domain.NewArtefact(alice, nil, "Legacy", "", "page.html", false, 0, time.Now())
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, legacy))
	legacyTrashed, err := domain.NewArtefact(alice, nil, "Legacy trashed", "", "index.html", false, 0, time.Now())
	require.NoError(t, err)
	require.NoError(t, repo.Create(ctx, legacyTrashed))
	require.NoError(t, repo.Trash(ctx, legacyTrashed.ID(), time.Now()))

	missing, err := env.search.ListUnindexed(ctx, "", 10)
	require.NoError(t, err)
	byID := map[domain.ArtefactID]searchrepo.Unindexed{}
	for _, u := range missing {
		byID[u.ID] = u
	}
	assert.Len(t, missing, 2, "trashed artefacts are backfilled too, so a restore finds them indexed")
	assert.Equal(t, "page.html", byID[legacy.ID()].EntryFile)
	assert.Equal(t, 1, byID[legacy.ID()].CurrentVersion)
	after, err := env.search.ListUnindexed(ctx, missing[0].ID, 10)
	require.NoError(t, err)
	assert.Len(t, after, 1)

	require.NoError(t, env.search.IndexMissing(ctx, legacy.ID(), "old words"))
	require.NoError(t, env.search.IndexMissing(ctx, legacy.ID(), "stale words"))
	assert.Len(t, env.find(t, alice, nil, "old"), 1)
	assert.Empty(t, env.find(t, alice, nil, "stale"), "IndexMissing never overwrites an entry")
	require.NoError(t, env.search.IndexMissing(ctx, art.ID(), "ignored"))
	assert.Len(t, env.find(t, alice, nil, "second"), 1)

	require.NoError(t, repo.Delete(ctx, art.ID()))
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM artefacts_search WHERE artefact_id = $1`, string(art.ID())).Scan(&n))
	assert.Zero(t, n, "entries are deleted with their artefact")
}

func TestSearchSurvivesHostileInput(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	env := searchEnv{pool: pool, search: pgadapter.NewSearchRepository(pool)}
	alice := domain.UserID(domain.NewID())

	var big strings.Builder
	for i := 0; big.Len() < domain.SearchContentMaxBytes-32; i++ {
		big.WriteString("tok")
		big.WriteString(strings.Repeat("x", i%40))
		big.WriteString("ü ")
	}
	env.artefact(t, alice, `<img src=x onerror=alert(1)>`, `"><script>alert(2)</script>`, big.String()+" needle")
	var words strings.Builder
	for i := 0; words.Len() < 4<<20; i++ {
		words.WriteString("w")
		words.WriteString(strconv.Itoa(i))
		words.WriteString(" ")
	}
	env.artefact(t, alice, "Huge description", words.String(), big.String())
	assert.Len(t, env.find(t, alice, nil, "w42"), 1, "an oversized description is indexed up to its cap instead of failing the write")

	var dense strings.Builder
	for i := 0; dense.Len() < 2*domain.SearchContentMaxBytes; i++ {
		dense.WriteString(strconv.FormatInt(int64(i), 36))
		dense.WriteString(" é")
		dense.WriteRune(rune(0x4E00 + i%20000))
		dense.WriteString(" ")
	}
	capped := domain.SearchableText([]domain.ArtefactFile{{Path: "dense.txt", MIMEType: "text/plain", Content: []byte(dense.String())}}, "index.html")
	env.artefact(t, alice, strings.Repeat("标题 ", 20), words.String(), capped)
	assert.NotEmpty(t, env.find(t, alice, nil, "zz"), "the densest capped content still fits in a tsvector")

	for _, q := range []string{`!!! & | :* ( ' " - <-> \`, `'; DROP TABLE artefacts_search; --`, `a:*`, `""`, `-`, `OR OR`} {
		_, err := env.search.Search(ctx, searchrepo.Query{Text: q, UserID: alice, Limit: 5, HeadlineStart: hlStart, HeadlineStop: hlStop})
		require.NoError(t, err, "query %q", q)
	}
	hits := env.find(t, alice, nil, "img onerror")
	require.Len(t, hits, 1)
	assert.Contains(t, hits[0].Headline, `"> alert(2)`, "the headline is raw, unescaped text: clients render it as text, never as HTML")
	assert.Len(t, env.find(t, alice, nil, "needle"), 1, "words past the tsvector position limit are still indexed")

	var tables int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM pg_tables WHERE tablename = 'artefacts_search'`).Scan(&tables))
	assert.Equal(t, 1, tables)
}

func TestMigrationsRunAsNonSuperuserDatabaseOwner(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping postgres integration test in -short mode")
	}
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:19-alpine",
		tcpostgres.WithDatabase("artefacts_owner_test"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Skipf("docker/postgres unavailable: %v", err)
	}
	t.Cleanup(func() { _ = container.Terminate(context.Background()) })
	superDSN, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	superPool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: superDSN})
	require.NoError(t, err)
	defer superPool.Close()
	for _, stmt := range []string{
		`CREATE ROLE oa_owner LOGIN NOSUPERUSER NOCREATEDB NOREPLICATION PASSWORD 'owner'`,
		`ALTER DATABASE artefacts_owner_test OWNER TO oa_owner`,
		`ALTER SCHEMA public OWNER TO oa_owner`,
	} {
		_, err := superPool.Exec(ctx, stmt)
		require.NoError(t, err, stmt)
	}
	host, err := container.Host(ctx)
	require.NoError(t, err)
	port, err := container.MappedPort(ctx, "5432/tcp")
	require.NoError(t, err)
	ownerPool, err := postgres.Connect(ctx, postgres.PoolConfig{DSN: "postgres://oa_owner:owner@" + host + ":" + port.Port() + "/artefacts_owner_test?sslmode=disable"})
	require.NoError(t, err)
	defer ownerPool.Close()

	require.NoError(t, postgres.Migrate(ctx, ownerPool, pgadapter.Migrations(), "artefacts", nil),
		"the unaccent extension is trusted: a CNPG-style owner can install it")
	var unaccented string
	require.NoError(t, ownerPool.QueryRow(ctx, `SELECT artefacts_unaccent('Crème Brûlée')`).Scan(&unaccented))
	assert.Equal(t, "Creme Brulee", unaccented)
}
