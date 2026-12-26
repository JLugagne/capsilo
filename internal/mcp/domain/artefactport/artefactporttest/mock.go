// Package artefactporttest provides function-based test doubles for MCP artefactport.
package artefactporttest

import (
	"context"
	"encoding/json"
	"time"

	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
)

type MockWorkspace struct {
	ListFoldersFn            func(ctx context.Context, actor domain.Actor) (any, error)
	CreateFolderFn           func(ctx context.Context, actor domain.Actor, parentID *string, name string) (any, error)
	RenameFolderFn           func(ctx context.Context, actor domain.Actor, id, name string, parentID *string) (any, error)
	DeleteFolderFn           func(ctx context.Context, actor domain.Actor, id string) error
	ListArtefactsFn          func(ctx context.Context, actor domain.Actor, in artefactport.ArtefactList) (any, error)
	ListProjectsFn           func(ctx context.Context, actor domain.Actor) (any, error)
	SearchArtefactsFn        func(ctx context.Context, actor domain.Actor, query string, limit int, cursor string) (any, error)
	GetArtefactFn            func(ctx context.Context, actor domain.Actor, in artefactport.ArtefactRead) (any, error)
	ReadFileFn               func(ctx context.Context, actor domain.Actor, in artefactport.FileRead) (any, error)
	CreateArtefactFn         func(ctx context.Context, actor domain.Actor, in artefactport.ArtefactCreate) (any, error)
	UpdateArtefactFilesFn    func(ctx context.Context, actor domain.Actor, in artefactport.FilesUpdate) (any, error)
	EditArtefactFileFn       func(ctx context.Context, actor domain.Actor, in artefactport.FileEdit) (any, error)
	CreateUploadURLFn        func(ctx context.Context, actor domain.Actor, in artefactport.UploadURLRequest) (any, error)
	CreatePreviewURLFn       func(ctx context.Context, actor domain.Actor, artefactRef string) (any, error)
	UpdateArtefactMetadataFn func(ctx context.Context, actor domain.Actor, in artefactport.MetadataUpdate) (any, error)
	ForkArtefactFn           func(ctx context.Context, actor domain.Actor, id, title string, origin artefactport.Origin) (any, error)
	ListTemplatesFn          func(ctx context.Context, actor domain.Actor) (any, error)
	CreateFromTemplateFn     func(ctx context.Context, actor domain.Actor, in artefactport.TemplateCreate) (any, error)
	ListVersionsFn           func(ctx context.Context, actor domain.Actor, id string) (any, error)
	RollbackVersionFn        func(ctx context.Context, actor domain.Actor, id string, targetVersion int, message string, origin artefactport.Origin) (any, error)
	DiffVersionsFn           func(ctx context.Context, actor domain.Actor, id string, from, to int) (any, error)
	CheckTemplateUpdateFn    func(ctx context.Context, actor domain.Actor, id string) (any, error)
	ApplyTemplateUpdateFn    func(ctx context.Context, actor domain.Actor, in artefactport.TemplateUpdateApply) (any, error)
	LabelVersionFn           func(ctx context.Context, actor domain.Actor, id string, version int, label string) (any, error)
	DeleteArtefactFn         func(ctx context.Context, actor domain.Actor, id string) error
	ListTrashFn              func(ctx context.Context, actor domain.Actor) (any, error)
	RestoreArtefactFn        func(ctx context.Context, actor domain.Actor, id string) (any, error)
	AddPageFn                func(ctx context.Context, actor domain.Actor, in artefactport.PageAdd) (any, error)
	UpdatePageFn             func(ctx context.Context, actor domain.Actor, in artefactport.PageUpdate) (any, error)
	ReorderPagesFn           func(ctx context.Context, actor domain.Actor, id string, slugs []string, message string, origin artefactport.Origin) (any, error)
	DeletePageFn             func(ctx context.Context, actor domain.Actor, id, slug, message string, origin artefactport.Origin) (any, error)
	ListSharesFn             func(ctx context.Context, actor domain.Actor, id string) (any, error)
	ShareArtefactFn          func(ctx context.Context, actor domain.Actor, id, principalType, principal, role string) (any, error)
	UnshareArtefactFn        func(ctx context.Context, actor domain.Actor, id, principalType, principal string) error
	SetPublicAccessFn        func(ctx context.Context, actor domain.Actor, in artefactport.PublicAccessRequest) (any, error)
	ListCommentsFn           func(ctx context.Context, actor domain.Actor, id string) (any, error)
	ReadAllCommentsFn        func(ctx context.Context, actor domain.Actor, artefactID string, since *time.Time, limit int, cursor string) (any, error)
	WatchArtefactFn          func(ctx context.Context, actor domain.Actor, id string, watching bool) (any, error)
	ListNotificationsFn      func(ctx context.Context, actor domain.Actor, unreadOnly bool, limit int, markRead bool) (any, error)
	AddCommentFn             func(ctx context.Context, actor domain.Actor, id, body, anchor string, anchorData *artefactport.CommentAnchor, page string, mentions []string) (any, error)
	AddChangeRequestFn       func(ctx context.Context, actor domain.Actor, id, body, anchor string, anchorData *artefactport.CommentAnchor, page string, mentions []string, assignee string) (any, error)
	ListChangeRequestsFn     func(ctx context.Context, actor domain.Actor, q artefactport.ChangeRequestQuery) (any, error)
	ClaimChangeRequestFn     func(ctx context.Context, actor domain.Actor, id, commentID string) (any, error)
	CompleteChangeRequestFn  func(ctx context.Context, actor domain.Actor, id, commentID string, resolvedVersion int) (any, error)
	DeclineChangeRequestFn   func(ctx context.Context, actor domain.Actor, id, commentID, reason string) (any, error)
	ReplyCommentFn           func(ctx context.Context, actor domain.Actor, id, commentID, body string, mentions []string) (any, error)
	ResolveCommentFn         func(ctx context.Context, actor domain.Actor, id, commentID string, resolved bool) (any, error)
	EnableDocDBFn            func(ctx context.Context, actor domain.Actor, id string, maxBytes *int64) (any, error)
	DocDBStatsFn             func(ctx context.Context, actor domain.Actor, id string) (any, error)
	DocDBGetRulesFn          func(ctx context.Context, actor domain.Actor, id string) (any, error)
	DocDBSetRulesFn          func(ctx context.Context, actor domain.Actor, id string, rules artefactport.DocDBRules) (any, error)
	DocDBListFn              func(ctx context.Context, actor domain.Actor, id, collection string, filter json.RawMessage, limit, offset int) (any, error)
	DocDBQueryFn             func(ctx context.Context, actor domain.Actor, id, collection string, q artefactport.DocDBQuery) (any, error)
	DocDBGetFn               func(ctx context.Context, actor domain.Actor, id, collection, docID string) (any, error)
	DocDBPutFn               func(ctx context.Context, actor domain.Actor, id, collection, docID string, data json.RawMessage, expectedVersion *int) (any, error)
	DocDBDeleteFn            func(ctx context.Context, actor domain.Actor, id, collection, docID string) error
	SetDataQuotaFn           func(ctx context.Context, actor domain.Actor, id string, maxBytes int64) (any, error)
	SetVisitorUploadsFn      func(ctx context.Context, actor domain.Actor, id string, enabled bool) (any, error)
	ListVisitorFilesFn       func(ctx context.Context, actor domain.Actor, id, bucket string, mine bool, limit, offset int) (any, error)
	ReadVisitorFileFn        func(ctx context.Context, actor domain.Actor, id, fileID string) (any, error)
	DeleteVisitorFileFn      func(ctx context.Context, actor domain.Actor, id, fileID string) error
	FilesGetRulesFn          func(ctx context.Context, actor domain.Actor, id string) (any, error)
	FilesSetRulesFn          func(ctx context.Context, actor domain.Actor, id string, rules artefactport.FileRules) (any, error)
}

func (m *MockWorkspace) SetDataQuota(ctx context.Context, actor domain.Actor, id string, maxBytes int64) (any, error) {
	if m.SetDataQuotaFn == nil {
		panic("MockWorkspace.SetDataQuotaFn not set")
	}
	return m.SetDataQuotaFn(ctx, actor, id, maxBytes)
}

func (m *MockWorkspace) SetVisitorUploads(ctx context.Context, actor domain.Actor, id string, enabled bool) (any, error) {
	if m.SetVisitorUploadsFn == nil {
		panic("MockWorkspace.SetVisitorUploadsFn not set")
	}
	return m.SetVisitorUploadsFn(ctx, actor, id, enabled)
}

func (m *MockWorkspace) ListVisitorFiles(ctx context.Context, actor domain.Actor, id, bucket string, mine bool, limit, offset int) (any, error) {
	if m.ListVisitorFilesFn == nil {
		panic("MockWorkspace.ListVisitorFilesFn not set")
	}
	return m.ListVisitorFilesFn(ctx, actor, id, bucket, mine, limit, offset)
}

func (m *MockWorkspace) ReadVisitorFile(ctx context.Context, actor domain.Actor, id, fileID string) (any, error) {
	if m.ReadVisitorFileFn == nil {
		panic("MockWorkspace.ReadVisitorFileFn not set")
	}
	return m.ReadVisitorFileFn(ctx, actor, id, fileID)
}

func (m *MockWorkspace) DeleteVisitorFile(ctx context.Context, actor domain.Actor, id, fileID string) error {
	if m.DeleteVisitorFileFn == nil {
		panic("MockWorkspace.DeleteVisitorFileFn not set")
	}
	return m.DeleteVisitorFileFn(ctx, actor, id, fileID)
}

func (m *MockWorkspace) FilesGetRules(ctx context.Context, actor domain.Actor, id string) (any, error) {
	if m.FilesGetRulesFn == nil {
		panic("MockWorkspace.FilesGetRulesFn not set")
	}
	return m.FilesGetRulesFn(ctx, actor, id)
}

func (m *MockWorkspace) FilesSetRules(ctx context.Context, actor domain.Actor, id string, rules artefactport.FileRules) (any, error) {
	if m.FilesSetRulesFn == nil {
		panic("MockWorkspace.FilesSetRulesFn not set")
	}
	return m.FilesSetRulesFn(ctx, actor, id, rules)
}

var _ artefactport.Workspace = (*MockWorkspace)(nil)

func (m *MockWorkspace) ListFolders(ctx context.Context, actor domain.Actor) (any, error) {
	if m.ListFoldersFn == nil {
		panic("MockWorkspace.ListFoldersFn not set")
	}
	return m.ListFoldersFn(ctx, actor)
}

func (m *MockWorkspace) CreateFolder(ctx context.Context, actor domain.Actor, parentID *string, name string) (any, error) {
	if m.CreateFolderFn == nil {
		panic("MockWorkspace.CreateFolderFn not set")
	}
	return m.CreateFolderFn(ctx, actor, parentID, name)
}

func (m *MockWorkspace) RenameFolder(ctx context.Context, actor domain.Actor, id, name string, parentID *string) (any, error) {
	if m.RenameFolderFn == nil {
		panic("MockWorkspace.RenameFolderFn not set")
	}
	return m.RenameFolderFn(ctx, actor, id, name, parentID)
}

func (m *MockWorkspace) DeleteFolder(ctx context.Context, actor domain.Actor, id string) error {
	if m.DeleteFolderFn == nil {
		panic("MockWorkspace.DeleteFolderFn not set")
	}
	return m.DeleteFolderFn(ctx, actor, id)
}

func (m *MockWorkspace) ListArtefacts(ctx context.Context, actor domain.Actor, in artefactport.ArtefactList) (any, error) {
	if m.ListArtefactsFn == nil {
		panic("MockWorkspace.ListArtefactsFn not set")
	}
	return m.ListArtefactsFn(ctx, actor, in)
}

func (m *MockWorkspace) ListProjects(ctx context.Context, actor domain.Actor) (any, error) {
	if m.ListProjectsFn == nil {
		panic("MockWorkspace.ListProjectsFn not set")
	}
	return m.ListProjectsFn(ctx, actor)
}

func (m *MockWorkspace) SearchArtefacts(ctx context.Context, actor domain.Actor, query string, limit int, cursor string) (any, error) {
	if m.SearchArtefactsFn == nil {
		panic("MockWorkspace.SearchArtefactsFn not set")
	}
	return m.SearchArtefactsFn(ctx, actor, query, limit, cursor)
}

func (m *MockWorkspace) GetArtefact(ctx context.Context, actor domain.Actor, in artefactport.ArtefactRead) (any, error) {
	if m.GetArtefactFn == nil {
		panic("MockWorkspace.GetArtefactFn not set")
	}
	return m.GetArtefactFn(ctx, actor, in)
}

func (m *MockWorkspace) ReadFile(ctx context.Context, actor domain.Actor, in artefactport.FileRead) (any, error) {
	if m.ReadFileFn == nil {
		panic("MockWorkspace.ReadFileFn not set")
	}
	return m.ReadFileFn(ctx, actor, in)
}

func (m *MockWorkspace) CreateArtefact(ctx context.Context, actor domain.Actor, in artefactport.ArtefactCreate) (any, error) {
	if m.CreateArtefactFn == nil {
		panic("MockWorkspace.CreateArtefactFn not set")
	}
	return m.CreateArtefactFn(ctx, actor, in)
}

func (m *MockWorkspace) UpdateArtefactFiles(ctx context.Context, actor domain.Actor, in artefactport.FilesUpdate) (any, error) {
	if m.UpdateArtefactFilesFn == nil {
		panic("MockWorkspace.UpdateArtefactFilesFn not set")
	}
	return m.UpdateArtefactFilesFn(ctx, actor, in)
}

func (m *MockWorkspace) EditArtefactFile(ctx context.Context, actor domain.Actor, in artefactport.FileEdit) (any, error) {
	if m.EditArtefactFileFn == nil {
		panic("MockWorkspace.EditArtefactFileFn not set")
	}
	return m.EditArtefactFileFn(ctx, actor, in)
}

func (m *MockWorkspace) CreateUploadURL(ctx context.Context, actor domain.Actor, in artefactport.UploadURLRequest) (any, error) {
	if m.CreateUploadURLFn == nil {
		panic("MockWorkspace.CreateUploadURLFn not set")
	}
	return m.CreateUploadURLFn(ctx, actor, in)
}

func (m *MockWorkspace) CreatePreviewURL(ctx context.Context, actor domain.Actor, artefactRef string) (any, error) {
	if m.CreatePreviewURLFn == nil {
		panic("MockWorkspace.CreatePreviewURLFn not set")
	}
	return m.CreatePreviewURLFn(ctx, actor, artefactRef)
}

func (m *MockWorkspace) UpdateArtefactMetadata(ctx context.Context, actor domain.Actor, in artefactport.MetadataUpdate) (any, error) {
	if m.UpdateArtefactMetadataFn == nil {
		panic("MockWorkspace.UpdateArtefactMetadataFn not set")
	}
	return m.UpdateArtefactMetadataFn(ctx, actor, in)
}

func (m *MockWorkspace) ForkArtefact(ctx context.Context, actor domain.Actor, id, title string, origin artefactport.Origin) (any, error) {
	if m.ForkArtefactFn == nil {
		panic("MockWorkspace.ForkArtefactFn not set")
	}
	return m.ForkArtefactFn(ctx, actor, id, title, origin)
}

func (m *MockWorkspace) ListTemplates(ctx context.Context, actor domain.Actor) (any, error) {
	if m.ListTemplatesFn == nil {
		panic("MockWorkspace.ListTemplatesFn not set")
	}
	return m.ListTemplatesFn(ctx, actor)
}

func (m *MockWorkspace) CreateFromTemplate(ctx context.Context, actor domain.Actor, in artefactport.TemplateCreate) (any, error) {
	if m.CreateFromTemplateFn == nil {
		panic("MockWorkspace.CreateFromTemplateFn not set")
	}
	return m.CreateFromTemplateFn(ctx, actor, in)
}

func (m *MockWorkspace) ListVersions(ctx context.Context, actor domain.Actor, id string) (any, error) {
	if m.ListVersionsFn == nil {
		panic("MockWorkspace.ListVersionsFn not set")
	}
	return m.ListVersionsFn(ctx, actor, id)
}

func (m *MockWorkspace) RollbackVersion(ctx context.Context, actor domain.Actor, id string, targetVersion int, message string, origin artefactport.Origin) (any, error) {
	if m.RollbackVersionFn == nil {
		panic("MockWorkspace.RollbackVersionFn not set")
	}
	return m.RollbackVersionFn(ctx, actor, id, targetVersion, message, origin)
}

func (m *MockWorkspace) DiffVersions(ctx context.Context, actor domain.Actor, id string, from, to int) (any, error) {
	if m.DiffVersionsFn == nil {
		panic("MockWorkspace.DiffVersionsFn not set")
	}
	return m.DiffVersionsFn(ctx, actor, id, from, to)
}

func (m *MockWorkspace) LabelVersion(ctx context.Context, actor domain.Actor, id string, version int, label string) (any, error) {
	if m.LabelVersionFn == nil {
		panic("MockWorkspace.LabelVersionFn not set")
	}
	return m.LabelVersionFn(ctx, actor, id, version, label)
}

func (m *MockWorkspace) DeleteArtefact(ctx context.Context, actor domain.Actor, id string) error {
	if m.DeleteArtefactFn == nil {
		panic("MockWorkspace.DeleteArtefactFn not set")
	}
	return m.DeleteArtefactFn(ctx, actor, id)
}

func (m *MockWorkspace) ListTrash(ctx context.Context, actor domain.Actor) (any, error) {
	if m.ListTrashFn == nil {
		panic("MockWorkspace.ListTrashFn not set")
	}
	return m.ListTrashFn(ctx, actor)
}

func (m *MockWorkspace) RestoreArtefact(ctx context.Context, actor domain.Actor, id string) (any, error) {
	if m.RestoreArtefactFn == nil {
		panic("MockWorkspace.RestoreArtefactFn not set")
	}
	return m.RestoreArtefactFn(ctx, actor, id)
}

func (m *MockWorkspace) AddPage(ctx context.Context, actor domain.Actor, in artefactport.PageAdd) (any, error) {
	if m.AddPageFn == nil {
		panic("MockWorkspace.AddPageFn not set")
	}
	return m.AddPageFn(ctx, actor, in)
}

func (m *MockWorkspace) UpdatePage(ctx context.Context, actor domain.Actor, in artefactport.PageUpdate) (any, error) {
	if m.UpdatePageFn == nil {
		panic("MockWorkspace.UpdatePageFn not set")
	}
	return m.UpdatePageFn(ctx, actor, in)
}

func (m *MockWorkspace) ReorderPages(ctx context.Context, actor domain.Actor, id string, slugs []string, message string, origin artefactport.Origin) (any, error) {
	if m.ReorderPagesFn == nil {
		panic("MockWorkspace.ReorderPagesFn not set")
	}
	return m.ReorderPagesFn(ctx, actor, id, slugs, message, origin)
}

func (m *MockWorkspace) DeletePage(ctx context.Context, actor domain.Actor, id, slug, message string, origin artefactport.Origin) (any, error) {
	if m.DeletePageFn == nil {
		panic("MockWorkspace.DeletePageFn not set")
	}
	return m.DeletePageFn(ctx, actor, id, slug, message, origin)
}

func (m *MockWorkspace) ListShares(ctx context.Context, actor domain.Actor, id string) (any, error) {
	if m.ListSharesFn == nil {
		panic("MockWorkspace.ListSharesFn not set")
	}
	return m.ListSharesFn(ctx, actor, id)
}

func (m *MockWorkspace) ShareArtefact(ctx context.Context, actor domain.Actor, id, principalType, principal, role string) (any, error) {
	if m.ShareArtefactFn == nil {
		panic("MockWorkspace.ShareArtefactFn not set")
	}
	return m.ShareArtefactFn(ctx, actor, id, principalType, principal, role)
}

func (m *MockWorkspace) UnshareArtefact(ctx context.Context, actor domain.Actor, id, principalType, principal string) error {
	if m.UnshareArtefactFn == nil {
		panic("MockWorkspace.UnshareArtefactFn not set")
	}
	return m.UnshareArtefactFn(ctx, actor, id, principalType, principal)
}

func (m *MockWorkspace) SetPublicAccess(ctx context.Context, actor domain.Actor, in artefactport.PublicAccessRequest) (any, error) {
	if m.SetPublicAccessFn == nil {
		panic("MockWorkspace.SetPublicAccessFn not set")
	}
	return m.SetPublicAccessFn(ctx, actor, in)
}

func (m *MockWorkspace) ListComments(ctx context.Context, actor domain.Actor, id string) (any, error) {
	if m.ListCommentsFn == nil {
		panic("MockWorkspace.ListCommentsFn not set")
	}
	return m.ListCommentsFn(ctx, actor, id)
}

func (m *MockWorkspace) ReadAllComments(ctx context.Context, actor domain.Actor, artefactID string, since *time.Time, limit int, cursor string) (any, error) {
	if m.ReadAllCommentsFn == nil {
		panic("MockWorkspace.ReadAllCommentsFn not set")
	}
	return m.ReadAllCommentsFn(ctx, actor, artefactID, since, limit, cursor)
}

func (m *MockWorkspace) WatchArtefact(ctx context.Context, actor domain.Actor, id string, watching bool) (any, error) {
	if m.WatchArtefactFn == nil {
		panic("MockWorkspace.WatchArtefactFn not set")
	}
	return m.WatchArtefactFn(ctx, actor, id, watching)
}

func (m *MockWorkspace) ListNotifications(ctx context.Context, actor domain.Actor, unreadOnly bool, limit int, markRead bool) (any, error) {
	if m.ListNotificationsFn == nil {
		panic("MockWorkspace.ListNotificationsFn not set")
	}
	return m.ListNotificationsFn(ctx, actor, unreadOnly, limit, markRead)
}

func (m *MockWorkspace) AddComment(ctx context.Context, actor domain.Actor, id, body, anchor string, anchorData *artefactport.CommentAnchor, page string, mentions []string) (any, error) {
	if m.AddCommentFn == nil {
		panic("MockWorkspace.AddCommentFn not set")
	}
	return m.AddCommentFn(ctx, actor, id, body, anchor, anchorData, page, mentions)
}

func (m *MockWorkspace) ReplyComment(ctx context.Context, actor domain.Actor, id, commentID, body string, mentions []string) (any, error) {
	if m.ReplyCommentFn == nil {
		panic("MockWorkspace.ReplyCommentFn not set")
	}
	return m.ReplyCommentFn(ctx, actor, id, commentID, body, mentions)
}

func (m *MockWorkspace) AddChangeRequest(ctx context.Context, actor domain.Actor, id, body, anchor string, anchorData *artefactport.CommentAnchor, page string, mentions []string, assignee string) (any, error) {
	if m.AddChangeRequestFn == nil {
		panic("MockWorkspace.AddChangeRequestFn not set")
	}
	return m.AddChangeRequestFn(ctx, actor, id, body, anchor, anchorData, page, mentions, assignee)
}

func (m *MockWorkspace) ListChangeRequests(ctx context.Context, actor domain.Actor, q artefactport.ChangeRequestQuery) (any, error) {
	if m.ListChangeRequestsFn == nil {
		panic("MockWorkspace.ListChangeRequestsFn not set")
	}
	return m.ListChangeRequestsFn(ctx, actor, q)
}

func (m *MockWorkspace) ClaimChangeRequest(ctx context.Context, actor domain.Actor, id, commentID string) (any, error) {
	if m.ClaimChangeRequestFn == nil {
		panic("MockWorkspace.ClaimChangeRequestFn not set")
	}
	return m.ClaimChangeRequestFn(ctx, actor, id, commentID)
}

func (m *MockWorkspace) CompleteChangeRequest(ctx context.Context, actor domain.Actor, id, commentID string, resolvedVersion int) (any, error) {
	if m.CompleteChangeRequestFn == nil {
		panic("MockWorkspace.CompleteChangeRequestFn not set")
	}
	return m.CompleteChangeRequestFn(ctx, actor, id, commentID, resolvedVersion)
}

func (m *MockWorkspace) DeclineChangeRequest(ctx context.Context, actor domain.Actor, id, commentID, reason string) (any, error) {
	if m.DeclineChangeRequestFn == nil {
		panic("MockWorkspace.DeclineChangeRequestFn not set")
	}
	return m.DeclineChangeRequestFn(ctx, actor, id, commentID, reason)
}

func (m *MockWorkspace) ResolveComment(ctx context.Context, actor domain.Actor, id, commentID string, resolved bool) (any, error) {
	if m.ResolveCommentFn == nil {
		panic("MockWorkspace.ResolveCommentFn not set")
	}
	return m.ResolveCommentFn(ctx, actor, id, commentID, resolved)
}

func (m *MockWorkspace) EnableDocDB(ctx context.Context, actor domain.Actor, id string, maxBytes *int64) (any, error) {
	if m.EnableDocDBFn == nil {
		panic("MockWorkspace.EnableDocDBFn not set")
	}
	return m.EnableDocDBFn(ctx, actor, id, maxBytes)
}

func (m *MockWorkspace) DocDBStats(ctx context.Context, actor domain.Actor, id string) (any, error) {
	if m.DocDBStatsFn == nil {
		panic("MockWorkspace.DocDBStatsFn not set")
	}
	return m.DocDBStatsFn(ctx, actor, id)
}

func (m *MockWorkspace) DocDBGetRules(ctx context.Context, actor domain.Actor, id string) (any, error) {
	if m.DocDBGetRulesFn == nil {
		panic("MockWorkspace.DocDBGetRulesFn not set")
	}
	return m.DocDBGetRulesFn(ctx, actor, id)
}

func (m *MockWorkspace) DocDBSetRules(ctx context.Context, actor domain.Actor, id string, rules artefactport.DocDBRules) (any, error) {
	if m.DocDBSetRulesFn == nil {
		panic("MockWorkspace.DocDBSetRulesFn not set")
	}
	return m.DocDBSetRulesFn(ctx, actor, id, rules)
}

func (m *MockWorkspace) DocDBList(ctx context.Context, actor domain.Actor, id, collection string, filter json.RawMessage, limit, offset int) (any, error) {
	if m.DocDBListFn == nil {
		panic("MockWorkspace.DocDBListFn not set")
	}
	return m.DocDBListFn(ctx, actor, id, collection, filter, limit, offset)
}

func (m *MockWorkspace) DocDBQuery(ctx context.Context, actor domain.Actor, id, collection string, q artefactport.DocDBQuery) (any, error) {
	if m.DocDBQueryFn == nil {
		panic("MockWorkspace.DocDBQueryFn not set")
	}
	return m.DocDBQueryFn(ctx, actor, id, collection, q)
}

func (m *MockWorkspace) DocDBGet(ctx context.Context, actor domain.Actor, id, collection, docID string) (any, error) {
	if m.DocDBGetFn == nil {
		panic("MockWorkspace.DocDBGetFn not set")
	}
	return m.DocDBGetFn(ctx, actor, id, collection, docID)
}

func (m *MockWorkspace) DocDBPut(ctx context.Context, actor domain.Actor, id, collection, docID string, data json.RawMessage, expectedVersion *int) (any, error) {
	if m.DocDBPutFn == nil {
		panic("MockWorkspace.DocDBPutFn not set")
	}
	return m.DocDBPutFn(ctx, actor, id, collection, docID, data, expectedVersion)
}

func (m *MockWorkspace) DocDBDelete(ctx context.Context, actor domain.Actor, id, collection, docID string) error {
	if m.DocDBDeleteFn == nil {
		panic("MockWorkspace.DocDBDeleteFn not set")
	}
	return m.DocDBDeleteFn(ctx, actor, id, collection, docID)
}

func (m *MockWorkspace) CheckTemplateUpdate(ctx context.Context, actor domain.Actor, id string) (any, error) {
	if m.CheckTemplateUpdateFn == nil {
		panic("MockWorkspace.CheckTemplateUpdateFn not set")
	}
	return m.CheckTemplateUpdateFn(ctx, actor, id)
}

func (m *MockWorkspace) ApplyTemplateUpdate(ctx context.Context, actor domain.Actor, in artefactport.TemplateUpdateApply) (any, error) {
	if m.ApplyTemplateUpdateFn == nil {
		panic("MockWorkspace.ApplyTemplateUpdateFn not set")
	}
	return m.ApplyTemplateUpdateFn(ctx, actor, in)
}
