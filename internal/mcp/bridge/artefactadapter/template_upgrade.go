package artefactadapter

import (
	"context"

	adom "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/mcp/domain"
	"github.com/JLugagne/capsilo/internal/mcp/domain/artefactport"
)

var errTemplateUpgradesUnavailable = validationErr("template updates are not available on this server")

func (a *Adapter) CheckTemplateUpdate(ctx context.Context, actor domain.Actor, id string) (any, error) {
	if a.uc.TemplateUpgrades == nil {
		return nil, errTemplateUpgradesUnavailable
	}
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, err
	}
	aid, err := parseArtefactRef(id)
	if err != nil {
		return nil, err
	}
	report, err := a.uc.TemplateUpgrades.CheckTemplateUpdate(ctx, act, aid)
	if err != nil {
		return nil, sanitizeErr(err)
	}
	pages := make([]map[string]any, 0, len(report.Pages))
	for _, p := range report.Pages {
		conflicts := make([]map[string]any, 0, len(p.Conflicts))
		for _, c := range p.Conflicts {
			conflicts = append(conflicts, map[string]any{
				"path":       c.Path,
				"kind":       string(c.Kind),
				"resolvable": c.Resolvable(),
				"binary":     c.Diff.Binary,
				"too_large":  c.Diff.TooLarge,
				"truncated":  c.Diff.Truncated,
				"diff":       unifiedText(c.Diff),
			})
		}
		page := map[string]any{
			"page":           p.Page,
			"template_key":   p.TemplateKey,
			"template_label": p.TemplateLabel,
			"status":         string(p.Status),
			"added":          nonNilList(p.Added),
			"replaced":       nonNilList(p.Replaced),
			"removed":        nonNilList(p.Removed),
			"rules_added":    nonNilList(p.RulesAdded),
			"conflicts":      conflicts,
			"db_expected":    p.DBExpected,
		}
		if p.DefaultRule != nil {
			page["default_rule"] = map[string]string{"current": p.DefaultRule.Current, "template": p.DefaultRule.Template}
		}
		pages = append(pages, page)
	}
	return map[string]any{
		"available": report.Available,
		"version":   report.Version,
		"pages":     pages,
		"truncated": report.Truncated,
	}, nil
}

func (a *Adapter) ApplyTemplateUpdate(ctx context.Context, actor domain.Actor, in artefactport.TemplateUpdateApply) (any, error) {
	if a.uc.TemplateUpgrades == nil {
		return nil, errTemplateUpgradesUnavailable
	}
	act, err := toDomainActor(actor)
	if err != nil {
		return nil, err
	}
	aid, err := parseArtefactRef(in.ArtefactID)
	if err != nil {
		return nil, err
	}
	res := make(map[string]map[string]adom.TemplateResolution, len(in.Resolutions))
	for page, paths := range in.Resolutions {
		res[page] = make(map[string]adom.TemplateResolution, len(paths))
		for p, r := range paths {
			res[page][p] = adom.TemplateResolution(r)
		}
	}
	d, err := a.uc.TemplateUpgrades.ApplyTemplateUpdate(ctx, act, aid, artefactuc.TemplateUpgradeInput{
		ExpectedVersion: in.ExpectedVersion,
		Resolutions:     res,
		Origin:          mcpOrigin(in.Origin),
	})
	if err != nil {
		return nil, sanitizeErr(err)
	}
	return a.publishResultMap(d), nil
}

func nonNilList(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
