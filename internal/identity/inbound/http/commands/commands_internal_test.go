package commands

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeNextURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "root", raw: "/", want: "/"},
		{name: "relative path with query", raw: "/a/b?x=1", want: "/a/b?x=1"},
		{name: "empty", raw: "", want: "/"},
		{name: "protocol relative double slash", raw: "//evil.com", want: "/"},
		{name: "slash backslash", raw: `/\evil.com`, want: "/"},
		{name: "embedded backslash", raw: `/a\b`, want: "/"},
		{name: "control char tab", raw: "/\t/evil.com", want: "/"},
		{name: "control char crlf", raw: "/\r\nLocation: https://evil.com", want: "/"},
		{name: "control char del", raw: "/a\x7fb", want: "/"},
		{name: "absolute https url", raw: "https://evil.com", want: "/"},
		{name: "relative without leading slash", raw: "a/b", want: "/"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, sanitizeNextURL(tc.raw))
		})
	}
}
