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

func TestVisitorFileToolsRouteToTheWorkspace(t *testing.T) {
	var calls []string
	a := app.New(app.Deps{Workspace: &artefactporttest.MockWorkspace{
		SetVisitorUploadsFn: func(_ context.Context, _ domain.Actor, id string, enabled bool) (any, error) {
			calls = append(calls, "uploads")
			assert.Equal(t, "a1", id)
			assert.True(t, enabled)
			return map[string]any{"uploads_enabled": enabled}, nil
		},
		ListVisitorFilesFn: func(_ context.Context, _ domain.Actor, id, bucket string, mine bool, limit, offset int) (any, error) {
			calls = append(calls, "list")
			assert.Equal(t, "photos", bucket)
			assert.True(t, mine)
			assert.Equal(t, 10, limit)
			assert.Equal(t, 20, offset)
			return map[string]any{}, nil
		},
		ReadVisitorFileFn: func(_ context.Context, _ domain.Actor, id, fileID string) (any, error) {
			calls = append(calls, "read")
			assert.Equal(t, "f1", fileID)
			return map[string]any{}, nil
		},
		DeleteVisitorFileFn: func(_ context.Context, _ domain.Actor, id, fileID string) error {
			calls = append(calls, "delete")
			assert.Equal(t, "f1", fileID)
			return nil
		},
		SetDataQuotaFn: func(_ context.Context, _ domain.Actor, id string, maxBytes int64) (any, error) {
			calls = append(calls, "data_quota")
			assert.Equal(t, int64(1<<20), maxBytes)
			return map[string]any{}, nil
		},
		FilesGetRulesFn: func(context.Context, domain.Actor, string) (any, error) {
			calls = append(calls, "get_rules")
			return map[string]any{}, nil
		},
		FilesSetRulesFn: func(_ context.Context, _ domain.Actor, _ string, rules artefactport.FileRules) (any, error) {
			calls = append(calls, "set_rules")
			assert.Equal(t, artefactport.FileRules{Default: "append_only", Buckets: map[string]string{"photos": "read_own"}}, rules)
			return map[string]any{}, nil
		},
	}})
	actor := domain.Actor{UserID: "u1"}
	for name, args := range map[string]string{
		"set_visitor_uploads": `{"artefact_id":"a1","enabled":true}`,
		"list_visitor_files":  `{"artefact_id":"a1","bucket":"photos","mine":true,"limit":10,"offset":20}`,
		"read_visitor_file":   `{"artefact_id":"a1","file_id":"f1"}`,
		"delete_visitor_file": `{"artefact_id":"a1","file_id":"f1"}`,
		"files_get_rules":     `{"artefact_id":"a1"}`,
		"files_set_rules":     `{"artefact_id":"a1","default":"append_only","buckets":{"photos":"read_own"}}`,
		"set_data_quota":      `{"artefact_id":"a1","max_size_bytes":1048576}`,
	} {
		res := a.CallTool(context.Background(), actor, name, json.RawMessage(args))
		require.False(t, res.IsError, "%s: %s", name, res.Content[0].Text)
	}
	assert.ElementsMatch(t, []string{"uploads", "list", "read", "delete", "get_rules", "set_rules", "data_quota"}, calls)

	res := a.CallTool(context.Background(), actor, "set_visitor_uploads", json.RawMessage(`{"artefact_id":"a1"}`))
	assert.True(t, res.IsError, "enabled is required")
	res = a.CallTool(context.Background(), actor, "set_data_quota", json.RawMessage(`{"artefact_id":"a1"}`))
	assert.True(t, res.IsError, "max_size_bytes is required")

	tools := a.ListTools()
	for _, name := range []string{"delete_visitor_file", "files_set_rules"} {
		assert.True(t, *toolByName(t, tools, name).Annotations.DestructiveHint, name)
	}
	for _, name := range []string{"list_visitor_files", "read_visitor_file", "files_get_rules"} {
		assert.True(t, *toolByName(t, tools, name).Annotations.ReadOnlyHint, name)
	}
}
