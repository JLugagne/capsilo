package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport/identityporttest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newShareTestApp(art *domain.Artefact, now time.Time, identity *identityporttest.MockIdentity, upsert func(*domain.Share)) *app.App {
	return app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return art, nil },
		},
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return nil, nil },
			UpsertFn: func(_ context.Context, s *domain.Share) error {
				if upsert != nil {
					upsert(s)
				}
				return nil
			},
		},
		Identity: identity,
		Now:      func() time.Time { return now },
	})
}

func TestSetShareRejectsGroupTheActorIsNotMemberOf(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	art := domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "Doc", "", "index.html", 1, true, 1<<20, domain.AccessNone, domain.AccessNone, 1, now, now)

	var upserted []*domain.Share
	a := newShareTestApp(art, now, nil, func(s *domain.Share) { upserted = append(upserted, s) })

	// Non-member cannot share with the group and nothing is persisted.
	nonMember := &domain.Actor{UserID: ownerID, Groups: []string{"platform"}}
	_, err := a.SetShare(context.Background(), nonMember, art.ID(), domain.PrincipalGroup, "engineering", domain.RoleRead)
	assert.ErrorIs(t, err, domain.ErrGroupNotMember)
	assert.Empty(t, upserted)

	// Member can share with their own group (name is trimmed before matching).
	member := &domain.Actor{UserID: ownerID, Groups: []string{"platform", "engineering"}}
	sh, err := a.SetShare(context.Background(), member, art.ID(), domain.PrincipalGroup, " engineering ", domain.RoleRead)
	require.NoError(t, err)
	assert.Equal(t, "engineering", sh.PrincipalID())
	require.Len(t, upserted, 1)

	// A non-owner still gets the anti-IDOR 404, never ErrGroupNotMember.
	stranger := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	_, err = a.SetShare(context.Background(), stranger, art.ID(), domain.PrincipalGroup, "engineering", domain.RoleRead)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	assert.Len(t, upserted, 1)
}

func TestSearchShareCandidates(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	art := domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "Doc", "", "index.html", 1, true, 1<<20, domain.AccessNone, domain.AccessNone, 1, now, now)

	var (
		identityCalled bool
		gotQuery       string
		gotLimit       int
	)
	identity := &identityporttest.MockIdentity{
		SearchDirectoryFn: func(_ context.Context, query string, limit int) ([]identityport.UserInfo, error) {
			identityCalled = true
			gotQuery = query
			gotLimit = limit
			return []identityport.UserInfo{
				{ID: domain.UserID(domain.NewID()), Email: "eng@corp.io", DisplayName: ""},
				{ID: domain.UserID(domain.NewID()), Email: "engineer@corp.io", DisplayName: "Engineer"},
				// Same person through a second identity provider: suggested once.
				{ID: domain.UserID(domain.NewID()), Email: "Engineer@corp.io", DisplayName: "Engineer (SAML)"},
			}, nil
		},
	}
	a := newShareTestApp(art, now, identity, nil)

	actor := &domain.Actor{UserID: ownerID, Groups: []string{"Engineering", "design", "Engineering"}}
	got, err := a.SearchShareCandidates(context.Background(), actor, art.ID(), " ENG ")
	require.NoError(t, err)
	require.True(t, identityCalled, "users are searched through the identity port")
	assert.Equal(t, "ENG", gotQuery)
	assert.Equal(t, 8, gotLimit)

	require.Len(t, got, 3)
	// Groups come first, from the actor's own groups only (case-insensitive, deduplicated).
	assert.Equal(t, domain.PrincipalGroup, got[0].PrincipalType)
	assert.Equal(t, "Engineering", got[0].Principal)
	assert.Equal(t, "Engineering", got[0].Label)
	assert.Equal(t, "", got[0].Detail)
	// Users are mapped to email principals, with display-name fallback.
	assert.Equal(t, domain.PrincipalUser, got[1].PrincipalType)
	assert.Equal(t, "eng@corp.io", got[1].Principal)
	assert.Equal(t, "eng@corp.io", got[1].Label)
	assert.Equal(t, "eng@corp.io", got[1].Detail)
	assert.Equal(t, "Engineer", got[2].Label)

	// A one-character query returns an empty, non-nil slice without touching the identity port.
	identityCalled = false
	got, err = a.SearchShareCandidates(context.Background(), actor, art.ID(), " e ")
	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Empty(t, got)
	assert.False(t, identityCalled)

	// The query is truncated to 100 runes before reaching the identity port.
	identityCalled = false
	long := strings.Repeat("a", 150)
	_, err = a.SearchShareCandidates(context.Background(), actor, art.ID(), long)
	require.NoError(t, err)
	require.True(t, identityCalled)
	assert.Equal(t, strings.Repeat("a", 100), gotQuery)

	// At most 8 groups are returned, sorted by name.
	identityCalled = false
	many := &domain.Actor{UserID: ownerID, Groups: []string{
		"team10", "team09", "team08", "team07", "team06", "team05",
		"team04", "team03", "team02", "team01",
	}}
	got, err = a.SearchShareCandidates(context.Background(), many, art.ID(), "team")
	require.NoError(t, err)
	require.True(t, identityCalled)
	groupCount := 0
	for _, c := range got {
		if c.PrincipalType == domain.PrincipalGroup {
			groupCount++
		}
	}
	assert.Equal(t, 8, groupCount)
	assert.Equal(t, "team01", got[0].Principal)
	assert.Equal(t, "team08", got[7].Principal)

	// A non-owner gets the anti-IDOR 404 and the identity port is never called.
	identityCalled = false
	stranger := &domain.Actor{UserID: domain.UserID(domain.NewID()), Groups: []string{"Engineering"}}
	_, err = a.SearchShareCandidates(context.Background(), stranger, art.ID(), "engineer")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	assert.False(t, identityCalled)
}
