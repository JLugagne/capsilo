package app

import (
	"context"
	"slices"
	"strings"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

var (
	_ artefactuc.PageCommands   = (*App)(nil)
	_ artefactuc.ProjectQueries = (*App)(nil)
)

func (a *App) usableTemplate(ctx context.Context, actor *domain.Actor, key string) (domain.Template, error) {
	tpl, err := a.findTemplate(ctx, key)
	if err != nil {
		return domain.Template{}, err
	}
	if !tpl.VisibleTo(actor) {
		return domain.Template{}, domain.ErrTemplateNotFound
	}
	if a.templateStore != nil {
		disabled, err := a.templateStore.Disabled(ctx)
		if err != nil {
			return domain.Template{}, err
		}
		if disabled[key] {
			return domain.Template{}, domain.ErrTemplateNotFound
		}
	}
	return tpl, nil
}

// buildPage returns the page, its files under the page directory, whether it needs the
// DocumentDB, and the template origin to record when it comes from a template.
func (a *App) buildPage(ctx context.Context, actor *domain.Actor, existing []domain.Page, in artefactuc.PageInput) (domain.Page, []domain.ArtefactFile, bool, *domain.TemplateOrigin, error) {
	slug := strings.TrimSpace(in.Slug)
	if slug == "" {
		slug = domain.UniquePageSlug(existing, domain.SlugifyPageTitle(in.Title))
	}
	kind, entry, files, needsDB := in.Kind, in.EntryFile, in.Files, false
	var tplKey string
	if key := strings.TrimSpace(in.Template); key != "" {
		tpl, err := a.usableTemplate(ctx, actor, key)
		if err != nil {
			return domain.Page{}, nil, false, nil, err
		}
		kind, entry, files, needsDB, tplKey = tpl.Kind, tpl.EntryFile, tpl.Render(in.Title), tpl.DBEnabled, key
	}
	page, err := domain.NewPage(slug, in.Title, kind, entry, in.Template)
	if err != nil {
		return domain.Page{}, nil, false, nil, err
	}
	if _, taken := domain.FindPage(existing, page.Slug); taken {
		return domain.Page{}, nil, false, nil, domain.ErrPageExists
	}
	if len(existing) >= domain.MaxPages {
		return domain.Page{}, nil, false, nil, domain.ErrTooManyPages
	}
	if len(files) == 0 {
		return domain.Page{}, nil, false, nil, domain.ErrEmptyFiles
	}
	for i, f := range files {
		norm, err := domain.NormalizeFilePath(f.Path)
		if err != nil {
			return domain.Page{}, nil, false, nil, err
		}
		files[i].Path = norm
	}
	var origin *domain.TemplateOrigin
	if tplKey != "" {
		o := domain.NewTemplateOrigin("", domain.TemplateOriginPage(page), tplKey, in.Title, files, a.now())
		origin = &o
	}
	return page, domain.PrefixPageFiles(page.Dir, files), needsDB, origin, nil
}

func (a *App) currentPages(ctx context.Context, art *domain.Artefact) (*domain.ArtefactVersion, []domain.ArtefactFile, []domain.Page, error) {
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), art.CurrentVersion())
	if err != nil {
		return nil, nil, nil, err
	}
	files, err := a.files.ListVersionFiles(ctx, ver.ID())
	if err != nil {
		return nil, nil, nil, err
	}
	return ver, files, domain.ResolvePages(art, ver.Pages()), nil
}

func (a *App) publishPages(ctx context.Context, actor *domain.Actor, art *domain.Artefact, ver *domain.ArtefactVersion, files []domain.ArtefactFile, pages []domain.Page, message string, origin domain.Origin) (*artefactuc.ArtefactDetail, error) {
	return a.publishPagesWith(ctx, actor, art, ver, files, pages, message, origin, nil)
}

func (a *App) publishPagesWith(ctx context.Context, actor *domain.Actor, art *domain.Artefact, ver *domain.ArtefactVersion, files []domain.ArtefactFile, pages []domain.Page, message string, origin domain.Origin, inTx publishHook) (*artefactuc.ArtefactDetail, error) {
	detail, err := a.publishWith(ctx, actor, art.ID(), artefactuc.UpdateFilesInput{
		Mode:            "replace",
		Message:         message,
		Files:           files,
		ExpectedVersion: ver.VersionNum(),
		Origin:          origin,
	}, &pages, inTx, publishOpts{})
	if err != nil {
		return nil, err
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventVersionPublish, versionDetails(detail, nil))
	return detail, nil
}

func (a *App) AddPage(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.PageInput, message string, origin domain.Origin) (*artefactuc.ArtefactDetail, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	ver, files, pages, err := a.currentPages(ctx, art)
	if err != nil {
		return nil, err
	}
	page, pageFiles, needsDB, tplOrigin, err := a.buildPage(ctx, actor, pages, in)
	if err != nil {
		return nil, err
	}
	if needsDB && !art.DBEnabled() && a.docdb != nil {
		if role != domain.RoleOwner {
			return nil, domain.ErrDocDBRequired
		}
		if _, err := a.EnableDocDB(ctx, actor, art.ID(), nil); err != nil {
			return nil, err
		}
	}
	if message == "" {
		message = "Added page " + page.Title
	}
	return a.publishPagesWith(ctx, actor, art, ver, append(files, pageFiles...), append(pages, page), message, origin,
		func(ctx context.Context, r uow.Repositories, art *domain.Artefact, _ *domain.ArtefactVersion) error {
			if a.templateOrigins == nil {
				return nil
			}
			if tplOrigin == nil {
				return r.TemplateOrigins().Delete(ctx, art.ID(), domain.TemplateOriginPage(page))
			}
			o := *tplOrigin
			o.ArtefactID = art.ID()
			return r.TemplateOrigins().Put(ctx, o)
		})
}

func (a *App) UpdatePage(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, slug string, in artefactuc.UpdatePageInput) (*artefactuc.ArtefactDetail, error) {
	art, role, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	ver, files, pages, err := a.currentPages(ctx, art)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(pages, func(p domain.Page) bool { return p.Slug == slug })
	if i < 0 {
		return nil, domain.ErrPageNotFound
	}
	page := pages[i]
	if in.Title != nil {
		page.Title = strings.TrimSpace(*in.Title)
	}
	if in.Kind != nil {
		k, err := domain.ParseArtefactKind(string(*in.Kind))
		if err != nil {
			return nil, err
		}
		page.Kind = k
	}
	if in.EntryFile != nil {
		e, err := domain.NormalizeFilePath(*in.EntryFile)
		if err != nil {
			return nil, err
		}
		page.EntryFile = e
	}
	var opts publishOpts
	if page.IsRoot() && (page.Kind != art.Kind() || page.EntryFile != art.EntryFile()) {
		if role != domain.RoleOwner {
			return nil, domain.ErrForbidden
		}
		targetKind, targetEntry := page.Kind, page.EntryFile
		opts.beforeUpdate = func(fresh *domain.Artefact) error {
			if err := fresh.SetKind(targetKind); err != nil {
				return err
			}
			return fresh.UpdateMetadata(fresh.Title(), fresh.Description(), fresh.FolderID(), targetEntry, a.now())
		}
	}
	pages[i] = page
	message := in.Message
	if message == "" {
		message = "Updated page " + page.Title
	}
	detail, err := a.publishWith(ctx, actor, art.ID(), artefactuc.UpdateFilesInput{
		Mode:            "replace",
		Message:         message,
		Files:           files,
		ExpectedVersion: ver.VersionNum(),
		Origin:          in.Origin,
	}, &pages, nil, opts)
	if err != nil {
		return nil, err
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventVersionPublish, versionDetails(detail, nil))
	return detail, nil
}

func (a *App) ReorderPages(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, slugs []string, message string, origin domain.Origin) (*artefactuc.ArtefactDetail, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	ver, files, pages, err := a.currentPages(ctx, art)
	if err != nil {
		return nil, err
	}
	if len(slugs) != len(pages) {
		return nil, domain.ErrInvalidPageOrder
	}
	ordered := make([]domain.Page, 0, len(pages))
	for _, s := range slugs {
		p, ok := domain.FindPage(pages, s)
		if !ok || slices.ContainsFunc(ordered, func(o domain.Page) bool { return o.Slug == s }) {
			return nil, domain.ErrInvalidPageOrder
		}
		ordered = append(ordered, p)
	}
	if message == "" {
		message = "Reordered pages"
	}
	return a.publishPages(ctx, actor, art, ver, files, ordered, message, origin)
}

func (a *App) DeletePage(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, slug, message string, origin domain.Origin) (*artefactuc.ArtefactDetail, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	ver, files, pages, err := a.currentPages(ctx, art)
	if err != nil {
		return nil, err
	}
	page, ok := domain.FindPage(pages, slug)
	if !ok {
		return nil, domain.ErrPageNotFound
	}
	if len(pages) == 1 {
		return nil, domain.ErrLastPage
	}
	remaining := slices.DeleteFunc(slices.Clone(pages), func(p domain.Page) bool { return p.Slug == slug })
	if page.IsRoot() {
		files = slices.DeleteFunc(files, func(f domain.ArtefactFile) bool {
			return !slices.ContainsFunc(remaining, func(p domain.Page) bool { return p.Contains(f.Path) })
		})
	} else {
		files = domain.DropPageFiles(page, files)
	}
	if message == "" {
		message = "Deleted page " + page.Title
	}
	return a.publishPages(ctx, actor, art, ver, files, remaining, message, origin)
}

func (a *App) artefactOrigins(ctx context.Context, ids []domain.ArtefactID) (map[domain.ArtefactID]domain.Origin, error) {
	if a.origins == nil || len(ids) == 0 {
		return map[domain.ArtefactID]domain.Origin{}, nil
	}
	return a.origins.FindArtefactOrigins(ctx, ids)
}

func (a *App) withOrigins(ctx context.Context, list []artefactuc.ArtefactSummary) ([]artefactuc.ArtefactSummary, error) {
	ids := make([]domain.ArtefactID, 0, len(list))
	for _, s := range list {
		if s.Role.AtLeast(domain.RoleEditor) {
			ids = append(ids, s.Artefact.ID())
		}
	}
	origins, err := a.artefactOrigins(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if !list[i].Role.AtLeast(domain.RoleEditor) {
			continue
		}
		if o, ok := origins[list[i].Artefact.ID()]; ok {
			list[i].Origin = &o
		}
	}
	return list, nil
}

func (a *App) editableSummaries(ctx context.Context, actor *domain.Actor) ([]artefactuc.ArtefactSummary, error) {
	owned, err := a.ListMyArtefacts(ctx, actor, nil, false)
	if err != nil {
		return nil, err
	}
	shared, err := a.ListSharedWithMe(ctx, actor)
	if err != nil {
		return nil, err
	}
	out := owned
	for _, s := range shared {
		if s.Role.AtLeast(domain.RoleEditor) && !slices.ContainsFunc(out, func(o artefactuc.ArtefactSummary) bool { return o.Artefact.ID() == s.Artefact.ID() }) {
			out = append(out, s)
		}
	}
	return out, nil
}

func (a *App) ListProjects(ctx context.Context, actor *domain.Actor) ([]domain.ProjectCount, error) {
	list, err := a.editableSummaries(ctx, actor)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, s := range list {
		if s.Origin != nil && s.Origin.Project != "" {
			counts[s.Origin.Project]++
		}
	}
	out := make([]domain.ProjectCount, 0, len(counts))
	for name, n := range counts {
		out = append(out, domain.ProjectCount{Name: name, Count: n})
	}
	slices.SortFunc(out, func(x, y domain.ProjectCount) int {
		return strings.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
	})
	return out, nil
}

func (a *App) ListByProject(ctx context.Context, actor *domain.Actor, project string) ([]artefactuc.ArtefactSummary, error) {
	list, err := a.editableSummaries(ctx, actor)
	if err != nil {
		return nil, err
	}
	project = strings.TrimSpace(project)
	out := slices.DeleteFunc(list, func(s artefactuc.ArtefactSummary) bool {
		return s.Origin == nil || s.Origin.Project != project
	})
	slices.SortStableFunc(out, func(x, y artefactuc.ArtefactSummary) int {
		return y.Artefact.UpdatedAt().Compare(x.Artefact.UpdatedAt())
	})
	return out, nil
}
