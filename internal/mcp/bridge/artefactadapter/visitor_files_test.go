package artefactadapter_test

import (
	"context"
	"strings"
	"testing"
	"time"

	adom "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/visitorfilerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/mcp/bridge/artefactadapter"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubVisitorFileQrys struct {
	artefactuc.VisitorFileQueries
	file artefactuc.VisitorFileView
}

func (s *stubVisitorFileQrys) ReadVisitorFile(context.Context, *adom.Actor, adom.ArtefactID, string) (artefactuc.VisitorFileView, error) {
	return s.file, nil
}

func (s *stubVisitorFileQrys) VisitorFileBuckets(context.Context, *adom.Actor, adom.ArtefactID) ([]visitorfilerepo.BucketUsage, error) {
	return []visitorfilerepo.BucketUsage{{Bucket: "photos", Files: 2, Bytes: 10}}, nil
}

func (s *stubVisitorFileQrys) GetFileRules(context.Context, *adom.Actor, adom.ArtefactID) (adom.FileRules, error) {
	return adom.FileRules{Buckets: map[string]adom.FilePolicy{"photos": adom.FilePolicyReadOwn}}, nil
}

func readVisitorFile(t *testing.T, f adom.VisitorFile) map[string]any {
	t.Helper()
	q := &stubVisitorFileQrys{file: artefactuc.VisitorFileView{File: f}}
	a := artefactadapter.New(artefactadapter.UseCases{VisitorFileQrys: q})
	out, err := a.ReadVisitorFile(context.Background(), domain.Actor{UserID: string(ownerUID)}, uuid.NewString(), f.ID)
	require.NoError(t, err)
	return out.(map[string]any)
}

func TestReadVisitorFileNeverReturnsBinaryContent(t *testing.T) {
	for _, ct := range []string{"image/png", "application/pdf", "audio/mpeg", "video/mp4"} {
		out := readVisitorFile(t, adom.VisitorFile{ID: uuid.NewString(), ContentType: ct, Name: "x", Content: []byte("BINARY-BYTES"), CreatedAt: time.Now()})
		assert.NotContains(t, out, "content", ct)
		assert.NotEmpty(t, out["content_omitted"], ct)
	}
}

func TestReadVisitorFileCapsTextContent(t *testing.T) {
	small := readVisitorFile(t, adom.VisitorFile{ID: uuid.NewString(), ContentType: "application/json", Content: []byte(`{"a":1}`), CreatedAt: time.Now()})
	assert.Equal(t, `{"a":1}`, small["content"])
	assert.Nil(t, small["truncated"])

	big := strings.Repeat("é", artefactport.MaxVisitorFileReadBytes)
	out := readVisitorFile(t, adom.VisitorFile{ID: uuid.NewString(), ContentType: "text/plain; charset=utf-8", Content: []byte(big), CreatedAt: time.Now()})
	content := out["content"].(string)
	assert.LessOrEqual(t, len(content), artefactport.MaxVisitorFileReadBytes)
	assert.True(t, strings.HasSuffix(content, "é"), "the cut never splits a rune")
	assert.Equal(t, true, out["truncated"])
}

func TestListVisitorFilesWithoutBucketListsBucketsAndPolicies(t *testing.T) {
	a := artefactadapter.New(artefactadapter.UseCases{VisitorFileQrys: &stubVisitorFileQrys{}})
	out, err := a.ListVisitorFiles(context.Background(), domain.Actor{UserID: string(ownerUID)}, uuid.NewString(), "", false, 0, 0)
	require.NoError(t, err)
	buckets := out.(map[string]any)["buckets"].([]map[string]any)
	require.Len(t, buckets, 1)
	assert.Equal(t, "read_own", buckets[0]["policy"])
	assert.EqualValues(t, 2, buckets[0]["files"])
}
