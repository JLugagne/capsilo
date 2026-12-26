package domain_test

import (
	"testing"

	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStampSkillVersion(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		version string
		want    string
		wantErr bool
	}{
		{
			name:    "no metadata creates the map",
			in:      "---\nname: s\ndescription: d\n---\n\n# Body\n",
			version: "1.2.3",
			want:    "---\nname: s\ndescription: d\nmetadata:\n  version: \"1.2.3\"\n---\n\n# Body\n",
		},
		{
			name:    "existing metadata with other keys gets version added",
			in:      "---\nname: s\nmetadata:\n  author: me\n  tags: x\ndescription: d\n---\nbody\n",
			version: "1.2.3",
			want:    "---\nname: s\nmetadata:\n  version: \"1.2.3\"\n  author: me\n  tags: x\ndescription: d\n---\nbody\n",
		},
		{
			name:    "existing version is replaced and other keys kept",
			in:      "---\nname: s\nmetadata:\n  author: me\n  version: \"0.0.1\"\n  tags: x\n---\nbody\n",
			version: "2.0.0",
			want:    "---\nname: s\nmetadata:\n  author: me\n  version: \"2.0.0\"\n  tags: x\n---\nbody\n",
		},
		{
			name:    "existing unquoted version with 4-space indent is replaced",
			in:      "---\nmetadata:\n    version: 0.0.1\n---\nbody\n",
			version: "2.0.0",
			want:    "---\nmetadata:\n    version: \"2.0.0\"\n---\nbody\n",
		},
		{
			name:    "version key outside metadata is untouched",
			in:      "---\nversion: top\nmetadata:\n  author: me\n---\nbody\n",
			version: "1.0.0",
			want:    "---\nversion: top\nmetadata:\n  version: \"1.0.0\"\n  author: me\n---\nbody\n",
		},
		{
			name:    "body after the frontmatter is byte-identical even with a second ---",
			in:      "---\nname: s\n---\ntext\n---\nmetadata:\n  version: keep\n",
			version: "1.0.0",
			want:    "---\nname: s\nmetadata:\n  version: \"1.0.0\"\n---\ntext\n---\nmetadata:\n  version: keep\n",
		},
		{
			name:    "CRLF is tolerated and preserved",
			in:      "---\r\nname: s\r\n---\r\nbody\r\n",
			version: "1.0.0",
			want:    "---\r\nname: s\r\nmetadata:\r\n  version: \"1.0.0\"\r\n---\r\nbody\r\n",
		},
		{
			name:    "CRLF existing version replaced",
			in:      "---\r\nmetadata:\r\n  version: \"0.1.0\"\r\n---\r\nbody\r\n",
			version: "1.0.0",
			want:    "---\r\nmetadata:\r\n  version: \"1.0.0\"\r\n---\r\nbody\r\n",
		},
		{name: "no frontmatter", in: "# Title\nbody\n", version: "1.0.0", wantErr: true},
		{name: "unterminated frontmatter", in: "---\nname: s\n", version: "1.0.0", wantErr: true},
		{name: "empty input", in: "", version: "1.0.0", wantErr: true},
		{name: "empty version", in: "---\nname: s\n---\n", version: "", wantErr: true},
		{name: "version with quote rejected", in: "---\nname: s\n---\n", version: `1"0`, wantErr: true},
		{name: "inline metadata map unsupported", in: "---\nmetadata: {a: b}\n---\n", version: "1.0.0", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.StampSkillVersion(tc.in, tc.version)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestStampSkillVersionIdempotent(t *testing.T) {
	in := "---\nname: s\n---\nbody\n"
	once, err := domain.StampSkillVersion(in, "1.0.0")
	require.NoError(t, err)
	twice, err := domain.StampSkillVersion(once, "1.0.0")
	require.NoError(t, err)
	assert.Equal(t, once, twice)
}

func TestSkillFrontmatterDescription(t *testing.T) {
	cases := []struct {
		name, in, want string
		wantErr        bool
	}{
		{"plain", "---\nname: s\ndescription: Build things, fast.\n---\nbody\n", "Build things, fast.", false},
		{"double quoted", "---\ndescription: \"Quoted: yes\"\n---\n", "Quoted: yes", false},
		{"crlf", "---\r\ndescription: hi\r\n---\r\n", "hi", false},
		{"folded block", "---\ndescription: >\n  line one\n  line two\n---\n", "line one line two", false},
		{"missing", "---\nname: s\n---\n", "", true},
		{"no frontmatter", "body", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.SkillDescription(tc.in)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSkillURIAndStaleness(t *testing.T) {
	assert.Equal(t, "skill://capsilo-mcp/references/a.md", domain.SkillResourceURI("capsilo-mcp", "references/a.md"))
	assert.True(t, domain.SameVersion("v1.2.3", "1.2.3"))
	assert.True(t, domain.SameVersion(" 1.2.3 ", "v1.2.3"))
	assert.False(t, domain.SameVersion("1.2.2", "1.2.3"))
	assert.False(t, domain.SameVersion("", "1.2.3"))
}
