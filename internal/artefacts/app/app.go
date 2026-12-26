// Package app implements all artefacts use-case ports with strict RBAC & anti-IDOR checks.
package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/bundler"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/filestore"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/identityport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/versionpub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/webhookpub"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/artefactrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/commentrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/crdtrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/eventrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/examplerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/notifyrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/originrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/policyrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/quotarepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/sharerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/statsrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templateoriginrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/templaterepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/uploadgrantrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/viewrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/visitorfilerepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/templatecatalog"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
)

// Deps holds all collaborators for the artefacts App.
type Deps struct {
	Folders   folderrepo.FolderRepository
	Artefacts artefactrepo.ArtefactRepository
	Shares    sharerepo.ShareRepository
	Comments  commentrepo.CommentRepository
	CRDT      crdtrepo.CRDTRepository
	// Notifications, Webhooks and AppOrigin are nil/empty on the restricted frontend pod.
	Notifications    notifyrepo.NotificationRepository
	Stats            statsrepo.StatsRepository
	Webhooks         webhookpub.Sender
	WebhookAllowlist domain.WebhookAllowlist
	AppOrigin        string
	// UploadGrants is nil on the restricted frontend pod (no access to the table).
	UploadGrants uploadgrantrepo.UploadGrantRepository
	// Search is nil on the restricted frontend pod (no access to the index).
	Search searchrepo.SearchRepository
	// Events is nil on the restricted frontend pod; nil records nothing.
	Events eventrepo.EventRepository
	// Views counts render exchanges; the renderer role may only upsert into it.
	Views     viewrepo.ViewRepository
	Files     filestore.FileStore
	UoW       uow.UnitOfWork
	Publisher versionpub.Publisher
	// ChangePublisher announces dashboard artefact-list invalidations to the
	// authenticated SSE stream; nil disables them (restricted frontend pod/tests).
	ChangePublisher changepub.Publisher
	Identity        identityport.Identity
	DocDB           docdbport.DocDB
	FileLimits      domain.FileLimits
	// Bundler builds TSX/JSX/TS sources on publish; nil on the restricted frontend pod
	// (it never writes versions), where sources are stored unbuilt.
	Bundler bundler.Bundler
	// Templates and TemplateStore are nil on the restricted frontend pod.
	Templates     templatecatalog.Catalog
	TemplateStore templaterepo.TemplateRepository
	// Examples is nil on the restricted frontend pod (no access to the tables).
	Examples examplerepo.ExampleRepository
	// Origins is nil on the restricted frontend pod (no access to the tables).
	Origins originrepo.OriginRepository
	// TemplateOrigins is nil on the restricted frontend pod (no access to the table);
	// nil disables template upgrades and records no template origin.
	TemplateOrigins templateoriginrepo.TemplateOriginRepository
	// Policy is nil on the restricted frontend pod, which only reads the mode through
	// the artefact queries.
	Policy policyrepo.PolicyRepository
	// Quotas is nil on the restricted frontend pod (no access to the overrides).
	Quotas quotarepo.QuotaRepository
	// DefaultUserQuotaBytes is the storage quota of users without an override (0:
	// unlimited).
	DefaultUserQuotaBytes int64
	// TrashRetention is how long deleted artefacts stay restorable; 0 deletes immediately.
	TrashRetention time.Duration
	// VisitorFiles stores visitor uploads; nil turns every visitor file call into
	// domain.ErrUploadsDisabled or an empty result.
	VisitorFiles visitorfilerepo.VisitorFileRepository
	// VisitorFileMaxBytes caps one upload (domain.DefaultVisitorFileMaxBytes when 0).
	VisitorFileMaxBytes int64
	// DefaultDataQuotaBytes is the data quota (DocumentDB plus visitor files) of an
	// artefact without db_max_size_bytes: the DocumentDB default quota.
	DefaultDataQuotaBytes int64
	// HardDataQuotaBytes caps the data quota an owner may set (docdb.hard_max_size_bytes).
	HardDataQuotaBytes int64
	Now                func() time.Time
}

// App implements every artefacts use-case port.
type App struct {
	folders         folderrepo.FolderRepository
	artefacts       artefactrepo.ArtefactRepository
	shares          sharerepo.ShareRepository
	comments        commentrepo.CommentRepository
	crdt            crdtrepo.CRDTRepository
	notifications   notifyrepo.NotificationRepository
	webhooks        webhookpub.Sender
	webhookAllow    domain.WebhookAllowlist
	stats           statsrepo.StatsRepository
	appOrigin       string
	uploadGrants    uploadgrantrepo.UploadGrantRepository
	search          searchrepo.SearchRepository
	events          eventrepo.EventRepository
	views           viewrepo.ViewRepository
	files           filestore.FileStore
	uow             uow.UnitOfWork
	publisher       versionpub.Publisher
	changePublisher changepub.Publisher
	identity        identityport.Identity
	docdb           docdbport.DocDB
	fileLimits      domain.FileLimits
	bundler         bundler.Bundler
	templates       templatecatalog.Catalog
	templateStore   templaterepo.TemplateRepository
	examples        examplerepo.ExampleRepository
	origins         originrepo.OriginRepository
	templateOrigins templateoriginrepo.TemplateOriginRepository
	policy          policyrepo.PolicyRepository
	quotas          quotarepo.QuotaRepository
	defaultQuota    int64
	trashRetention  time.Duration
	visitorFiles    visitorfilerepo.VisitorFileRepository
	visitorMaxBytes int64
	dataQuota       int64
	hardDataQuota   int64
	builds          *userBuilds
	exampleRuns     *userBuilds
	now             func() time.Time
}

func New(d Deps) *App {
	now := d.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &App{
		folders:         d.Folders,
		artefacts:       d.Artefacts,
		shares:          d.Shares,
		comments:        d.Comments,
		crdt:            d.CRDT,
		notifications:   d.Notifications,
		webhooks:        d.Webhooks,
		webhookAllow:    d.WebhookAllowlist,
		stats:           d.Stats,
		appOrigin:       d.AppOrigin,
		uploadGrants:    d.UploadGrants,
		search:          d.Search,
		events:          d.Events,
		views:           d.Views,
		files:           d.Files,
		uow:             d.UoW,
		publisher:       d.Publisher,
		changePublisher: d.ChangePublisher,
		identity:        d.Identity,
		docdb:           d.DocDB,
		fileLimits:      d.FileLimits,
		bundler:         d.Bundler,
		templates:       d.Templates,
		templateStore:   d.TemplateStore,
		examples:        d.Examples,
		origins:         d.Origins,
		templateOrigins: d.TemplateOrigins,
		policy:          d.Policy,
		quotas:          d.Quotas,
		defaultQuota:    d.DefaultUserQuotaBytes,
		trashRetention:  d.TrashRetention,
		visitorFiles:    d.VisitorFiles,
		visitorMaxBytes: d.VisitorFileMaxBytes,
		dataQuota:       d.DefaultDataQuotaBytes,
		hardDataQuota:   d.HardDataQuotaBytes,
		builds:          &userBuilds{running: map[domain.UserID]struct{}{}},
		exampleRuns:     &userBuilds{running: map[domain.UserID]struct{}{}},
		now:             now,
	}
}

func requireActor(actor *domain.Actor) error {
	if actor == nil || actor.UserID == "" {
		return domain.ErrActorRequired
	}
	return nil
}

func (a *App) authorizeArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, required domain.Role) (*domain.Artefact, domain.Role, error) {
	if err := requireActor(actor); err != nil {
		return nil, domain.RoleNone, err
	}
	art, err := a.artefacts.FindByID(ctx, id)
	if err != nil {
		return nil, domain.RoleNone, err
	}
	shares, err := a.shares.ListByArtefact(ctx, id)
	if err != nil {
		return nil, domain.RoleNone, err
	}
	role, err := domain.AuthorizeAt(actor, art, shares, required, a.now())
	if err != nil {
		return nil, domain.RoleNone, err
	}
	return art, role, nil
}

func (a *App) authorizeRender(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (*domain.Artefact, domain.Role, domain.Role, error) {
	if err := requireActor(actor); err != nil {
		return nil, domain.RoleNone, domain.RoleNone, err
	}
	art, err := a.artefacts.FindByID(ctx, id)
	if err != nil {
		return nil, domain.RoleNone, domain.RoleNone, err
	}
	shares, err := a.shares.ListByArtefact(ctx, id)
	if err != nil {
		return nil, domain.RoleNone, domain.RoleNone, err
	}
	role, err := domain.AuthorizeAt(actor, art, shares, domain.RoleRead, a.now())
	if err != nil {
		return nil, domain.RoleNone, domain.RoleNone, err
	}
	return art, role, domain.OwnRole(actor, art, shares), nil
}

func (a *App) publishVersion(ctx context.Context, artID domain.ArtefactID, versionNum int) {
	if a.publisher == nil {
		return
	}
	if err := a.publisher.PublishVersion(ctx, versionpub.VersionEvent{
		ArtefactID: artID,
		VersionNum: versionNum,
	}); err != nil {
		logger.FromContext(ctx).Warn("artefacts: publish version event failed", slog.Any("error", err), slog.String("artefact_id", string(artID)))
	}
}
