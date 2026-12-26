package tsxbuild_test

import (
	"context"
	"strings"
	"testing"

	"github.com/JLugagne/capsilo/internal/artefacts/outbound/tsxbuild"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildSurvivesDeeplyNestedSources(t *testing.T) {
	const depth = 800_000
	b := newBundler(t, tsxbuild.Options{})
	hostile := "export const x = " + strings.Repeat("[", depth) + strings.Repeat("]", depth) + ";\n"
	out, err := b.Build(context.Background(), files("app.tsx", hostile), []string{"app.tsx"}, 0)
	msg := buildErr(t, err)
	assert.Nil(t, out)
	assert.Contains(t, msg, "crashed")

	out, err = b.Build(context.Background(), files("app.tsx", "export const a = <p>still alive</p>;"), []string{"app.tsx"}, 0)
	require.NoError(t, err, "the process survives and keeps building")
	require.Len(t, out, 1)
}
