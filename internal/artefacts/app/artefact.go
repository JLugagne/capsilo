package app

import (
	"bytes"
	"context"
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/docdbport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

func (a *App) CreateArtefact(ctx context.Context, actor *domain.Actor, in artefactuc.CreateArtefactInput) (*artefactuc.ArtefactDetail, error) {
	detail, err := a.createArtefact(ctx, actor, in, createOpts{})
	if err != nil {
		return nil, err
	}
	a.recordEvent(ctx, detail.Artefact.ID(), actor, domain.EventVersionPublish, versionDetails(detail, map[string]string{"source": "create"}))
	return detail, nil
}

func versionDetails(detail *artefactuc.ArtefactDetail, extra map[string]string) map[string]string {
	out := map[string]string{"version": strconv.Itoa(detail.Version.VersionNum())}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

type createHook func(ctx context.Context, r uow.Repositories, art *domain.Artefact) error

type createOpts struct {
	forkedFrom      *domain.ArtefactID
	pages           []domain.Page
	inTx            createHook
	templateOrigins []domain.TemplateOrigin
}

func normalizeOrigin(o domain.Origin) (domain.Origin, error) {
	src := o.Source
	if src == "" {
		src = domain.OriginWeb
	}
	return domain.NormalizeOrigin(o, src)
}

func (a *App) createArtefact(ctx context.Context, actor *domain.Actor, in artefactuc.CreateArtefactInput, opts createOpts) (*artefactuc.ArtefactDetail, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	if in.FolderID != nil {
		if _, err := a.folders.FindByIDForOwner(ctx, *in.FolderID, actor.UserID); err != nil {
			return nil, err
		}
	}
	kind, err := domain.ParseArtefactKind(string(in.Kind))
	if err != nil {
		return nil, err
	}
	origin, err := normalizeOrigin(in.Origin)
	if err != nil {
		return nil, err
	}
	var rawFiles []domain.ArtefactFile
	if len(in.Files) > 0 {
		rawFiles = domain.EnsureKindRenderedFiles(kind, in.Title, in.Files)
	}
	pages := opts.pages
	dbEnabled := in.DBEnabled
	if len(in.Pages) > 0 {
		if len(rawFiles) > 0 {
			root := domain.Page{Slug: domain.DefaultPageSlug, Title: in.Title, Kind: kind, EntryFile: in.EntryFile}
			if root.EntryFile == "" {
				root.EntryFile = "index.html"
			}
			pages = append(pages, root)
		}
		for _, pin := range in.Pages {
			page, pageFiles, needsDB, tplOrigin, err := a.buildPage(ctx, actor, pages, pin)
			if err != nil {
				return nil, err
			}
			if tplOrigin != nil {
				opts.templateOrigins = append(opts.templateOrigins, *tplOrigin)
			}
			pages = append(pages, page)
			rawFiles = append(rawFiles, pageFiles...)
			dbEnabled = dbEnabled || needsDB
		}
		rawFiles = domain.EnsurePagesRenderedFiles(pages, rawFiles, func(string) bool { return false })
	}
	files, err := a.validateAndBuild(ctx, actor, rawFiles)
	if err != nil {
		return nil, err
	}
	if len(pages) > 0 {
		if err := domain.ValidatePages(pages, files); err != nil {
			return nil, err
		}
	}

	now := a.now()
	art, err := domain.NewArtefact(actor.UserID, in.FolderID, in.Title, in.Description, in.EntryFile, false, 0, now)
	if err != nil {
		return nil, err
	}
	if err := art.SetKind(kind); err != nil {
		return nil, err
	}
	if opts.forkedFrom != nil {
		art.MarkForkedFrom(*opts.forkedFrom)
	}
	msg := in.Message
	if msg == "" {
		msg = "Initial version"
	}
	ver := domain.NewArtefactVersion(art.ID(), 1, msg, actor.UserID, files, now).WithPages(pages).WithOrigin(&origin)
	provisionMaxBytes := in.DBMaxSizeBytes
	if dbEnabled && a.docdb != nil {
		if err := a.requireStorageHeadroom(ctx, actor.UserID); err != nil {
			return nil, err
		}
		if provisionMaxBytes != nil {
			if err := domain.ValidateDataQuota(*provisionMaxBytes, a.hardDataQuota); err != nil {
				return nil, err
			}
		}
		if a.quotas != nil {
			limit, qErr := a.quotaLimit(ctx, actor.UserID)
			if qErr != nil {
				return nil, qErr
			}
			if limit > 0 {
				if provisionMaxBytes != nil {
					if *provisionMaxBytes > limit {
						return nil, domain.ErrStorageQuotaExceeded
					}
				} else if a.defaultDataQuota() > limit {
					if limit < domain.MinDataQuotaBytes {
						return nil, domain.ErrStorageQuotaExceeded
					}
					clamped := limit
					provisionMaxBytes = &clamped
				}
			}
		}
	}
	quota, err := a.quotaGuardFor(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}

	if err := a.uow.Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		if err := quota.begin(ctx, r); err != nil {
			return err
		}
		if err := r.Artefacts().Create(ctx, art); err != nil {
			return err
		}
		if err := r.Artefacts().CreateVersion(ctx, ver); err != nil {
			return err
		}
		if err := r.Files().PutVersionFiles(ctx, ver.ID(), files); err != nil {
			return err
		}
		if err := quota.verify(ctx, r); err != nil {
			return err
		}
		if err := r.Search().Index(ctx, art.ID(), domain.SearchableText(files, art.EntryFile())); err != nil {
			return err
		}
		if err := r.Origins().SetArtefactOrigin(ctx, art.ID(), origin, now); err != nil {
			return err
		}
		if err := r.Origins().SetVersionOrigin(ctx, art.ID(), ver.ID(), origin); err != nil {
			return err
		}
		if err := a.recordTemplateOrigins(ctx, r, art.ID(), opts); err != nil {
			return err
		}
		if opts.inTx == nil {
			return nil
		}
		return opts.inTx(ctx, r, art)
	}); err != nil {
		return nil, err
	}

	if dbEnabled && a.docdb != nil {
		maxBytes, err := a.docdb.Provision(ctx, art.ID(), provisionMaxBytes)
		if err != nil {
			_ = a.purgeArtefactRows(ctx, art.ID())
			return nil, err
		}
		art.EnableDB(maxBytes, a.now())
		if err := a.artefacts.Update(ctx, art); err != nil {
			return nil, err
		}
	}

	a.notifyArtefactChange(ctx, art, "artefact.created", nil, nil)
	return &artefactuc.ArtefactDetail{
		Artefact: art,
		Role:     domain.RoleOwner,
		Version:  ver,
		Files:    files,
		Pages:    domain.ResolvePages(art, pages),
		Origin:   &origin,
		Warnings: append(domain.LintFiles(files), a.applyManifest(ctx, art, domain.RoleOwner, files, pages)...),
	}, nil
}

func (a *App) validateAndBuild(ctx context.Context, actor *domain.Actor, raw []domain.ArtefactFile) ([]domain.ArtefactFile, error) {
	files, err := domain.ValidateFiles(raw, a.fileLimits)
	if err != nil || a.bundler == nil {
		return files, err
	}
	sources, entries, err := domain.PrepareBuild(files)
	if err != nil {
		return nil, err
	}
	if len(entries) > 0 {
		if err := requireActor(actor); err != nil {
			return nil, err
		}
		if !a.builds.acquire(actor.UserID) {
			return nil, domain.ErrBuildInProgress
		}
		defer a.builds.release(actor.UserID)
		derived, err := a.bundler.Build(ctx, sources, entries, a.fileLimits.VersionBytes())
		if err != nil {
			return nil, err
		}
		sources = append(sources, derived...)
	}
	return domain.ValidateFiles(sources, a.fileLimits)
}

func isManifestPath(p string) bool {
	if p == domain.ManifestPath {
		return true
	}
	if strings.HasPrefix(p, "pages/") && strings.HasSuffix(p, "/"+domain.ManifestPath) {
		slug := strings.TrimSuffix(strings.TrimPrefix(p, "pages/"), "/"+domain.ManifestPath)
		return slug != "" && !strings.Contains(slug, "/")
	}
	return false
}

func manifestWarning(code, message string) domain.FileWarning {
	return domain.FileWarning{Path: domain.ManifestPath, Code: code, Message: message}
}

func (a *App) applyManifest(ctx context.Context, art *domain.Artefact, role domain.Role, files []domain.ArtefactFile, pages []domain.Page) []domain.FileWarning {
	return append(a.applyManifestDocDB(ctx, art, role, files, pages), a.applyManifestFiles(ctx, art, role, files, pages)...)
}

func (a *App) applyManifestFiles(ctx context.Context, art *domain.Artefact, role domain.Role, files []domain.ArtefactFile, pages []domain.Page) []domain.FileWarning {
	buckets, found, err := domain.MergePageFileRules(pages, files)
	if err != nil || !found {
		return nil
	}
	if role != domain.RoleOwner {
		return []domain.FileWarning{manifestWarning("MANIFEST_IGNORED", "only the artefact owner can apply artefact.json settings; the current visitor file rules are unchanged")}
	}
	rules := domain.FileRules{Buckets: buckets}
	if err := art.SetFileRules(rules, a.now()); err != nil {
		return []domain.FileWarning{manifestWarning("MANIFEST_INVALID", "visitor file rules were not applied: "+err.Error())}
	}
	if err := a.artefacts.SetFileRules(ctx, art.ID(), rules); err != nil {
		return []domain.FileWarning{manifestWarning("MANIFEST_INVALID", "visitor file rules were not applied: "+err.Error())}
	}
	return nil
}

func (a *App) applyManifestDocDB(ctx context.Context, art *domain.Artefact, role domain.Role, files []domain.ArtefactFile, pages []domain.Page) []domain.FileWarning {
	rules, found, err := domain.MergePageRules(pages, files)
	if err != nil {
		return []domain.FileWarning{manifestWarning("MANIFEST_INVALID", err.Error())}
	}
	if !found {
		return nil
	}
	if role != domain.RoleOwner {
		return []domain.FileWarning{manifestWarning("MANIFEST_IGNORED", "only the artefact owner can apply artefact.json settings; the current DocumentDB rules are unchanged")}
	}
	if !art.DBEnabled() || a.docdb == nil {
		return []domain.FileWarning{manifestWarning("MANIFEST_DOCDB_DISABLED", "artefact.json declares DocumentDB rules but the DocumentDB is not enabled for this artefact")}
	}
	if _, err := a.docdb.SetRules(ctx, art.ID(), docdbport.Rules{Default: rules.Default, Collections: rules.Collections}); err != nil {
		return []domain.FileWarning{manifestWarning("MANIFEST_INVALID", "DocumentDB rules were not applied: "+err.Error())}
	}
	return nil
}

func (a *App) UpdateArtefactMetadata(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.UpdateMetadataInput) (*domain.Artefact, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleOwner)
	if err != nil {
		return nil, err
	}
	var project *string
	if in.Project != nil {
		p, err := domain.NormalizeProject(*in.Project)
		if err != nil {
			return nil, err
		}
		project = &p
	}
	folderID := art.FolderID()
	if in.MoveFolder {
		// Only the artefact owner can place it into one of their own folders (anti-IDOR).
		if in.FolderID != nil {
			if _, err := a.folders.FindByIDForOwner(ctx, *in.FolderID, actor.UserID); err != nil {
				return nil, err
			}
		}
		folderID = in.FolderID
	}
	now := a.now()
	oldTitle, oldDescription := art.Title(), art.Description()
	title := in.Title
	if title == "" {
		title = art.Title()
	}
	description := art.Description()
	if in.Description != nil {
		description = *in.Description
	}
	if err := art.UpdateMetadata(title, description, folderID, in.EntryFile, now); err != nil {
		return nil, err
	}
	var quotaChanged *int64
	if in.DBMaxSizeBytes != nil && *in.DBMaxSizeBytes > 0 && *in.DBMaxSizeBytes != art.DBMaxSizeBytes() {
		if err := a.prepareDataQuota(ctx, art, *in.DBMaxSizeBytes); err != nil {
			return nil, err
		}
		q := *in.DBMaxSizeBytes
		quotaChanged = &q
	}
	if in.AllowRemix != nil {
		art.SetAllowRemix(*in.AllowRemix, now)
	}
	if err := a.uow.Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		if err := r.Artefacts().Update(ctx, art); err != nil {
			return err
		}
		if project != nil {
			if err := r.Origins().SetProject(ctx, art.ID(), *project, now); err != nil {
				return err
			}
		}
		if art.Title() == oldTitle && art.Description() == oldDescription {
			return nil
		}
		return r.Search().RefreshMetadata(ctx, art.ID())
	}); err != nil {
		return nil, err
	}
	if quotaChanged != nil && art.DBEnabled() && a.docdb != nil {
		if _, err := a.docdb.UpdateQuota(ctx, art.ID(), *quotaChanged); err != nil {
			return nil, err
		}
	}
	a.notifyArtefactChange(ctx, art, "artefact.updated", nil, nil)
	return art, nil
}

func (a *App) recordTemplateOrigins(ctx context.Context, r uow.Repositories, id domain.ArtefactID, opts createOpts) error {
	if a.templateOrigins == nil {
		return nil
	}
	if opts.forkedFrom != nil {
		return r.TemplateOrigins().Copy(ctx, *opts.forkedFrom, id, a.now())
	}
	for _, o := range opts.templateOrigins {
		o.ArtefactID = id
		if err := r.TemplateOrigins().Put(ctx, o); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) PublishVersion(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.UpdateFilesInput) (*artefactuc.ArtefactDetail, error) {
	detail, err := a.publish(ctx, actor, id, in, nil)
	if err != nil {
		return nil, err
	}
	a.recordEvent(ctx, id, actor, domain.EventVersionPublish, versionDetails(detail, nil))
	return detail, nil
}

type publishHook func(ctx context.Context, r uow.Repositories, art *domain.Artefact, ver *domain.ArtefactVersion) error

// publish publishes a new version. pages replaces the page manifest; nil keeps the
// current one.
type publishOpts struct {
	allowEditorManifest bool
	beforeUpdate        func(art *domain.Artefact) error
}

func (a *App) publish(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.UpdateFilesInput, pages *[]domain.Page) (*artefactuc.ArtefactDetail, error) {
	return a.publishWith(ctx, actor, id, in, pages, nil, publishOpts{})
}

func (a *App) publishWith(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.UpdateFilesInput, pages *[]domain.Page, inTx publishHook, opts publishOpts) (*artefactuc.ArtefactDetail, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	if in.ExpectedVersion > 0 && in.ExpectedVersion != art.CurrentVersion() {
		return nil, domain.ErrStaleVersion
	}
	origin, err := normalizeOrigin(in.Origin)
	if err != nil {
		return nil, err
	}

	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = "replace"
	}
	if mode != "replace" && mode != "patch" {
		return nil, domain.ErrInvalidPublishMode
	}

	curVer, err := a.artefacts.FindVersion(ctx, art.ID(), art.CurrentVersion())
	if err != nil {
		return nil, err
	}
	newPages := curVer.Pages()
	if pages != nil {
		newPages = *pages
	}

	var (
		candidateFiles        []domain.ArtefactFile
		editorManifestIgnored bool
		ownerTouchedManifest  bool
	)
	allowEditorManifest := opts.allowEditorManifest
	if mode == "patch" {
		existing, err := a.files.ListVersionFiles(ctx, curVer.ID())
		if err != nil {
			return nil, err
		}
		byPath := make(map[string]domain.ArtefactFile, len(existing))
		for _, f := range existing {
			byPath[f.Path] = f
		}
		for _, del := range in.DeletePaths {
			if norm, err := domain.NormalizeFilePath(del); err == nil {
				if isManifestPath(norm) {
					if role != domain.RoleOwner && !allowEditorManifest {
						if _, exists := byPath[norm]; exists {
							editorManifestIgnored = true
						}
						continue
					}
					ownerTouchedManifest = true
				}
				delete(byPath, norm)
			}
		}
		for _, f := range in.Files {
			norm, err := domain.NormalizeFilePath(f.Path)
			if err != nil {
				return nil, err
			}
			f.Path = norm
			if isManifestPath(norm) {
				if role != domain.RoleOwner && !allowEditorManifest {
					if prev, exists := byPath[norm]; !exists || !bytes.Equal(prev.Content, f.Content) {
						editorManifestIgnored = true
					}
					continue
				}
				ownerTouchedManifest = true
			}
			byPath[norm] = f
		}
		candidateFiles = make([]domain.ArtefactFile, 0, len(byPath))
		for _, f := range byPath {
			candidateFiles = append(candidateFiles, f)
		}
		slices.SortFunc(candidateFiles, func(x, y domain.ArtefactFile) int {
			return strings.Compare(x.Path, y.Path)
		})
	} else {
		candidateFiles = make([]domain.ArtefactFile, 0, len(in.Files))
		for _, f := range in.Files {
			if norm, err := domain.NormalizeFilePath(f.Path); err == nil && isManifestPath(norm) {
				if role != domain.RoleOwner && !allowEditorManifest {
					editorManifestIgnored = true
					continue
				}
				ownerTouchedManifest = true
			}
			candidateFiles = append(candidateFiles, f)
		}
	}

	explicit := func(p string) bool {
		return slices.ContainsFunc(in.Files, func(f domain.ArtefactFile) bool { return strings.TrimSpace(f.Path) == p })
	}
	candidateFiles = domain.EnsurePagesRenderedFiles(newPages, candidateFiles, explicit)

	// For document/presentation artefacts updated via MCP/API with only document.html or slides.json,
	// regenerate index.html if caller did not explicitly provide an updated index.html.
	if art.Kind() != domain.KindCode && (len(newPages) == 0 || slices.ContainsFunc(newPages, domain.Page.IsRoot)) {
		hasExplicitIndex := false
		for _, f := range in.Files {
			if strings.TrimSpace(f.Path) == "index.html" {
				hasExplicitIndex = true
				break
			}
		}
		if !hasExplicitIndex {
			stripped := make([]domain.ArtefactFile, 0, len(candidateFiles))
			for _, f := range candidateFiles {
				if f.Path != "index.html" {
					stripped = append(stripped, f)
				}
			}
			candidateFiles = domain.EnsureKindRenderedFiles(art.Kind(), art.Title(), stripped)
		}
	}

	validated, err := a.validateAndBuild(ctx, actor, candidateFiles)
	if err != nil {
		return nil, err
	}
	if len(newPages) > 0 {
		if err := domain.ValidatePages(newPages, validated); err != nil {
			return nil, err
		}
	}

	var ver *domain.ArtefactVersion
	now := a.now()
	quota, err := a.quotaGuardFor(ctx, art.OwnerID())
	if err != nil {
		return nil, err
	}
	if err := a.uow.Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		if err := quota.begin(ctx, r); err != nil {
			return err
		}
		fresh, err := r.Artefacts().FindByID(ctx, id)
		if err != nil {
			return err
		}
		if fresh.CurrentVersion() != curVer.VersionNum() && (in.ExpectedVersion > 0 || pages != nil) {
			return domain.ErrStaleVersion
		}
		if opts.beforeUpdate != nil {
			if err := opts.beforeUpdate(fresh); err != nil {
				return err
			}
		}
		nextNum := fresh.BumpVersion(now)
		ver = domain.NewArtefactVersion(fresh.ID(), nextNum, in.Message, actor.UserID, validated, now).WithPages(newPages).WithOrigin(&origin)
		if err := r.Artefacts().Update(ctx, fresh); err != nil {
			return err
		}
		if err := r.Artefacts().CreateVersion(ctx, ver); err != nil {
			return err
		}
		if err := r.Files().PutVersionFiles(ctx, ver.ID(), validated); err != nil {
			return err
		}
		if err := quota.verify(ctx, r); err != nil {
			return err
		}
		if err := r.Search().Index(ctx, fresh.ID(), domain.SearchableText(validated, fresh.EntryFile())); err != nil {
			return err
		}
		if err := r.Origins().SetVersionOrigin(ctx, fresh.ID(), ver.ID(), origin); err != nil {
			return err
		}
		art = fresh
		if inTx == nil {
			return nil
		}
		return inTx(ctx, r, fresh, ver)
	}); err != nil {
		return nil, err
	}

	// Publish version notification AFTER commit so WS clients always read committed data.
	a.publishVersion(ctx, art.ID(), ver.VersionNum())
	a.afterVersion(ctx, art, actor, ver)
	a.notifyArtefactChange(ctx, art, "artefact.updated", nil, nil)

	warnings := domain.LintFiles(validated)
	if editorManifestIgnored {
		warnings = append(warnings, manifestWarning("MANIFEST_IGNORED", "only the artefact owner can apply artefact.json settings; the current rules are unchanged"))
	} else if role == domain.RoleOwner && ownerTouchedManifest {
		warnings = append(warnings, a.applyManifest(ctx, art, role, validated, newPages)...)
	}

	return &artefactuc.ArtefactDetail{
		Artefact: art,
		Role:     role,
		Version:  ver,
		Files:    validated,
		Pages:    domain.ResolvePages(art, newPages),
		Warnings: warnings,
	}, nil
}

func (a *App) RollbackVersion(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, targetVersion int, message string, origin domain.Origin) (*artefactuc.ArtefactDetail, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), targetVersion)
	if err != nil {
		return nil, err
	}
	files, err := a.files.ListVersionFiles(ctx, ver.ID())
	if err != nil {
		return nil, err
	}
	if message == "" {
		message = "Restored from v" + itoa(targetVersion)
	}
	targetPages := ver.Pages()
	detail, err := a.publish(ctx, actor, id, artefactuc.UpdateFilesInput{
		Mode:    "replace",
		Message: message,
		Files:   files,
		Origin:  origin,
	}, &targetPages)
	if err != nil {
		return nil, err
	}
	a.recordEvent(ctx, id, actor, domain.EventVersionRestore, versionDetails(detail, map[string]string{"from": strconv.Itoa(targetVersion)}))
	return detail, nil
}

func (a *App) DeleteArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) error {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleOwner)
	if err != nil {
		return err
	}
	if a.trashRetention > 0 {
		if err := a.artefacts.Trash(ctx, art.ID(), a.now()); err != nil {
			return err
		}
		a.recordEvent(ctx, art.ID(), actor, domain.EventArtefactTrash, nil)
		a.notifyArtefactChange(ctx, art, "artefact.deleted", nil, nil)
		return nil
	}
	return a.hardDelete(ctx, art)
}

func (a *App) hardDelete(ctx context.Context, art *domain.Artefact) error {
	users, groups := a.artefactAudience(ctx, art, nil, nil)
	if art.DBEnabled() && a.docdb != nil {
		if err := a.docdb.Drop(ctx, art.ID()); err != nil {
			return err
		}
	}
	if err := a.purgeArtefactRows(ctx, art.ID()); err != nil {
		return err
	}
	a.publishChange(ctx, "artefact.deleted", users, groups)
	return nil
}

func (a *App) purgeArtefactRows(ctx context.Context, id domain.ArtefactID) error {
	return a.uow.Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		versions, err := r.Artefacts().ListVersions(ctx, id)
		if err != nil {
			return err
		}
		ids := make([]domain.VersionID, len(versions))
		for i, v := range versions {
			ids[i] = v.ID()
		}
		if err := r.Files().DeleteVersionFiles(ctx, ids); err != nil {
			return err
		}
		return r.Artefacts().Delete(ctx, id)
	})
}

func (a *App) IssueRenderTicket(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (artefactuc.RenderTicketView, error) {
	art, role, own, err := a.authorizeRender(ctx, actor, id)
	if err != nil {
		return artefactuc.RenderTicketView{}, err
	}
	ticket, exp, err := a.identity.IssueRenderTicket(ctx, actor.UserID, art.ID(), role, own)
	if err != nil {
		return artefactuc.RenderTicketView{}, err
	}
	return artefactuc.RenderTicketView{
		Ticket:    ticket,
		ExpiresAt: exp,
		Role:      role,
	}, nil
}

func (a *App) IssuePinnedRenderTicket(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, versionNum int) (artefactuc.RenderTicketView, error) {
	art, _, own, err := a.authorizeRender(ctx, actor, id)
	if err != nil {
		return artefactuc.RenderTicketView{}, err
	}
	if versionNum <= 0 {
		return artefactuc.RenderTicketView{}, domain.ErrVersionNotFound
	}
	if _, err := a.artefacts.FindVersion(ctx, art.ID(), versionNum); err != nil {
		return artefactuc.RenderTicketView{}, err
	}
	ticket, exp, err := a.identity.IssuePinnedRenderTicket(ctx, actor.UserID, art.ID(), versionNum, own)
	if err != nil {
		return artefactuc.RenderTicketView{}, err
	}
	return artefactuc.RenderTicketView{Ticket: ticket, ExpiresAt: exp, Role: domain.RoleRead, Version: versionNum}, nil
}

func (a *App) LabelVersion(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, versionNum int, label string) (*domain.ArtefactVersion, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	norm, err := domain.NormalizeVersionLabel(label)
	if err != nil {
		return nil, err
	}
	ver, err := a.artefacts.SetVersionLabel(ctx, art.ID(), versionNum, norm)
	if err != nil {
		return nil, err
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventVersionLabel, map[string]string{
		"version": strconv.Itoa(versionNum),
		"label":   norm,
	})
	return ver, nil
}

func (a *App) DiffVersions(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, from, to int) (domain.VersionDiff, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleRead)
	if err != nil {
		return domain.VersionDiff{}, err
	}
	if from <= 0 || to <= 0 {
		return domain.VersionDiff{}, domain.ErrInvalidDiffRange
	}
	fromFiles, err := a.versionFiles(ctx, art.ID(), from)
	if err != nil {
		return domain.VersionDiff{}, err
	}
	toFiles, err := a.versionFiles(ctx, art.ID(), to)
	if err != nil {
		return domain.VersionDiff{}, err
	}
	if !role.AtLeast(domain.RoleEditor) {
		fromFiles = filterDiffFilesForNonEditor(fromFiles)
		toFiles = filterDiffFilesForNonEditor(toFiles)
	}
	return domain.DiffVersionFiles(from, fromFiles, to, toFiles), nil
}

// filterDiffFilesForNonEditor hides owner manifests (artefact.json), sourcemaps, and
// raw compiled sources (.tsx/.jsx/.ts or files referenced by GeneratedFrom) from callers
// below RoleEditor so DiffVersions matches GetArtefact/ExportVersion boundaries.
func filterDiffFilesForNonEditor(files []domain.ArtefactFile) []domain.ArtefactFile {
	sources := make(map[string]struct{})
	for _, f := range files {
		if f.GeneratedFrom != "" {
			sources[f.GeneratedFrom] = struct{}{}
		}
	}
	out := make([]domain.ArtefactFile, 0, len(files))
	for _, f := range files {
		if isManifestPath(f.Path) {
			continue
		}
		if _, isSrc := sources[f.Path]; isSrc {
			continue
		}
		ext := strings.ToLower(path.Ext(f.Path))
		if ext == ".tsx" || ext == ".jsx" || ext == ".ts" || ext == ".map" {
			continue
		}
		out = append(out, f)
	}
	return out
}

func (a *App) versionFiles(ctx context.Context, id domain.ArtefactID, versionNum int) ([]domain.ArtefactFile, error) {
	ver, err := a.artefacts.FindVersion(ctx, id, versionNum)
	if err != nil {
		return nil, err
	}
	return a.files.ListVersionFiles(ctx, ver.ID())
}

func (a *App) ListMyArtefacts(ctx context.Context, actor *domain.Actor, folderID *domain.FolderID, rootOnly bool) ([]artefactuc.ArtefactSummary, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	if folderID != nil {
		if _, err := a.folders.FindByIDForOwner(ctx, *folderID, actor.UserID); err != nil {
			return nil, err
		}
	}
	list, err := a.artefacts.ListOwned(ctx, actor.UserID, folderID, rootOnly)
	if err != nil {
		return nil, err
	}
	out := make([]artefactuc.ArtefactSummary, 0, len(list))
	for _, art := range list {
		out = append(out, artefactuc.ArtefactSummary{Artefact: art, Role: domain.RoleOwner})
	}
	return a.withOrigins(ctx, out)
}

func (a *App) ListMyPublicArtefacts(ctx context.Context, actor *domain.Actor) ([]artefactuc.ArtefactSummary, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	list, err := a.artefacts.ListPublicOwned(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	out := make([]artefactuc.ArtefactSummary, 0, len(list))
	for _, art := range list {
		out = append(out, artefactuc.ArtefactSummary{Artefact: art, Role: domain.RoleOwner})
	}
	return out, nil
}

func (a *App) ListSharedWithMe(ctx context.Context, actor *domain.Actor) ([]artefactuc.ArtefactSummary, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	items, err := a.artefacts.ListSharedWith(ctx, actor.UserID, actor.Groups)
	if err != nil {
		return nil, err
	}
	out := make([]artefactuc.ArtefactSummary, 0, len(items))
	for _, item := range items {
		out = append(out, artefactuc.ArtefactSummary{Artefact: item.Artefact, Role: item.Role})
	}
	return a.withOrigins(ctx, out)
}

func (a *App) GetArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, versionNum *int) (*artefactuc.ArtefactDetail, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleRead)
	if err != nil {
		return nil, err
	}
	vNum := art.CurrentVersion()
	if versionNum != nil && *versionNum > 0 {
		vNum = *versionNum
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), vNum)
	if err != nil {
		return nil, err
	}
	// Source files are only exposed to roles that can edit them. Readers and contributors see
	// the rendered artefact (served by the renderer); the control-plane API and MCP never hand
	// them the source. (Least privilege, not secrecy: rendered files remain fetchable.)
	files := []domain.ArtefactFile{}
	if role.AtLeast(domain.RoleEditor) {
		files, err = a.files.ListVersionFiles(ctx, ver.ID())
		if err != nil {
			return nil, err
		}
	}
	detail := &artefactuc.ArtefactDetail{
		Artefact: art,
		Role:     role,
		Version:  ver,
		Files:    files,
		Pages:    domain.ResolvePages(art, ver.Pages()),
	}
	if role.AtLeast(domain.RoleEditor) {
		origins, err := a.artefactOrigins(ctx, []domain.ArtefactID{art.ID()})
		if err != nil {
			return nil, err
		}
		if o, ok := origins[art.ID()]; ok {
			detail.Origin = &o
		}
	}
	return detail, nil
}

func (a *App) ExportVersion(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, versionNum int) (*artefactuc.ArtefactDetail, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), versionNum)
	if err != nil {
		return nil, err
	}
	files, err := a.files.ListVersionFiles(ctx, ver.ID())
	if err != nil {
		return nil, err
	}
	return &artefactuc.ArtefactDetail{Artefact: art, Role: role, Version: ver, Files: files}, nil
}

func (a *App) ListVersions(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) ([]*domain.ArtefactVersion, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleRead)
	if err != nil {
		return nil, err
	}
	versions, err := a.artefacts.ListVersions(ctx, art.ID())
	if err != nil || !role.AtLeast(domain.RoleEditor) || a.origins == nil {
		return versions, err
	}
	origins, err := a.origins.FindVersionOrigins(ctx, art.ID())
	if err != nil {
		return nil, err
	}
	for _, v := range versions {
		if o, ok := origins[v.ID()]; ok {
			v.WithOrigin(&o)
		}
	}
	return versions, nil
}

func (a *App) GetPublicAccessForRender(ctx context.Context, artefactID domain.ArtefactID) (domain.AccessLevel, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return domain.AccessNone, err
	}
	return art.OpenPublicAccessAt(a.now()), nil
}

func (a *App) GetPagesForRender(ctx context.Context, artefactID domain.ArtefactID, versionNum int) ([]domain.Page, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return nil, err
	}
	vNum := art.CurrentVersion()
	if versionNum > 0 {
		vNum = versionNum
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), vNum)
	if err != nil {
		return nil, err
	}
	return domain.ResolvePages(art, ver.Pages()), nil
}

func (a *App) GetTitleForRender(ctx context.Context, artefactID domain.ArtefactID, versionNum int) (string, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return "", err
	}
	if versionNum > 0 {
		if _, err := a.artefacts.FindVersion(ctx, art.ID(), versionNum); err != nil {
			return "", err
		}
	}
	return art.Title(), nil
}

// GetFileForRender resolves a render path of a version (0: current) to a file and the
// page serving it. An empty path or a page directory ("pages/<slug>", with or without a
// trailing slash) serves the page entry file; an extensionless miss falls back to the
// entry file of the page owning the path (SPA History API routes).
func (a *App) GetFileForRender(ctx context.Context, artefactID domain.ArtefactID, filePath string, versionNum int) (artefactuc.RenderFile, error) {
	art, err := a.artefacts.FindByID(ctx, artefactID)
	if err != nil {
		return artefactuc.RenderFile{}, err
	}
	vNum := art.CurrentVersion()
	if versionNum > 0 {
		vNum = versionNum
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), vNum)
	if err != nil {
		return artefactuc.RenderFile{}, err
	}
	pages := domain.ResolvePages(art, ver.Pages())
	target := strings.Trim(strings.TrimSpace(filePath), "/")
	var page domain.Page
	var hasPage bool
	if target == "" {
		page, hasPage = pages[0], true
		for _, p := range pages {
			if p.IsRoot() {
				page = p
			}
		}
		target = page.EntryPath()
	} else if p, ok := domain.PageForDir(pages, target); ok {
		page, hasPage, target = p, true, p.EntryPath()
	}
	norm, err := domain.NormalizeFilePath(target)
	if err != nil {
		return artefactuc.RenderFile{}, domain.ErrFileNotFound
	}
	if !hasPage {
		page, hasPage = domain.PageForPath(pages, norm)
	}
	f, err := a.files.GetVersionFile(ctx, ver.ID(), norm)
	if errors.Is(err, domain.ErrFileNotFound) && path.Ext(norm) == "" && hasPage && norm != page.EntryPath() {
		f, err = a.files.GetVersionFile(ctx, ver.ID(), page.EntryPath())
	}
	if err != nil {
		return artefactuc.RenderFile{}, err
	}
	out := artefactuc.RenderFile{File: f, VersionNum: ver.VersionNum(), Title: art.Title()}
	if hasPage {
		out.Page = &page
	}
	return out, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func (a *App) IssuePreviewTicket(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (artefactuc.RenderTicketView, error) {
	art, _, own, err := a.authorizeRender(ctx, actor, id)
	if err != nil {
		return artefactuc.RenderTicketView{}, err
	}
	if a.identity == nil {
		return artefactuc.RenderTicketView{}, domain.ErrForbidden
	}
	ticket, exp, err := a.identity.IssuePreviewTicket(ctx, actor.UserID, art.ID(), own)
	if err != nil {
		return artefactuc.RenderTicketView{}, err
	}
	return artefactuc.RenderTicketView{Ticket: ticket, ExpiresAt: exp, Role: domain.RoleRead}, nil
}
