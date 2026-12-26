package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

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

func TestPinnedSessionServesItsVersionAndIsClampedToRead(t *testing.T) {
	art := uuid.NewString()
	pinned := identityport.Session{UserID: "u1", ArtefactID: art, Role: "editor", VersionNum: 3, ExpiresAt: time.Now().Add(time.Hour)}
	var servedVersions []int
	var writeRoles []string

	svc := app.New(app.Deps{
		Identity: &identityporttest.MockIdentity{
			ExchangeTicketFn: func(_ context.Context, raw, aid string) (identityport.ExchangedTokens, error) {
				if raw == "pinned-ticket" && aid == art {
					return identityport.ExchangedTokens{Session: pinned, CookieToken: "asset-pinned", TabToken: "tab-pinned"}, nil
				}
				return identityport.ExchangedTokens{}, domain.ErrUnauthorized
			},
			ValidateCookieFn: func(_ context.Context, ck, aid string) (identityport.Session, error) {
				if ck == "asset-pinned" && aid == art {
					return pinned, nil
				}
				return identityport.Session{}, domain.ErrUnauthorized
			},
			ValidateTabTokenFn: func(_ context.Context, tok, aid string) (identityport.Session, error) {
				if tok == "tab-pinned" && aid == art {
					return pinned, nil
				}
				return identityport.Session{}, domain.ErrUnauthorized
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPagesFn:        func(context.Context, string, int) ([]artefactport.Page, error) { return nil, nil },
			RecordViewFn:      func(context.Context, string) error { return nil },
			GetPublicAccessFn: func(context.Context, string) (string, error) { return "contribute", nil },
			GetFileFn: func(_ context.Context, _, _ string, v int) (artefactport.File, error) {
				servedVersions = append(servedVersions, v)
				return artefactport.File{Path: "index.html", MIMEType: "text/html", Content: []byte("<html><head></head><body>v3</body></html>"), VersionNum: v}, nil
			},
			PutDocumentFn: func(_ context.Context, _ string, c artefactport.Caller, col, id string, data json.RawMessage, _ *int) (artefactport.Document, error) {
				writeRoles = append(writeRoles, c.Role)
				if c.Role == "read" {
					return artefactport.Document{}, domain.ErrForbidden
				}
				return artefactport.Document{Collection: col, ID: id, Data: data}, nil
			},
			AppendCRDTFn: func(_ context.Context, _ string, c artefactport.Caller, _ string, _ []byte) (artefactport.CRDTAppend, error) {
				writeRoles = append(writeRoles, c.Role)
				if c.Role == "read" {
					return artefactport.CRDTAppend{}, domain.ErrForbidden
				}
				return artefactport.CRDTAppend{Seq: 1}, nil
			},
		},
	})
	h := newHandler(t, svc)
	appOrigin := "http://app.localhost:8080"
	host := "http://" + art + ".usercontent.localhost:8080"

	rec := do(h, http.MethodPost, appOrigin+"/_r/"+art+"/_auth/exchange", `{"ticket":"pinned-ticket"}`, map[string]string{"Origin": appOrigin})
	require.Equal(t, http.StatusOK, rec.Code)
	var exch struct {
		Role    string `json:"role"`
		Version int    `json:"version"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &exch))
	assert.Equal(t, "read", exch.Role, "a pinned session is read-only whatever identity returns")
	assert.Equal(t, 3, exch.Version)

	rec = do(h, http.MethodGet, host+"/t/asset-pinned/", "", map[string]string{"Sec-Fetch-Dest": "iframe"})
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, []int{3}, servedVersions, "the asset token serves only its pinned version")

	me := do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_auth/me", "", map[string]string{"Origin": appOrigin, "Authorization": "Bearer tab-pinned"})
	require.Equal(t, http.StatusOK, me.Code)
	assert.Contains(t, me.Body.String(), `"role":"read"`)
	assert.Contains(t, me.Body.String(), `"version":3`)

	put := do(h, http.MethodPut, appOrigin+"/_r/"+art+"/_db/collections/notes/documents/n1", `{"data":{"x":1}}`,
		map[string]string{"Origin": appOrigin, "Authorization": "Bearer tab-pinned", "Content-Type": "application/json"})
	assert.Equal(t, http.StatusForbidden, put.Code, "DocumentDB writes are refused for pinned sessions")
	crdt := do(h, http.MethodPost, appOrigin+"/_r/"+art+"/_db/crdt/board/updates", `{"update":"AAE="}`,
		map[string]string{"Origin": appOrigin, "Authorization": "Bearer tab-pinned", "Content-Type": "application/json"})
	assert.Equal(t, http.StatusForbidden, crdt.Code, "shared document writes are refused for pinned sessions")
	assert.Empty(t, writeRoles, "read-only pinned sessions must be rejected before reaching storage")
}
