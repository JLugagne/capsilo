package http_test

import (
	"net/http"
	"testing"

	"github.com/JLugagne/capsilo/internal/renderer/app"
	"github.com/JLugagne/capsilo/internal/renderer/domain/artefactport/artefactporttest"
	"github.com/JLugagne/capsilo/internal/renderer/domain/identityport/identityporttest"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// A hostile artefact controls the collection and document names the Host Shell puts in
// /_r/<id>/ URLs. The renderer must never answer an unclean path with a path-cleaning
// redirect, which the browser would follow to another artefact or to the control plane.
func TestRendererNeverRedirectsUncleanPaths(t *testing.T) {
	svc := app.New(app.Deps{Identity: &identityporttest.MockIdentity{}, Artefacts: &artefactporttest.MockArtefacts{}})
	h := newHandler(t, svc)
	appO := "http://app.localhost:8080"
	art := uuid.NewString()
	other := uuid.NewString()
	artHost := "http://" + art + ".usercontent.localhost:8080"
	headers := map[string]string{"Origin": appO, "Authorization": "Bearer tab", "Sec-Fetch-Dest": "iframe"}

	for _, target := range []string{
		appO + "/_r/" + art + "/_db/collections/..%2F..%2F..%2F..%2Fapi%2Fv1%2Fme/documents",
		appO + "/_r/" + art + "/_db/collections/..%2F..%2F..%2F" + other + "%2F_db%2Fcollections%2Fnotes/documents/d1",
		appO + "/_r/" + art + "/_db/collections/notes/documents/..%2F..%2F..%2F..%2F..%2Fmcp",
		appO + "/_r/" + art + "/_db/collections/x/../../../../api/v1/me",
		appO + "/_r/" + art + "/_db/collections/%2e%2e/%2e%2e/%2e%2e/%2e%2e/api/v1/me",
		appO + "/_r/" + art + "/_auth/..%2F..%2F" + other + "%2F_auth%2Fme",
		appO + "/_r/" + art + "//_auth/me",
		appO + "/_r/" + art + "/_db/collections/a%5C..%5C..%5Cb/documents",
		artHost + "/t/public/../../_runtime/artefact.js",
		artHost + "/t/public/..%2F..%2F_runtime%2Fartefact.js",
		artHost + "/_runtime/libs/../artefact.js",
	} {
		for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodPost, http.MethodDelete} {
			rec := do(h, method, target, "", headers)
			assert.Equal(t, http.StatusNotFound, rec.Code, "%s %s", method, target)
			assert.Empty(t, rec.Header().Get("Location"), "%s %s", method, target)
		}
	}
	rec := do(h, http.MethodGet, "http://cdn.usercontent.localhost:8080/libs/..%2F..%2Ft%2Fpublic%2F", "", nil)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Empty(t, rec.Header().Get("Location"))
}
