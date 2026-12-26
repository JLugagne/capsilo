package renderhost_test

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/pkg/renderhost"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	h, err := renderhost.Parse("https", "UserContent.Example-Usercontent.com")
	require.NoError(t, err)
	assert.Equal(t, "usercontent.example-usercontent.com", h.Domain())

	h, err = renderhost.Parse("http", "usercontent.localhost:8080")
	require.NoError(t, err)
	assert.Equal(t, "usercontent.localhost", h.Domain())

	for _, bad := range []string{"", "localhost", "*.example.com", "http://x.example.com", "a/b.example.com", "example.com:abc", ".example.com"} {
		_, err := renderhost.Parse("https", bad)
		assert.Error(t, err, bad)
	}
	_, err = renderhost.Parse("ftp", "usercontent.example.com")
	assert.Error(t, err)
}

func TestOriginAndArtefactIDRoundTrip(t *testing.T) {
	h, err := renderhost.Parse("http", "usercontent.localhost:8080")
	require.NoError(t, err)
	id := uuid.NewString()

	assert.Equal(t, "http://"+id+".usercontent.localhost:8080", h.Origin(id))

	got, ok := h.ArtefactID(id + ".usercontent.localhost:8080")
	require.True(t, ok)
	assert.Equal(t, id, got)
}

func TestArtefactIDIsStrict(t *testing.T) {
	h, err := renderhost.Parse("https", "usercontent.example.net")
	require.NoError(t, err)
	id := uuid.NewString()

	cases := map[string]string{
		"app host":             "app.example.com",
		"bare artefact domain": "usercontent.example.net",
		"non uuid label":       "evil.usercontent.example.net",
		"nested label":         "x." + id + ".usercontent.example.net",
		"uppercase uuid":       upper(id) + ".usercontent.example.net",
		"wrong port":           id + ".usercontent.example.net:8443",
		"suffix confusion":     id + ".usercontent.example.net.evil.com",
		"lookalike parent":     id + ".xusercontent.example.net",
		"uuid without hyphens": "0123456789abcdef0123456789abcdef.usercontent.example.net",
		"empty":                "",
		"trailing dot":         id + ".usercontent.example.net.",
	}
	for name, host := range cases {
		_, ok := h.ArtefactID(host)
		assert.False(t, ok, name)
	}
}

func TestIsUnderDomainCatchesEveryArtefactOrigin(t *testing.T) {
	h, err := renderhost.Parse("https", "usercontent.example.net")
	require.NoError(t, err)

	assert.True(t, h.IsUnderDomain("usercontent.example.net"))
	assert.True(t, h.IsUnderDomain(uuid.NewString()+".usercontent.example.net"))
	assert.True(t, h.IsUnderDomain("anything.usercontent.example.net:9999"))
	assert.True(t, h.IsUnderDomain("ANYTHING.UserContent.Example.Net"))
	assert.True(t, h.IsUnderDomain("usercontent.example.net."), "trailing-dot bare artefact domain must be caught")
	assert.True(t, h.IsUnderDomain(uuid.NewString()+".usercontent.example.net."), "trailing-dot artefact host must be caught")
	assert.True(t, h.IsUnderDomain(uuid.NewString()+".usercontent.example.net.:443"), "trailing-dot artefact host with port must be caught")
	assert.False(t, h.IsUnderDomain("app.example.com"))
	assert.False(t, h.IsUnderDomain("xusercontent.example.net"))
}

func TestValidateSiteSeparation(t *testing.T) {
	sep, err := renderhost.Parse("https", "usercontent.example-usercontent.com")
	require.NoError(t, err)
	assert.NoError(t, sep.ValidateSiteSeparation("app.example.com"))

	local, err := renderhost.Parse("http", "usercontent.localhost:8080")
	require.NoError(t, err)
	assert.NoError(t, local.ValidateSiteSeparation("app.localhost:8080"))

	// Same registrable domain as the app => same-site => refuse.
	same, err := renderhost.Parse("https", "usercontent.example.com")
	require.NoError(t, err)
	assert.Error(t, same.ValidateSiteSeparation("app.example.com"))
	assert.Error(t, same.ValidateSiteSeparation("example.com"))

	// App served from inside the artefact domain => refuse.
	assert.Error(t, sep.ValidateSiteSeparation("app.usercontent.example-usercontent.com"))
}

func upper(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'a' && c <= 'f' {
			b[i] = c - 32
		}
	}
	return string(b)
}

func TestWildcardSource(t *testing.T) {
	h, err := renderhost.Parse("https", "u.example-usercontent.com")
	require.NoError(t, err)
	assert.Equal(t, "https://*.u.example-usercontent.com", h.WildcardSource())

	h, err = renderhost.Parse("http", "usercontent.localhost:8080")
	require.NoError(t, err)
	assert.Equal(t, "http://*.usercontent.localhost:8080", h.WildcardSource())
}

func TestCDNHostIsExplicitAndNeverAnArtefact(t *testing.T) {
	h, err := renderhost.Parse("https", "u.example.net:8443")
	require.NoError(t, err)
	assert.Equal(t, "https://cdn.u.example.net:8443", h.CDNOrigin())

	assert.True(t, h.IsCDNHost("cdn.u.example.net:8443"))
	assert.True(t, h.IsCDNHost("CDN.U.Example.Net:8443"))

	_, isArtefact := h.ArtefactID("cdn.u.example.net:8443")
	assert.False(t, isArtefact, "the cdn label must never resolve to an artefact")
	assert.True(t, h.IsUnderDomain("cdn.u.example.net:8443"), "the CDN origin is an artefact-domain origin for Origin checks")

	id := uuid.NewString()
	for name, host := range map[string]string{
		"artefact host":      id + ".u.example.net:8443",
		"bare domain":        "u.example.net:8443",
		"nested label":       "x.cdn.u.example.net:8443",
		"wrong port":         "cdn.u.example.net:9443",
		"no port":            "cdn.u.example.net",
		"lookalike label":    "cdn1.u.example.net:8443",
		"suffix confusion":   "cdn.u.example.net.evil.com:8443",
		"other domain":       "cdn.example.com:8443",
		"empty":              "",
		"trailing dot":       "cdn.u.example.net.:8443",
		"lookalike parent":   "cdn.xu.example.net:8443",
		"uuid-shaped prefix": "cdn-" + id + ".u.example.net:8443",
	} {
		assert.False(t, h.IsCDNHost(host), name)
	}

	plain, err := renderhost.Parse("http", "usercontent.localhost")
	require.NoError(t, err)
	assert.Equal(t, "http://cdn.usercontent.localhost", plain.CDNOrigin())
	assert.True(t, plain.IsCDNHost("cdn.usercontent.localhost"))
	assert.False(t, plain.IsCDNHost("cdn.usercontent.localhost:80"))
}
