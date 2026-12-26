package app_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport/docdbporttest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/versionpub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/versionpub/versionpubtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo/commentrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo/folderrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo/sharerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow/uowtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRBACAndAntiIDORAcrossRoles(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	readerID := domain.UserID(domain.NewID())
	contributorID := domain.UserID(domain.NewID())
	editorID := domain.UserID(domain.NewID())
	strangerID := domain.UserID(domain.NewID())

	art := domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "CRM", "", "index.html", 1, true, 1<<20, domain.AccessNone, domain.AccessNone, 1, now, now)
	v1 := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), art.ID(), 1, "init", ownerID, 12, 1, now)
	storedFiles := map[domain.VersionID][]domain.ArtefactFile{
		v1.ID(): {{Path: "index.html", MIMEType: "text/html", Content: []byte("<h1>v1</h1>"), SizeBytes: 11}},
	}
	shares := []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), art.ID(), domain.PrincipalUser, string(readerID), "r", domain.RoleRead, ownerID, now, now),
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), art.ID(), domain.PrincipalGroup, "contributors", "contributors", domain.RoleContribute, ownerID, now, now),
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), art.ID(), domain.PrincipalUser, string(editorID), "e", domain.RoleEditor, ownerID, now, now),
	}

	var publishedEvt *versionpub.VersionEvent
	artRepo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn: func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return art, nil },
		UpdateFn:   func(_ context.Context, updated *domain.Artefact) error { art = updated; return nil },
		FindVersionFn: func(_ context.Context, _ domain.ArtefactID, num int) (*domain.ArtefactVersion, error) {
			if num == 1 {
				return v1, nil
			}
			return nil, domain.ErrVersionNotFound
		},
		CreateVersionFn: func(_ context.Context, v *domain.ArtefactVersion) error { v1 = v; return nil },
	}
	shareRepo := &sharerepotest.MockShareRepository{
		ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return shares, nil },
	}
	fileStore := &filestoretest.MockFileStore{
		ListVersionFilesFn: func(_ context.Context, vid domain.VersionID) ([]domain.ArtefactFile, error) {
			return storedFiles[vid], nil
		},
		PutVersionFilesFn: func(_ context.Context, vid domain.VersionID, files []domain.ArtefactFile) error {
			storedFiles[vid] = files
			return nil
		},
	}
	repos := &uowtest.MockRepositories{
		OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
		ArtefactsFn: func() artefactrepo.ArtefactRepository { return artRepo },
		FilesFn:     func() filestore.FileStore { return fileStore },
		SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
		SharesFn:    func() sharerepo.ShareRepository { return shareRepo },
		FoldersFn:   func() folderrepo.FolderRepository { return &folderrepotest.MockFolderRepository{} },
	}

	a := app.New(app.Deps{
		Artefacts: artRepo,
		Shares:    shareRepo,
		Files:     fileStore,
		UoW: &uowtest.MockUnitOfWork{
			DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
				return fn(ctx, repos)
			},
		},
		Publisher: &versionpubtest.MockPublisher{
			PublishVersionFn: func(_ context.Context, evt versionpub.VersionEvent) error {
				publishedEvt = &evt
				return nil
			},
		},
		DocDB: &docdbporttest.MockDocDB{
			PutDocumentFn: func(_ context.Context, _ domain.ArtefactID, col, id string, data json.RawMessage, _ *int, caller docdbport.Caller) (docdbport.Document, error) {
				assert.True(t, caller.CanWrite)
				return docdbport.Document{Collection: col, ID: id, Data: data, Version: 1}, nil
			},
		},
		Now: func() time.Time { return now },
	})

	// 1. Stranger gets 404 ErrArtefactNotFound (anti-IDOR).
	_, err := a.GetArtefact(context.Background(), &domain.Actor{UserID: strangerID}, art.ID(), nil)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)

	// 2. Reader can read, CANNOT write to DocDB (403).
	_, err = a.GetArtefact(context.Background(), &domain.Actor{UserID: readerID}, art.ID(), nil)
	require.NoError(t, err)
	_, err = a.PutDocument(context.Background(), &domain.Actor{UserID: readerID}, art.ID(), "items", "1", json.RawMessage(`{"x":1}`), nil)
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// 3. Group contributor CAN write to DocDB, CANNOT publish code (403).
	contribActor := &domain.Actor{UserID: contributorID, Groups: []string{"contributors"}}
	_, err = a.PutDocument(context.Background(), contribActor, art.ID(), "items", "1", json.RawMessage(`{"x":1}`), nil)
	require.NoError(t, err)
	_, err = a.PublishVersion(context.Background(), contribActor, art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("<h1>hack</h1>")}},
	})
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// 3b. Source files are only exposed to roles that can edit them (editor, owner): readers and
	//     contributors get the artefact metadata without files (they only see the rendered artefact).
	readerDetail, err := a.GetArtefact(context.Background(), &domain.Actor{UserID: readerID}, art.ID(), nil)
	require.NoError(t, err)
	assert.Empty(t, readerDetail.Files, "reader must not receive source files")
	assert.Equal(t, domain.RoleRead, readerDetail.Role)
	contribDetail, err := a.GetArtefact(context.Background(), contribActor, art.ID(), nil)
	require.NoError(t, err)
	assert.Empty(t, contribDetail.Files, "contributor must not receive source files")
	editorDetail, err := a.GetArtefact(context.Background(), &domain.Actor{UserID: editorID}, art.ID(), nil)
	require.NoError(t, err)
	assert.Len(t, editorDetail.Files, 1, "editor receives source files")
	ownerDetail, err := a.GetArtefact(context.Background(), &domain.Actor{UserID: ownerID}, art.ID(), nil)
	require.NoError(t, err)
	assert.Len(t, ownerDetail.Files, 1, "owner receives source files")

	// 4. Editor CAN patch-publish a new version and triggers WS version event, CANNOT list shares (403).
	editorActor := &domain.Actor{UserID: editorID}
	detail, err := a.PublishVersion(context.Background(), editorActor, art.ID(), artefactuc.UpdateFilesInput{
		Mode:    "patch",
		Message: "Add styles",
		Files:   []domain.ArtefactFile{{Path: "style.css", Content: []byte("body{color:red}")}},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, detail.Version.VersionNum())
	assert.Len(t, detail.Files, 2) // index.html preserved + style.css added!
	require.NotNil(t, publishedEvt)
	assert.Equal(t, 2, publishedEvt.VersionNum)

	_, err = a.ListShares(context.Background(), editorActor, art.ID())
	assert.ErrorIs(t, err, domain.ErrForbidden)
}

func TestGetFileForRenderSPAFallback(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	art := domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "SPA", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, now, now)
	v1 := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), art.ID(), 1, "init", ownerID, 20, 1, now)

	a := app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn:    func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return art, nil },
			FindVersionFn: func(context.Context, domain.ArtefactID, int) (*domain.ArtefactVersion, error) { return v1, nil },
		},
		Files: &filestoretest.MockFileStore{
			GetVersionFileFn: func(_ context.Context, _ domain.VersionID, p string) (domain.ArtefactFile, error) {
				if p == "index.html" {
					return domain.ArtefactFile{Path: "index.html", MIMEType: "text/html", Content: []byte("<html>SPA</html>")}, nil
				}
				return domain.ArtefactFile{}, domain.ErrFileNotFound
			},
		},
	})

	// Extensionless SPA route falls back to index.html.
	rf, err := a.GetFileForRender(context.Background(), art.ID(), "/dashboard/42", 0)
	require.NoError(t, err)
	assert.Equal(t, "index.html", rf.File.Path)
	assert.Equal(t, 1, rf.VersionNum)

	// Missing static asset with extension MUST still return 404 ErrFileNotFound.
	_, err = a.GetFileForRender(context.Background(), art.ID(), "/assets/missing.js", 0)
	assert.ErrorIs(t, err, domain.ErrFileNotFound)
}

func TestSetPublicAndOrgAccessPermissions(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	ssoUserID := domain.UserID(domain.NewID())

	art := domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "Board", "", "index.html", 1, true, 1<<20, domain.AccessNone, domain.AccessNone, 1, now, now)
	v1 := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), art.ID(), 1, "init", ownerID, 12, 1, now)

	artRepo := &artefactrepotest.MockArtefactRepository{
		FindByIDFn:    func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return art, nil },
		UpdateFn:      func(_ context.Context, updated *domain.Artefact) error { art = updated; return nil },
		FindVersionFn: func(context.Context, domain.ArtefactID, int) (*domain.ArtefactVersion, error) { return v1, nil },
		ListPublicOwnedFn: func(_ context.Context, oid domain.UserID) ([]*domain.Artefact, error) {
			if oid == ownerID && (art.PublicAccess().IsActive() || art.OrgAccess().IsActive()) {
				return []*domain.Artefact{art}, nil
			}
			return nil, nil
		},
	}
	shareRepo := &sharerepotest.MockShareRepository{
		ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return nil, nil },
	}
	fileStore := &filestoretest.MockFileStore{
		ListVersionFilesFn: func(context.Context, domain.VersionID) ([]domain.ArtefactFile, error) {
			return []domain.ArtefactFile{{Path: "index.html", MIMEType: "text/html", Content: []byte("<h1>v1</h1>")}}, nil
		},
	}
	a := app.New(app.Deps{
		Artefacts: artRepo,
		Shares:    shareRepo,
		Files:     fileStore,
		DocDB: &docdbporttest.MockDocDB{
			PutDocumentFn: func(_ context.Context, _ domain.ArtefactID, col, id string, data json.RawMessage, _ *int, _ docdbport.Caller) (docdbport.Document, error) {
				return docdbport.Document{Collection: col, ID: id, Data: data, Version: 1}, nil
			},
		},
		Now: func() time.Time { return now },
	})

	owner := &domain.Actor{UserID: ownerID}
	ssoUser := &domain.Actor{UserID: ssoUserID}

	// Initially private: SSO user gets 404, public list is empty.
	_, err := a.GetArtefact(context.Background(), ssoUser, art.ID(), nil)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	pubList, err := a.ListMyPublicArtefacts(context.Background(), owner)
	require.NoError(t, err)
	assert.Empty(t, pubList)

	// Owner cannot set editor/owner as public or org access.
	_, err = a.SetPublicAccess(context.Background(), owner, art.ID(), domain.PublicAccessChange{Public: domain.AccessLevel("editor"), Org: domain.AccessNone})
	assert.ErrorIs(t, err, domain.ErrInvalidAccessLevel)

	// Owner enables public=read, org=contribute.
	updated, err := a.SetPublicAccess(context.Background(), owner, art.ID(), domain.PublicAccessChange{Public: domain.AccessRead, Org: domain.AccessContribute})
	require.NoError(t, err)
	assert.Equal(t, domain.AccessRead, updated.PublicAccess())
	assert.Equal(t, domain.AccessContribute, updated.OrgAccess())

	// Public render query sees AccessRead.
	pubLvl, err := a.GetPublicAccessForRender(context.Background(), art.ID())
	require.NoError(t, err)
	assert.Equal(t, domain.AccessRead, pubLvl)

	// Owner's public list now shows the artefact.
	pubList, err = a.ListMyPublicArtefacts(context.Background(), owner)
	require.NoError(t, err)
	require.Len(t, pubList, 1)
	assert.Equal(t, art.ID(), pubList[0].Artefact.ID())

	// SSO user can now read & contribute to DocDB, CANNOT publish code or change public access!
	detail, err := a.GetArtefact(context.Background(), ssoUser, art.ID(), nil)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleContribute, detail.Role)

	_, err = a.PutDocument(context.Background(), ssoUser, art.ID(), "notes", "1", json.RawMessage(`{"ok":true}`), nil)
	require.NoError(t, err)

	_, err = a.PublishVersion(context.Background(), ssoUser, art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("<h1>pwn</h1>")}},
	})
	assert.ErrorIs(t, err, domain.ErrForbidden)

	_, err = a.SetPublicAccess(context.Background(), ssoUser, art.ID(), domain.PublicAccessChange{Public: domain.AccessNone, Org: domain.AccessNone})
	assert.ErrorIs(t, err, domain.ErrForbidden)
}

func TestCommentsRBACAnonymousBlockedAndResolution(t *testing.T) {
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	ownerID := domain.UserID(domain.NewID())
	readerID := domain.UserID(domain.NewID())
	otherReaderID := domain.UserID(domain.NewID())
	strangerID := domain.UserID(domain.NewID())

	art := domain.ReconstituteArtefact(domain.NewArtefactID(), ownerID, nil, "Spec Doc", "", "index.html", 1, false, 0, domain.AccessRead, domain.AccessNone, 1, now, now)
	_ = art.SetKind(domain.KindDocument)

	var stored []*domain.Comment
	commentRepo := &commentrepotest.MockCommentRepository{
		CreateFn: func(_ context.Context, c *domain.Comment) error {
			stored = append(stored, c)
			return nil
		},
		ListByArtefactFn: func(_ context.Context, _ domain.ArtefactID) ([]*domain.Comment, error) {
			return stored, nil
		},
		FindByIDFn: func(_ context.Context, _ domain.ArtefactID, id domain.CommentID) (*domain.Comment, error) {
			for _, c := range stored {
				if c.ID() == id {
					return c, nil
				}
			}
			return nil, domain.ErrCommentNotFound
		},
		UpdateFn: func(_ context.Context, c *domain.Comment) error {
			for i, cur := range stored {
				if cur.ID() == c.ID() {
					stored[i] = c
					return nil
				}
			}
			return domain.ErrCommentNotFound
		},
		DeleteFn: func(_ context.Context, _ domain.ArtefactID, id domain.CommentID) error {
			for i, cur := range stored {
				if cur.ID() == id {
					stored = append(stored[:i], stored[i+1:]...)
					return nil
				}
			}
			return domain.ErrCommentNotFound
		},
	}

	a := app.New(app.Deps{
		Artefacts: &artefactrepotest.MockArtefactRepository{
			FindByIDFn: func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return art, nil },
		},
		Shares: &sharerepotest.MockShareRepository{
			ListByArtefactFn: func(context.Context, domain.ArtefactID) ([]*domain.Share, error) { return nil, nil },
		},
		Comments: commentRepo,
		Now:      func() time.Time { return now },
	})

	// 1. Anonymous (nil actor) CANNOT comment or list comments even on a public artefact!
	_, err := a.AddComment(context.Background(), nil, art.ID(), "anon spam", "", nil, "", nil)
	assert.ErrorIs(t, err, domain.ErrActorRequired)
	_, err = a.ListComments(context.Background(), nil, art.ID())
	assert.ErrorIs(t, err, domain.ErrActorRequired)

	// 2. Authenticated reader CAN add a comment bound to their SSO identity.
	reader := &domain.Actor{UserID: readerID, Email: "bob@corp.io", DisplayName: "Bob Dupont"}
	c, err := a.AddComment(context.Background(), reader, art.ID(), "Corriger la section 2", "section:2", &domain.CommentAnchor{
		Kind:     "element",
		Selector: "section:nth-of-type(2)",
		Tag:      "section",
		Quote:    "Section 2",
	}, "", nil)
	require.NoError(t, err)
	assert.Equal(t, readerID, c.AuthorID())
	assert.Equal(t, "bob@corp.io", c.AuthorEmail())
	assert.Equal(t, "Bob Dupont", c.AuthorName())
	assert.Equal(t, "section:2", c.Anchor())
	require.NotNil(t, c.AnchorData())
	assert.Equal(t, "section", c.AnchorData().Tag)

	// 3. Another authenticated reader cannot delete Bob's comment (403), nor resolve it (403).
	other := &domain.Actor{UserID: otherReaderID, Email: "carol@corp.io", DisplayName: "Carol"}
	assert.ErrorIs(t, a.DeleteComment(context.Background(), other, art.ID(), c.ID()), domain.ErrForbidden)
	_, err = a.SetCommentResolved(context.Background(), other, art.ID(), c.ID(), true)
	assert.ErrorIs(t, err, domain.ErrForbidden)

	// 4. Owner can resolve and delete any comment; stranger gets 404 when artefact is private.
	owner := &domain.Actor{UserID: ownerID, Email: "alice@corp.io", DisplayName: "Alice"}
	resolved, err := a.SetCommentResolved(context.Background(), owner, art.ID(), c.ID(), true)
	require.NoError(t, err)
	assert.True(t, resolved.Resolved())

	require.NoError(t, a.DeleteComment(context.Background(), owner, art.ID(), c.ID()))
	list, err := a.ListComments(context.Background(), owner, art.ID())
	require.NoError(t, err)
	assert.Empty(t, list)

	require.NoError(t, art.SetPublicAccess(domain.PublicAccessChange{Public: domain.AccessNone, Org: domain.AccessNone}, now))
	_, err = a.ListComments(context.Background(), &domain.Actor{UserID: strangerID}, art.ID())
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
}
