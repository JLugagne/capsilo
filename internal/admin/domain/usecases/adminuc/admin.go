// Package adminuc declares the administration use cases. Every method returns
// domain.ErrAdminRequired unless the actor is an admin.
package adminuc

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
)

type InstanceQueries interface {
	// Stats aggregates the whole instance; it never returns artefact ids or titles.
	Stats(ctx context.Context, actor *domain.Actor) (domain.Stats, error)
	// Settings lists the non-secret effective configuration and the server version.
	Settings(ctx context.Context, actor *domain.Actor) ([]domain.Setting, string, error)
}

type AuditQueries interface {
	// ListAudit pages the audit trail newest first; before is the created_at of the
	// last entry of the previous page.
	ListAudit(ctx context.Context, actor *domain.Actor, before *time.Time, limit int) ([]domain.AuditEntry, error)
}

// TemplateCommands manage the template catalogue; every successful write is recorded
// in the audit trail. Promoting an artefact goes through the regular artefact access
// checks of the actor: being an admin grants nothing on content.
type TemplateCommands interface {
	ListTemplates(ctx context.Context, actor *domain.Actor) ([]domain.Template, error)
	CreateTemplateFromArchive(ctx context.Context, actor *domain.Actor, in domain.TemplateInput, archive []byte) (domain.Template, error)
	CreateTemplateFromArtefact(ctx context.Context, actor *domain.Actor, artefactID string, in domain.TemplateInput) (domain.Template, error)
	// ReplaceTemplateFilesFromArchive and ReplaceTemplateFilesFromArtefact swap the files
	// of an administrator template, keeping its key, so that artefacts created from it
	// are offered the change; built-in and user templates are refused.
	ReplaceTemplateFilesFromArchive(ctx context.Context, actor *domain.Actor, key string, archive []byte) (domain.Template, error)
	ReplaceTemplateFilesFromArtefact(ctx context.Context, actor *domain.Actor, key, artefactID string) (domain.Template, error)
	SetTemplateEnabled(ctx context.Context, actor *domain.Actor, key string, enabled bool) error
	// DeleteTemplate removes a custom template; built-ins can only be disabled.
	DeleteTemplate(ctx context.Context, actor *domain.Actor, key string) error
}

// ControlCommands manage the public link policy and per-user storage quotas; every
// successful write is recorded in the audit trail. Administrators see a user's email,
// display name and storage usage only (an explicit exception to the aggregates-only
// rule), never artefact ids, titles or content.
type ControlCommands interface {
	GetPublicAccessPolicy(ctx context.Context, actor *domain.Actor) (domain.PublicAccessPolicy, error)
	// SetPublicAccessPolicy applies at once on every pod: lowering the mode cuts
	// existing public links immediately, without rewriting what owners configured.
	SetPublicAccessPolicy(ctx context.Context, actor *domain.Actor, in domain.PublicAccessPolicy) (domain.PublicAccessPolicy, error)
	// PublicAccessImpact counts the live public links mode would cut or cap, computed
	// on the levels owners configured; counts only, never which artefacts.
	PublicAccessImpact(ctx context.Context, actor *domain.Actor, mode string) (domain.PublicAccessImpact, error)
	// ListUserQuotas pages users by email; cursor is the previous page's NextCursor.
	ListUserQuotas(ctx context.Context, actor *domain.Actor, query, cursor string, limit int) (domain.UserQuotaPage, error)
	// SetUserQuota sets a per-user limit (0: unlimited); domain.ErrUserNotFound,
	// domain.ErrInvalidQuota.
	SetUserQuota(ctx context.Context, actor *domain.Actor, userID string, maxBytes int64) (domain.UserQuota, error)
	// DeleteUserQuota puts the user back on the default quota; domain.ErrUserNotFound.
	DeleteUserQuota(ctx context.Context, actor *domain.Actor, userID string) (domain.UserQuota, error)
}
