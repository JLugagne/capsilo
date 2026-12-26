package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport/identityporttest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/versionpub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/versionpub/versionpubtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo/folderrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/uploadgrantrepo/uploadgrantrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/pkg/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type uploadFixture struct {
	app        *app.App
	art        *domain.Artefact
	ownerID    domain.UserID
	editorID   domain.UserID
	readerID   domain.UserID
	groupUser  domain.UserID
	grants     map[string]*domain.UploadGrant
	used       map[string]bool
	shares     []*domain.Share
	published  []domain.ArtefactFile
	publisher  *domain.UserID
	userInfo   map[domain.UserID]identityport.UserInfo
	identity   *identityporttest.MockIdentity
	artRepo    *artefactrepotest.MockArtefactRepository
	folderRepo *folderrepotest.MockFolderRepository
	fileStore  *filestoretest.MockFileStore
}

func newUploadFixture(t *testing.T) *uploadFixture {
	t.Helper()
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	f := &uploadFixture{
		ownerID:   domain.UserID(domain.NewID()),
		editorID:  domain.UserID(domain.NewID()),
		readerID:  domain.UserID(domain.NewID()),
		groupUser: domain.UserID(domain.NewID()),
		grants:    map[string]*domain.UploadGrant{},
		used:      map[string]bool{},
	}
	f.art = domain.ReconstituteArtefact(domain.NewArtefactID(), f.ownerID, nil, "T", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	v1 := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), f.art.ID(), 1, "init", f.ownerID, 5, 1, now)
	f.shares = []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), f.art.ID(), domain.PrincipalUser, string(f.editorID), "e", domain.RoleEditor, f.ownerID, now, now),
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), f.art.ID(), domain.PrincipalUser, string(f.readerID), "r", domain.RoleRead, f.ownerID, now, now),
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), f.art.ID(), domain.PrincipalGroup, "designers", "designers", domain.RoleEditor, f.ownerID, now, now),
	}
	f.userInfo = map[domain.UserID]identityport.UserInfo{
		f.ownerID:   {ID: f.ownerID},
		f.editorID:  {ID: f.editorID},
		f.readerID:  {ID: f.readerID},
		f.groupUser: {ID: f.groupUser, Groups: []string{"designers"}},
	}

	artRepo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(_ context.Context, id domain.ArtefactID) (*domain.Artefact, error) {
			if id != f.art.ID() {
				return nil, domain.ErrArtefactNotFound
			}
			return f.art, nil
		},
		UpdateFn:      func(context.Context, *domain.Artefact) error { return nil },
		FindVersionFn: func(context.Context, domain.ArtefactID, int) (*domain.ArtefactVersion, error) { return v1, nil },
		CreateVersionFn: func(_ context.Context, v *domain.ArtefactVersion) error {
			u := v.CreatedBy()
			f.publisher = &u
			return nil
		},
	}
	f.artRepo = artRepo
	f.identity = &identityporttest.MockIdentity{FindUserByIDFn: func(_ context.Context, id domain.UserID) (identityport.UserInfo, error) {
		u, ok := f.userInfo[id]
		if !ok {
			return identityport.UserInfo{}, domain.ErrUserNotFound
		}
		return u, nil
	}}
	f.folderRepo = &folderrepotest.MockFolderRepository{}
	shareRepo := &sharerepotest.MockShareRepository{
		ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return f.shares, nil },
	}
	fileStore := &filestoretest.MockFileStore{
		ListVersionFilesFn: func(context.Context, domain.VersionID) ([]domain.ArtefactFile, error) {
			return []domain.ArtefactFile{{Path: "index.html", MIMEType: "text/html", Content: []byte("<h1/>"), SizeBytes: 5}}, nil
		},
		PutVersionFilesFn: func(_ context.Context, _ domain.VersionID, files []domain.ArtefactFile) error {
			f.published = files
			return nil
		},
	}
	f.fileStore = fileStore
	repos := &uowtest.MockRepositories{
		OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
		ArtefactsFn: func() artefactrepo.ArtefactRepository { return artRepo },
		FilesFn:     func() filestore.FileStore { return fileStore },
		SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
		SharesFn:    func() sharerepo.ShareRepository { return shareRepo },
		FoldersFn:   func() folderrepo.FolderRepository { return f.folderRepo },
	}
	grantRepo := &uploadgrantrepotest.MockUploadGrantRepository{
		CreateFn: func(_ context.Context, g *domain.UploadGrant) error { f.grants[g.TokenHash()] = g; return nil },
		FindActiveFn: func(_ context.Context, h string, n time.Time) (*domain.UploadGrant, error) {
			g, ok := f.grants[h]
			if !ok || f.used[h] || !n.Before(g.ExpiresAt()) {
				return nil, domain.ErrUploadGrantNotFound
			}
			return g, nil
		},
		ConsumeFn: func(_ context.Context, h string, n time.Time) (*domain.UploadGrant, error) {
			g, ok := f.grants[h]
			if !ok || f.used[h] || !n.Before(g.ExpiresAt()) {
				return nil, domain.ErrUploadGrantNotFound
			}
			f.used[h] = true
			return g, nil
		},
	}
	f.app = app.New(app.Deps{
		Artefacts:    artRepo,
		Folders:      f.folderRepo,
		Shares:       shareRepo,
		Files:        fileStore,
		UploadGrants: grantRepo,
		UoW: &uowtest.MockUnitOfWork{DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
			return fn(ctx, repos)
		}},
		Publisher:  &versionpubtest.MockPublisher{PublishVersionFn: func(context.Context, versionpub.VersionEvent) error { return nil }},
		Identity:   f.identity,
		FileLimits: domain.FileLimits{MaxFileSizeBytes: 1 << 20, MaxVersionSizeBytes: 4 << 20},
		Now:        func() time.Time { return now },
	})
	return f
}

var cssFile = []domain.ArtefactFile{{Path: "style.css", Content: []byte("body{}")}}

func TestIssueUploadGrantStoresOnlyTokenHash(t *testing.T) {
	f := newUploadFixture(t)
	v, err := f.app.IssueUploadGrant(context.Background(), &domain.Actor{UserID: f.editorID}, f.art.ID(), "", "msg")
	require.NoError(t, err)
	require.NotEmpty(t, v.Token)
	assert.Equal(t, domain.UploadModePatch, v.Mode)
	_, rawStored := f.grants[v.Token]
	assert.False(t, rawStored, "raw token must never be persisted")
	g, ok := f.grants[crypto.SHA256Hex(v.Token)]
	require.True(t, ok)
	assert.Equal(t, f.editorID, g.UserID())
	assert.Equal(t, f.art.ID(), g.ArtefactID())
}

func TestIssueUploadGrantRequiresEditor(t *testing.T) {
	f := newUploadFixture(t)
	_, err := f.app.IssueUploadGrant(context.Background(), &domain.Actor{UserID: f.readerID}, f.art.ID(), "patch", "")
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = f.app.IssueUploadGrant(context.Background(), &domain.Actor{UserID: domain.UserID(domain.NewID())}, f.art.ID(), "patch", "")
	assert.ErrorIs(t, err, domain.ErrNotFound, "strangers get 404 (anti-IDOR)")
	_, err = f.app.IssueUploadGrant(context.Background(), &domain.Actor{UserID: f.editorID}, f.art.ID(), "merge", "")
	assert.ErrorIs(t, err, domain.ErrValidation)
	assert.Empty(t, f.grants)
}

func TestPublishWithUploadGrantIsSingleUseAndActsAsIssuer(t *testing.T) {
	f := newUploadFixture(t)
	ctx := context.Background()
	v, err := f.app.IssueUploadGrant(ctx, &domain.Actor{UserID: f.editorID}, f.art.ID(), "patch", "via curl")
	require.NoError(t, err)

	require.NoError(t, f.app.CheckUploadGrant(ctx, v.Token))
	d, err := f.app.PublishWithUploadGrant(ctx, v.Token, cssFile)
	require.NoError(t, err)
	require.NotNil(t, f.publisher)
	assert.Equal(t, f.editorID, *f.publisher)
	assert.Equal(t, "via curl", d.Version.Message())
	paths := []string{}
	for _, p := range f.published {
		paths = append(paths, p.Path)
	}
	assert.ElementsMatch(t, []string{"index.html", "style.css"}, paths, "patch mode keeps existing files")

	_, err = f.app.PublishWithUploadGrant(ctx, v.Token, cssFile)
	assert.ErrorIs(t, err, domain.ErrUploadGrantNotFound, "grant must be single-use")
	assert.ErrorIs(t, f.app.CheckUploadGrant(ctx, v.Token), domain.ErrUploadGrantNotFound)
}

func TestPublishWithUploadGrantUsesFreshGroups(t *testing.T) {
	f := newUploadFixture(t)
	ctx := context.Background()
	v, err := f.app.IssueUploadGrant(ctx, &domain.Actor{UserID: f.groupUser, Groups: []string{"designers"}}, f.art.ID(), "patch", "")
	require.NoError(t, err)
	_, err = f.app.PublishWithUploadGrant(ctx, v.Token, cssFile)
	require.NoError(t, err)
}

func TestPublishWithUploadGrantRechecksRole(t *testing.T) {
	f := newUploadFixture(t)
	ctx := context.Background()
	v, err := f.app.IssueUploadGrant(ctx, &domain.Actor{UserID: f.editorID}, f.art.ID(), "patch", "")
	require.NoError(t, err)
	f.shares = f.shares[1:] // editor share revoked after issuance
	_, err = f.app.PublishWithUploadGrant(ctx, v.Token, cssFile)
	assert.ErrorIs(t, err, domain.ErrNotFound)
	assert.Nil(t, f.publisher)
}

func TestPublishWithUploadGrantRejectsInvalidFilesWithoutConsuming(t *testing.T) {
	f := newUploadFixture(t)
	ctx := context.Background()
	v, err := f.app.IssueUploadGrant(ctx, &domain.Actor{UserID: f.editorID}, f.art.ID(), "patch", "")
	require.NoError(t, err)
	_, err = f.app.PublishWithUploadGrant(ctx, v.Token, []domain.ArtefactFile{{Path: "../evil.html", Content: []byte("x")}})
	assert.ErrorIs(t, err, domain.ErrValidation)
	_, err = f.app.PublishWithUploadGrant(ctx, v.Token, nil)
	assert.ErrorIs(t, err, domain.ErrValidation)
	require.NoError(t, f.app.CheckUploadGrant(ctx, v.Token), "invalid payloads must not burn the grant")
}

func TestUploadGrantRejectsUnknownToken(t *testing.T) {
	f := newUploadFixture(t)
	ctx := context.Background()
	assert.ErrorIs(t, f.app.CheckUploadGrant(ctx, ""), domain.ErrUploadGrantNotFound)
	assert.ErrorIs(t, f.app.CheckUploadGrant(ctx, "nope"), domain.ErrUploadGrantNotFound)
	_, err := f.app.PublishWithUploadGrant(ctx, "nope", cssFile)
	assert.ErrorIs(t, err, domain.ErrUploadGrantNotFound)
}

func TestCreateUploadGrantCreatesArtefactOnUpload(t *testing.T) {
	f := newUploadFixture(t)
	ctx := context.Background()
	var created *domain.Artefact
	f.artRepo.CreateFn = func(_ context.Context, a *domain.Artefact) error { created = a; return nil }

	v, err := f.app.IssueCreateUploadGrant(ctx, &domain.Actor{UserID: f.editorID}, domain.UploadCreateSpec{Title: "New board"}, "first")
	require.NoError(t, err)
	assert.Equal(t, domain.UploadModeReplace, v.Mode)
	assert.Nil(t, created, "nothing is created before the upload")

	d, err := f.app.PublishWithUploadGrant(ctx, v.Token, []domain.ArtefactFile{{Path: "index.html", Content: []byte("<h1>x</h1>")}})
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Equal(t, "New board", created.Title())
	assert.Equal(t, f.editorID, created.OwnerID(), "the issuing user owns the new artefact")
	assert.Equal(t, 1, d.Version.VersionNum(), "uploaded files are version 1, no placeholder")
	assert.Equal(t, "first", d.Version.Message())

	_, err = f.app.PublishWithUploadGrant(ctx, v.Token, cssFile)
	assert.ErrorIs(t, err, domain.ErrUploadGrantNotFound, "single use")
}

func TestCreateUploadGrantValidatesBeforeIssuing(t *testing.T) {
	f := newUploadFixture(t)
	ctx := context.Background()
	_, err := f.app.IssueCreateUploadGrant(ctx, &domain.Actor{UserID: f.editorID}, domain.UploadCreateSpec{Title: ""}, "")
	assert.ErrorIs(t, err, domain.ErrValidation)
	_, err = f.app.IssueCreateUploadGrant(ctx, nil, domain.UploadCreateSpec{Title: "x"}, "")
	assert.ErrorIs(t, err, domain.ErrUnauthorized)

	someoneElsesFolder := domain.FolderID(domain.NewID())
	f.folderRepo.FindByIDForOwnerFn = func(context.Context, domain.FolderID, domain.UserID) (*domain.Folder, error) {
		return nil, domain.ErrFolderNotFound
	}
	_, err = f.app.IssueCreateUploadGrant(ctx, &domain.Actor{UserID: f.editorID}, domain.UploadCreateSpec{Title: "x", FolderID: &someoneElsesFolder}, "")
	assert.ErrorIs(t, err, domain.ErrNotFound, "foreign folders are 404 (anti-IDOR)")
	assert.Empty(t, f.grants)
}

func TestPublishReturnsLintWarnings(t *testing.T) {
	f := newUploadFixture(t)
	ctx := context.Background()
	v, err := f.app.IssueUploadGrant(ctx, &domain.Actor{UserID: f.editorID}, f.art.ID(), "replace", "")
	require.NoError(t, err)
	d, err := f.app.PublishWithUploadGrant(ctx, v.Token, []domain.ArtefactFile{
		{Path: "index.html", Content: []byte(`<div style="background:url(/bg.png)"></div><script src="app.js"></script>`)},
	})
	require.NoError(t, err, "warnings never block a publish")
	codes := map[string]string{}
	for _, w := range d.Warnings {
		codes[w.Ref] = w.Code
	}
	assert.Equal(t, "ABSOLUTE_PATH", codes["/bg.png"])
	assert.Equal(t, "MISSING_FILE", codes["app.js"])
}

func TestIssuePreviewTicketRequiresReadAndIsReadOnly(t *testing.T) {
	f := newUploadFixture(t)
	ctx := context.Background()
	var gotRole domain.Role
	var gotOwnRole domain.Role
	issued := 0
	f.identity.IssuePreviewTicketFn = func(_ context.Context, uid domain.UserID, aid domain.ArtefactID, ownRole domain.Role) (string, time.Time, error) {
		issued++
		gotRole = domain.RoleRead
		gotOwnRole = ownRole
		return "tk-" + string(uid), time.Now().Add(5 * time.Minute), nil
	}
	v, err := f.app.IssuePreviewTicket(ctx, &domain.Actor{UserID: f.readerID}, f.art.ID())
	require.NoError(t, err)
	assert.Equal(t, "tk-"+string(f.readerID), v.Ticket)
	assert.Equal(t, domain.RoleRead, v.Role)
	assert.Equal(t, domain.RoleRead, gotRole)
	assert.Equal(t, domain.RoleRead, gotOwnRole, "share holder preview records ownRole=read")

	stranger := &domain.Actor{UserID: domain.UserID(domain.NewID())}
	_, err = f.app.IssuePreviewTicket(ctx, stranger, f.art.ID())
	assert.ErrorIs(t, err, domain.ErrNotFound, "strangers get 404 (anti-IDOR)")
	_, err = f.app.IssuePreviewTicket(ctx, nil, f.art.ID())
	assert.ErrorIs(t, err, domain.ErrUnauthorized)
	assert.Equal(t, 1, issued)

	// When opened via an open public link, a stranger's preview ticket MUST record ownRole=RoleNone
	// so closing or password-protecting the link ends the preview session immediately.
	require.NoError(t, f.art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessRead}, time.Now()))
	_, err = f.app.IssuePreviewTicket(ctx, stranger, f.art.ID())
	require.NoError(t, err)
	assert.Equal(t, domain.RoleNone, gotOwnRole, "public-link stranger preview must record ownRole=none")
	assert.Equal(t, 2, issued)
}

func TestSetPublicContributeThroughApp(t *testing.T) {
	f := newUploadFixture(t)
	ctx := context.Background()
	owner := &domain.Actor{UserID: f.ownerID}
	_, err := f.app.SetPublicAccess(ctx, owner, f.art.ID(), domain.PublicAccessChange{Public: domain.AccessContribute})
	assert.ErrorIs(t, err, domain.ErrAnonymousWriteNotConfirmed)

	art, err := f.app.SetPublicAccess(ctx, owner, f.art.ID(), domain.PublicAccessChange{Public: domain.AccessContribute, ConfirmAnonymousWrite: true})
	require.NoError(t, err)
	require.NotNil(t, art.PublicAccessExpiresAt())
	assert.Equal(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC).Add(24*time.Hour), *art.PublicAccessExpiresAt(), "24h from the app clock")

	_, err = f.app.SetPublicAccess(ctx, &domain.Actor{UserID: f.editorID}, f.art.ID(), domain.PublicAccessChange{Public: domain.AccessRead})
	assert.ErrorIs(t, err, domain.ErrForbidden, "owner only")
}
