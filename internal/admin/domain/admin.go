// Package domain holds the administration bounded context: the admin actor, the audit
// trail of admin writes, the instance-level aggregates admins may see, the public link
// policy and the per-user storage quotas. Nothing here grants access to artefact
// content, DocumentDBs, comments or shares; the only per-user data admins see is a
// user's email, display name and storage usage.
package domain

import (
	"time"

	"github.com/google/uuid"
)

// Actor is an authenticated administrator. Admin must come from the auth middleware
// (cookie session of a member of auth.admin_groups); use cases refuse anyone else.
// Email and Groups only feed the regular access checks of the other contexts (for
// example promoting an artefact to a template), never an admin bypass.
type Actor struct {
	UserID      string
	Email       string
	DisplayName string
	Groups      []string
	Admin       bool
}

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
	ErrNotFound     = NewError("NOT_FOUND", "resource not found")
	ErrValidation   = NewError("VALIDATION_FAILED", "validation failed")
	ErrConflict     = NewError("CONFLICT", "conflicting state")
	ErrForbidden    = NewError("FORBIDDEN", "operation not permitted")
	ErrUnauthorized = NewError("UNAUTHORIZED", "authentication required")
)

var ErrAdminRequired = Wrap(ErrForbidden, "ADMIN_REQUIRED", "administrator group membership required")

// RequireAdmin returns ErrUnauthorized without an actor and ErrAdminRequired for
// non-admins.
func RequireAdmin(a *Actor) error {
	switch {
	case a == nil || a.UserID == "":
		return ErrUnauthorized
	case !a.Admin:
		return ErrAdminRequired
	}
	return nil
}

// AuditAction names an admin write recorded in the audit trail.
type AuditAction string

const (
	ActionTemplateCreate  AuditAction = "template.create"
	ActionTemplateEnable  AuditAction = "template.enable"
	ActionTemplateDisable AuditAction = "template.disable"
	ActionTemplateDelete  AuditAction = "template.delete"
	// ActionTemplateReplaceFiles records new files for an existing administrator
	// template (never the artefact they were copied from).
	ActionTemplateReplaceFiles AuditAction = "template.replace_files"
	// ActionPublicAccessPolicySet records a change of the public link mode or groups.
	ActionPublicAccessPolicySet AuditAction = "public_access.policy.set"
	ActionUserQuotaSet          AuditAction = "user_quota.set"
	ActionUserQuotaDelete       AuditAction = "user_quota.delete"
)

// AuditEntry records who did what, on which target, when. Details holds small
// descriptive values only (never secrets or artefact content).
type AuditEntry struct {
	ID        string
	ActorID   string
	ActorName string
	Action    AuditAction
	Target    string
	Details   map[string]string
	CreatedAt time.Time
}

// NewAuditEntry stamps a new entry with a time-sortable id.
func NewAuditEntry(actor *Actor, action AuditAction, target string, details map[string]string, now time.Time) AuditEntry {
	id, err := uuid.NewV7()
	if err != nil {
		id = uuid.New()
	}
	return AuditEntry{
		ID:        id.String(),
		ActorID:   actor.UserID,
		ActorName: actor.DisplayName,
		Action:    action,
		Target:    target,
		Details:   details,
		CreatedAt: now,
	}
}
