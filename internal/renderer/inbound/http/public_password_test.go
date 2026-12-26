package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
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

type protectedFixture struct {
	mu       sync.Mutex
	level    map[string]string
	password map[string]string
	binding  map[string]string
	expires  map[string]time.Time
	sessions map[string]identityport.Session
	views    map[string]int
	writes   int
	seq      int
}

func newProtectedFixture() *protectedFixture {
	return &protectedFixture{
		level: map[string]string{}, password: map[string]string{}, binding: map[string]string{}, expires: map[string]time.Time{},
		sessions: map[string]identityport.Session{}, views: map[string]int{},
	}
}

func (f *protectedFixture) protect(art, level, password string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	f.level[art] = level
	f.password[art] = password
	f.binding[art] = ""
	if password != "" {
		f.binding[art] = fmt.Sprintf("binding-%d", f.seq)
	}
}

func (f *protectedFixture) service() *app.App {
	return f.serviceWith(domain.NewUnlockKeys(testMasterKey))
}

func (f *protectedFixture) serviceWithoutUnlock() *app.App {
	return f.serviceWith(domain.UnlockKeys{})
}

func (f *protectedFixture) serviceWith(unlock domain.UnlockKeys) *app.App {
	lookup := func(tok, aid string) (identityport.Session, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		s, ok := f.sessions[tok]
		if !ok || s.ArtefactID != aid {
			return identityport.Session{}, domain.ErrUnauthorized
		}
		return s, nil
	}
	return app.New(app.Deps{
		Unlock: unlock,
		Identity: &identityporttest.MockIdentity{
			ExchangeTicketFn: func(context.Context, string, string) (identityport.ExchangedTokens, error) {
				return identityport.ExchangedTokens{}, domain.ErrUnauthorized
			},
			ValidateCookieFn:   func(_ context.Context, ck, aid string) (identityport.Session, error) { return lookup("ck:"+ck, aid) },
			ValidateTabTokenFn: func(_ context.Context, tok, aid string) (identityport.Session, error) { return lookup("tab:"+tok, aid) },
			OpenAnonymousFn: func(_ context.Context, aid, role, binding string) (identityport.ExchangedTokens, error) {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.seq++
				s := identityport.Session{ArtefactID: aid, Role: role, AnonBinding: binding, ExpiresAt: time.Now().Add(time.Hour)}
				ck, tab := fmt.Sprintf("asset-%d", f.seq), fmt.Sprintf("tab-%d", f.seq)
				f.sessions["ck:"+ck], f.sessions["tab:"+tab] = s, s
				return identityport.ExchangedTokens{Session: s, CookieToken: ck, TabToken: tab}, nil
			},
		},
		Artefacts: &artefactporttest.MockArtefacts{
			GetPagesFn: func(context.Context, string, int) ([]artefactport.Page, error) { return nil, nil },
			GetPublicAccessFn: func(_ context.Context, aid string) (string, error) {
				f.mu.Lock()
				defer f.mu.Unlock()
				if f.password[aid] != "" || f.level[aid] == "" {
					return "none", nil
				}
				return f.level[aid], nil
			},
			PublicGateFn: func(_ context.Context, aid string) (artefactport.PublicGate, error) {
				f.mu.Lock()
				defer f.mu.Unlock()
				if f.level[aid] == "" {
					return artefactport.PublicGate{Level: "none"}, domain.ErrNotFound
				}
				return artefactport.PublicGate{Level: f.level[aid], Binding: f.binding[aid], ExpiresAt: f.expires[aid]}, nil
			},
			VerifyPasswordFn: func(_ context.Context, aid, pw string) (artefactport.PublicGate, error) {
				f.mu.Lock()
				defer f.mu.Unlock()
				lvl := f.level[aid]
				if lvl != "read" && lvl != "contribute" {
					return artefactport.PublicGate{Level: "none"}, domain.ErrNotFound
				}
				switch {
				case f.password[aid] == "":
					return artefactport.PublicGate{Level: lvl}, nil
				case pw == "":
					return artefactport.PublicGate{Level: "none"}, domain.ErrPasswordRequired
				case pw != f.password[aid]:
					return artefactport.PublicGate{Level: "none"}, domain.ErrPasswordInvalid
				}
				return artefactport.PublicGate{Level: lvl, Binding: f.binding[aid], ExpiresAt: f.expires[aid]}, nil
			},
			RecordViewFn: func(_ context.Context, aid string) error {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.views[aid]++
				return nil
			},
			GetFileFn: func(context.Context, string, string, int) (artefactport.File, error) {
				return artefactport.File{Path: "index.html", MIMEType: "text/html", Content: []byte("<html><head></head><body>secret</body></html>"), VersionNum: 1}, nil
			},
			GetDocumentFn: func(_ context.Context, _ string, _ artefactport.Caller, col, id string) (artefactport.Document, error) {
				return artefactport.Document{Collection: col, ID: id, Data: json.RawMessage(`{"secret":true}`)}, nil
			},
			PutDocumentFn: func(_ context.Context, _ string, c artefactport.Caller, col, id string, data json.RawMessage, _ *int) (artefactport.Document, error) {
				f.mu.Lock()
				defer f.mu.Unlock()
				f.writes++
				return artefactport.Document{Collection: col, ID: id, Data: data}, nil
			},
		},
	})
}

var testMasterKey = []byte("0123456789abcdef0123456789abcdef")

type exchangeResult struct {
	Code         string `json:"code"`
	AssetToken   string `json:"asset_token"`
	TabToken     string `json:"tab_token"`
	Role         string `json:"role"`
	RenderOrigin string `json:"render_origin"`
	Anonymous    bool   `json:"anonymous"`
}

func exchange(t *testing.T, h http.Handler, art, body, ip string) (int, exchangeResult, string) {
	t.Helper()
	rec := do(h, http.MethodPost, appOrigin+"/_r/"+art+"/_auth/exchange", body,
		map[string]string{"Origin": appOrigin, "Content-Type": "application/json", "X-Forwarded-For": ip})
	var res exchangeResult
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	return rec.Code, res, rec.Body.String()
}

// A password-protected public link only opens through the password exchange: the
// tabless "public" paths, the probe and the DocumentDB all refuse anonymous visitors.
func TestProtectedPublicLinkRefusesTablessAccess(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "contribute", "correct horse battery")
	h := newHandler(t, f.service())

	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, "http://"+art+".usercontent.localhost:8080/t/public/", "",
		map[string]string{"Sec-Fetch-Dest": "iframe"}).Code)
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_auth/me", "", nil).Code)
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_db/collections/c/documents/d", "", nil).Code)
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodPut, appOrigin+"/_r/"+art+"/_db/collections/c/documents/d", `{"data":{}}`,
		map[string]string{"Origin": appOrigin}).Code)
	assert.Zero(t, f.writes)
}

func TestPasswordExchangeOpensAnAnonymousSession(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "read", "correct horse battery")
	h := newHandler(t, f.service())

	code, res, _ := exchange(t, h, art, `{}`, "198.51.100.1")
	assert.Equal(t, http.StatusUnauthorized, code)
	assert.Equal(t, "PASSWORD_REQUIRED", res.Code)

	code, res, raw := exchange(t, h, art, `{"password":"wrong password!"}`, "198.51.100.1")
	assert.Equal(t, http.StatusUnauthorized, code)
	assert.Equal(t, "PASSWORD_INVALID", res.Code)
	assert.NotContains(t, raw, "wrong password!", "the password is never echoed")
	assert.Zero(t, f.views[art], "failed exchanges count no view")

	code, res, raw = exchange(t, h, art, `{"password":"correct horse battery"}`, "198.51.100.1")
	require.Equal(t, http.StatusOK, code, raw)
	assert.NotContains(t, raw, "correct horse battery")
	assert.True(t, res.Anonymous)
	assert.Equal(t, "read", res.Role)
	assert.Equal(t, "http://"+art+".usercontent.localhost:8080", res.RenderOrigin)
	require.NotEmpty(t, res.TabToken)
	require.NotEqual(t, "public", res.AssetToken)
	assert.Equal(t, 1, f.views[art])

	file := do(h, http.MethodGet, "http://"+art+".usercontent.localhost:8080/t/"+res.AssetToken+"/", "", map[string]string{"Sec-Fetch-Dest": "iframe"})
	assert.Equal(t, http.StatusOK, file.Code)
	assert.NotContains(t, file.Body.String(), res.TabToken, "the tab token never reaches the artefact frame")

	me := do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_auth/me", "", map[string]string{"Authorization": "Bearer " + res.TabToken})
	require.Equal(t, http.StatusOK, me.Code)
	assert.Contains(t, me.Body.String(), `"authenticated":false`)
	assert.Contains(t, me.Body.String(), `"role":"read"`)

	// The anonymous session is bound to its artefact.
	other := uuid.NewString()
	f.protect(other, "read", "another password")
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, appOrigin+"/_r/"+other+"/_auth/me", "",
		map[string]string{"Authorization": "Bearer " + res.TabToken}).Code)
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, "http://"+other+".usercontent.localhost:8080/t/"+res.AssetToken+"/", "",
		map[string]string{"Sec-Fetch-Dest": "iframe"}).Code)
}

// Changing the password, or closing the public link, ends every anonymous session at
// its next request.
func TestAnonymousSessionsEndWhenThePasswordChanges(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "contribute", "first password 123")
	h := newHandler(t, f.service())
	code, res, raw := exchange(t, h, art, `{"password":"first password 123"}`, "198.51.100.2")
	require.Equal(t, http.StatusOK, code, raw)
	assert.Equal(t, "contribute", res.Role)
	bearer := map[string]string{"Authorization": "Bearer " + res.TabToken}
	require.Equal(t, http.StatusOK, do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_auth/me", "", bearer).Code)

	f.protect(art, "contribute", "second password 456")
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_auth/me", "", bearer).Code)
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, "http://"+art+".usercontent.localhost:8080/t/"+res.AssetToken+"/", "",
		map[string]string{"Sec-Fetch-Dest": "iframe"}).Code)

	code, res, raw = exchange(t, h, art, `{"password":"second password 456"}`, "198.51.100.2")
	require.Equal(t, http.StatusOK, code, raw)
	bearer = map[string]string{"Authorization": "Bearer " + res.TabToken}
	f.protect(art, "none", "second password 456")
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_auth/me", "", bearer).Code)
}

// Private and unknown artefacts answer the same generic 401 with or without a password:
// the exchange is no existence oracle.
func TestPasswordExchangeIsNoExistenceOracle(t *testing.T) {
	f := newProtectedFixture()
	private := uuid.NewString()
	f.protect(private, "none", "")
	unknown := uuid.NewString()
	h := newHandler(t, f.service())
	for _, art := range []string{private, unknown} {
		for _, body := range []string{`{}`, `{"password":"some password 123"}`} {
			code, res, _ := exchange(t, h, art, body, "198.51.100.3")
			assert.Equal(t, http.StatusUnauthorized, code, art+body)
			assert.Equal(t, "UNAUTHORIZED", res.Code, art+body)
		}
	}
}

func TestOpenPublicExchangeCountsAViewWithoutSession(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "read", "")
	h := newHandler(t, f.service())
	code, res, raw := exchange(t, h, art, `{}`, "198.51.100.4")
	require.Equal(t, http.StatusOK, code, raw)
	assert.Equal(t, "public", res.AssetToken)
	assert.Empty(t, res.TabToken)
	assert.True(t, res.Anonymous)
	assert.Equal(t, 1, f.views[art])
}

func TestPasswordAttemptsAreRateLimited(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "read", "correct horse battery")
	h := newHandler(t, f.service())
	for i := 0; i < 10; i++ {
		code, _, _ := exchange(t, h, art, fmt.Sprintf(`{"password":"guess number %d"}`, i), "198.51.100.5")
		require.Equal(t, http.StatusUnauthorized, code)
	}
	rec := do(h, http.MethodPost, appOrigin+"/_r/"+art+"/_auth/exchange", `{"password":"correct horse battery"}`,
		map[string]string{"Origin": appOrigin, "X-Forwarded-For": "198.51.100.5"})
	assert.Equal(t, http.StatusTooManyRequests, rec.Code, "even the right password waits once the client budget is spent")
	assert.NotEmpty(t, rec.Header().Get("Retry-After"))

	code, _, _ := exchange(t, h, art, `{"password":"correct horse battery"}`, "198.51.100.6")
	assert.Equal(t, http.StatusOK, code, "another client keeps its own budget")

	ok := 0
	for c := 10; c < 40; c++ {
		for i := 0; i < 10; i++ {
			if code, _, _ := exchange(t, h, art, `{"password":"nope nope nope"}`, fmt.Sprintf("198.51.100.%d", c)); code != http.StatusTooManyRequests {
				ok++
			}
		}
	}
	assert.Equal(t, 100-11, ok, "artefact-wide cap of password attempts per minute")
}

func TestAnonymousPasswordSessionWritesAreRateLimited(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "contribute", "correct horse battery")
	h := newHandler(t, f.service())
	code, res, raw := exchange(t, h, art, `{"password":"correct horse battery"}`, "198.51.100.8")
	require.Equal(t, http.StatusOK, code, raw)
	limited := false
	for i := 0; i < 30; i++ {
		rec := do(h, http.MethodPut, fmt.Sprintf("%s/_r/%s/_db/collections/c/documents/x%d", appOrigin, art, i), `{"data":{"x":1}}`,
			map[string]string{"Origin": appOrigin, "X-Forwarded-For": "198.51.100.8", "Authorization": "Bearer " + res.TabToken})
		if rec.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
		require.Equal(t, http.StatusOK, rec.Code)
	}
	assert.True(t, limited)
	assert.Equal(t, 20, f.writes)
}

func TestExchangeRefusesSandboxAndArtefactOrigins(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "read", "correct horse battery")
	h := newHandler(t, f.service())
	for _, origin := range []string{"null", "http://" + art + ".usercontent.localhost:8080", "https://evil.example", ""} {
		rec := do(h, http.MethodPost, appOrigin+"/_r/"+art+"/_auth/exchange", `{"password":"correct horse battery"}`,
			map[string]string{"Origin": origin})
		assert.Equal(t, http.StatusForbidden, rec.Code, origin)
		assert.Empty(t, rec.Result().Cookies())
	}
	assert.Zero(t, f.views[art])
}

// A signed-in session above the user's own role holds the extra role only through the
// open public link: a password, a lower level or a closed link ends it (down to the own
// role) at its next request. Sessions within the own role are never affected.
func TestSignedInPublicSessionsFollowThePublicLink(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "contribute", "")
	put := func(tok string, s identityport.Session) {
		f.mu.Lock()
		defer f.mu.Unlock()
		s.ArtefactID, s.ExpiresAt = art, time.Now().Add(time.Hour)
		f.sessions["tab:"+tok], f.sessions["ck:"+tok] = s, s
	}
	put("stranger", identityport.Session{UserID: "u-stranger", Role: "contribute", OwnRole: "none"})
	put("reader", identityport.Session{UserID: "u-reader", Role: "contribute", OwnRole: "read"})
	put("editor", identityport.Session{UserID: "u-editor", Role: "editor", OwnRole: "editor"})
	put("preview", identityport.Session{UserID: "u-preview", Role: "read"})
	put("pinned", identityport.Session{UserID: "u-pinned", Role: "read", OwnRole: "none", VersionNum: 2})
	h := newHandler(t, f.service())
	me := func(tok string) (int, string) {
		rec := do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_auth/me", "", map[string]string{"Authorization": "Bearer " + tok})
		return rec.Code, rec.Body.String()
	}
	file := func(tok string) int {
		return do(h, http.MethodGet, "http://"+art+".usercontent.localhost:8080/t/"+tok+"/", "", map[string]string{"Sec-Fetch-Dest": "iframe"}).Code
	}
	write := func(tok string) int {
		return do(h, http.MethodPut, appOrigin+"/_r/"+art+"/_db/collections/c/documents/d", `{"data":{"x":1}}`,
			map[string]string{"Origin": appOrigin, "Authorization": "Bearer " + tok}).Code
	}

	code, body := me("stranger")
	require.Equal(t, http.StatusOK, code, body)
	assert.Contains(t, body, `"role":"contribute"`)
	assert.Equal(t, http.StatusOK, write("stranger"))
	assert.Equal(t, http.StatusOK, file("pinned"))

	f.protect(art, "contribute", "a brand new password")
	for _, tok := range []string{"stranger", "pinned"} {
		code, body = me(tok)
		assert.Equal(t, http.StatusUnauthorized, code, "%s: %s", tok, body)
		assert.Equal(t, http.StatusUnauthorized, file(tok), tok)
	}
	writesBefore := f.writes
	assert.Equal(t, http.StatusUnauthorized, write("stranger"))
	assert.Equal(t, writesBefore, f.writes, "no write through the closed link")
	code, body = me("reader")
	require.Equal(t, http.StatusOK, code, body)
	assert.Contains(t, body, `"role":"read"`, "a share holder falls back to the own role")
	code, body = me("editor")
	require.Equal(t, http.StatusOK, code, body)
	assert.Contains(t, body, `"role":"editor"`)
	code, body = me("preview")
	assert.Equal(t, http.StatusOK, code, "sessions without a recorded own role (preview links) are unaffected: %s", body)

	f.protect(art, "read", "")
	code, body = me("stranger")
	require.Equal(t, http.StatusOK, code, body)
	assert.Contains(t, body, `"role":"read"`, "a lowered public level applies at once")
	assert.Equal(t, http.StatusOK, file("pinned"))

	f.protect(art, "none", "")
	code, _ = me("stranger")
	assert.Equal(t, http.StatusUnauthorized, code, "closing the link ends the session")
}
