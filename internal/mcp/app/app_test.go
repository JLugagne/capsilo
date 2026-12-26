package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/mcp/app"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport/artefactporttest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMCPToolsAndResources(t *testing.T) {
	a := app.New(app.Deps{
		Workspace: &artefactporttest.MockWorkspace{
			ShareArtefactFn: func(_ context.Context, actor domain.Actor, id, pType, principal, role string) (any, error) {
				assert.Equal(t, "u1", actor.UserID)
				assert.Equal(t, "group", pType)
				assert.Equal(t, "engineering", principal)
				assert.Equal(t, "editor", role)
				return map[string]any{"shared": true}, nil
			},
			SetPublicAccessFn: func(_ context.Context, actor domain.Actor, in artefactport.PublicAccessRequest) (any, error) {
				assert.Equal(t, "u1", actor.UserID)
				assert.Equal(t, "a1", in.ArtefactID)
				assert.Equal(t, "read", in.PublicAccess)
				assert.Equal(t, "contribute", in.OrgAccess)
				assert.False(t, in.ConfirmAnonymousWrite)
				return map[string]any{"public_access": in.PublicAccess, "org_access": in.OrgAccess}, nil
			},
			ListCommentsFn: func(_ context.Context, actor domain.Actor, id string) (any, error) {
				assert.Equal(t, "a1", id)
				return []map[string]any{{"id": "c1", "author_email": actor.Email, "body": "LGTM"}}, nil
			},
		},
		Limits: domain.Limits{DefaultDocDBBytes: 10 << 20},
	})

	tools := a.ListTools()
	assert.GreaterOrEqual(t, len(tools), 20)

	actor := domain.Actor{UserID: "u1", Email: "alice@corp.io", Groups: []string{"engineering"}, AuthMethod: "oauth"}

	res := a.CallTool(context.Background(), actor, "whoami", nil)
	assert.False(t, res.IsError)
	assert.Contains(t, res.Content[0].Text, `"engineering"`)

	res2 := a.CallTool(context.Background(), actor, "share_artefact", json.RawMessage(`{"artefact_id":"a1","principal_type":"group","principal":"engineering","role":"editor"}`))
	assert.False(t, res2.IsError)
	assert.Contains(t, res2.Content[0].Text, `"shared":true`)

	res3 := a.CallTool(context.Background(), actor, "set_public_access", json.RawMessage(`{"artefact_id":"a1","public_access":"read","org_access":"contribute"}`))
	assert.False(t, res3.IsError)
	assert.Contains(t, res3.Content[0].Text, `"public_access":"read"`)
	assert.Contains(t, res3.Content[0].Text, `"org_access":"contribute"`)

	res4 := a.CallTool(context.Background(), actor, "list_comments", json.RawMessage(`{"artefact_id":"a1"}`))
	assert.False(t, res4.IsError)
	assert.Contains(t, res4.Content[0].Text, `"body":"LGTM"`)

	doc, ok := a.ReadResource("artefact://sdk-docs")
	require.True(t, ok)
	assert.Contains(t, doc.Text, "window.artefactDB")
	assert.Contains(t, doc.Text, "window.__artefact.getUser()")
}

func TestCreateUploadURLTool(t *testing.T) {
	a := app.New(app.Deps{
		Workspace: &artefactporttest.MockWorkspace{
			CreateUploadURLFn: func(_ context.Context, actor domain.Actor, in artefactport.UploadURLRequest) (any, error) {
				assert.Equal(t, "u1", actor.UserID)
				if in.ArtefactID == "" {
					assert.Equal(t, "New board", in.Title)
					assert.True(t, in.DBEnabled)
					require.NotNil(t, in.FolderID)
					assert.Equal(t, "f1", *in.FolderID)
					return map[string]any{"upload_url": "https://app/api/v1/uploads/create"}, nil
				}
				assert.Equal(t, "a1", in.ArtefactID)
				assert.Equal(t, "patch", in.Mode, "mode defaults to patch")
				assert.Equal(t, "restyle", in.Message)
				return map[string]any{"upload_url": "https://app/api/v1/uploads/tok"}, nil
			},
		},
	})
	found := false
	for _, tl := range a.ListTools() {
		if tl.Name == "create_upload_url" {
			found = true
		}
	}
	require.True(t, found, "create_upload_url must be listed")

	res := a.CallTool(context.Background(), domain.Actor{UserID: "u1"}, "create_upload_url", json.RawMessage(`{"artefact_id":"a1","message":"restyle"}`))
	require.False(t, res.IsError, res.Content[0].Text)
	assert.Contains(t, res.Content[0].Text, "upload_url")

	res = a.CallTool(context.Background(), domain.Actor{UserID: "u1"}, "create_upload_url", json.RawMessage(`{"title":"New board","folder_id":"f1","db_enabled":true}`))
	require.False(t, res.IsError, res.Content[0].Text)
	assert.Contains(t, res.Content[0].Text, "uploads/create")

	res = a.CallTool(context.Background(), domain.Actor{UserID: "u1"}, "create_upload_url", json.RawMessage(`{}`))
	assert.True(t, res.IsError, "artefact_id or title is required")
}

func TestCreatePreviewURLTool(t *testing.T) {
	a := app.New(app.Deps{
		Workspace: &artefactporttest.MockWorkspace{
			CreatePreviewURLFn: func(_ context.Context, actor domain.Actor, ref string) (any, error) {
				assert.Equal(t, "u1", actor.UserID)
				assert.Equal(t, "https://app/a/a1", ref)
				return map[string]any{"preview_url": "https://app/a/a1#capsilo-preview=tk"}, nil
			},
		},
	})
	res := a.CallTool(context.Background(), domain.Actor{UserID: "u1"}, "create_preview_url", json.RawMessage(`{"artefact_id":"https://app/a/a1"}`))
	require.False(t, res.IsError, res.Content[0].Text)
	assert.Contains(t, res.Content[0].Text, "#capsilo-preview=")
}

func TestTrashTools(t *testing.T) {
	a := app.New(app.Deps{
		Workspace: &artefactporttest.MockWorkspace{
			ListTrashFn: func(_ context.Context, actor domain.Actor) (any, error) {
				assert.Equal(t, "u1", actor.UserID)
				return map[string]any{"trash": []map[string]any{{"id": "a1", "purge_at": "2027-01-03T12:00:00Z"}}}, nil
			},
			RestoreArtefactFn: func(_ context.Context, _ domain.Actor, id string) (any, error) {
				assert.Equal(t, "a1", id)
				return map[string]any{"id": id, "public_access": "none"}, nil
			},
		},
	})
	actor := domain.Actor{UserID: "u1"}

	res := a.CallTool(context.Background(), actor, "list_trash", nil)
	require.False(t, res.IsError, res.Content[0].Text)
	assert.Contains(t, res.Content[0].Text, `"purge_at"`)

	res = a.CallTool(context.Background(), actor, "restore_artefact", json.RawMessage(`{"artefact_id":"a1"}`))
	require.False(t, res.IsError, res.Content[0].Text)
	assert.Contains(t, res.Content[0].Text, `"public_access":"none"`)

	res = a.CallTool(context.Background(), actor, "restore_artefact", json.RawMessage(`{"artefact_id":`))
	assert.True(t, res.IsError)
}

func TestTemplateTools(t *testing.T) {
	a := app.New(app.Deps{
		Workspace: &artefactporttest.MockWorkspace{
			ListTemplatesFn: func(_ context.Context, _ domain.Actor) (any, error) {
				return map[string]any{"templates": []map[string]any{{"key": "blank"}}}, nil
			},
			CreateFromTemplateFn: func(_ context.Context, _ domain.Actor, in artefactport.TemplateCreate) (any, error) {
				assert.Equal(t, "app-db", in.Template)
				assert.Equal(t, "Votes", in.Title)
				assert.Nil(t, in.DBEnabled)
				return map[string]any{"artefact": map[string]any{"title": in.Title}}, nil
			},
		},
	})
	actor := domain.Actor{UserID: "u1"}

	res := a.CallTool(context.Background(), actor, "list_templates", nil)
	require.False(t, res.IsError, res.Content[0].Text)
	assert.Contains(t, res.Content[0].Text, `"blank"`)

	res = a.CallTool(context.Background(), actor, "create_from_template", json.RawMessage(`{"template":"app-db","title":"Votes"}`))
	require.False(t, res.IsError, res.Content[0].Text)
	assert.Contains(t, res.Content[0].Text, `"Votes"`)

	res = a.CallTool(context.Background(), actor, "create_from_template", json.RawMessage(`{"template":`))
	assert.True(t, res.IsError)
}

func TestAgentLoopTools(t *testing.T) {
	var gotWatch []bool
	a := app.New(app.Deps{Workspace: &artefactporttest.MockWorkspace{
		ReadAllCommentsFn: func(_ context.Context, _ domain.Actor, artefactID string, since *time.Time, limit int, cursor string) (any, error) {
			assert.Equal(t, "a1", artefactID)
			require.NotNil(t, since)
			assert.Equal(t, 2026, since.Year())
			assert.Equal(t, 5, limit)
			assert.Equal(t, "c", cursor)
			return map[string]any{"threads": []any{}}, nil
		},
		WatchArtefactFn: func(_ context.Context, _ domain.Actor, id string, watching bool) (any, error) {
			assert.Equal(t, "a1", id)
			gotWatch = append(gotWatch, watching)
			return map[string]any{"watching": watching}, nil
		},
		ListNotificationsFn: func(_ context.Context, _ domain.Actor, unreadOnly bool, limit int, markRead bool) (any, error) {
			assert.True(t, unreadOnly)
			assert.True(t, markRead)
			assert.Equal(t, 3, limit)
			return map[string]any{"notifications": []any{}, "unread": 0}, nil
		},
	}})
	actor := domain.Actor{UserID: "u1"}
	res := a.CallTool(context.Background(), actor, "read_all_comments", json.RawMessage(`{"artefact_id":"a1","since":"2026-01-02T03:04:05Z","limit":5,"cursor":"c"}`))
	assert.False(t, res.IsError, res.Content[0].Text)
	res = a.CallTool(context.Background(), actor, "read_all_comments", json.RawMessage(`{"since":"yesterday"}`))
	assert.True(t, res.IsError)
	assert.False(t, a.CallTool(context.Background(), actor, "watch_artefact", json.RawMessage(`{"artefact_id":"a1"}`)).IsError)
	assert.False(t, a.CallTool(context.Background(), actor, "unwatch_artefact", json.RawMessage(`{"artefact_id":"a1"}`)).IsError)
	assert.Equal(t, []bool{true, false}, gotWatch)
	assert.False(t, a.CallTool(context.Background(), actor, "list_notifications", json.RawMessage(`{"unread_only":true,"limit":3,"mark_read":true}`)).IsError)
}

func TestEveryToolHasTitleAnnotationsAndDescribedParams(t *testing.T) {
	a := app.New(app.Deps{Workspace: &artefactporttest.MockWorkspace{}})
	tools := a.ListTools()
	seen := map[string]bool{}
	for _, tl := range tools {
		assert.False(t, seen[tl.Name], "duplicate tool %s", tl.Name)
		seen[tl.Name] = true
		assert.NotEmpty(t, tl.Title, tl.Name)
		require.NotNil(t, tl.Annotations, tl.Name)
		require.NotNil(t, tl.Annotations.ReadOnlyHint, tl.Name)
		require.NotNil(t, tl.Annotations.DestructiveHint, tl.Name)
		require.NotNil(t, tl.Annotations.IdempotentHint, tl.Name)
		require.NotNil(t, tl.Annotations.OpenWorldHint, tl.Name)
		assert.False(t, *tl.Annotations.OpenWorldHint, tl.Name)
		props, _ := tl.InputSchema["properties"].(map[string]any)
		for name, p := range props {
			assert.NotEmpty(t, p.(map[string]any)["description"], "%s.%s has no description", tl.Name, name)
		}
	}
	readOnly := []string{"get_artefact", "read_file", "list_artefacts", "list_projects", "diff_versions"}
	for _, name := range readOnly {
		assert.True(t, toolByName(t, tools, name).Annotations.ReadOnlyHint != nil && *toolByName(t, tools, name).Annotations.ReadOnlyHint, name)
	}
	destructive := []string{"delete_artefact", "delete_folder", "delete_page", "unshare_artefact", "docdb_set_rules", "docdb_delete_document", "update_artefact_files", "rollback_artefact_version"}
	for _, name := range destructive {
		assert.True(t, *toolByName(t, tools, name).Annotations.DestructiveHint, name)
	}
	assert.False(t, *toolByName(t, tools, "edit_artefact_file").Annotations.DestructiveHint)
	for _, name := range []string{"read_file", "edit_artefact_file", "add_page", "update_page", "reorder_pages", "delete_page", "list_projects"} {
		assert.True(t, seen[name], name)
	}
	assert.Equal(t, tools, a.ListTools(), "the order is deterministic")
}

func toolByName(t *testing.T, tools []domain.ToolDefinition, name string) domain.ToolDefinition {
	t.Helper()
	for _, tl := range tools {
		if tl.Name == name {
			return tl
		}
	}
	t.Fatalf("tool %s not listed", name)
	return domain.ToolDefinition{}
}

func TestArgumentValidation(t *testing.T) {
	a := app.New(app.Deps{Workspace: &artefactporttest.MockWorkspace{}})
	actor := domain.Actor{UserID: "u1"}
	cases := map[string]struct{ tool, args, want string }{
		"removed principal_id":  {"unshare_artefact", `{"artefact_id":"a1","principal_type":"user","principal_id":"u2"}`, "unknown parameter: principal_id"},
		"removed move_parent":   {"rename_folder", `{"folder_id":"f1","parent_id":"","move_parent":true}`, "unknown parameter: move_parent"},
		"missing number":        {"diff_versions", `{"artefact_id":"a1","from":1}`, "missing required parameter: to"},
		"null required":         {"rollback_artefact_version", `{"artefact_id":"a1","target_version":null}`, "missing required parameter: target_version"},
		"bad enum":              {"update_artefact_files", `{"artefact_id":"a1","mode":"merge","files":[]}`, "invalid parameter mode"},
		"replace without files": {"update_artefact_files", `{"artefact_id":"a1","mode":"replace"}`, "replace needs files"},
		"nothing to publish":    {"update_artefact_files", `{"artefact_id":"a1"}`, "files or delete_paths"},
		"no files nor pages":    {"create_artefact", `{"title":"x"}`, "files or pages"},
		"wrong type":            {"label_version", `{"artefact_id":"a1","version":"two","label":"x"}`, "invalid parameter version"},
		"bad kind":              {"create_upload_url", `{"title":"x","kind":"sheet"}`, "invalid parameter kind"},
		"not an object":         {"get_artefact", `[1]`, "JSON object"},
		"empty old_string":      {"edit_artefact_file", `{"artefact_id":"a1","path":"a","old_string":"","new_string":"b"}`, "old_string"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			res := a.CallTool(context.Background(), actor, c.tool, json.RawMessage(c.args))
			require.True(t, res.IsError)
			assert.Contains(t, res.Content[0].Text, c.want)
		})
	}
}

func TestRenameFolderParentSemantics(t *testing.T) {
	var got []*string
	a := app.New(app.Deps{Workspace: &artefactporttest.MockWorkspace{
		RenameFolderFn: func(_ context.Context, _ domain.Actor, id, _ string, parentID *string) (any, error) {
			assert.Equal(t, "f1", id)
			got = append(got, parentID)
			return map[string]any{"id": id}, nil
		},
	}})
	actor := domain.Actor{UserID: "u1"}
	require.False(t, a.CallTool(context.Background(), actor, "rename_folder", json.RawMessage(`{"folder_id":"f1","parent_id":""}`)).IsError)
	require.False(t, a.CallTool(context.Background(), actor, "rename_folder", json.RawMessage(`{"folder_id":"f1","name":"n"}`)).IsError)
	require.Len(t, got, 2)
	require.NotNil(t, got[0], "\"\" moves to the root")
	assert.Equal(t, "", *got[0])
	assert.Nil(t, got[1], "omitted keeps the parent")
}

func TestPageAndListParamsArePassedThrough(t *testing.T) {
	a := app.New(app.Deps{Workspace: &artefactporttest.MockWorkspace{
		ListArtefactsFn: func(_ context.Context, _ domain.Actor, in artefactport.ArtefactList) (any, error) {
			assert.Equal(t, artefactport.ArtefactList{IncludeShared: true, Project: "shop", Limit: 10, Offset: 20}, in)
			return map[string]any{"artefacts": []any{}}, nil
		},
		AddCommentFn: func(_ context.Context, _ domain.Actor, id, body, _ string, _ *artefactport.CommentAnchor, page string, _ []string) (any, error) {
			assert.Equal(t, "b", page)
			return map[string]any{"id": "c1"}, nil
		},
		UpdatePageFn: func(_ context.Context, _ domain.Actor, in artefactport.PageUpdate) (any, error) {
			require.NotNil(t, in.Title)
			assert.Equal(t, "New", *in.Title)
			assert.Nil(t, in.Kind)
			assert.Equal(t, "b", in.Slug)
			assert.Equal(t, "shop", in.Origin.Project)
			return map[string]any{}, nil
		},
		ReorderPagesFn: func(_ context.Context, _ domain.Actor, _ string, slugs []string, _ string, _ artefactport.Origin) (any, error) {
			assert.Equal(t, []string{"b", "main"}, slugs)
			return map[string]any{}, nil
		},
		DeletePageFn: func(_ context.Context, _ domain.Actor, _ string, slug, _ string, _ artefactport.Origin) (any, error) {
			assert.Equal(t, "b", slug)
			return map[string]any{}, nil
		},
		ListProjectsFn: func(context.Context, domain.Actor) (any, error) {
			return map[string]any{"projects": []any{}}, nil
		},
	}})
	actor := domain.Actor{UserID: "u1"}
	for tool, args := range map[string]string{
		"list_artefacts": `{"project":"shop","limit":10,"offset":20}`,
		"add_comment":    `{"artefact_id":"a1","body":"hi","page":"b"}`,
		"update_page":    `{"artefact_id":"a1","slug":"b","title":"New","origin":{"project":"shop"}}`,
		"reorder_pages":  `{"artefact_id":"a1","slugs":["b","main"]}`,
		"delete_page":    `{"artefact_id":"a1","slug":"b"}`,
		"list_projects":  `{}`,
	} {
		res := a.CallTool(context.Background(), actor, tool, json.RawMessage(args))
		assert.False(t, res.IsError, "%s: %s", tool, res.Content[0].Text)
	}
	res := a.CallTool(context.Background(), actor, "update_page", json.RawMessage(`{"artefact_id":"a1","slug":"b"}`))
	assert.True(t, res.IsError, "update_page needs a change")
}

func TestChangeRequestToolsArePassedThroughAndValidated(t *testing.T) {
	var got, statuses []string
	a := app.New(app.Deps{Workspace: &artefactporttest.MockWorkspace{
		AddChangeRequestFn: func(_ context.Context, _ domain.Actor, id, body, _ string, _ *artefactport.CommentAnchor, page string, _ []string, assignee string) (any, error) {
			got = append(got, "add:"+id+":"+body+":"+page+":"+assignee)
			return map[string]any{"id": "c1", "kind": "request"}, nil
		},
		ListChangeRequestsFn: func(_ context.Context, _ domain.Actor, q artefactport.ChangeRequestQuery) (any, error) {
			want := artefactport.ChangeRequestQuery{ArtefactID: "a1", Statuses: q.Statuses, Assignee: "me", Limit: 5, Cursor: "c"}
			assert.Equal(t, want, q)
			assert.Len(t, q.Statuses, 1)
			statuses = append(statuses, q.Statuses[0])
			return map[string]any{"requests": []any{}}, nil
		},
		ClaimChangeRequestFn: func(_ context.Context, _ domain.Actor, id, cid string) (any, error) {
			got = append(got, "claim:"+id+":"+cid)
			return map[string]any{}, nil
		},
		CompleteChangeRequestFn: func(_ context.Context, _ domain.Actor, id, cid string, v int) (any, error) {
			assert.Equal(t, 4, v)
			got = append(got, "complete:"+cid)
			return map[string]any{}, nil
		},
		DeclineChangeRequestFn: func(_ context.Context, _ domain.Actor, id, cid, reason string) (any, error) {
			got = append(got, "decline:"+cid+":"+reason)
			return map[string]any{}, nil
		},
	}})
	actor := domain.Actor{UserID: "u1"}
	call := func(tool, args string) bool {
		return a.CallTool(context.Background(), actor, tool, json.RawMessage(args)).IsError
	}
	assert.False(t, call("add_comment", `{"artefact_id":"a1","body":"fix","page":"b","kind":"request","assignee":"any_agent"}`))
	assert.True(t, call("add_comment", `{"artefact_id":"a1","body":"fix","kind":"task"}`), "kind is an enum")
	assert.True(t, call("add_comment", `{"artefact_id":"a1","body":"fix","assignee":"any_agent"}`), "assignee needs kind=request")
	assert.False(t, call("list_change_requests", `{"artefact_id":"a1","status":"open","assigned_to_me":true,"limit":5,"cursor":"c"}`))
	for _, st := range []string{"done", "declined", "in_progress"} {
		assert.False(t, call("list_change_requests", `{"artefact_id":"a1","status":"`+st+`","assigned_to_me":true,"limit":5,"cursor":"c"}`), st)
	}
	assert.True(t, call("list_change_requests", `{"status":"closed"}`), "status is an enum")
	assert.True(t, call("list_change_requests", `{"assigned_to_me":true,"any_agent":true}`))
	assert.False(t, call("claim_change_request", `{"artefact_id":"a1","comment_id":"c1"}`))
	assert.False(t, call("complete_change_request", `{"artefact_id":"a1","comment_id":"c1","resolved_version":4}`))
	assert.True(t, call("complete_change_request", `{"artefact_id":"a1","comment_id":"c1"}`), "resolved_version is required")
	assert.False(t, call("decline_change_request", `{"artefact_id":"a1","comment_id":"c1","reason":"no"}`))
	assert.True(t, call("decline_change_request", `{"artefact_id":"a1","comment_id":"c1"}`), "reason is required")
	assert.Equal(t, []string{"open", "done", "declined", "in_progress"}, statuses)
	assert.Equal(t, []string{"add:a1:fix:b:any_agent", "claim:a1:c1", "complete:c1", "decline:c1:no"}, got)
}

func TestMCPAppErrorSanitizationAndSchemaUpdates(t *testing.T) {
	a := app.New(app.Deps{Workspace: &artefactporttest.MockWorkspace{
		ListFoldersFn: func(context.Context, domain.Actor) (any, error) {
			return nil, errors.New("dial tcp 10.0.0.5:5432: connection refused")
		},
		ListProjectsFn: func(context.Context, domain.Actor) (any, error) {
			return nil, domain.NewError("FORBIDDEN", "not allowed")
		},
		AddCommentFn: func(_ context.Context, _ domain.Actor, _, _, _ string, anchor *artefactport.CommentAnchor, _ string, _ []string) (any, error) {
			require.NotNil(t, anchor)
			assert.Equal(t, "slide", anchor.Kind)
			return map[string]any{"id": "c1"}, nil
		},
	}})
	actor := domain.Actor{UserID: "u1"}

	res := a.CallTool(context.Background(), actor, "list_folders", nil)
	require.True(t, res.IsError)
	assert.Equal(t, "internal server error", res.Content[0].Text)

	res = a.CallTool(context.Background(), actor, "list_projects", nil)
	require.True(t, res.IsError)
	assert.Equal(t, "FORBIDDEN: not allowed", res.Content[0].Text)

	res = a.CallTool(context.Background(), actor, "add_comment", json.RawMessage(`{"artefact_id":"a1","body":"fix slide","anchor_data":{"kind":"slide","slide_index":2}}`))
	assert.False(t, res.IsError, res.Content[0].Text)

	readFile := toolByName(t, a.ListTools(), "read_file")
	assert.Contains(t, readFile.Description, "editor+")
}
