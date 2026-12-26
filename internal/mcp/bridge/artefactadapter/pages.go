package artefactadapter

import (
	"context"
	"strings"

	adom "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
)

var (
	errPagesUnavailable    = validationErr("pages are not available on this server")
	errProjectsUnavailable = validationErr("projects are not available on this server")
)

func mcpOrigin(o artefactport.Origin) adom.Origin {
	return adom.Origin{
		Source:     adom.OriginMCP,
		Project:    o.Project,
		Repository: o.Repository,
		Branch:     o.Branch,
		Commit:     o.Commit,
		Request:    o.Request,
		LocalPath:  o.LocalPath,
	}
}

func originMap(o adom.Origin) map[string]any {
	m := map[string]any{"source": string(o.Source)}
	for k, v := range map[string]string{
		"project": o.Project, "repository": o.Repository, "branch": o.Branch,
		"commit": o.Commit, "request": o.Request, "local_path": o.LocalPath,
	} {
		if v != "" {
			m[k] = v
		}
	}
	return m
}

func pagesList(pages []adom.Page, viewerURL string) []map[string]any {
	out := make([]map[string]any, 0, len(pages))
	defaultSlug := ""
	if len(pages) > 0 {
		defaultSlug = pages[0].Slug
	}
	for _, p := range pages {
		if p.IsRoot() {
			defaultSlug = p.Slug
		}
	}
	for _, p := range pages {
		url := viewerURL
		if p.Slug != defaultSlug {
			url += "/p/" + p.Slug
		}
		renderPath := "/"
		if !p.IsRoot() {
			renderPath = "/" + p.Dir + "/"
		}
		m := map[string]any{
			"slug":        p.Slug,
			"title":       p.Title,
			"kind":        string(p.Kind),
			"dir":         p.Dir,
			"entry_file":  p.EntryFile,
			"entry_path":  p.EntryPath(),
			"render_path": renderPath,
			"url":         url,
		}
		if prefix := p.DataPrefix(); prefix != "" {
			m["data_prefix"] = prefix
		}
		if p.Template != "" {
			m["template"] = p.Template
		}
		out = append(out, m)
	}
	return out
}

func toDomainPage(in artefactport.PageInput) (artefactuc.PageInput, error) {
	files, err := toDomainFiles(in.Files)
	if err != nil {
		return artefactuc.PageInput{}, err
	}
	if strings.TrimSpace(in.Template) != "" && len(files) > 0 {
		return artefactuc.PageInput{}, validationErr("page " + in.Title + ": send either template or files, not both")
	}
	kind, err := adom.ParseArtefactKind(in.Kind)
	if err != nil {
		return artefactuc.PageInput{}, wrapDomainErr("page "+in.Title+": invalid parameter kind", adom.ErrInvalidKind)
	}
	return artefactuc.PageInput{
		Slug: in.Slug, Title: in.Title, Kind: kind, EntryFile: in.EntryFile, Template: in.Template, Files: files,
	}, nil
}

func toDomainPages(in []artefactport.PageInput) ([]artefactuc.PageInput, error) {
	out := make([]artefactuc.PageInput, 0, len(in))
	for _, p := range in {
		dp, err := toDomainPage(p)
		if err != nil {
			return nil, err
		}
		out = append(out, dp)
	}
	return out, nil
}

func (a *Adapter) pageTarget(actor domain.Actor, id string) (*adom.Actor, adom.ArtefactID, error) {
	if a.uc.PageCmds == nil {
		return nil, "", errPagesUnavailable
	}
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, "", err
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, "", err
	}
	return act, aid, nil
}

func (a *Adapter) AddPage(ctx context.Context, actor domain.Actor, in artefactport.PageAdd) (any, error) {
	act, aid, err := a.pageTarget(actor, in.ArtefactID)
	if err != nil {
		return nil, err
	}
	page, err := toDomainPage(in.Page)
	if err != nil {
		return nil, err
	}
	d, err := a.uc.PageCmds.AddPage(ctx, act, aid, page, in.Message, mcpOrigin(in.Origin))
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.publishResultMap(d), nil
}

func (a *Adapter) UpdatePage(ctx context.Context, actor domain.Actor, in artefactport.PageUpdate) (any, error) {
	act, aid, err := a.pageTarget(actor, in.ArtefactID)
	if err != nil {
		return nil, err
	}
	upd := artefactuc.UpdatePageInput{Title: in.Title, EntryFile: in.EntryFile, Message: in.Message, Origin: mcpOrigin(in.Origin)}
	if in.Kind != nil {
		k, err := adom.ParseArtefactKind(*in.Kind)
		if err != nil {
			return nil, wrapDomainErr("invalid parameter kind", adom.ErrInvalidKind)
		}
		upd.Kind = &k
	}
	d, err := a.uc.PageCmds.UpdatePage(ctx, act, aid, strings.TrimSpace(in.Slug), upd)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.publishResultMap(d), nil
}

func (a *Adapter) ReorderPages(ctx context.Context, actor domain.Actor, id string, slugs []string, message string, origin artefactport.Origin) (any, error) {
	act, aid, err := a.pageTarget(actor, id)
	if err != nil {
		return nil, err
	}
	d, err := a.uc.PageCmds.ReorderPages(ctx, act, aid, slugs, message, mcpOrigin(origin))
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.publishResultMap(d), nil
}

func (a *Adapter) DeletePage(ctx context.Context, actor domain.Actor, id, slug, message string, origin artefactport.Origin) (any, error) {
	act, aid, err := a.pageTarget(actor, id)
	if err != nil {
		return nil, err
	}
	d, err := a.uc.PageCmds.DeletePage(ctx, act, aid, strings.TrimSpace(slug), message, mcpOrigin(origin))
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.publishResultMap(d), nil
}

func (a *Adapter) ListProjects(ctx context.Context, actor domain.Actor) (any, error) {
	if a.uc.ProjectQrys == nil {
		return nil, errProjectsUnavailable
	}
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, err
	}
	list, err := a.uc.ProjectQrys.ListProjects(ctx, act)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	out := make([]map[string]any, 0, len(list))
	for _, p := range list {
		out = append(out, map[string]any{"name": p.Name, "count": p.Count})
	}
	return map[string]any{"projects": out}, nil
}
