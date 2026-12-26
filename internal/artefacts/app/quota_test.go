package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport/docdbporttest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/policyrepo/policyrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/quotarepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/quotarepo/quotarepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type quotaFixture struct {
	now       time.Time
	owner     domain.UserID
	art       *domain.Artefact
	shares    []*domain.Share
	quotas    *quotarepotest.MockQuotaRepository
	files     map[domain.UserID]int64
	addBytes  int64
	overrides map[domain.UserID]int64
	calls     []string
	repos     *uowtest.MockRepositories
	deps      app.Deps
}

func newQuotaFixture(t *testing.T) *quotaFixture {
	t.Helper()
	fx := &quotaFixture{
		now:       time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC),
		owner:     domain.UserID(domain.NewID()),
		files:     map[domain.UserID]int64{},
		overrides: map[domain.UserID]int64{},
	}
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner, nil, "Quota", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, fx.now, fx.now)
	v1 := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), fx.art.ID(), 1, "init", fx.owner, 3, 1, fx.now)
	fx.quotas = &quotarepotest.MockQuotaRepository{
		LockOwnerFn: func(_ context.Context, owner domain.UserID) error {
			fx.calls = append(fx.calls, "lock:"+string(owner))
			return nil
		},
		FileBytesFn: func(_ context.Context, owners []domain.UserID) (map[domain.UserID]int64, error) {
			out := map[domain.UserID]int64{}
			for _, o := range owners {
				out[o] = fx.files[o]
			}
			return out, nil
		},
		DocDBArtefactsFn: func(context.Context, []domain.UserID) (map[domain.UserID][]domain.ArtefactID, error) {
			return map[domain.UserID][]domain.ArtefactID{}, nil
		},
		VisitorFileBytesFn: func(context.Context, []domain.UserID) (map[domain.UserID]int64, error) {
			return map[domain.UserID]int64{}, nil
		},
		OverridesFn: func(_ context.Context, users []domain.UserID) (map[domain.UserID]int64, error) {
			out := map[domain.UserID]int64{}
			for _, u := range users {
				if v, ok := fx.overrides[u]; ok {
					out[u] = v
				}
			}
			return out, nil
		},
	}
	artRepo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return fx.art, nil },
		UpdateFn:   func(context.Context, *domain.Artefact) error { return nil },
		CreateFn:   func(context.Context, *domain.Artefact) error { return nil },
		FindVersionFn: func(context.Context, domain.ArtefactID, int) (*domain.ArtefactVersion, error) {
			return v1, nil
		},
		CreateVersionFn: func(context.Context, *domain.ArtefactVersion) error { return nil },
	}
	fileStore := &filestoretest.MockFileStore{
		PutVersionFilesFn: func(context.Context, domain.VersionID, []domain.ArtefactFile) error {
			fx.calls = append(fx.calls, "put")
			fx.files[fx.art.OwnerID()] += fx.addBytes
			return nil
		},
	}
	fx.repos = &uowtest.MockRepositories{
		ArtefactsFn: func() artefactrepo.ArtefactRepository { return artRepo },
		FilesFn:     func() filestore.FileStore { return fileStore },
		SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
		OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
		QuotasFn:    func() quotarepo.QuotaRepository { return fx.quotas },
	}
	fx.deps = app.Deps{
		Artefacts: artRepo,
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return fx.shares, nil },
		},
		Files:  fileStore,
		Quotas: fx.quotas,
		UoW: &uowtest.MockUnitOfWork{DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
			snapshot := map[domain.UserID]int64{}
			for k, v := range fx.files {
				snapshot[k] = v
			}
			if err := fn(ctx, fx.repos); err != nil {
				fx.files = snapshot
				return err
			}
			return nil
		}},
		Now: func() time.Time { return fx.now },
	}
	return fx
}

func (fx *quotaFixture) app(defaultQuota int64) *app.App {
	d := fx.deps
	d.DefaultUserQuotaBytes = defaultQuota
	return app.New(d)
}

func createInput() artefactuc.CreateArtefactInput {
	return artefactuc.CreateArtefactInput{
		Title: "New", Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("<h1>hello</h1>")}},
	}
}

func TestCreateArtefactFailsWhenTheNewBlobsExceedTheQuota(t *testing.T) {
	fx := newQuotaFixture(t)
	fx.files[fx.owner] = 90
	fx.addBytes = 20
	a := fx.app(100)

	_, err := a.CreateArtefact(context.Background(), &domain.Actor{UserID: fx.owner}, createInput())
	require.ErrorIs(t, err, domain.ErrStorageQuotaExceeded)
	assert.ErrorIs(t, err, domain.ErrConflict)
	assert.Equal(t, []string{"lock:" + string(fx.owner), "put"}, fx.calls, "the owner is locked before writing")
	assert.Equal(t, int64(90), fx.files[fx.owner], "the transaction is rolled back")

	fx.addBytes = 10
	_, err = a.CreateArtefact(context.Background(), &domain.Actor{UserID: fx.owner}, createInput())
	require.NoError(t, err, "reaching the quota exactly is allowed")
	assert.Equal(t, int64(100), fx.files[fx.owner])
}

func TestWritesThatAddNoBlobSucceedEvenOverQuota(t *testing.T) {
	fx := newQuotaFixture(t)
	fx.files[fx.owner] = 500
	fx.addBytes = 0
	a := fx.app(100)

	_, err := a.PublishVersion(context.Background(), &domain.Actor{UserID: fx.owner}, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("<h1>same</h1>")}},
	})
	require.NoError(t, err, "re-publishing deduplicated files costs nothing")
}

func TestUnlimitedQuotaNeverTouchesTheQuotaRepositoryInTheTransaction(t *testing.T) {
	fx := newQuotaFixture(t)
	fx.repos.QuotasFn = nil
	fx.addBytes = 1 << 30
	_, err := fx.app(0).CreateArtefact(context.Background(), &domain.Actor{UserID: fx.owner}, createInput())
	require.NoError(t, err)

	fx.overrides[fx.owner] = 0
	_, err = fx.app(10).CreateArtefact(context.Background(), &domain.Actor{UserID: fx.owner}, createInput())
	require.NoError(t, err, "a zero override is unlimited even below a default quota")
}

func TestEditorPublishesAgainstTheOwnerQuota(t *testing.T) {
	fx := newQuotaFixture(t)
	editor := domain.UserID(domain.NewID())
	fx.shares = []*domain.Share{domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(editor), "e", domain.RoleEditor, fx.owner, fx.now, fx.now)}
	fx.overrides[fx.owner] = 50
	fx.overrides[editor] = 0
	fx.addBytes = 60
	_, err := fx.app(0).PublishVersion(context.Background(), &domain.Actor{UserID: editor}, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("<h1>big</h1>")}},
	})
	require.ErrorIs(t, err, domain.ErrStorageQuotaExceeded)
	assert.Equal(t, "lock:"+string(fx.owner), fx.calls[0])
}

func TestEnableDocDBNeedsStorageHeadroom(t *testing.T) {
	fx := newQuotaFixture(t)
	provisioned := 0
	var lastRequested *int64
	fx.deps.DocDB = &docdbporttest.MockDocDB{
		ProvisionFn: func(_ context.Context, _ domain.ArtefactID, maxBytes *int64) (int64, error) {
			provisioned++
			lastRequested = maxBytes
			if maxBytes != nil {
				return *maxBytes, nil
			}
			return 1 << 20, nil
		},
		UsedBytesFn: func(_ context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]int64, error) {
			return map[domain.ArtefactID]int64{}, nil
		},
	}
	fx.files[fx.owner] = 100 << 10
	owner := &domain.Actor{UserID: fx.owner}

	_, err := fx.app(100<<10).EnableDocDB(context.Background(), owner, fx.art.ID(), nil)
	require.ErrorIs(t, err, domain.ErrStorageQuotaExceeded)
	assert.Zero(t, provisioned)

	// Explicitly requesting more than the user's quota is rejected even with headroom.
	tooBig := int64(5 << 20)
	_, err = fx.app(2<<20).EnableDocDB(context.Background(), owner, fx.art.ID(), &tooBig)
	require.ErrorIs(t, err, domain.ErrStorageQuotaExceeded)
	assert.Zero(t, provisioned)

	// Omitting maxSizeBytes when default (10 MiB) exceeds user quota (2 MiB) clamps to 2 MiB.
	_, err = fx.app(2<<20).EnableDocDB(context.Background(), owner, fx.art.ID(), nil)
	require.NoError(t, err)
	assert.Equal(t, 1, provisioned)
	require.NotNil(t, lastRequested)
	assert.Equal(t, int64(2<<20), *lastRequested)
}

func TestMyStorageSumsFilesAndDocumentDBs(t *testing.T) {
	fx := newQuotaFixture(t)
	dbArt := domain.NewArtefactID()
	fx.files[fx.owner] = 1000
	fx.quotas.DocDBArtefactsFn = func(_ context.Context, owners []domain.UserID) (map[domain.UserID][]domain.ArtefactID, error) {
		assert.Equal(t, []domain.UserID{fx.owner}, owners)
		return map[domain.UserID][]domain.ArtefactID{fx.owner: {dbArt}}, nil
	}
	fx.deps.DocDB = &docdbporttest.MockDocDB{
		UsedBytesFn: func(_ context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]int64, error) {
			assert.Equal(t, []domain.ArtefactID{dbArt}, ids)
			return map[domain.ArtefactID]int64{dbArt: 24576}, nil
		},
	}
	st, err := fx.app(1<<20).MyStorage(context.Background(), &domain.Actor{UserID: fx.owner})
	require.NoError(t, err)
	assert.Equal(t, domain.StorageUsage{Files: 1000, DocDB: 24576}, st.Usage)
	assert.Equal(t, int64(1<<20), st.Quota)
	assert.Nil(t, st.Override)

	fx.overrides[fx.owner] = 5000
	all, err := fx.app(1<<20).UsersStorage(context.Background(), []domain.UserID{fx.owner})
	require.NoError(t, err)
	require.NotNil(t, all[fx.owner].Override)
	assert.Equal(t, int64(5000), all[fx.owner].Quota)

	_, err = fx.app(0).MyStorage(context.Background(), nil)
	assert.ErrorIs(t, err, domain.ErrActorRequired)
}

func TestSetUserQuotaValidatesTheLimit(t *testing.T) {
	fx := newQuotaFixture(t)
	var stored int64 = -1
	fx.quotas.SetOverrideFn = func(_ context.Context, _ domain.UserID, maxBytes int64, _ time.Time) error {
		stored = maxBytes
		return nil
	}
	a := fx.app(0)
	assert.ErrorIs(t, a.SetUserQuota(context.Background(), fx.owner, -1), domain.ErrInvalidUserQuota)
	assert.Equal(t, int64(-1), stored)
	require.NoError(t, a.SetUserQuota(context.Background(), fx.owner, 0))
	assert.Equal(t, int64(0), stored)
}

func TestSetPublicAccessAppliesTheInstanceGroups(t *testing.T) {
	fx := newQuotaFixture(t)
	fx.deps.Policy = &policyrepotest.MockPolicyRepository{
		GetFn: func(context.Context) (domain.PublicAccessPolicy, error) {
			return domain.PublicAccessPolicy{Mode: domain.PublicAccessModeAll, Groups: []string{"publishers"}}, nil
		},
	}
	a := fx.app(0)

	_, err := a.SetPublicAccess(context.Background(), &domain.Actor{UserID: fx.owner, Groups: []string{"staff"}}, fx.art.ID(),
		domain.PublicAccessChange{Public: domain.AccessRead})
	require.ErrorIs(t, err, domain.ErrPublicAccessNotAllowed)

	art, err := a.SetPublicAccess(context.Background(), &domain.Actor{UserID: fx.owner, Groups: []string{"publishers"}}, fx.art.ID(),
		domain.PublicAccessChange{Public: domain.AccessRead})
	require.NoError(t, err)
	assert.Equal(t, domain.AccessRead, art.PublicAccessAt(fx.now))

	grant, err := a.MyPublicAccess(context.Background(), &domain.Actor{UserID: fx.owner, Groups: []string{"staff"}})
	require.NoError(t, err)
	assert.Equal(t, domain.PublicAccessGrant{Mode: domain.PublicAccessModeAll, MaxLevel: domain.AccessContribute, MayGrant: false}, grant)
}

func TestSetPublicAccessPolicyValidatesAndStores(t *testing.T) {
	fx := newQuotaFixture(t)
	var stored domain.PublicAccessPolicy
	fx.deps.Policy = &policyrepotest.MockPolicyRepository{
		SetFn: func(_ context.Context, p domain.PublicAccessPolicy, _ time.Time) error {
			stored = p
			return nil
		},
	}
	a := fx.app(0)
	_, err := a.SetPublicAccessPolicy(context.Background(), "nobody", nil)
	require.ErrorIs(t, err, domain.ErrInvalidPublicAccessMode)

	p, err := a.SetPublicAccessPolicy(context.Background(), "off", []string{" a ", "a"})
	require.NoError(t, err)
	assert.Equal(t, domain.PublicAccessPolicy{Mode: domain.PublicAccessModeOff, Groups: []string{"a"}}, p)
	assert.Equal(t, p, stored)
}

func TestPublicAccessImpactUsesConfiguredLevels(t *testing.T) {
	fx := newQuotaFixture(t)
	fx.deps.Policy = &policyrepotest.MockPolicyRepository{
		CountPublicLinksFn: func(_ context.Context, now time.Time) (map[domain.AccessLevel]int64, error) {
			assert.Equal(t, fx.now, now)
			return map[domain.AccessLevel]int64{domain.AccessRead: 4, domain.AccessContribute: 1}, nil
		},
	}
	a := fx.app(0)
	im, err := a.PublicAccessImpact(context.Background(), "read_only")
	require.NoError(t, err)
	assert.Equal(t, domain.PublicAccessImpact{Capped: 1}, im)
	im, err = a.PublicAccessImpact(context.Background(), "off")
	require.NoError(t, err)
	assert.Equal(t, domain.PublicAccessImpact{Cut: 5}, im)
	_, err = a.PublicAccessImpact(context.Background(), "nope")
	assert.ErrorIs(t, err, domain.ErrInvalidPublicAccessMode)
}
