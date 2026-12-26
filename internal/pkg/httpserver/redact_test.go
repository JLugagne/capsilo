package httpserver

import "testing"

func TestRedactPathHidesUploadTokens(t *testing.T) {
	cases := map[string]string{
		"/api/v1/uploads/s3cr3t-token":   "/api/v1/uploads/[redacted]",
		"/api/v1/uploads/s3cr3t/extra":   "/api/v1/uploads/[redacted]",
		"/api/v1/uploads/":               "/api/v1/uploads/",
		"/api/v1/artefacts/abc/versions": "/api/v1/artefacts/abc/versions",
		"/healthz":                       "/healthz",
	}
	for in, want := range cases {
		if got := redactPath(in); got != want {
			t.Errorf("redactPath(%q) = %q, want %q", in, got, want)
		}
	}
}
