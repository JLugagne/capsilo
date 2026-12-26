package buildinfo

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVersionFrom(t *testing.T) {
	cases := []struct {
		name      string
		ldflags   string
		buildInfo string
		want      string
	}{
		{"ldflags wins", "1.2.3", "9.9.9", "1.2.3"},
		{"ldflags strips leading v", "v1.2.3", "", "1.2.3"},
		{"build info used when no ldflags", "", "v0.4.0", "0.4.0"},
		{"build info without v", "", "0.4.0", "0.4.0"},
		{"devel build info ignored", "", "(devel)", "0.0.0-dev"},
		{"empty everything", "", "", "0.0.0-dev"},
		{"pre-release and metadata kept", "v1.0.0-rc.1+abc", "", "1.0.0-rc.1+abc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, versionFrom(tc.ldflags, tc.buildInfo))
		})
	}
}

func TestVersionNeverEmpty(t *testing.T) {
	assert.NotEmpty(t, Version())
}
