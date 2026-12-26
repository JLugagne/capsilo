// Package app implements the administration use cases on top of the audit trail and
// the bridges to the other bounded contexts.
package app

import (
	"context"
	"slices"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/controlport"
	"github.com/JLugagne/capsilo/internal/admin/domain/repositories/auditrepo"
	"github.com/JLugagne/capsilo/internal/admin/domain/statsport"
	"github.com/JLugagne/capsilo/internal/admin/domain/templateport"
)

const maxAuditPage = 200

type Deps struct {
	Audit     auditrepo.AuditRepository
	Users     statsport.Users
	Artefacts statsport.Artefacts
	DocDBs    statsport.DocDBs
	Templates templateport.Templates
	Policy    controlport.Policy
	Quotas    controlport.Quotas
	Directory controlport.Directory
	Settings  []domain.Setting
	Version   string
	Now       func() time.Time
}

type App struct {
	audit     auditrepo.AuditRepository
	users     statsport.Users
	artefacts statsport.Artefacts
	docdbs    statsport.DocDBs
	templates templateport.Templates
	policy    controlport.Policy
	quotas    controlport.Quotas
	directory controlport.Directory
	settings  []domain.Setting
	version   string
	now       func() time.Time
}

func New(d Deps) *App {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	return &App{
		audit:     d.Audit,
		users:     d.Users,
		artefacts: d.Artefacts,
		docdbs:    d.DocDBs,
		templates: d.Templates,
		policy:    d.Policy,
		quotas:    d.Quotas,
		directory: d.Directory,
		settings:  slices.Clone(d.Settings),
		version:   d.Version,
		now:       now,
	}
}

func (a *App) ListAudit(ctx context.Context, actor *domain.Actor, before *time.Time, limit int) ([]domain.AuditEntry, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > maxAuditPage {
		limit = maxAuditPage
	}
	return a.audit.List(ctx, before, limit)
}

func (a *App) record(ctx context.Context, actor *domain.Actor, action domain.AuditAction, target string, details map[string]string) error {
	return a.audit.Record(ctx, domain.NewAuditEntry(actor, action, target, details, a.now().UTC()))
}
