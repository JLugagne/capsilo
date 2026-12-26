package app

import (
	"context"
	"encoding/json"
	"time"

	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
)

type handler func(a *App, ctx context.Context, actor domain.Actor, raw json.RawMessage) domain.ToolResult

func call[T any](fn func(a *App, ctx context.Context, actor domain.Actor, p T) domain.ToolResult) handler {
	return func(a *App, ctx context.Context, actor domain.Actor, raw json.RawMessage) domain.ToolResult {
		var p T
		if err := bind(raw, &p); err != nil {
			return domain.ErrorResult(err.Error())
		}
		return fn(a, ctx, actor, p)
	}
}

type idArgs struct {
	ArtefactID string `json:"artefact_id"`
}

type docArgs struct {
	ArtefactID string `json:"artefact_id"`
	Collection string `json:"collection"`
	DocumentID string `json:"document_id"`
}

type originArgs struct {
	Origin artefactport.Origin `json:"origin"`
}

var handlers = map[string]handler{
	"get_skill": func(a *App, _ context.Context, _ domain.Actor, raw json.RawMessage) domain.ToolResult {
		return a.getSkill(raw)
	},
	"whoami": func(a *App, _ context.Context, actor domain.Actor, _ json.RawMessage) domain.ToolResult {
		return domain.JSONResult(map[string]any{
			"user_id":      actor.UserID,
			"email":        actor.Email,
			"display_name": actor.DisplayName,
			"groups":       actor.Groups,
			"auth_method":  actor.AuthMethod,
			"limits":       a.limits,
		})
	},

	"list_folders": func(a *App, ctx context.Context, actor domain.Actor, _ json.RawMessage) domain.ToolResult {
		return wrapRes(a.ws.ListFolders(ctx, actor))
	},
	"create_folder": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}) domain.ToolResult {
		return wrapRes(a.ws.CreateFolder(ctx, actor, p.ParentID, p.Name))
	}),
	"rename_folder": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		FolderID string  `json:"folder_id"`
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}) domain.ToolResult {
		if p.Name == "" && p.ParentID == nil {
			return domain.ErrorResult("pass name, parent_id, or both")
		}
		return wrapRes(a.ws.RenameFolder(ctx, actor, p.FolderID, p.Name, p.ParentID))
	}),
	"delete_folder": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		FolderID string `json:"folder_id"`
	}) domain.ToolResult {
		return done("deleted", a.ws.DeleteFolder(ctx, actor, p.FolderID))
	}),

	"list_projects": func(a *App, ctx context.Context, actor domain.Actor, _ json.RawMessage) domain.ToolResult {
		return wrapRes(a.ws.ListProjects(ctx, actor))
	},
	"list_artefacts": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		FolderID      *string `json:"folder_id"`
		IncludeShared *bool   `json:"include_shared"`
		PublicOnly    bool    `json:"public_only"`
		Project       string  `json:"project"`
		Limit         int     `json:"limit"`
		Offset        int     `json:"offset"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ListArtefacts(ctx, actor, artefactport.ArtefactList{
			FolderID: p.FolderID, IncludeShared: p.IncludeShared == nil || *p.IncludeShared, PublicOnly: p.PublicOnly,
			Project: p.Project, Limit: p.Limit, Offset: p.Offset,
		}))
	}),
	"search_artefacts": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		Query  string `json:"query"`
		Limit  int    `json:"limit"`
		Cursor string `json:"cursor"`
	}) domain.ToolResult {
		return wrapRes(a.ws.SearchArtefacts(ctx, actor, p.Query, p.Limit, p.Cursor))
	}),
	"get_artefact": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID     string   `json:"artefact_id"`
		Version        *int     `json:"version"`
		IncludeContent bool     `json:"include_content"`
		Paths          []string `json:"paths"`
	}) domain.ToolResult {
		return wrapRes(a.ws.GetArtefact(ctx, actor, artefactport.ArtefactRead{
			ArtefactID: p.ArtefactID, Version: p.Version, IncludeContent: p.IncludeContent, Paths: p.Paths,
		}))
	}),
	"read_file": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string `json:"artefact_id"`
		Path       string `json:"path"`
		Version    *int   `json:"version"`
		Offset     int    `json:"offset"`
		Limit      int    `json:"limit"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ReadFile(ctx, actor, artefactport.FileRead{
			ArtefactID: p.ArtefactID, Path: p.Path, Version: p.Version, Offset: p.Offset, Limit: p.Limit,
		}))
	}),

	"create_artefact": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		Kind           string                     `json:"kind"`
		Title          string                     `json:"title"`
		Description    string                     `json:"description"`
		FolderID       *string                    `json:"folder_id"`
		EntryFile      string                     `json:"entry_file"`
		DBEnabled      bool                       `json:"db_enabled"`
		DBMaxSizeBytes *int64                     `json:"db_max_size_bytes"`
		Message        string                     `json:"message"`
		Files          []artefactport.FilePayload `json:"files"`
		Pages          []artefactport.PageInput   `json:"pages"`
	}) domain.ToolResult {
		if len(p.Files) == 0 && len(p.Pages) == 0 {
			return domain.ErrorResult("missing required parameter: files or pages (pass root files, pages, or both)")
		}
		return wrapRes(a.ws.CreateArtefact(ctx, actor, artefactport.ArtefactCreate{
			Kind: p.Kind, Title: p.Title, Description: p.Description, FolderID: p.FolderID, EntryFile: p.EntryFile,
			DBEnabled: p.DBEnabled, DBMaxSizeBytes: p.DBMaxSizeBytes, Message: p.Message,
			Files: p.Files, Pages: p.Pages, Origin: p.Origin,
		}))
	}),
	"update_artefact_files": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		ArtefactID      string                     `json:"artefact_id"`
		Mode            string                     `json:"mode"`
		Message         string                     `json:"message"`
		Files           []artefactport.FilePayload `json:"files"`
		DeletePaths     []string                   `json:"delete_paths"`
		ExpectedVersion int                        `json:"expected_version"`
	}) domain.ToolResult {
		if p.Mode == "" {
			p.Mode = "patch"
		}
		switch {
		case p.Mode == "replace" && len(p.Files) == 0:
			return domain.ErrorResult("invalid parameter mode: replace needs files (it replaces the whole bundle); use patch with delete_paths to remove files")
		case p.Mode == "replace" && len(p.DeletePaths) > 0:
			return domain.ErrorResult("invalid parameter delete_paths: only used in patch mode")
		case len(p.Files) == 0 && len(p.DeletePaths) == 0:
			return domain.ErrorResult("missing required parameter: files or delete_paths")
		}
		return wrapRes(a.ws.UpdateArtefactFiles(ctx, actor, artefactport.FilesUpdate{
			ArtefactID: p.ArtefactID, Mode: p.Mode, Message: p.Message, Files: p.Files, DeletePaths: p.DeletePaths,
			ExpectedVersion: p.ExpectedVersion, Origin: p.Origin,
		}))
	}),
	"edit_artefact_file": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		ArtefactID      string `json:"artefact_id"`
		Path            string `json:"path"`
		OldString       string `json:"old_string"`
		NewString       string `json:"new_string"`
		ReplaceAll      bool   `json:"replace_all"`
		ExpectedSHA256  string `json:"expected_sha256"`
		ExpectedVersion int    `json:"expected_version"`
		Message         string `json:"message"`
	}) domain.ToolResult {
		if p.OldString == "" {
			return domain.ErrorResult("invalid parameter old_string: must not be empty")
		}
		return wrapRes(a.ws.EditArtefactFile(ctx, actor, artefactport.FileEdit{
			ArtefactID: p.ArtefactID, Path: p.Path, OldString: p.OldString, NewString: p.NewString,
			ReplaceAll: p.ReplaceAll, ExpectedSHA256: p.ExpectedSHA256, ExpectedVersion: p.ExpectedVersion,
			Message: p.Message, Origin: p.Origin,
		}))
	}),

	"add_page": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		ArtefactID string                     `json:"artefact_id"`
		Title      string                     `json:"title"`
		Slug       string                     `json:"slug"`
		Template   string                     `json:"template"`
		Kind       string                     `json:"kind"`
		EntryFile  string                     `json:"entry_file"`
		Files      []artefactport.FilePayload `json:"files"`
		Message    string                     `json:"message"`
	}) domain.ToolResult {
		if (p.Template == "") == (len(p.Files) == 0) {
			return domain.ErrorResult("pass either template or files")
		}
		return wrapRes(a.ws.AddPage(ctx, actor, artefactport.PageAdd{
			ArtefactID: p.ArtefactID,
			Page:       artefactport.PageInput{Slug: p.Slug, Title: p.Title, Kind: p.Kind, EntryFile: p.EntryFile, Template: p.Template, Files: p.Files},
			Message:    p.Message, Origin: p.Origin,
		}))
	}),
	"update_page": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		ArtefactID string  `json:"artefact_id"`
		Slug       string  `json:"slug"`
		Title      *string `json:"title"`
		Kind       *string `json:"kind"`
		EntryFile  *string `json:"entry_file"`
		Message    string  `json:"message"`
	}) domain.ToolResult {
		if p.Title == nil && p.Kind == nil && p.EntryFile == nil {
			return domain.ErrorResult("pass at least one of title, kind or entry_file")
		}
		return wrapRes(a.ws.UpdatePage(ctx, actor, artefactport.PageUpdate{
			ArtefactID: p.ArtefactID, Slug: p.Slug, Title: p.Title, Kind: p.Kind, EntryFile: p.EntryFile,
			Message: p.Message, Origin: p.Origin,
		}))
	}),
	"reorder_pages": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		ArtefactID string   `json:"artefact_id"`
		Slugs      []string `json:"slugs"`
		Message    string   `json:"message"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ReorderPages(ctx, actor, p.ArtefactID, p.Slugs, p.Message, p.Origin))
	}),
	"delete_page": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		ArtefactID string `json:"artefact_id"`
		Slug       string `json:"slug"`
		Message    string `json:"message"`
	}) domain.ToolResult {
		return wrapRes(a.ws.DeletePage(ctx, actor, p.ArtefactID, p.Slug, p.Message, p.Origin))
	}),

	"create_upload_url": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID  string  `json:"artefact_id"`
		Mode        string  `json:"mode"`
		Message     string  `json:"message"`
		Title       string  `json:"title"`
		Description string  `json:"description"`
		Kind        string  `json:"kind"`
		FolderID    *string `json:"folder_id"`
		EntryFile   string  `json:"entry_file"`
		DBEnabled   bool    `json:"db_enabled"`
	}) domain.ToolResult {
		if p.ArtefactID == "" && p.Title == "" {
			return domain.ErrorResult("pass artefact_id to update an artefact, or title to create one")
		}
		if p.Mode == "" {
			p.Mode = "patch"
		}
		return wrapRes(a.ws.CreateUploadURL(ctx, actor, artefactport.UploadURLRequest{
			ArtefactID: p.ArtefactID, Mode: p.Mode, Message: p.Message,
			Kind: p.Kind, Title: p.Title, Description: p.Description,
			FolderID: p.FolderID, EntryFile: p.EntryFile, DBEnabled: p.DBEnabled,
		}))
	}),
	"create_preview_url": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.CreatePreviewURL(ctx, actor, p.ArtefactID))
	}),
	"update_artefact_metadata": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID     string  `json:"artefact_id"`
		Title          *string `json:"title"`
		Description    *string `json:"description"`
		FolderID       *string `json:"folder_id"`
		EntryFile      *string `json:"entry_file"`
		DBMaxSizeBytes *int64  `json:"db_max_size_bytes"`
		AllowRemix     *bool   `json:"allow_remix"`
		Project        *string `json:"project"`
	}) domain.ToolResult {
		return wrapRes(a.ws.UpdateArtefactMetadata(ctx, actor, artefactport.MetadataUpdate{
			ArtefactID: p.ArtefactID, Title: p.Title, Description: p.Description, FolderID: p.FolderID,
			EntryFile: p.EntryFile, DBMaxSizeBytes: p.DBMaxSizeBytes, AllowRemix: p.AllowRemix, Project: p.Project,
		}))
	}),
	"fork_artefact": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		ArtefactID string `json:"artefact_id"`
		Title      string `json:"title"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ForkArtefact(ctx, actor, p.ArtefactID, p.Title, p.Origin))
	}),

	"list_templates": func(a *App, ctx context.Context, actor domain.Actor, _ json.RawMessage) domain.ToolResult {
		return wrapRes(a.ws.ListTemplates(ctx, actor))
	},
	"create_from_template": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		Template       string                   `json:"template"`
		Title          string                   `json:"title"`
		Description    string                   `json:"description"`
		FolderID       *string                  `json:"folder_id"`
		DBEnabled      *bool                    `json:"db_enabled"`
		DBMaxSizeBytes *int64                   `json:"db_max_size_bytes"`
		Message        string                   `json:"message"`
		Pages          []artefactport.PageInput `json:"pages"`
	}) domain.ToolResult {
		return wrapRes(a.ws.CreateFromTemplate(ctx, actor, artefactport.TemplateCreate{
			Template: p.Template, Title: p.Title, Description: p.Description, FolderID: p.FolderID,
			DBEnabled: p.DBEnabled, DBMaxSizeBytes: p.DBMaxSizeBytes, Message: p.Message,
			Pages: p.Pages, Origin: p.Origin,
		}))
	}),

	"list_artefact_versions": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.ListVersions(ctx, actor, p.ArtefactID))
	}),
	"diff_versions": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string `json:"artefact_id"`
		From       *int   `json:"from"`
		To         *int   `json:"to"`
	}) domain.ToolResult {
		return wrapRes(a.ws.DiffVersions(ctx, actor, p.ArtefactID, *p.From, *p.To))
	}),
	"check_template_update": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.CheckTemplateUpdate(ctx, actor, p.ArtefactID))
	}),
	"apply_template_update": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		ArtefactID      string                       `json:"artefact_id"`
		ExpectedVersion *int                         `json:"expected_version"`
		Resolutions     map[string]map[string]string `json:"resolutions"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ApplyTemplateUpdate(ctx, actor, artefactport.TemplateUpdateApply{
			ArtefactID: p.ArtefactID, ExpectedVersion: *p.ExpectedVersion, Resolutions: p.Resolutions, Origin: p.Origin,
		}))
	}),
	"label_version": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string `json:"artefact_id"`
		Version    *int   `json:"version"`
		Label      string `json:"label"`
	}) domain.ToolResult {
		return wrapRes(a.ws.LabelVersion(ctx, actor, p.ArtefactID, *p.Version, p.Label))
	}),
	"rollback_artefact_version": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		originArgs
		ArtefactID    string `json:"artefact_id"`
		TargetVersion *int   `json:"target_version"`
		Message       string `json:"message"`
	}) domain.ToolResult {
		return wrapRes(a.ws.RollbackVersion(ctx, actor, p.ArtefactID, *p.TargetVersion, p.Message, p.Origin))
	}),
	"delete_artefact": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return done("deleted", a.ws.DeleteArtefact(ctx, actor, p.ArtefactID))
	}),
	"list_trash": func(a *App, ctx context.Context, actor domain.Actor, _ json.RawMessage) domain.ToolResult {
		return wrapRes(a.ws.ListTrash(ctx, actor))
	},
	"restore_artefact": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.RestoreArtefact(ctx, actor, p.ArtefactID))
	}),

	"list_shares": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.ListShares(ctx, actor, p.ArtefactID))
	}),
	"share_artefact": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID    string `json:"artefact_id"`
		PrincipalType string `json:"principal_type"`
		Principal     string `json:"principal"`
		Role          string `json:"role"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ShareArtefact(ctx, actor, p.ArtefactID, p.PrincipalType, p.Principal, p.Role))
	}),
	"unshare_artefact": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID    string `json:"artefact_id"`
		PrincipalType string `json:"principal_type"`
		Principal     string `json:"principal"`
	}) domain.ToolResult {
		return done("removed", a.ws.UnshareArtefact(ctx, actor, p.ArtefactID, p.PrincipalType, p.Principal))
	}),
	"set_public_access": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID            string `json:"artefact_id"`
		PublicAccess          string `json:"public_access"`
		OrgAccess             string `json:"org_access"`
		ExpiresAt             string `json:"public_access_expires_at"`
		ConfirmAnonymousWrite bool   `json:"confirm_anonymous_write"`
	}) domain.ToolResult {
		return wrapRes(a.ws.SetPublicAccess(ctx, actor, artefactport.PublicAccessRequest{
			ArtefactID: p.ArtefactID, PublicAccess: p.PublicAccess, OrgAccess: p.OrgAccess,
			ExpiresAt: p.ExpiresAt, ConfirmAnonymousWrite: p.ConfirmAnonymousWrite,
		}))
	}),

	"list_comments": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.ListComments(ctx, actor, p.ArtefactID))
	}),
	"read_all_comments": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string `json:"artefact_id"`
		Since      string `json:"since"`
		Limit      int    `json:"limit"`
		Cursor     string `json:"cursor"`
	}) domain.ToolResult {
		var since *time.Time
		if p.Since != "" {
			t, err := time.Parse(time.RFC3339, p.Since)
			if err != nil {
				return domain.ErrorResult("invalid parameter since: expected an RFC 3339 timestamp")
			}
			since = &t
		}
		return wrapRes(a.ws.ReadAllComments(ctx, actor, p.ArtefactID, since, p.Limit, p.Cursor))
	}),
	"watch_artefact": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.WatchArtefact(ctx, actor, p.ArtefactID, true))
	}),
	"unwatch_artefact": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.WatchArtefact(ctx, actor, p.ArtefactID, false))
	}),
	"list_notifications": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		UnreadOnly bool `json:"unread_only"`
		Limit      int  `json:"limit"`
		MarkRead   bool `json:"mark_read"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ListNotifications(ctx, actor, p.UnreadOnly, p.Limit, p.MarkRead))
	}),
	"add_comment": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string                      `json:"artefact_id"`
		Body       string                      `json:"body"`
		Page       string                      `json:"page"`
		Anchor     string                      `json:"anchor"`
		AnchorData *artefactport.CommentAnchor `json:"anchor_data"`
		Mentions   []string                    `json:"mentions"`
		Kind       string                      `json:"kind"`
		Assignee   string                      `json:"assignee"`
	}) domain.ToolResult {
		if p.Kind == "request" {
			return wrapRes(a.ws.AddChangeRequest(ctx, actor, p.ArtefactID, p.Body, p.Anchor, p.AnchorData, p.Page, p.Mentions, p.Assignee))
		}
		if p.Assignee != "" {
			return domain.ErrorResult("invalid parameter assignee: only valid with kind=request")
		}
		return wrapRes(a.ws.AddComment(ctx, actor, p.ArtefactID, p.Body, p.Anchor, p.AnchorData, p.Page, p.Mentions))
	}),
	"list_change_requests": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID   string `json:"artefact_id"`
		Status       string `json:"status"`
		AssignedToMe bool   `json:"assigned_to_me"`
		AnyAgent     bool   `json:"any_agent"`
		Limit        int    `json:"limit"`
		Cursor       string `json:"cursor"`
	}) domain.ToolResult {
		q := artefactport.ChangeRequestQuery{ArtefactID: p.ArtefactID, Limit: p.Limit, Cursor: p.Cursor}
		if p.Status != "" {
			q.Statuses = []string{p.Status}
		}
		switch {
		case p.AssignedToMe && p.AnyAgent:
			return domain.ErrorResult("assigned_to_me and any_agent are mutually exclusive")
		case p.AssignedToMe:
			q.Assignee = "me"
		case p.AnyAgent:
			q.Assignee = "any_agent"
		}
		return wrapRes(a.ws.ListChangeRequests(ctx, actor, q))
	}),
	"claim_change_request": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string `json:"artefact_id"`
		CommentID  string `json:"comment_id"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ClaimChangeRequest(ctx, actor, p.ArtefactID, p.CommentID))
	}),
	"complete_change_request": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID      string `json:"artefact_id"`
		CommentID       string `json:"comment_id"`
		ResolvedVersion *int   `json:"resolved_version"`
	}) domain.ToolResult {
		if p.ResolvedVersion == nil {
			return domain.ErrorResult("missing required parameter: resolved_version")
		}
		return wrapRes(a.ws.CompleteChangeRequest(ctx, actor, p.ArtefactID, p.CommentID, *p.ResolvedVersion))
	}),
	"decline_change_request": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string `json:"artefact_id"`
		CommentID  string `json:"comment_id"`
		Reason     string `json:"reason"`
	}) domain.ToolResult {
		return wrapRes(a.ws.DeclineChangeRequest(ctx, actor, p.ArtefactID, p.CommentID, p.Reason))
	}),
	"reply_comment": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string   `json:"artefact_id"`
		CommentID  string   `json:"comment_id"`
		Body       string   `json:"body"`
		Mentions   []string `json:"mentions"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ReplyComment(ctx, actor, p.ArtefactID, p.CommentID, p.Body, p.Mentions))
	}),
	"resolve_comment": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string `json:"artefact_id"`
		CommentID  string `json:"comment_id"`
		Resolved   *bool  `json:"resolved"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ResolveComment(ctx, actor, p.ArtefactID, p.CommentID, *p.Resolved))
	}),

	"docdb_enable": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID   string `json:"artefact_id"`
		MaxSizeBytes *int64 `json:"max_size_bytes"`
	}) domain.ToolResult {
		return wrapRes(a.ws.EnableDocDB(ctx, actor, p.ArtefactID, p.MaxSizeBytes))
	}),
	"docdb_stats": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.DocDBStats(ctx, actor, p.ArtefactID))
	}),
	"docdb_get_rules": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.DocDBGetRules(ctx, actor, p.ArtefactID))
	}),
	"docdb_set_rules": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID  string            `json:"artefact_id"`
		Default     string            `json:"default"`
		Collections map[string]string `json:"collections"`
	}) domain.ToolResult {
		return wrapRes(a.ws.DocDBSetRules(ctx, actor, p.ArtefactID, artefactport.DocDBRules{Default: p.Default, Collections: p.Collections}))
	}),
	"docdb_list_documents": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string          `json:"artefact_id"`
		Collection string          `json:"collection"`
		Filter     json.RawMessage `json:"filter"`
		Limit      int             `json:"limit"`
		Offset     int             `json:"offset"`
	}) domain.ToolResult {
		return wrapRes(a.ws.DocDBList(ctx, actor, p.ArtefactID, p.Collection, p.Filter, p.Limit, p.Offset))
	}),
	"docdb_query_documents": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string                        `json:"artefact_id"`
		Collection string                        `json:"collection"`
		Where      json.RawMessage               `json:"where"`
		Sort       []artefactport.DocDBSortField `json:"sort"`
		Limit      int                           `json:"limit"`
		Offset     int                           `json:"offset"`
	}) domain.ToolResult {
		return wrapRes(a.ws.DocDBQuery(ctx, actor, p.ArtefactID, p.Collection, artefactport.DocDBQuery{
			Where: p.Where, Sort: p.Sort, Limit: p.Limit, Offset: p.Offset,
		}))
	}),
	"docdb_get_document": call(func(a *App, ctx context.Context, actor domain.Actor, p docArgs) domain.ToolResult {
		return wrapRes(a.ws.DocDBGet(ctx, actor, p.ArtefactID, p.Collection, p.DocumentID))
	}),
	"docdb_put_document": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID      string          `json:"artefact_id"`
		Collection      string          `json:"collection"`
		DocumentID      string          `json:"document_id"`
		Data            json.RawMessage `json:"data"`
		ExpectedVersion *int            `json:"expected_version"`
	}) domain.ToolResult {
		return wrapRes(a.ws.DocDBPut(ctx, actor, p.ArtefactID, p.Collection, p.DocumentID, p.Data, p.ExpectedVersion))
	}),
	"docdb_delete_document": call(func(a *App, ctx context.Context, actor domain.Actor, p docArgs) domain.ToolResult {
		return done("deleted", a.ws.DocDBDelete(ctx, actor, p.ArtefactID, p.Collection, p.DocumentID))
	}),

	"set_data_quota": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID   string `json:"artefact_id"`
		MaxSizeBytes *int64 `json:"max_size_bytes"`
	}) domain.ToolResult {
		return wrapRes(a.ws.SetDataQuota(ctx, actor, p.ArtefactID, *p.MaxSizeBytes))
	}),
	"set_visitor_uploads": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string `json:"artefact_id"`
		Enabled    *bool  `json:"enabled"`
	}) domain.ToolResult {
		return wrapRes(a.ws.SetVisitorUploads(ctx, actor, p.ArtefactID, *p.Enabled))
	}),
	"list_visitor_files": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string `json:"artefact_id"`
		Bucket     string `json:"bucket"`
		Mine       bool   `json:"mine"`
		Limit      int    `json:"limit"`
		Offset     int    `json:"offset"`
	}) domain.ToolResult {
		return wrapRes(a.ws.ListVisitorFiles(ctx, actor, p.ArtefactID, p.Bucket, p.Mine, p.Limit, p.Offset))
	}),
	"read_visitor_file": call(func(a *App, ctx context.Context, actor domain.Actor, p visitorFileArgs) domain.ToolResult {
		return wrapRes(a.ws.ReadVisitorFile(ctx, actor, p.ArtefactID, p.FileID))
	}),
	"delete_visitor_file": call(func(a *App, ctx context.Context, actor domain.Actor, p visitorFileArgs) domain.ToolResult {
		return done("deleted", a.ws.DeleteVisitorFile(ctx, actor, p.ArtefactID, p.FileID))
	}),
	"files_get_rules": call(func(a *App, ctx context.Context, actor domain.Actor, p idArgs) domain.ToolResult {
		return wrapRes(a.ws.FilesGetRules(ctx, actor, p.ArtefactID))
	}),
	"files_set_rules": call(func(a *App, ctx context.Context, actor domain.Actor, p struct {
		ArtefactID string            `json:"artefact_id"`
		Default    string            `json:"default"`
		Buckets    map[string]string `json:"buckets"`
	}) domain.ToolResult {
		return wrapRes(a.ws.FilesSetRules(ctx, actor, p.ArtefactID, artefactport.FileRules{Default: p.Default, Buckets: p.Buckets}))
	}),
}

type visitorFileArgs struct {
	ArtefactID string `json:"artefact_id"`
	FileID     string `json:"file_id"`
}
