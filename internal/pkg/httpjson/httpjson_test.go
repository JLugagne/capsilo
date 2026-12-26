package httpjson_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/httpjson"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeAndRespond(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"demo"}`))
	rec := httptest.NewRecorder()
	var got payload
	require.NoError(t, httpjson.Decode(rec, req, &got))
	assert.Equal(t, "demo", got.Name)

	httpjson.Respond(rec, req, http.StatusCreated, got)
	assert.Equal(t, http.StatusCreated, rec.Code)
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.JSONEq(t, `{"name":"demo"}`, rec.Body.String())
}

func TestDecodeRejectsInvalidAndTrailingJSON(t *testing.T) {
	var dst map[string]any

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{invalid`))
	assert.ErrorIs(t, httpjson.Decode(httptest.NewRecorder(), req, &dst), httpjson.ErrBadRequest)

	req2 := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":1}{"b":2}`))
	assert.ErrorIs(t, httpjson.Decode(httptest.NewRecorder(), req2, &dst), httpjson.ErrBadRequest)
}
