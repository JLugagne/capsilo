package webhook

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPublicAddress(t *testing.T) {
	for _, ip := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "::1", "fe80::1", "fc00::1", "::ffff:127.0.0.1", "224.0.0.1", "64:ff9b::a00:1",
		"fec0::1", "100::1", "2001::1", "2001:2::1", "2001:10::1", "2001:20::1", "::ffff:0:192.0.2.1",
	} {
		assert.False(t, PublicAddress(netip.MustParseAddr(ip)), ip)
	}
	for _, ip := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"} {
		assert.True(t, PublicAddress(netip.MustParseAddr(ip)), ip)
	}
}

func TestSenderRefusesInternalDestinations(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("an internal service must never be reached")
	}))
	defer srv.Close()
	err := NewSender().Send(context.Background(), srv.URL, []byte(`{}`))
	require.ErrorIs(t, err, ErrForbiddenDestination)
	assert.NotContains(t, err.Error(), "127.0.0.1", "error text must never disclose resolved internal IP")
}

func TestSenderPostsJSONAndNeverFollowsRedirects(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/target", http.StatusFound)
			return
		}
		if r.URL.Path == "/target" {
			t.Error("redirects must not be followed")
		}
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	s := newSender(func(netip.Addr) bool { return true })
	require.NoError(t, s.Send(context.Background(), srv.URL+"/hook", []byte(`{"text":"hi"}`)))
	assert.Equal(t, `{"text":"hi"}`, got)
	err := s.Send(context.Background(), srv.URL+"/redirect", []byte(`{}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HTTP 302")
}
