package app_test

import (
	"context"
	"slices"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/app"
	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo/artefactrepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/visitorfilerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/visitorfilerepo/visitorfilerepotest"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const visitorPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"

type visitorFixture struct {
	*quotaFixture
	editor, contrib, reader, stranger domain.UserID
	stored                            []domain.VisitorFile
	budgets                           []int64
	trashed                           bool
	rulesSaved                        int
	app                               *app.App
}

func newVisitorFixture(t *testing.T) *visitorFixture {
	t.Helper()
	fx := &visitorFixture{quotaFixture: newQuotaFixture(t)}
	fx.editor, fx.contrib, fx.reader, fx.stranger = domain.UserID(domain.NewID()), domain.UserID(domain.NewID()), domain.UserID(domain.NewID()), domain.UserID(domain.NewID())
	for user, role := range map[domain.UserID]domain.Role{fx.editor: domain.RoleEditor, fx.contrib: domain.RoleContribute, fx.reader: domain.RoleRead} {
		sh, err := domain.NewShare(fx.art.ID(), domain.PrincipalUser, string(user), "", role, fx.owner, fx.now)
		require.NoError(t, err)
		fx.shares = append(fx.shares, sh)
	}
	repo := &visitorfilerepotest.MockVisitorFileRepository{
		CreateFn: func(_ context.Context, f domain.VisitorFile, budget int64) error {
			fx.budgets = append(fx.budgets, budget)
			var used int64
			for _, s := range fx.stored {
				used += s.Size
			}
			if used+f.Size > budget {
				return domain.ErrDataQuotaExceeded
			}
			fx.stored = append(fx.stored, f)
			return nil
		},
		FindFn: func(_ context.Context, _ domain.ArtefactID, id string) (domain.VisitorFile, error) {
			for _, s := range fx.stored {
				if s.ID == id {
					s.Content = nil
					return s, nil
				}
			}
			return domain.VisitorFile{}, domain.ErrFileNotFound
		},
		OpenFn: func(_ context.Context, _ domain.ArtefactID, id string) (domain.VisitorFile, error) {
			for _, s := range fx.stored {
				if s.ID == id {
					return s, nil
				}
			}
			return domain.VisitorFile{}, domain.ErrFileNotFound
		},
		ListFn: func(_ context.Context, _ domain.ArtefactID, f visitorfilerepo.ListFilter) (visitorfilerepo.Page, error) {
			var out visitorfilerepo.Page
			for _, s := range fx.stored {
				if s.Bucket == f.Bucket && (f.CreatedBy == "" || s.CreatedBy == f.CreatedBy) {
					out.Items = append(out.Items, s)
				}
			}
			out.Total = int64(len(out.Items))
			return out, nil
		},
		DeleteFn: func(_ context.Context, _ domain.ArtefactID, id string) error {
			fx.stored = slices.DeleteFunc(fx.stored, func(s domain.VisitorFile) bool { return s.ID == id })
			return nil
		},
		BucketsFn: func(context.Context, domain.ArtefactID) ([]visitorfilerepo.BucketUsage, error) {
			return []visitorfilerepo.BucketUsage{{Bucket: "photos", Files: int64(len(fx.stored))}}, nil
		},
	}
	fx.deps.VisitorFiles = repo
	fx.deps.VisitorFileMaxBytes = 1 << 10
	fx.deps.DefaultDataQuotaBytes = 64
	return fx
}

func (fx *visitorFixture) build(t *testing.T) *app.App {
	t.Helper()
	mock, ok := fx.deps.Artefacts.(*artefactrepotest.MockArtefactRepository)
	require.True(t, ok)
	mock.FindByIDFn = func(context.Context, domain.ArtefactID) (*domain.Artefact, error) {
		if fx.trashed {
			return nil, domain.ErrArtefactNotFound
		}
		return fx.art, nil
	}
	mock.SetFileRulesFn = func(context.Context, domain.ArtefactID, domain.FileRules) error {
		fx.rulesSaved++
		return nil
	}
	fx.app = app.New(fx.deps)
	return fx.app
}

func (fx *visitorFixture) caller(user domain.UserID, role domain.Role) artefactuc.RenderFileCaller {
	return artefactuc.RenderFileCaller{Role: role, UserID: user, DisplayName: "Visitor"}
}

func (fx *visitorFixture) upload(t *testing.T, c artefactuc.RenderFileCaller, bucket, data string) (artefactuc.VisitorFileView, error) {
	t.Helper()
	return fx.app.UploadVisitorFileForRender(context.Background(), fx.art.ID(), c, bucket, "x.png", []byte(data))
}

func TestVisitorUploadsSwitchNeedsAnEditorAndStorageHeadroom(t *testing.T) {
	fx := newVisitorFixture(t)
	a := fx.build(t)
	ctx := context.Background()

	_, err := a.SetVisitorUploads(ctx, &domain.Actor{UserID: fx.stranger}, fx.art.ID(), true)
	assert.ErrorIs(t, err, domain.ErrNotFound, "strangers never learn the artefact exists")
	_, err = a.SetVisitorUploads(ctx, &domain.Actor{UserID: fx.contrib}, fx.art.ID(), true)
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = a.SetVisitorUploads(ctx, &domain.Actor{UserID: fx.reader}, fx.art.ID(), true)
	assert.ErrorIs(t, err, domain.ErrForbidden)

	fx.files[fx.owner] = 1 << 20
	fx.deps.DefaultUserQuotaBytes = 1 << 20
	a = fx.build(t)
	_, err = a.SetVisitorUploads(ctx, &domain.Actor{UserID: fx.editor}, fx.art.ID(), true)
	assert.ErrorIs(t, err, domain.ErrStorageQuotaExceeded, "enabling needs the owner below quota")
	assert.False(t, fx.art.UploadsEnabled())

	fx.files[fx.owner] = 0
	art, err := a.SetVisitorUploads(ctx, &domain.Actor{UserID: fx.editor}, fx.art.ID(), true)
	require.NoError(t, err)
	assert.True(t, art.UploadsEnabled())

	fx.files[fx.owner] = 1 << 20
	art, err = a.SetVisitorUploads(ctx, &domain.Actor{UserID: fx.owner}, fx.art.ID(), false)
	require.NoError(t, err, "turning off never needs headroom")
	assert.False(t, art.UploadsEnabled())
}

func TestVisitorFileUploadPermissionMatrix(t *testing.T) {
	fx := newVisitorFixture(t)
	fx.build(t)
	fx.art.SetUploadsEnabled(true, fx.now)

	cases := []struct {
		name   string
		caller artefactuc.RenderFileCaller
		want   error
	}{
		{"anonymous on a contribute link", fx.caller("", domain.RoleContribute), domain.ErrSignInRequired},
		{"anonymous reader", fx.caller("", domain.RoleRead), domain.ErrSignInRequired},
		{"reader", fx.caller(fx.reader, domain.RoleRead), domain.ErrForbidden},
		{"contributor", fx.caller(fx.contrib, domain.RoleContribute), nil},
		{"editor", fx.caller(fx.editor, domain.RoleEditor), nil},
		{"owner", fx.caller(fx.owner, domain.RoleOwner), nil},
	}
	for _, c := range cases {
		_, err := fx.upload(t, c.caller, "photos", visitorPNG)
		if c.want == nil {
			assert.NoError(t, err, c.name)
		} else {
			assert.ErrorIs(t, err, c.want, c.name)
		}
	}
	assert.Len(t, fx.stored, 3)
	assert.Equal(t, fx.contrib, fx.stored[0].CreatedBy)

	fx.art.SetUploadsEnabled(false, fx.now)
	_, err := fx.upload(t, fx.caller(fx.owner, domain.RoleOwner), "photos", visitorPNG)
	assert.ErrorIs(t, err, domain.ErrUploadsDisabled, "nobody uploads while the switch is off")

	fx.trashed = true
	_, err = fx.upload(t, fx.caller(fx.owner, domain.RoleOwner), "photos", visitorPNG)
	assert.ErrorIs(t, err, domain.ErrNotFound, "a trashed artefact is gone")
}

func TestVisitorFileUploadValidatesBeforeStoring(t *testing.T) {
	fx := newVisitorFixture(t)
	fx.build(t)
	fx.art.SetUploadsEnabled(true, fx.now)
	c := fx.caller(fx.contrib, domain.RoleContribute)

	_, err := fx.upload(t, c, "../photos", visitorPNG)
	assert.ErrorIs(t, err, domain.ErrInvalidBucket)
	_, err = fx.upload(t, c, "photos", "<svg onload=alert(1)>")
	assert.ErrorIs(t, err, domain.ErrUnsupportedFileType)
	_, err = fx.upload(t, c, "photos", "")
	assert.ErrorIs(t, err, domain.ErrEmptyVisitorFile)
	_, err = fx.upload(t, c, "photos", string(make([]byte, 2<<10)))
	assert.ErrorIs(t, err, domain.ErrVisitorFileTooLarge)
	require.NoError(t, fx.art.SetFileRules(domain.FileRules{Buckets: map[string]domain.FilePolicy{"admin": domain.FilePolicyEditorOnly}}, fx.now))
	_, err = fx.upload(t, c, "admin", visitorPNG)
	assert.ErrorIs(t, err, domain.ErrFilePolicyDenied)
	assert.Empty(t, fx.stored)
}

func TestVisitorFileUploadsShareTheDataQuota(t *testing.T) {
	fx := newVisitorFixture(t)
	fx.build(t)
	fx.art.SetUploadsEnabled(true, fx.now)
	c := fx.caller(fx.contrib, domain.RoleContribute)
	for range 3 {
		_, err := fx.upload(t, c, "photos", visitorPNG)
		require.NoError(t, err)
	}
	_, err := fx.upload(t, c, "photos", visitorPNG+visitorPNG)
	assert.ErrorIs(t, err, domain.ErrDataQuotaExceeded)
	assert.ErrorIs(t, err, domain.ErrQuotaExceeded, "maps to 413")
	assert.Equal(t, []int64{64, 64, 64, 64}, fx.budgets, "without a DocumentDB the default data quota is the budget")
}

func TestVisitorFileReadOwnBucketsHideOtherUploads(t *testing.T) {
	fx := newVisitorFixture(t)
	fx.build(t)
	fx.art.SetUploadsEnabled(true, fx.now)
	require.NoError(t, fx.art.SetFileRules(domain.FileRules{Buckets: map[string]domain.FilePolicy{"photos": domain.FilePolicyReadOwn}}, fx.now))
	contrib, other := fx.caller(fx.contrib, domain.RoleContribute), fx.caller(fx.editor, domain.RoleEditor)
	mine, err := fx.upload(t, contrib, "photos", visitorPNG)
	require.NoError(t, err)
	theirs, err := fx.upload(t, other, "photos", visitorPNG)
	require.NoError(t, err)
	ctx := context.Background()

	list, err := fx.app.ListVisitorFilesForRender(ctx, fx.art.ID(), contrib, artefactuc.VisitorFileListInput{Bucket: "photos"})
	require.NoError(t, err)
	require.Len(t, list.Items, 1)
	assert.Equal(t, mine.File.ID, list.Items[0].File.ID)
	assert.True(t, list.Items[0].Mine)
	assert.Empty(t, list.Items[0].File.CreatedBy, "non-editors never see uploader identities")
	assert.Empty(t, list.Items[0].File.CreatedByName)

	_, err = fx.app.OpenVisitorFileForRender(ctx, fx.art.ID(), contrib, theirs.File.ID)
	assert.ErrorIs(t, err, domain.ErrFileNotFound, "read_own also applies to serving")
	_, err = fx.app.OpenVisitorFileForRender(ctx, fx.art.ID(), fx.caller("", domain.RoleRead), mine.File.ID)
	assert.ErrorIs(t, err, domain.ErrFileNotFound, "anonymous readers own nothing")
	opened, err := fx.app.OpenVisitorFileForRender(ctx, fx.art.ID(), contrib, mine.File.ID)
	require.NoError(t, err)
	assert.Equal(t, []byte(visitorPNG), opened.File.Content)

	anon, err := fx.app.ListVisitorFilesForRender(ctx, fx.art.ID(), fx.caller("", domain.RoleRead), artefactuc.VisitorFileListInput{Bucket: "photos"})
	require.NoError(t, err)
	assert.Empty(t, anon.Items)

	all, err := fx.app.ListVisitorFilesForRender(ctx, fx.art.ID(), other, artefactuc.VisitorFileListInput{Bucket: "photos"})
	require.NoError(t, err)
	assert.Len(t, all.Items, 2, "editors see every file")
	assert.NotEmpty(t, all.Items[0].File.CreatedBy)

	_, err = fx.app.GetVisitorFileForRender(ctx, fx.art.ID(), other, "other", mine.File.ID)
	assert.ErrorIs(t, err, domain.ErrFileNotFound, "a file is only found in its own bucket")
}

func TestVisitorFileDeleteRules(t *testing.T) {
	fx := newVisitorFixture(t)
	fx.build(t)
	fx.art.SetUploadsEnabled(true, fx.now)
	ctx := context.Background()
	contrib := fx.caller(fx.contrib, domain.RoleContribute)
	other := domain.UserID(domain.NewID())
	mine, err := fx.upload(t, contrib, "photos", visitorPNG)
	require.NoError(t, err)
	theirs, err := fx.upload(t, fx.caller(other, domain.RoleContribute), "photos", visitorPNG)
	require.NoError(t, err)

	assert.ErrorIs(t, fx.app.DeleteVisitorFileForRender(ctx, fx.art.ID(), fx.caller("", domain.RoleContribute), "photos", mine.File.ID), domain.ErrSignInRequired)
	assert.ErrorIs(t, fx.app.DeleteVisitorFileForRender(ctx, fx.art.ID(), fx.caller(fx.reader, domain.RoleRead), "photos", mine.File.ID), domain.ErrForbidden)
	assert.ErrorIs(t, fx.app.DeleteVisitorFileForRender(ctx, fx.art.ID(), contrib, "photos", theirs.File.ID), domain.ErrFilePolicyDenied, "owner_write: only your own files")
	require.NoError(t, fx.app.DeleteVisitorFileForRender(ctx, fx.art.ID(), contrib, "photos", mine.File.ID))

	fx.art.SetUploadsEnabled(false, fx.now)
	assert.ErrorIs(t, fx.app.DeleteVisitorFileForRender(ctx, fx.art.ID(), fx.caller(other, domain.RoleContribute), "photos", theirs.File.ID), domain.ErrUploadsDisabled)
	list, err := fx.app.ListVisitorFiles(ctx, &domain.Actor{UserID: fx.reader}, fx.art.ID(), artefactuc.VisitorFileListInput{Bucket: "photos"})
	require.NoError(t, err)
	assert.Len(t, list.Items, 1, "files stay readable while uploads are off")
	assert.ErrorIs(t, fx.app.DeleteVisitorFile(ctx, &domain.Actor{UserID: fx.contrib}, fx.art.ID(), theirs.File.ID), domain.ErrForbidden)
	require.NoError(t, fx.app.DeleteVisitorFile(ctx, &domain.Actor{UserID: fx.editor}, fx.art.ID(), theirs.File.ID), "editors moderate while uploads are off")
	assert.Empty(t, fx.stored)
}

func TestVisitorFileControlPlaneQueriesHideTheArtefactFromStrangers(t *testing.T) {
	fx := newVisitorFixture(t)
	a := fx.build(t)
	ctx := context.Background()
	stranger := &domain.Actor{UserID: fx.stranger}
	_, err := a.ListVisitorFiles(ctx, stranger, fx.art.ID(), artefactuc.VisitorFileListInput{Bucket: "photos"})
	assert.ErrorIs(t, err, domain.ErrNotFound)
	_, err = a.GetFileRules(ctx, stranger, fx.art.ID())
	assert.ErrorIs(t, err, domain.ErrNotFound)
	_, err = a.VisitorFileBuckets(ctx, &domain.Actor{UserID: fx.contrib}, fx.art.ID())
	assert.ErrorIs(t, err, domain.ErrForbidden, "bucket inventory is editor+")

	_, err = a.SetFileRules(ctx, &domain.Actor{UserID: fx.contrib}, fx.art.ID(), domain.FileRules{Default: domain.FilePolicyOpen})
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = a.SetFileRules(ctx, &domain.Actor{UserID: fx.editor}, fx.art.ID(), domain.FileRules{Default: domain.FilePolicyOpen})
	assert.ErrorIs(t, err, domain.ErrForbidden, "bucket rules are owner only, like DocumentDB rules")
	rules, err := a.SetFileRules(ctx, &domain.Actor{UserID: fx.owner}, fx.art.ID(), domain.FileRules{Buckets: map[string]domain.FilePolicy{"photos": domain.FilePolicyAppendOnly}})
	require.NoError(t, err)
	assert.Equal(t, domain.FilePolicyAppendOnly, rules.PolicyFor("photos"))
	assert.Equal(t, 1, fx.rulesSaved)
	_, err = a.SetFileRules(ctx, &domain.Actor{UserID: fx.owner}, fx.art.ID(), domain.FileRules{Default: "anyone"})
	assert.ErrorIs(t, err, domain.ErrInvalidFileRules)

	fx.trashed = true
	_, err = a.ListVisitorFiles(ctx, &domain.Actor{UserID: fx.owner}, fx.art.ID(), artefactuc.VisitorFileListInput{Bucket: "photos"})
	assert.ErrorIs(t, err, domain.ErrNotFound, "trashed artefacts hide their files")
}

func TestSetDataQuotaIsOwnerOnlyAndWorksWithoutADocumentDB(t *testing.T) {
	fx := newVisitorFixture(t)
	fx.deps.HardDataQuotaBytes = 1 << 20
	a := fx.build(t)
	ctx := context.Background()
	owner := &domain.Actor{UserID: fx.owner}

	_, err := a.SetDataQuota(ctx, &domain.Actor{UserID: fx.stranger}, fx.art.ID(), 128<<10)
	assert.ErrorIs(t, err, domain.ErrNotFound)
	_, err = a.SetDataQuota(ctx, &domain.Actor{UserID: fx.editor}, fx.art.ID(), 128<<10)
	assert.ErrorIs(t, err, domain.ErrForbidden)
	for _, bad := range []int64{0, 1 << 10, 2 << 20} {
		_, err = a.SetDataQuota(ctx, owner, fx.art.ID(), bad)
		assert.ErrorIs(t, err, domain.ErrInvalidDataQuota, bad)
	}

	art, err := a.SetDataQuota(ctx, owner, fx.art.ID(), 128<<10)
	require.NoError(t, err)
	assert.False(t, art.DBEnabled(), "the DocumentDB stays off")
	assert.Equal(t, int64(128<<10), art.DataQuotaBytes(64))

	fx.art.SetUploadsEnabled(true, fx.now)
	_, err = fx.upload(t, fx.caller(fx.contrib, domain.RoleContribute), "photos", visitorPNG)
	require.NoError(t, err)
	assert.Equal(t, int64(128<<10), fx.budgets[len(fx.budgets)-1], "uploads use the owner's data quota")

	fx.files[fx.owner] = 1 << 20
	fx.deps.DefaultUserQuotaBytes = 1 << 20
	a = fx.build(t)
	_, err = a.SetDataQuota(ctx, owner, fx.art.ID(), 256<<10)
	assert.ErrorIs(t, err, domain.ErrStorageQuotaExceeded, "raising the data quota is control-plane growth")
	art, err = a.SetDataQuota(ctx, owner, fx.art.ID(), 64<<10)
	require.NoError(t, err, "lowering it never needs headroom")
	assert.Equal(t, int64(64<<10), art.DBMaxSizeBytes())
}
