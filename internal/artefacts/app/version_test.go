package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type versionedFixture struct {
	*uploadFixture
	versions map[int]*domain.ArtefactVersion
	files    map[domain.VersionID][]domain.ArtefactFile
}

func newVersionedFixture(t *testing.T) *versionedFixture {
	t.Helper()
	f := &versionedFixture{uploadFixture: newUploadFixture(t), versions: map[int]*domain.ArtefactVersion{}, files: map[domain.VersionID][]domain.ArtefactFile{}}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for n, body := range map[int]string{1: "<h1>one</h1>\n", 2: "<h1>two</h1>\n"} {
		v := domain.ReconstituteArtefactVersion(domain.VersionID(domain.NewID()), f.art.ID(), n, "v", f.ownerID, int64(len(body)), 1, now)
		f.versions[n] = v
		f.files[v.ID()] = []domain.ArtefactFile{{Path: "index.html", MIMEType: "text/html", Content: []byte(body), SizeBytes: int64(len(body)), SHA256: body}}
	}
	f.fileStore.ListVersionFilesFn = func(_ context.Context, vid domain.VersionID) ([]domain.ArtefactFile, error) {
		return f.files[vid], nil
	}
	f.fileStore.GetVersionFileFn = func(_ context.Context, vid domain.VersionID, p string) (domain.ArtefactFile, error) {
		for _, file := range f.files[vid] {
			if file.Path == p {
				return file, nil
			}
		}
		return domain.ArtefactFile{}, domain.ErrFileNotFound
	}
	f.artRepo.FindVersionFn = func(_ context.Context, id domain.ArtefactID, n int) (*domain.ArtefactVersion, error) {
		v, ok := f.versions[n]
		if !ok || id != f.art.ID() {
			return nil, domain.ErrVersionNotFound
		}
		return v, nil
	}
	return f
}

func TestDiffVersionsRequiresReadAndComparesFiles(t *testing.T) {
	f := newVersionedFixture(t)
	ctx := context.Background()

	d, err := f.app.DiffVersions(ctx, &domain.Actor{UserID: f.readerID}, f.art.ID(), 1, 2)
	require.NoError(t, err)
	require.Len(t, d.Files, 1)
	assert.Equal(t, domain.FileModified, d.Files[0].Status)
	assert.Equal(t, 1, d.Files[0].Additions)

	_, err = f.app.DiffVersions(ctx, &domain.Actor{UserID: domain.UserID(domain.NewID())}, f.art.ID(), 1, 2)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound, "strangers get 404 (anti-IDOR)")
	_, err = f.app.DiffVersions(ctx, &domain.Actor{UserID: f.readerID}, f.art.ID(), 1, 9)
	assert.ErrorIs(t, err, domain.ErrVersionNotFound)
	_, err = f.app.DiffVersions(ctx, &domain.Actor{UserID: f.readerID}, f.art.ID(), 0, 2)
	assert.ErrorIs(t, err, domain.ErrValidation)
	_, err = f.app.DiffVersions(ctx, nil, f.art.ID(), 1, 2)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)
}

func TestDiffVersionsHidesManifestAndRawSourcesFromNonEditors(t *testing.T) {
	f := newVersionedFixture(t)
	ctx := context.Background()
	f.files[f.versions[1].ID()] = []domain.ArtefactFile{
		{Path: "index.html", Content: []byte("v1\n")},
		{Path: "app.tsx", Content: []byte("export const a = 1;\n")},
		{Path: "app.js", Content: []byte("compiled v1\n"), GeneratedFrom: "app.tsx"},
		{Path: domain.ManifestPath, Content: []byte(`{"docdb":{"rules":{"default":"open"}}}`)},
	}
	f.files[f.versions[2].ID()] = []domain.ArtefactFile{
		{Path: "index.html", Content: []byte("v2\n")},
		{Path: "app.tsx", Content: []byte("export const a = 2;\n")},
		{Path: "app.js", Content: []byte("compiled v2\n"), GeneratedFrom: "app.tsx"},
		{Path: domain.ManifestPath, Content: []byte(`{"docdb":{"rules":{"default":"read_own"}}}`)},
	}

	readerDiff, err := f.app.DiffVersions(ctx, &domain.Actor{UserID: f.readerID}, f.art.ID(), 1, 2)
	require.NoError(t, err)
	for _, fd := range readerDiff.Files {
		assert.NotEqual(t, domain.ManifestPath, fd.Path, "non-editors must not see artefact.json hunks")
		assert.NotEqual(t, "app.tsx", fd.Path, "non-editors must not see raw .tsx hunks")
	}

	ownerDiff, err := f.app.DiffVersions(ctx, &domain.Actor{UserID: f.ownerID}, f.art.ID(), 1, 2)
	require.NoError(t, err)
	paths := make([]string, 0, len(ownerDiff.Files))
	for _, fd := range ownerDiff.Files {
		paths = append(paths, fd.Path)
	}
	assert.Contains(t, paths, domain.ManifestPath)
	assert.Contains(t, paths, "app.tsx")
}

func TestLabelVersionRequiresEditorAndValidates(t *testing.T) {
	f := newVersionedFixture(t)
	ctx := context.Background()
	var stored []string
	f.artRepo.SetVersionLabelFn = func(_ context.Context, id domain.ArtefactID, n int, label string) (*domain.ArtefactVersion, error) {
		require.Equal(t, f.art.ID(), id)
		stored = append(stored, label)
		return f.versions[n].WithLabel(label), nil
	}

	v, err := f.app.LabelVersion(ctx, &domain.Actor{UserID: f.editorID}, f.art.ID(), 1, "  Approved  ")
	require.NoError(t, err)
	assert.Equal(t, "Approved", v.Label())

	_, err = f.app.LabelVersion(ctx, &domain.Actor{UserID: f.readerID}, f.art.ID(), 1, "nope")
	assert.ErrorIs(t, err, domain.ErrForbidden)
	_, err = f.app.LabelVersion(ctx, &domain.Actor{UserID: domain.UserID(domain.NewID())}, f.art.ID(), 1, "nope")
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	_, err = f.app.LabelVersion(ctx, &domain.Actor{UserID: f.ownerID}, f.art.ID(), 1, "bad\u202elabel")
	assert.ErrorIs(t, err, domain.ErrInvalidVersionLabel)
	assert.Equal(t, []string{"Approved"}, stored)
}

func TestIssuePinnedRenderTicketIsReadOnlyAndChecksVersion(t *testing.T) {
	f := newVersionedFixture(t)
	ctx := context.Background()
	var pinned []int
	f.identity.IssuePinnedTicketFn = func(_ context.Context, uid domain.UserID, aid domain.ArtefactID, n int, own domain.Role) (string, time.Time, error) {
		require.Equal(t, f.art.ID(), aid)
		assert.Equal(t, domain.RoleOwner, own)
		pinned = append(pinned, n)
		return "pinned-" + string(uid), time.Now().Add(time.Minute), nil
	}

	tk, err := f.app.IssuePinnedRenderTicket(ctx, &domain.Actor{UserID: f.ownerID}, f.art.ID(), 1)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleRead, tk.Role, "pinned sessions are read-only even for the owner")
	assert.Equal(t, 1, tk.Version)

	_, err = f.app.IssuePinnedRenderTicket(ctx, &domain.Actor{UserID: f.ownerID}, f.art.ID(), 7)
	assert.ErrorIs(t, err, domain.ErrVersionNotFound)
	_, err = f.app.IssuePinnedRenderTicket(ctx, &domain.Actor{UserID: f.ownerID}, f.art.ID(), 0)
	assert.ErrorIs(t, err, domain.ErrVersionNotFound)
	_, err = f.app.IssuePinnedRenderTicket(ctx, &domain.Actor{UserID: domain.UserID(domain.NewID())}, f.art.ID(), 1)
	assert.ErrorIs(t, err, domain.ErrArtefactNotFound)
	assert.Equal(t, []int{1}, pinned)
}

func TestGetFileForRenderServesPinnedVersion(t *testing.T) {
	f := newVersionedFixture(t)
	ctx := context.Background()
	f.art.BumpVersion(time.Now())

	rf, err := f.app.GetFileForRender(ctx, f.art.ID(), "", 0)
	require.NoError(t, err)
	assert.Equal(t, 2, rf.VersionNum)
	assert.Equal(t, "<h1>two</h1>\n", string(rf.File.Content))

	rf, err = f.app.GetFileForRender(ctx, f.art.ID(), "index.html", 1)
	require.NoError(t, err)
	assert.Equal(t, 1, rf.VersionNum)
	assert.Equal(t, "<h1>one</h1>\n", string(rf.File.Content))

	_, err = f.app.GetFileForRender(ctx, f.art.ID(), "index.html", 5)
	assert.ErrorIs(t, err, domain.ErrVersionNotFound)
}

func TestRestoreCreatesNewVersionWithOldFiles(t *testing.T) {
	f := newVersionedFixture(t)
	ctx := context.Background()
	f.art.BumpVersion(time.Now())
	var created *domain.ArtefactVersion
	f.artRepo.CreateVersionFn = func(_ context.Context, v *domain.ArtefactVersion) error { created = v; return nil }

	d, err := f.app.RollbackVersion(ctx, &domain.Actor{UserID: f.editorID}, f.art.ID(), 1, "", domain.Origin{})
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Equal(t, 3, created.VersionNum(), "a restore appends a version, history is never rewritten")
	assert.Equal(t, "Restored from v1", created.Message())
	require.Len(t, d.Files, 1)
	assert.Equal(t, "<h1>one</h1>\n", string(d.Files[0].Content))

	_, err = f.app.RollbackVersion(ctx, &domain.Actor{UserID: f.readerID}, f.art.ID(), 1, "", domain.Origin{})
	assert.ErrorIs(t, err, domain.ErrForbidden)
}
