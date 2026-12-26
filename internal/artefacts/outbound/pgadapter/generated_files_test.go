package pgadapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/outbound/pgadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileStorePersistsTheBuildSourceOfDerivedFiles(t *testing.T) {
	pool := startPostgres(t)
	ctx := context.Background()
	art := newArtefact(t, pool)
	validated, err := domain.ValidateFiles([]domain.ArtefactFile{
		{Path: "app.tsx", Content: []byte("export const a = <p />;")},
		{Path: "app.js", Content: []byte("// built"), GeneratedFrom: "app.tsx"},
	}, domain.FileLimits{})
	require.NoError(t, err)
	ver := domain.NewArtefactVersion(art.ID(), 1, "", art.OwnerID(), validated, time.Now())
	require.NoError(t, pgadapter.NewArtefactRepository(pool).CreateVersion(ctx, ver))
	fs := pgadapter.NewFileStore(pool)
	require.NoError(t, fs.PutVersionFiles(ctx, ver.ID(), validated))

	list, err := fs.ListVersionFiles(ctx, ver.ID())
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "app.js", list[0].Path)
	assert.Equal(t, "app.tsx", list[0].GeneratedFrom)
	assert.Equal(t, "app.tsx", list[1].Path)
	assert.Equal(t, "text/tsx", list[1].MIMEType)
	assert.Empty(t, list[1].GeneratedFrom)

	f, err := fs.GetVersionFile(ctx, ver.ID(), "app.js")
	require.NoError(t, err)
	assert.Equal(t, "app.tsx", f.GeneratedFrom)
	var stored *string
	require.NoError(t, pool.QueryRow(ctx, `SELECT generated_from FROM artefacts_version_files WHERE version_id = $1 AND path = 'app.tsx'`, string(ver.ID())).Scan(&stored))
	assert.Nil(t, stored, "authored files store NULL")
}
