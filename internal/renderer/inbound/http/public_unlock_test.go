package http_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/renderer/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const unlockPassword = "correct horse battery"

func exchangeWith(h http.Handler, art, body, ip string, headers map[string]string) *httptest.ResponseRecorder {
	all := map[string]string{"Origin": appOrigin, "Content-Type": "application/json", "X-Forwarded-For": ip}
	for k, v := range headers {
		all[k] = v
	}
	return do(h, http.MethodPost, appOrigin+"/_r/"+art+"/_auth/exchange", body, all)
}

func withUnlock(value string) map[string]string {
	return map[string]string{"Cookie": domain.PublicUnlockCookie + "=" + value}
}

func unlockFrom(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == domain.PublicUnlockCookie && c.MaxAge > 0 {
			return c.Value
		}
	}
	t.Fatalf("no unlock cookie in %v", rec.Header().Values("Set-Cookie"))
	return ""
}

func unlockWith(t *testing.T, h http.Handler, art, password, ip string) string {
	t.Helper()
	rec := exchangeWith(h, art, `{"password":"`+password+`"}`, ip, nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return unlockFrom(t, rec)
}

func assertCleared(t *testing.T, rec *httptest.ResponseRecorder, art string) {
	t.Helper()
	set := rec.Header().Values("Set-Cookie")
	require.Len(t, set, 1, "exactly the clearing cookie")
	assert.Equal(t, domain.PublicUnlockCookie+"=; Path=/_r/"+art+"/_auth/exchange; Max-Age=0; HttpOnly; Secure; SameSite=Strict", set[0])
}

func TestCorrectPasswordSetsTheUnlockCookie(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "read", unlockPassword)
	h := newHandler(t, f.service())

	rec := exchangeWith(h, art, `{"password":"`+unlockPassword+`"}`, "198.51.100.20", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	set := rec.Header().Values("Set-Cookie")
	require.Len(t, set, 1)
	raw := set[0]
	value := unlockFrom(t, rec)
	assert.Equal(t, domain.PublicUnlockCookie+"="+value+"; Path=/_r/"+art+"/_auth/exchange; Max-Age=604800; HttpOnly; Secure; SameSite=Strict", raw)
	assert.NotContains(t, strings.ToLower(raw), "domain=")
	assert.NotContains(t, raw, unlockPassword)
	assert.NotContains(t, raw, f.binding[art])
	assert.NotContains(t, rec.Body.String(), value, "the token never travels in the body")
}

func TestUnlockCookieIsCappedAtTheLinkExpiry(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "contribute", unlockPassword)
	f.expires[art] = time.Now().Add(time.Hour)
	h := newHandler(t, f.service())

	rec := exchangeWith(h, art, `{"password":"`+unlockPassword+`"}`, "198.51.100.21", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	assert.LessOrEqual(t, cookies[0].MaxAge, 3600)
	assert.Greater(t, cookies[0].MaxAge, 3500)

	f.expires[art] = time.Now().Add(500 * time.Millisecond)
	rec = exchangeWith(h, art, `{"password":"`+unlockPassword+`"}`, "198.51.100.21", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Values("Set-Cookie"), "no cookie for less than a second")
}

func TestFailedAndOtherExchangesSetNoCookie(t *testing.T) {
	f := newProtectedFixture()
	art, open, private := uuid.NewString(), uuid.NewString(), uuid.NewString()
	f.protect(art, "read", unlockPassword)
	f.protect(open, "read", "")
	f.protect(private, "none", "")
	h := newHandler(t, f.service())

	cases := []struct {
		name, art, body string
		headers         map[string]string
	}{
		{"password required", art, `{}`, nil},
		{"wrong password", art, `{"password":"not the password"}`, nil},
		{"open link", open, `{}`, nil},
		{"open link with a password", open, `{"password":"` + unlockPassword + `"}`, nil},
		{"private", private, `{"password":"` + unlockPassword + `"}`, nil},
		{"unknown", uuid.NewString(), `{"password":"` + unlockPassword + `"}`, nil},
		{"null origin", art, `{"password":"` + unlockPassword + `"}`, map[string]string{"Origin": "null"}},
		{"artefact origin", art, `{"password":"` + unlockPassword + `"}`, map[string]string{"Origin": "http://" + art + ".usercontent.localhost:8080"}},
		{"cross-site fetch", art, `{"password":"` + unlockPassword + `"}`, map[string]string{"Sec-Fetch-Site": "cross-site"}},
		{"same-site fetch", art, `{"password":"` + unlockPassword + `"}`, map[string]string{"Sec-Fetch-Site": "same-site"}},
		{"bad ticket", art, `{"ticket":"nope"}`, nil},
	}
	for _, c := range cases {
		rec := exchangeWith(h, c.art, c.body, "198.51.100.22", c.headers)
		if c.name == "open link" || c.name == "open link with a password" {
			assert.Equal(t, http.StatusOK, rec.Code, c.name)
		} else {
			assert.NotEqual(t, http.StatusOK, rec.Code, c.name)
		}
		assert.Empty(t, rec.Header().Values("Set-Cookie"), c.name)
	}

	tab := do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_auth/me", "", nil)
	assert.Empty(t, tab.Header().Values("Set-Cookie"))
	file := do(h, http.MethodGet, "http://"+open+".usercontent.localhost:8080/t/public/", "", map[string]string{"Sec-Fetch-Dest": "iframe"})
	assert.Equal(t, http.StatusOK, file.Code)
	assert.Empty(t, file.Header().Values("Set-Cookie"))
}

func TestUnlockCookieOpensTheSessionWithoutThePassword(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "contribute", unlockPassword)
	h := newHandler(t, f.service())
	value := unlockWith(t, h, art, unlockPassword, "198.51.100.23")

	for i := range 9 {
		rec := exchangeWith(h, art, fmt.Sprintf(`{"password":"wrong guess %d!"}`, i), "198.51.100.23", nil)
		require.Equal(t, http.StatusUnauthorized, rec.Code)
	}
	require.Equal(t, http.StatusTooManyRequests, exchangeWith(h, art, `{"password":"`+unlockPassword+`"}`, "198.51.100.23", nil).Code,
		"the password budget of this client is spent")

	views := f.views[art]
	rec := exchangeWith(h, art, `{}`, "198.51.100.23", withUnlock(value))
	require.Equal(t, http.StatusOK, rec.Code, "a valid cookie is no password try: %s", rec.Body.String())
	assert.Empty(t, rec.Header().Values("Set-Cookie"), "the cookie is only ever set by the password")
	assert.Equal(t, views+1, f.views[art])
	var res exchangeResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
	assert.True(t, res.Anonymous)
	assert.Equal(t, "contribute", res.Role)
	require.NotEmpty(t, res.TabToken)
	assert.NotContains(t, rec.Body.String(), value)

	me := do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_auth/me", "", map[string]string{"Authorization": "Bearer " + res.TabToken})
	require.Equal(t, http.StatusOK, me.Code)
	file := do(h, http.MethodGet, "http://"+art+".usercontent.localhost:8080/t/"+res.AssetToken+"/", "", map[string]string{"Sec-Fetch-Dest": "iframe"})
	require.Equal(t, http.StatusOK, file.Code)
	assert.NotContains(t, file.Body.String(), value, "the unlock token never reaches the artefact frame")

	f.protect(art, "contribute", "a brand new password")
	assert.Equal(t, http.StatusUnauthorized, do(h, http.MethodGet, appOrigin+"/_r/"+art+"/_auth/me", "",
		map[string]string{"Authorization": "Bearer " + res.TabToken}).Code, "the session keeps the password binding")
}

func TestPasswordInTheBodyWinsOverTheCookie(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "read", unlockPassword)
	h := newHandler(t, f.service())
	value := unlockWith(t, h, art, unlockPassword, "198.51.100.24")

	rec := exchangeWith(h, art, `{"password":"not the password"}`, "198.51.100.24", withUnlock(value))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), "PASSWORD_INVALID")
	assert.Empty(t, rec.Header().Values("Set-Cookie"))

	rec = exchangeWith(h, art, `{"password":"`+unlockPassword+`"}`, "198.51.100.24", withUnlock("garbage"))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotEmpty(t, unlockFrom(t, rec), "a correct password renews the cookie")
}

func TestInvalidUnlockCookieIsClearedAndCounted(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "read", unlockPassword)
	h := newHandler(t, f.service())
	value := unlockWith(t, h, art, unlockPassword, "198.51.100.25")
	buf, err := base64.RawURLEncoding.DecodeString(value)
	require.NoError(t, err)
	buf[len(buf)-1] ^= 1
	tampered := base64.RawURLEncoding.EncodeToString(buf)

	views := f.views[art]
	for _, bad := range []string{tampered, "garbage", strings.Repeat("A", 400)} {
		rec := exchangeWith(h, art, `{}`, "198.51.100.26", withUnlock(bad))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Contains(t, rec.Body.String(), `"code":"UNAUTHORIZED"`, "the generic code, no oracle")
		assertCleared(t, rec, art)
	}
	assert.Equal(t, views, f.views[art])

	limited := false
	for range 20 {
		rec := exchangeWith(h, art, `{}`, "198.51.100.26", withUnlock(tampered))
		if rec.Code == http.StatusTooManyRequests {
			limited = true
			assertCleared(t, rec, art)
			break
		}
	}
	assert.True(t, limited, "invalid cookies spend the password budget")
	assert.Equal(t, http.StatusTooManyRequests, exchangeWith(h, art, `{"password":"`+unlockPassword+`"}`, "198.51.100.26", nil).Code)
}

func TestUnlockCookieOfOneArtefactDoesNotOpenAnother(t *testing.T) {
	f := newProtectedFixture()
	a, b := uuid.NewString(), uuid.NewString()
	f.protect(a, "read", unlockPassword)
	f.protect(b, "read", unlockPassword)
	h := newHandler(t, f.service())
	value := unlockWith(t, h, a, unlockPassword, "198.51.100.27")

	rec := exchangeWith(h, b, `{}`, "198.51.100.27", withUnlock(value))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assertCleared(t, rec, b)
	assert.Equal(t, http.StatusOK, exchangeWith(h, a, `{}`, "198.51.100.27", withUnlock(value)).Code)
}

func TestOriginGuardsRunBeforeTheUnlockCookie(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "read", unlockPassword)
	h := newHandler(t, f.service())
	value := unlockWith(t, h, art, unlockPassword, "198.51.100.28")
	views := f.views[art]

	for _, headers := range []map[string]string{
		{"Origin": "null"},
		{"Origin": "http://" + art + ".usercontent.localhost:8080"},
		{"Origin": "http://cdn.usercontent.localhost:8080"},
		{"Origin": "https://evil.example"},
		{"Origin": ""},
		{"Sec-Fetch-Site": "cross-site"},
	} {
		for k, v := range withUnlock(value) {
			headers[k] = v
		}
		rec := exchangeWith(h, art, `{}`, "198.51.100.28", headers)
		assert.Equal(t, http.StatusForbidden, rec.Code, headers)
		assert.Empty(t, rec.Header().Values("Set-Cookie"), headers)
	}
	assert.Equal(t, views, f.views[art])
}

func TestUnlockCookieEndsWithTheLink(t *testing.T) {
	cases := []struct {
		name   string
		change func(f *protectedFixture, art string)
	}{
		{"password changed", func(f *protectedFixture, art string) { f.protect(art, "contribute", "another password 1") }},
		{"password re-set to the same value", func(f *protectedFixture, art string) { f.protect(art, "contribute", unlockPassword) }},
		{"password removed", func(f *protectedFixture, art string) { f.protect(art, "contribute", "") }},
		{"link closed", func(f *protectedFixture, art string) { f.level[art] = "none" }},
		{"artefact gone", func(f *protectedFixture, art string) { delete(f.level, art) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newProtectedFixture()
			art := uuid.NewString()
			f.protect(art, "contribute", unlockPassword)
			h := newHandler(t, f.service())
			value := unlockWith(t, h, art, unlockPassword, "198.51.100.29")
			c.change(f, art)
			rec := exchangeWith(h, art, `{}`, "198.51.100.29", withUnlock(value))
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
			assert.Contains(t, rec.Body.String(), `"code":"UNAUTHORIZED"`)
			assertCleared(t, rec, art)
		})
	}

	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "contribute", unlockPassword)
	h := newHandler(t, f.service())
	value := unlockWith(t, h, art, unlockPassword, "198.51.100.30")
	f.level[art] = "read"
	rec := exchangeWith(h, art, `{}`, "198.51.100.30", withUnlock(value))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"role":"read"`, "a lowered level applies to the next exchange")
}

func TestTicketExchangeIgnoresTheUnlockCookie(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "read", unlockPassword)
	h := newHandler(t, f.service())
	value := unlockWith(t, h, art, unlockPassword, "198.51.100.31")
	rec := exchangeWith(h, art, `{"ticket":"unknown-ticket"}`, "198.51.100.31", withUnlock(value))
	assert.NotEqual(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Values("Set-Cookie"))
}

func TestUnlockDisabledWithoutAKey(t *testing.T) {
	f := newProtectedFixture()
	art := uuid.NewString()
	f.protect(art, "read", unlockPassword)
	keyed := newHandler(t, f.service())
	value := unlockWith(t, keyed, art, unlockPassword, "198.51.100.32")

	h := newHandler(t, f.serviceWithoutUnlock())
	rec := exchangeWith(h, art, `{"password":"`+unlockPassword+`"}`, "198.51.100.32", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Empty(t, rec.Header().Values("Set-Cookie"))
	rec = exchangeWith(h, art, `{}`, "198.51.100.32", withUnlock(value))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assertCleared(t, rec, art)
}
