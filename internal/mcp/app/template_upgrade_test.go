package app_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/JLugagne/capsilo/internal/mcp/app"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport/artefactporttest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTemplateUpdateTools(t *testing.T) {
	var applied artefactport.TemplateUpdateApply
	a := app.New(app.Deps{Workspace: &artefactporttest.MockWorkspace{
		CheckTemplateUpdateFn: func(_ context.Context, _ domain.Actor, id string) (any, error) {
			assert.Equal(t, "a1", id)
			return map[string]any{"available": true, "version": 3}, nil
		},
		ApplyTemplateUpdateFn: func(_ context.Context, _ domain.Actor, in artefactport.TemplateUpdateApply) (any, error) {
			applied = in
			return map[string]any{"version": 4}, nil
		},
	}})
	actor := domain.Actor{UserID: "u1"}
	tools := a.ListTools()
	assert.True(t, *toolByName(t, tools, "check_template_update").Annotations.ReadOnlyHint)
	apply := toolByName(t, tools, "apply_template_update")
	assert.False(t, *apply.Annotations.ReadOnlyHint)
	assert.False(t, *apply.Annotations.DestructiveHint, "an upgrade publishes a new version: history keeps the previous one")
	assert.ElementsMatch(t, []string{"artefact_id", "expected_version"}, apply.InputSchema["required"])

	res := a.CallTool(context.Background(), actor, "check_template_update", json.RawMessage(`{"artefact_id":"a1"}`))
	require.False(t, res.IsError)
	assert.Contains(t, res.Content[0].Text, `"available":true`)

	res = a.CallTool(context.Background(), actor, "apply_template_update", json.RawMessage(`{"artefact_id":"a1"}`))
	require.True(t, res.IsError)
	assert.Contains(t, res.Content[0].Text, "missing required parameter: expected_version")

	res = a.CallTool(context.Background(), actor, "apply_template_update", json.RawMessage(
		`{"artefact_id":"a1","expected_version":3,"resolutions":{"":{"app.js":"template"}},"origin":{"project":"shop"}}`))
	require.False(t, res.IsError, res.Content[0].Text)
	assert.Equal(t, "a1", applied.ArtefactID)
	assert.Equal(t, 3, applied.ExpectedVersion)
	assert.Equal(t, map[string]map[string]string{"": {"app.js": "template"}}, applied.Resolutions)
	assert.Equal(t, "shop", applied.Origin.Project)
}
