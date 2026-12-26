package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/renderer/app"
	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport/artefactporttest"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport/identityporttest"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const appOrigin = "http://app.localhost:8080"

func callerFixture(t *testing.T, putErr error) (http.Handler, *[]artefactport.Caller, string, string) {
	t.Helper()
	pub := uuid.NewString()
	other := uuid.NewString()
	var seen []artefactport.Caller
	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ValidateTabTokenFn: func(_ context.Context, tok, aid string) (identityport.Session, error) {
				if tok == "tab-alice" {
					return identityport.Session{UserID: "alice", ArtefactID: aid, Role: "contribute"}, nil
				}
				return identityport.Session{}, domain.ErrUnauthorized
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPagesFn:        func(context.Context, string, int) ([]artefactport.Page, error) { return nil, nil },
			GetPublicAccessFn: func(context.Context, string) (string, error) { return "contribute", nil },
			PutDocumentFn: func(_ context.Context, _ string, c artefactport.Caller, col, id string, data json.RawMessage, _ *int) (artefactport.Document, error) {
				seen = append(seen, c)
				if putErr != nil {
					return artefactport.Document{}, putErr
				}
				return artefactport.Document{Collection: col, ID: id, Data: data, Version: 1, Mine: true}, nil
			},
		},
	})
	return newHandler(t, svc), &seen, pub, other
}

func putDoc(h http.Handler, artID string, headers map[string]string) (int, string) {
	all := map[string]string{"Origin": appOrigin, "Content-Type": "application/json"}
	for k, v := range headers {
		all[k] = v
	}
	rec := do(h, http.MethodPut, appOrigin+"/_r/"+artID+"/_db/collections/votes/documents/v1", `{"data":{"x":1}}`, all)
	return rec.Code, rec.Body.String()
}

func TestRendererDocDBCallerPrincipal(t *testing.T) {
	h, seen, art, other := callerFixture(t, nil)
	key := strings.Repeat("k", 43)

	code, body := putDoc(h, art, map[string]string{"Authorization": "Bearer tab-alice", domain.AnonKeyHeader: key})
	require.Equal(t, http.StatusOK, code, body)
	assert.Contains(t, body, `"mine":true`)

	code, _ = putDoc(h, art, map[string]string{domain.AnonKeyHeader: key})
	require.Equal(t, http.StatusOK, code)
	code, _ = putDoc(h, art, map[string]string{domain.AnonKeyHeader: key})
	require.Equal(t, http.StatusOK, code)
	code, _ = putDoc(h, other, map[string]string{domain.AnonKeyHeader: key})
	require.Equal(t, http.StatusOK, code)
	code, _ = putDoc(h, art, map[string]string{domain.AnonKeyHeader: "short"})
	require.Equal(t, http.StatusOK, code)
	code, _ = putDoc(h, art, nil)
	require.Equal(t, http.StatusOK, code)

	require.Len(t, *seen, 6)
	assert.Equal(t, artefactport.Caller{Role: "contribute", Principal: "alice"}, (*seen)[0], "signed-in viewers keep their user ID")
	anon := (*seen)[1].Principal
	assert.True(t, strings.HasPrefix(anon, "anon:"))
	assert.Equal(t, anon, (*seen)[2].Principal, "same tab key, same pseudonym")
	assert.NotEqual(t, anon, (*seen)[3].Principal, "pseudonyms are unlinkable across artefacts")
	assert.Empty(t, (*seen)[4].Principal, "malformed keys give no identity")
	assert.Empty(t, (*seen)[5].Principal)
	assert.Equal(t, "contribute", (*seen)[5].Role)
}

func TestRendererDocDBPolicyDeniedIs403WithCode(t *testing.T) {
	h, _, art, _ := callerFixture(t, domain.ErrPolicyDenied)
	code, body := putDoc(h, art, nil)
	assert.Equal(t, http.StatusForbidden, code)
	assert.Contains(t, body, "DOCDB_POLICY_DENIED")
}
