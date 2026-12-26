package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/pkg/zipbundle"
)

const maxTemplateFiles = 500

func (a *App) ListTemplates(ctx context.Context, actor *domain.Actor) ([]domain.Template, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	entries, err := a.allTemplateEntries(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Template, 0, len(entries))
	for _, e := range entries {
		if e.Enabled && e.VisibleTo(actor) {
			out = append(out, e.Template)
		}
	}
	return out, nil
}

func (a *App) CatalogueEntries(ctx context.Context) ([]domain.TemplateEntry, error) {
	entries, err := a.allTemplateEntries(ctx)
	if err != nil {
		return nil, err
	}
	for i, e := range entries {
		if e.Scope == domain.TemplateScopeGroup {
			entries[i] = domain.TemplateEntry{
				Template:  domain.Template{Key: e.Key, Scope: e.Scope, GroupName: e.GroupName},
				Enabled:   e.Enabled,
				SizeBytes: e.SizeBytes,
				CreatedAt: e.CreatedAt,
			}
		}
	}
	return entries, nil
}

func (a *App) allTemplateEntries(ctx context.Context) ([]domain.TemplateEntry, error) {
	disabled := map[string]bool{}
	var custom []domain.TemplateEntry
	if a.templateStore != nil {
		var err error
		if disabled, err = a.templateStore.Disabled(ctx); err != nil {
			return nil, err
		}
		if custom, err = a.templateStore.ListCustom(ctx); err != nil {
			return nil, err
		}
	}
	var builtins []domain.Template
	if a.templates != nil {
		builtins = a.templates.List()
	}
	out := make([]domain.TemplateEntry, 0, len(builtins)+len(custom))
	for _, t := range builtins {
		var size int64
		for _, f := range t.Files {
			size += int64(len(f.Content))
		}
		out = append(out, domain.TemplateEntry{Template: t, Builtin: true, Enabled: !disabled[t.Key], SizeBytes: size})
	}
	out = append(out, custom...)
	slices.SortStableFunc(out, func(x, y domain.TemplateEntry) int { return domain.CompareTemplates(x.Template, y.Template) })
	return out, nil
}

func (a *App) findTemplate(ctx context.Context, key string) (domain.Template, error) {
	if a.templates != nil {
		tpl, err := a.templates.Get(key)
		if err == nil {
			return tpl, nil
		}
		if !errors.Is(err, domain.ErrTemplateNotFound) {
			return domain.Template{}, err
		}
	}
	if a.templateStore == nil {
		return domain.Template{}, domain.ErrTemplateNotFound
	}
	return a.templateStore.GetCustom(ctx, key)
}

func (a *App) CreateFromTemplate(ctx context.Context, actor *domain.Actor, key string, in artefactuc.CreateFromTemplateInput) (*artefactuc.ArtefactDetail, error) {
	return a.createFromTemplate(ctx, actor, key, in, nil)
}

func (a *App) createFromTemplate(ctx context.Context, actor *domain.Actor, key string, in artefactuc.CreateFromTemplateInput, inTx createHook) (*artefactuc.ArtefactDetail, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	tpl, err := a.usableTemplate(ctx, actor, key)
	if err != nil {
		return nil, err
	}
	dbEnabled := tpl.DBEnabled
	if in.DBEnabled != nil {
		dbEnabled = *in.DBEnabled
	}
	msg := in.Message
	if msg == "" {
		msg = "Created from the " + tpl.Label + " template"
	}
	rendered := tpl.Render(in.Title)
	detail, err := a.createArtefact(ctx, actor, artefactuc.CreateArtefactInput{
		Kind:           tpl.Kind,
		Title:          in.Title,
		Description:    in.Description,
		FolderID:       in.FolderID,
		EntryFile:      tpl.EntryFile,
		DBEnabled:      dbEnabled,
		DBMaxSizeBytes: in.DBMaxSizeBytes,
		Message:        msg,
		Files:          rendered,
		Origin:         in.Origin,
	}, createOpts{inTx: inTx, templateOrigins: []domain.TemplateOrigin{
		domain.NewTemplateOrigin("", "", key, in.Title, rendered, a.now()),
	}})
	if err != nil {
		return nil, err
	}
	a.recordEvent(ctx, detail.Artefact.ID(), actor, domain.EventVersionPublish, versionDetails(detail, map[string]string{
		"source":   "template",
		"template": key,
	}))
	return detail, nil
}

func (a *App) CreateTemplateFromArchive(ctx context.Context, actor *domain.Actor, meta artefactuc.TemplateMeta, archive []byte) (domain.TemplateEntry, error) {
	if err := requireActor(actor); err != nil {
		return domain.TemplateEntry{}, err
	}
	files, err := a.expandTemplateArchive(archive)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	return a.storeTemplate(ctx, actor, templateFromMeta(meta, files))
}

func (a *App) expandTemplateArchive(archive []byte) ([]domain.ArtefactFile, error) {
	entries, err := zipbundle.Expand(archive, zipbundle.Limits{
		MaxEntries:    maxTemplateFiles,
		MaxFileBytes:  a.fileLimits.MaxFileSizeBytes,
		MaxTotalBytes: a.fileLimits.MaxVersionSizeBytes,
	})
	switch {
	case errors.Is(err, zipbundle.ErrInvalidPath):
		return nil, domain.ErrInvalidFilePath
	case errors.Is(err, zipbundle.ErrTooManyEntries):
		return nil, domain.ErrTooManyFiles
	case errors.Is(err, zipbundle.ErrFileTooLarge):
		return nil, domain.ErrFileTooLarge
	case errors.Is(err, zipbundle.ErrTotalTooLarge):
		return nil, domain.ErrVersionTooLarge
	case err != nil:
		return nil, domain.ErrInvalidArchive
	}
	files := make([]domain.ArtefactFile, len(entries))
	for i, e := range entries {
		files[i] = domain.ArtefactFile{Path: e.Path, Content: e.Content}
	}
	return files, nil
}

func (a *App) ReplaceTemplateFilesFromArchive(ctx context.Context, actor *domain.Actor, key string, archive []byte) (domain.TemplateEntry, error) {
	if err := requireActor(actor); err != nil {
		return domain.TemplateEntry{}, err
	}
	current, err := a.replaceableTemplate(ctx, key)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	files, err := a.expandTemplateArchive(archive)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	current.Files = files
	return a.replaceTemplateFiles(ctx, current)
}

func (a *App) ReplaceTemplateFilesFromArtefact(ctx context.Context, actor *domain.Actor, key string, id domain.ArtefactID) (domain.TemplateEntry, error) {
	current, err := a.replaceableTemplate(ctx, key)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), art.CurrentVersion())
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	files, err := a.files.ListVersionFiles(ctx, ver.ID())
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	current.Kind, current.EntryFile, current.DBEnabled, current.Files = art.Kind(), art.EntryFile(), art.DBEnabled(), files
	return a.replaceTemplateFiles(ctx, current)
}

func (a *App) replaceableTemplate(ctx context.Context, key string) (domain.Template, error) {
	if a.templateStore == nil {
		return domain.Template{}, domain.ErrForbidden
	}
	if a.templates != nil {
		if _, err := a.templates.Get(key); err == nil {
			return domain.Template{}, domain.ErrBuiltinTemplateFiles
		}
	}
	tpl, err := a.templateStore.GetCustom(ctx, key)
	if err != nil {
		return domain.Template{}, err
	}
	if tpl.IsUserTemplate() {
		return domain.Template{}, domain.ErrUserTemplate
	}
	return tpl, nil
}

func (a *App) replaceTemplateFiles(ctx context.Context, raw domain.Template) (domain.TemplateEntry, error) {
	tpl, err := domain.NewCustomTemplate(raw, a.fileLimits)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	tpl.Scope, tpl.GroupName = domain.TemplateScopeAdmin, ""
	if err := a.templateStore.ReplaceFiles(ctx, tpl, nil, a.now()); err != nil {
		return domain.TemplateEntry{}, err
	}
	return a.catalogueEntry(ctx, tpl)
}

func (a *App) catalogueEntry(ctx context.Context, tpl domain.Template) (domain.TemplateEntry, error) {
	entries, err := a.allTemplateEntries(ctx)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	for _, e := range entries {
		if e.Key == tpl.Key {
			return e, nil
		}
	}
	return listedEntry(tpl, a.now()), nil
}

func (a *App) CreateTemplateFromArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, meta artefactuc.TemplateMeta) (domain.TemplateEntry, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), art.CurrentVersion())
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	files, err := a.files.ListVersionFiles(ctx, ver.ID())
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	meta.Kind = art.Kind()
	meta.EntryFile = art.EntryFile()
	meta.DBEnabled = art.DBEnabled()
	return a.storeTemplate(ctx, actor, templateFromMeta(meta, files))
}

func templateFromMeta(m artefactuc.TemplateMeta, files []domain.ArtefactFile) domain.Template {
	return domain.Template{
		Key: m.Key, Label: m.Label, Description: m.Description, Badge: m.Badge, Placeholder: m.Placeholder,
		Kind: m.Kind, EntryFile: m.EntryFile, DBEnabled: m.DBEnabled, Order: m.Order, Files: files,
	}
}

func (a *App) storeTemplate(ctx context.Context, actor *domain.Actor, raw domain.Template) (domain.TemplateEntry, error) {
	if a.templateStore == nil {
		return domain.TemplateEntry{}, domain.ErrForbidden
	}
	tpl, err := domain.NewCustomTemplate(raw, a.fileLimits)
	if err != nil {
		return domain.TemplateEntry{}, err
	}
	if strings.HasPrefix(tpl.Key, domain.UserTemplateKeyPrefix) {
		return domain.TemplateEntry{}, domain.ErrReservedTemplateKey
	}
	tpl.Scope, tpl.GroupName = domain.TemplateScopeAdmin, ""
	if a.templates != nil {
		if _, err := a.templates.Get(tpl.Key); err == nil {
			return domain.TemplateEntry{}, domain.ErrTemplateExists
		}
	}
	now := a.now()
	if err := a.templateStore.CreateCustom(ctx, tpl, actor.UserID, now); err != nil {
		return domain.TemplateEntry{}, err
	}
	return listedEntry(tpl, now), nil
}

func listedEntry(tpl domain.Template, at time.Time) domain.TemplateEntry {
	var size int64
	listed := make([]domain.ArtefactFile, len(tpl.Files))
	for i, f := range tpl.Files {
		size += f.SizeBytes
		f.Content = nil
		listed[i] = f
	}
	tpl.Files = listed
	return domain.TemplateEntry{Template: tpl, Enabled: true, SizeBytes: size, CreatedAt: at}
}

func (a *App) SetTemplateEnabled(ctx context.Context, key string, enabled bool) error {
	if a.templateStore == nil {
		return domain.ErrForbidden
	}
	if _, err := a.findTemplate(ctx, key); err != nil {
		return err
	}
	return a.templateStore.SetEnabled(ctx, key, enabled, a.now())
}

func (a *App) DeleteCustomTemplate(ctx context.Context, key string) error {
	if a.templateStore == nil {
		return domain.ErrForbidden
	}
	if a.templates != nil {
		if _, err := a.templates.Get(key); err == nil {
			return domain.ErrBuiltinTemplate
		}
	}
	tpl, err := a.templateStore.GetCustom(ctx, key)
	if err != nil {
		return err
	}
	if tpl.IsUserTemplate() {
		return domain.ErrUserTemplate
	}
	return a.templateStore.DeleteCustom(ctx, key)
}
