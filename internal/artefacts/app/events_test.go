package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore/filestoretest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub/changepubtest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/eventrepo/eventrepotest"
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

type eventFixture struct {
	now       time.Time
	art       *domain.Artefact
	owner     *domain.Actor
	editor    *domain.Actor
	reader    *domain.Actor
	stranger  *domain.Actor
	shares    []*domain.Share
	folders   []*domain.Folder
	events    *eventrepotest.MockEventRepository
	recorded  []domain.Event
	changePub *changepubtest.MockPublisher
	changes   []changepub.Change
	app       *app.App
}

func newEventFixture(t *testing.T) *eventFixture {
	t.Helper()
	fx := &eventFixture{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	fx.owner = &domain.Actor{UserID: domain.UserID(domain.NewID()), DisplayName: "Olivia Owner", Groups: []string{"team"}}
	fx.editor = &domain.Actor{UserID: domain.UserID(domain.NewID()), DisplayName: "Ed"}
	fx.reader = &domain.Actor{UserID: domain.UserID(domain.NewID()), DisplayName: "Rita"}
	fx.stranger = &domain.Actor{UserID: domain.UserID(domain.NewID()), DisplayName: "Stan"}
	fx.art = domain.ReconstituteArtefact(domain.NewArtefactID(), fx.owner.UserID, nil, "Audited", "", "index.html", 1, false, 0, domain.AccessNone, domain.AccessNone, 1, fx.now, fx.now)
	fx.shares = []*domain.Share{
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(fx.editor.UserID), "ed@corp.io", domain.RoleEditor, fx.owner.UserID, fx.now, fx.now),
		domain.ReconstituteShare(domain.ShareID(domain.NewID()), fx.art.ID(), domain.PrincipalUser, string(fx.reader.UserID), "rita@corp.io", domain.RoleRead, fx.owner.UserID, fx.now, fx.now),
	}
	versions := map[int]*domain.ArtefactVersion{
		1: domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), fx.art.ID(), 1, "init", fx.owner.UserID, 4, 1, fx.now),
	}
	stored := map[domain.VersionID][]domain.ArtefactFile{
		versions[1].ID(): {{Path: "index.html", MIMEType: "text/html", Content: []byte("<p>"), SizeBytes: 3}},
	}
	repo := &artefactrepotest.MockArtefactRepository{
		CreateFn:   func(context.Context, *domain.Artefact) error { return nil },
		FindByIDFn: func(context.Context, domain.ArtefactID) (*domain.Artefact, error) { return fx.art, nil },
		UpdateFn:   func(_ context.Context, a *domain.Artefact) error { fx.art = a; return nil },
		DetachFolderFn: func(context.Context, domain.FolderID, domain.UserID) error {
			return nil
		},
		FindVersionFn: func(_ context.Context, _ domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
			if v, ok := versions[n]; ok {
				return v, nil
			}
			return nil, domain.ErrVersionNotFound
		},
		CreateVersionFn: func(_ context.Context, v *domain.ArtefactVersion) error {
			versions[v.VersionNum()] = v
			return nil
		},
		SetVersionLabelFn: func(_ context.Context, _ domain.ArtefactID, n int, label string) (*domain.ArtefactVersion, error) {
			return versions[n], nil
		},
		TrashFn:   func(context.Context, domain.ArtefactID, time.Time) error { return nil },
		RestoreFn: func(context.Context, domain.ArtefactID, domain.UserID, time.Time, time.Time) error { return nil },
	}
	files := &filestoretest.MockFileStore{
		ListVersionFilesFn: func(_ context.Context, id domain.VersionID) ([]domain.ArtefactFile, error) { return stored[id], nil },
		PutVersionFilesFn: func(_ context.Context, id domain.VersionID, f []domain.ArtefactFile) error {
			stored[id] = f
			return nil
		},
	}
	shareRepo := &sharerepotest.MockShareRepository{
		ListByArtefactFn: func(_ context.Context, id domain.ArtefactID) ([]*domain.Share, error) {
			if id != fx.art.ID() {
				return nil, nil
			}
			return append([]*domain.Share(nil), fx.shares...), nil
		},
		UpsertFn: func(_ context.Context, sh *domain.Share) error {
			for i, existing := range fx.shares {
				if existing.PrincipalType() == sh.PrincipalType() && existing.PrincipalID() == sh.PrincipalID() {
					fx.shares[i] = sh
					return nil
				}
			}
			fx.shares = append(fx.shares, sh)
			return nil
		},
		DeleteFn: func(_ context.Context, _ domain.ArtefactID, ptype domain.PrincipalType, pid string) error {
			kept := make([]*domain.Share, 0, len(fx.shares))
			for _, existing := range fx.shares {
				if existing.PrincipalType() == ptype && existing.PrincipalID() == pid {
					continue
				}
				kept = append(kept, existing)
			}
			fx.shares = kept
			return nil
		},
	}
	folderRepo := &folderrepotest.MockFolderRepository{
		CreateFn: func(_ context.Context, f *domain.Folder) error {
			fx.folders = append(fx.folders, f)
			return nil
		},
		UpdateFn: func(_ context.Context, f *domain.Folder) error {
			for i, existing := range fx.folders {
				if existing.ID() == f.ID() {
					fx.folders[i] = f
					return nil
				}
			}
			fx.folders = append(fx.folders, f)
			return nil
		},
		DeleteFn: func(_ context.Context, id domain.FolderID, _ domain.UserID) error {
			kept := fx.folders[:0]
			for _, existing := range fx.folders {
				if existing.ID() != id {
					kept = append(kept, existing)
				}
			}
			fx.folders = kept
			return nil
		},
		FindByIDForOwnerFn: func(_ context.Context, id domain.FolderID, ownerID domain.UserID) (*domain.Folder, error) {
			for _, existing := range fx.folders {
				if existing.ID() == id && existing.OwnerID() == ownerID {
					return existing, nil
				}
			}
			return nil, domain.ErrFolderNotFound
		},
		ListByOwnerFn: func(_ context.Context, ownerID domain.UserID) ([]*domain.Folder, error) {
			out := make([]*domain.Folder, 0, len(fx.folders))
			for _, f := range fx.folders {
				if f.OwnerID() == ownerID {
					out = append(out, f)
				}
			}
			return out, nil
		},
	}
	fx.events = &eventrepotest.MockEventRepository{
		RecordFn: func(_ context.Context, ev domain.Event) error {
			fx.recorded = append(fx.recorded, ev)
			return nil
		},
	}
	fx.changePub = &changepubtest.MockPublisher{
		PublishChangeFn: func(_ context.Context, evt changepub.Change) error {
			fx.changes = append(fx.changes, evt)
			return nil
		},
	}
	fx.app = app.New(app.Deps{
		Artefacts:       repo,
		Shares:          shareRepo,
		Files:           files,
		Folders:         folderRepo,
		Events:          fx.events,
		ChangePublisher: fx.changePub,
		UoW: &uowtest.MockUnitOfWork{
			DoFn: func(ctx context.Context, fn func(context.Context, uow.Repositories) error) error {
				return fn(ctx, &uowtest.MockRepositories{
					OriginsFn:   func() originrepo.OriginRepository { return acceptingOrigins() },
					ArtefactsFn: func() artefactrepo.ArtefactRepository { return repo },
					FilesFn:     func() filestore.FileStore { return files },
					SearchFn:    func() searchrepo.SearchRepository { return acceptingSearch() },
					SharesFn:    func() sharerepo.ShareRepository { return shareRepo },
					FoldersFn:   func() folderrepo.FolderRepository { return folderRepo },
				})
			},
		},
		TrashRetention: 30 * 24 * time.Hour,
		Now:            func() time.Time { return fx.now },
	})
	return fx
}

func (fx *eventFixture) actions() []domain.EventAction {
	out := make([]domain.EventAction, 0, len(fx.recorded))
	for _, ev := range fx.recorded {
		out = append(out, ev.Action)
	}
	return out
}

func TestOwnerChangesAreRecordedInTheEventLog(t *testing.T) {
	ctx := context.Background()
	fx := newEventFixture(t)

	_, err := fx.app.SetShare(ctx, fx.owner, fx.art.ID(), domain.PrincipalGroup, "team", domain.RoleEditor)
	require.NoError(t, err)
	require.NoError(t, fx.app.RemoveShare(ctx, fx.owner, fx.art.ID(), domain.PrincipalUser, string(fx.reader.UserID)))
	_, err = fx.app.SetPublicAccess(ctx, fx.owner, fx.art.ID(), domain.PublicAccessChange{Public: domain.AccessRead, Org: domain.AccessNone})
	require.NoError(t, err)
	require.NoError(t, fx.app.DeleteArtefact(ctx, fx.owner, fx.art.ID()))
	_, err = fx.app.RestoreArtefact(ctx, fx.owner, fx.art.ID())
	require.NoError(t, err)

	assert.Equal(t, []domain.EventAction{
		domain.EventShareSet, domain.EventShareRemove, domain.EventPublicAccessSet,
		domain.EventArtefactTrash, domain.EventArtefactRestore,
	}, fx.actions())
	for _, ev := range fx.recorded {
		assert.Equal(t, fx.art.ID(), ev.ArtefactID)
		assert.Equal(t, fx.owner.UserID, ev.ActorID)
		assert.Equal(t, "Olivia Owner", ev.ActorName)
		assert.Equal(t, fx.now, ev.CreatedAt)
	}
	assert.Equal(t, map[string]string{"principal_type": "group", "principal": "team", "role": "editor"}, fx.recorded[0].Details)
	assert.Equal(t, "rita@corp.io", fx.recorded[1].Details["principal"], "removals name the principal, not its id")
	assert.Equal(t, "read", fx.recorded[2].Details["public_access"])
}

func TestVersionChangesAreRecordedOncePerOperation(t *testing.T) {
	ctx := context.Background()
	fx := newEventFixture(t)

	_, err := fx.app.PublishVersion(ctx, fx.editor, fx.art.ID(), artefactuc.UpdateFilesInput{
		Files: []domain.ArtefactFile{{Path: "index.html", Content: []byte("<p>v2</p>")}},
	})
	require.NoError(t, err)
	_, err = fx.app.RollbackVersion(ctx, fx.editor, fx.art.ID(), 1, "", domain.Origin{})
	require.NoError(t, err)
	_, err = fx.app.LabelVersion(ctx, fx.editor, fx.art.ID(), 1, `<img src=x onerror=alert(1)>`)
	require.NoError(t, err)

	require.Equal(t, []domain.EventAction{domain.EventVersionPublish, domain.EventVersionRestore, domain.EventVersionLabel}, fx.actions(),
		"a restore publishes through the same path but records only version.restore")
	assert.Equal(t, map[string]string{"version": "2"}, fx.recorded[0].Details)
	assert.Equal(t, map[string]string{"version": "3", "from": "1"}, fx.recorded[1].Details)
	assert.Equal(t, `<img src=x onerror=alert(1)>`, fx.recorded[2].Details["label"], "stored as plain text, escaped by the client")
	assert.Equal(t, fx.editor.UserID, fx.recorded[2].ActorID)
}

func TestFailedOperationsRecordNothing(t *testing.T) {
	ctx := context.Background()
	fx := newEventFixture(t)

	_, err := fx.app.SetPublicAccess(ctx, fx.editor, fx.art.ID(), domain.PublicAccessChange{Public: domain.AccessRead})
	require.ErrorIs(t, err, domain.ErrForbidden)
	_, err = fx.app.LabelVersion(ctx, fx.reader, fx.art.ID(), 1, "x")
	require.ErrorIs(t, err, domain.ErrForbidden)
	err = fx.app.DeleteArtefact(ctx, fx.stranger, fx.art.ID())
	require.ErrorIs(t, err, domain.ErrArtefactNotFound)

	assert.Empty(t, fx.recorded)
}

func TestEventRecordingFailureNeverFailsTheOperation(t *testing.T) {
	fx := newEventFixture(t)
	fx.events.RecordFn = func(context.Context, domain.Event) error { return errors.New("db down") }

	_, err := fx.app.SetPublicAccess(context.Background(), fx.owner, fx.art.ID(), domain.PublicAccessChange{Public: domain.AccessRead})
	require.NoError(t, err)
}

func TestListEventsIsOwnerOnly(t *testing.T) {
	ctx := context.Background()
	fx := newEventFixture(t)
	fx.events.ListFn = func(context.Context, domain.ArtefactID, *domain.EventID, int) ([]domain.Event, error) {
		return []domain.Event{}, nil
	}

	_, err := fx.app.ListEvents(ctx, fx.stranger, fx.art.ID(), "", 0)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "no read access: 404")
	_, err = fx.app.ListEvents(ctx, fx.reader, fx.art.ID(), "", 0)
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = fx.app.ListEvents(ctx, fx.editor, fx.art.ID(), "", 0)
	assert.ErrorIs(t, err, domain.ErrForbidden, "editors are not owners")
	_, err = fx.app.ListEvents(ctx, fx.stranger, fx.art.ID(), "not-a-uuid", 0)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "access is checked before the cursor")
	_, err = fx.app.ListEvents(ctx, fx.owner, fx.art.ID(), "not-a-uuid", 0)
	assert.ErrorIs(t, err, domain.ErrInvalidID)
	page, err := fx.app.ListEvents(ctx, fx.owner, fx.art.ID(), "", 0)
	require.NoError(t, err)
	assert.Empty(t, page.Events)
}

func TestListEventsPaginatesWithTheLastEventID(t *testing.T) {
	ctx := context.Background()
	fx := newEventFixture(t)
	all := make([]domain.Event, 5)
	for i := range all {
		all[i] = domain.NewEvent(fx.art.ID(), fx.owner.UserID, "o", domain.EventVersionPublish, nil, fx.now)
	}
	var gotBefore *domain.EventID
	var gotLimit int
	fx.events.ListFn = func(_ context.Context, id domain.ArtefactID, before *domain.EventID, limit int) ([]domain.Event, error) {
		assert.Equal(t, fx.art.ID(), id)
		gotBefore, gotLimit = before, limit
		if limit > len(all) {
			return all, nil
		}
		return all[:limit], nil
	}

	page, err := fx.app.ListEvents(ctx, fx.owner, fx.art.ID(), "", 2)
	require.NoError(t, err)
	assert.Nil(t, gotBefore)
	assert.Equal(t, 3, gotLimit, "one extra row detects the next page")
	assert.Len(t, page.Events, 2)
	assert.Equal(t, string(all[1].ID), page.NextBefore)

	page, err = fx.app.ListEvents(ctx, fx.owner, fx.art.ID(), page.NextBefore, 10)
	require.NoError(t, err)
	require.NotNil(t, gotBefore)
	assert.Equal(t, all[1].ID, *gotBefore)
	assert.Empty(t, page.NextBefore)

	_, err = fx.app.ListEvents(ctx, fx.owner, fx.art.ID(), "", 100000)
	require.NoError(t, err)
	assert.Equal(t, domain.EventMaxLimit+1, gotLimit)
}

func TestPurgeExpiredEventsKeeps180Days(t *testing.T) {
	fx := newEventFixture(t)
	var cutoff time.Time
	fx.events.PurgeFn = func(_ context.Context, before time.Time) (int64, error) {
		cutoff = before
		return 3, nil
	}

	n, err := fx.app.PurgeExpiredEvents(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(3), n)
	assert.Equal(t, fx.now.Add(-180*24*time.Hour), cutoff)
}
