// Package domain holds the artefacts bounded context's entities, value objects,
// RBAC anti-IDOR policy, errors, and port definitions.
package domain

type Error struct {
	Code    string
	Message string
	parent  error
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }
func (e *Error) Unwrap() error { return e.parent }

func NewError(code, message string) *Error { return &Error{Code: code, Message: message} }
func Wrap(category *Error, code, message string) *Error {
	return &Error{Code: code, Message: message, parent: category}
}

var (
	ErrNotFound      = NewError("NOT_FOUND", "resource not found")
	ErrValidation    = NewError("VALIDATION_FAILED", "validation failed")
	ErrConflict      = NewError("CONFLICT", "conflicting state")
	ErrForbidden     = NewError("FORBIDDEN", "operation not permitted")
	ErrUnauthorized  = NewError("UNAUTHORIZED", "authentication required")
	ErrQuotaExceeded = NewError("QUOTA_EXCEEDED", "storage quota exceeded")
)

var (
	ErrActorRequired          = Wrap(ErrUnauthorized, "ACTOR_REQUIRED", "authenticated actor required")
	ErrInvalidID              = Wrap(ErrValidation, "INVALID_ID", "invalid identifier")
	ErrInvalidTitle           = Wrap(ErrValidation, "INVALID_TITLE", "title must be between 1 and 200 characters")
	ErrInvalidFolder          = Wrap(ErrValidation, "INVALID_FOLDER", "folder name must be between 1 and 120 characters")
	ErrFolderCycle            = Wrap(ErrValidation, "FOLDER_CYCLE", "cannot move folder into itself or a descendant")
	ErrInvalidFolderContents  = Wrap(ErrValidation, "INVALID_FOLDER_CONTENTS", "contents must be empty or \"delete\"")
	ErrInvalidFilePath        = Wrap(ErrValidation, "INVALID_FILE_PATH", "invalid or reserved file path")
	ErrUnsupportedMIME        = Wrap(ErrValidation, "UNSUPPORTED_MIME", "file MIME type is not allowed")
	ErrFileTooLarge           = Wrap(ErrValidation, "FILE_TOO_LARGE", "file exceeds maximum allowed size")
	ErrVersionTooLarge        = Wrap(ErrValidation, "VERSION_TOO_LARGE", "total version size exceeds maximum allowed size")
	ErrEmptyFiles             = Wrap(ErrValidation, "EMPTY_FILES", "at least one file is required")
	ErrInvalidRole            = Wrap(ErrValidation, "INVALID_ROLE", "role must be read, contribute, editor, or owner")
	ErrInvalidAccessLevel     = Wrap(ErrValidation, "INVALID_ACCESS_LEVEL", "public and organization access must be none, read, or contribute")
	ErrInvalidKind            = Wrap(ErrValidation, "INVALID_KIND", "artefact kind must be code, document, or presentation")
	ErrInvalidComment         = Wrap(ErrValidation, "INVALID_COMMENT", "comment body must be between 1 and 4000 characters")
	ErrNotChangeRequest       = Wrap(ErrValidation, "NOT_A_CHANGE_REQUEST", "this comment is not a change request")
	ErrInvalidAssignee        = Wrap(ErrValidation, "INVALID_ASSIGNEE", "the assignee must be any_agent or a user who can edit this artefact")
	ErrInvalidResolvedVersion = Wrap(ErrValidation, "INVALID_RESOLVED_VERSION", "resolved_version must be an existing version number of the artefact")
	ErrRequestReasonRequired  = Wrap(ErrValidation, "REQUEST_REASON_REQUIRED", "declining a change request requires a reason of at most 500 characters")
	ErrUseRequestStatus       = Wrap(ErrValidation, "USE_REQUEST_STATUS", "change requests are closed with complete or decline, not with a plain resolve")
	ErrRequestStateConflict   = Wrap(ErrConflict, "REQUEST_STATE_CONFLICT", "the change request is not in a state that allows this action")
	ErrInvalidPrincipal       = Wrap(ErrValidation, "INVALID_PRINCIPAL", "principal type must be user or group with a non-empty identifier")
	ErrInvalidQuota           = Wrap(ErrValidation, "INVALID_QUOTA", "invalid document database quota")
	ErrArtefactNotFound       = Wrap(ErrNotFound, "ARTEFACT_NOT_FOUND", "artefact not found")
	ErrInvalidCRDTDoc         = Wrap(ErrValidation, "INVALID_CRDT_DOC", "shared document names are 1 to 100 letters, digits, '_' or '-'")
	ErrCRDTTooLarge           = Wrap(ErrValidation, "CRDT_TOO_LARGE", "shared document update or snapshot exceeds the size limit")
	ErrCRDTTooManyDocs        = Wrap(ErrQuotaExceeded, "CRDT_TOO_MANY_DOCS", "this artefact already has the maximum number of shared documents")
	ErrCRDTQuotaExceeded      = Wrap(ErrQuotaExceeded, "CRDT_QUOTA_EXCEEDED", "shared documents of this artefact exceed their storage quota")
	ErrCRDTCompaction         = Wrap(ErrConflict, "CRDT_COMPACTION_REQUIRED", "the shared document log is full: upload a snapshot first")
	ErrCRDTStaleSnapshot      = Wrap(ErrConflict, "CRDT_SNAPSHOT_STALE", "the snapshot does not cover newer updates than the current one")
	ErrCRDTUpdateNotFound     = Wrap(ErrNotFound, "CRDT_UPDATE_NOT_FOUND", "shared document update not found")
	ErrFolderNotFound         = Wrap(ErrNotFound, "FOLDER_NOT_FOUND", "folder not found")
	ErrVersionNotFound        = Wrap(ErrNotFound, "VERSION_NOT_FOUND", "version not found")
	ErrFileNotFound           = Wrap(ErrNotFound, "FILE_NOT_FOUND", "file not found")
	ErrShareNotFound          = Wrap(ErrNotFound, "SHARE_NOT_FOUND", "share not found")
	ErrCommentNotFound        = Wrap(ErrNotFound, "COMMENT_NOT_FOUND", "comment not found")
	ErrTemplateNotFound       = Wrap(ErrNotFound, "TEMPLATE_NOT_FOUND", "template not found")
	ErrInvalidTemplateKey     = Wrap(ErrValidation, "INVALID_TEMPLATE_KEY", "template keys are 1 to 64 lowercase letters, digits or '-', not starting with '-'")
	ErrInvalidTemplate        = Wrap(ErrValidation, "INVALID_TEMPLATE", "template label must be 1 to 80 characters, description at most 300, badge and placeholder at most 120")
	ErrTemplateEntryMissing   = Wrap(ErrValidation, "TEMPLATE_ENTRY_MISSING", "the template entry file is not part of its files")
	ErrTemplateExists         = Wrap(ErrConflict, "TEMPLATE_EXISTS", "a template with this key already exists")
	ErrInvalidArchive         = Wrap(ErrValidation, "INVALID_ARCHIVE", "not a valid zip archive with at least one file")
	ErrTooManyFiles           = Wrap(ErrValidation, "TOO_MANY_FILES", "too many files in the bundle")
	ErrBuiltinTemplate        = Wrap(ErrConflict, "BUILTIN_TEMPLATE", "built-in templates cannot be deleted: disable them instead")
	ErrReservedTemplateKey    = Wrap(ErrValidation, "RESERVED_TEMPLATE_KEY", "template keys starting with u- are reserved for templates published by users")
	ErrUserTemplate           = Wrap(ErrConflict, "USER_TEMPLATE", "templates published by users can only be disabled: their owner unpublishes them")
	ErrInvalidTemplateScope   = Wrap(ErrValidation, "INVALID_TEMPLATE_SCOPE", "publish to the organisation (scope org) or to one group (scope group with group_name)")
	ErrTemplateGroupNotMember = Wrap(ErrForbidden, "GROUP_NOT_MEMBER", "you can only publish templates to groups you belong to")
	ErrTooManyTemplates       = Wrap(ErrConflict, "TOO_MANY_TEMPLATES", "you already published the maximum number of templates: unpublish one first")
	ErrDocDBNotEnabled        = Wrap(ErrNotFound, "DOCDB_NOT_ENABLED", "document database is not enabled for this artefact")
	ErrDocumentNotFound       = Wrap(ErrNotFound, "DOCUMENT_NOT_FOUND", "document not found")
	ErrVersionConflict        = Wrap(ErrConflict, "VERSION_CONFLICT", "concurrent modification detected")
	ErrDocDBPolicyDenied      = Wrap(ErrForbidden, "DOCDB_POLICY_DENIED", "the collection access rule does not allow this operation")
	ErrUserNotFound           = Wrap(ErrNotFound, "USER_NOT_FOUND", "target user not found")
	ErrGroupNotMember         = Wrap(ErrForbidden, "GROUP_NOT_MEMBER", "you can only share with groups you belong to")
	ErrInvalidPublishMode     = Wrap(ErrValidation, "INVALID_PUBLISH_MODE", "mode must be patch or replace")
	ErrStaleVersion           = Wrap(ErrConflict, "STALE_VERSION", "the artefact has a newer version than expected_version: read it again, then retry")
	ErrDocDBRequired          = Wrap(ErrForbidden, "DOCDB_REQUIRED", "this template needs the DocumentDB, which only the artefact owner can enable")
)
