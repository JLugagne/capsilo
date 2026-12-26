package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
)

const templateOriginBackfillBatch = 50

var _ artefactuc.TemplateUpgrades = (*App)(nil)

type pageUpgrade struct {
	origin domain.TemplateOrigin
	tpl    domain.Template
	plan   domain.TemplatePagePlan
	index  int
}

func (a *App) CheckTemplateUpdate(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (domain.TemplateUpdateReport, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return domain.TemplateUpdateReport{}, err
	}
	report, _, _, err := a.planTemplateUpgrade(ctx, actor, art)
	return report, err
}

func (a *App) planTemplateUpgrade(ctx context.Context, actor *domain.Actor, art *domain.Artefact) (domain.TemplateUpdateReport, []*pageUpgrade, []domain.ArtefactFile, error) {
	report := domain.TemplateUpdateReport{Version: art.CurrentVersion(), Pages: []domain.TemplatePageUpdate{}}
	if a.templateOrigins == nil {
		return report, nil, nil, nil
	}
	origins, err := a.templateOrigins.List(ctx, art.ID())
	if err != nil || len(origins) == 0 {
		return report, nil, nil, err
	}
	_, files, pages, err := a.currentPages(ctx, art)
	if err != nil {
		return report, nil, nil, err
	}
	var ups []*pageUpgrade
	for _, o := range origins {
		page, ok := domain.FindTemplateOriginPage(pages, o.Page)
		if !ok {
			continue
		}
		entry := domain.TemplatePageUpdate{Page: o.Page, TemplateKey: o.TemplateKey, Status: domain.TemplateUnavailable}
		tpl, err := a.usableTemplate(ctx, actor, o.TemplateKey)
		if errors.Is(err, domain.ErrTemplateNotFound) {
			report.Pages = append(report.Pages, entry)
			continue
		}
		if err != nil {
			return report, nil, nil, err
		}
		entry.TemplateLabel = tpl.Label
		rendered := tpl.Render(o.TitleUsed)
		if domain.TemplateRevision(domain.TemplateFileHashes(rendered)) == o.BaseRevision {
			entry.Status = domain.TemplateUpToDate
			report.Pages = append(report.Pages, entry)
			continue
		}
		entry.Status = domain.TemplateUpdateAvailable
		ups = append(ups, &pageUpgrade{origin: o, tpl: tpl, plan: domain.PlanTemplateUpgrade(page, o.BaseFiles, files, rendered), index: len(report.Pages)})
		report.Pages = append(report.Pages, entry)
		report.Available = true
	}
	plans := make([]*domain.TemplatePagePlan, len(ups))
	for i, up := range ups {
		plans[i] = &up.plan
	}
	report.Truncated = domain.DiffTemplateConflicts(plans)
	for _, up := range ups {
		e := &report.Pages[up.index]
		e.Added, e.Replaced, e.Removed, e.RulesAdded, e.Conflicts = up.plan.Added, up.plan.Replaced, up.plan.Removed, up.plan.RulesAdded, up.plan.Conflicts
		e.DefaultRule = up.plan.DefaultRule
		e.DBExpected = up.tpl.DBEnabled && !art.DBEnabled()
	}
	return report, ups, files, nil
}

func (a *App) ApplyTemplateUpdate(ctx context.Context, actor *domain.Actor, id domain.ArtefactID, in artefactuc.TemplateUpgradeInput) (*artefactuc.ArtefactDetail, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, id, domain.RoleEditor)
	if err != nil {
		return nil, err
	}
	if in.ExpectedVersion <= 0 {
		return nil, domain.ErrExpectedVersionRequired
	}
	if in.ExpectedVersion != art.CurrentVersion() {
		return nil, domain.ErrStaleVersion
	}
	_, ups, files, err := a.planTemplateUpgrade(ctx, actor, art)
	if err != nil {
		return nil, err
	}
	byPage := make(map[string]*pageUpgrade, len(ups))
	for _, up := range ups {
		byPage[up.origin.Page] = up
	}
	for page, res := range in.Resolutions {
		up, ok := byPage[page]
		if !ok {
			return nil, domain.ErrInvalidTemplateResolution
		}
		if err := up.plan.ValidateResolutions(res); err != nil {
			return nil, err
		}
	}
	if len(ups) == 0 {
		return nil, domain.ErrNoTemplateUpdate
	}
	now := a.now()
	next := files
	counts := map[string]int{}
	keys := make([]string, 0, len(ups))
	labels := make([]string, 0, len(ups))
	bases := make([]domain.TemplateOrigin, 0, len(ups))
	for _, up := range ups {
		res := in.Resolutions[up.origin.Page]
		next = up.plan.Apply(next, res)
		counts["added"] += len(up.plan.Added)
		counts["replaced"] += len(up.plan.Replaced)
		counts["removed"] += len(up.plan.Removed)
		counts["rules_added"] += len(up.plan.RulesAdded)
		counts["conflicts"] += len(up.plan.Conflicts)
		counts["kept"] += up.plan.Kept(res)
		if !slices.Contains(keys, up.origin.TemplateKey) {
			keys = append(keys, up.origin.TemplateKey)
			labels = append(labels, up.tpl.Label)
		}
		base := domain.NewTemplateOrigin(art.ID(), up.origin.Page, up.origin.TemplateKey, up.origin.TitleUsed, up.plan.NextFiles, now)
		base.CreatedAt = up.origin.CreatedAt
		bases = append(bases, base)
	}
	moveBases := func(ctx context.Context, r uow.Repositories) error {
		for _, o := range bases {
			if err := r.TemplateOrigins().Put(ctx, o); err != nil {
				return err
			}
		}
		return nil
	}
	var detail *artefactuc.ArtefactDetail
	if sameAuthoredFiles(files, next) {
		if err := a.uow.Do(ctx, moveBases); err != nil {
			return nil, err
		}
		if detail, err = a.GetArtefact(ctx, actor, art.ID(), nil); err != nil {
			return nil, err
		}
	} else {
		origin := in.Origin
		origin.Source = domain.OriginTemplateUpgrade
		detail, err = a.publishWith(ctx, actor, art.ID(), artefactuc.UpdateFilesInput{
			Mode:            "replace",
			Message:         "Updated from the " + strings.Join(labels, ", ") + " template",
			Files:           next,
			ExpectedVersion: in.ExpectedVersion,
			Origin:          origin,
		}, nil, func(ctx context.Context, r uow.Repositories, _ *domain.Artefact, _ *domain.ArtefactVersion) error {
			return moveBases(ctx, r)
		}, publishOpts{allowEditorManifest: true})
		if err != nil {
			return nil, err
		}
	}
	details := map[string]string{
		"version":  strconv.Itoa(detail.Version.VersionNum()),
		"template": strings.Join(keys, ","),
	}
	for k, n := range counts {
		details[k] = strconv.Itoa(n)
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventTemplateUpgrade, details)
	return detail, nil
}

func sameAuthoredFiles(before, after []domain.ArtefactFile) bool {
	authored := make(map[string][]byte, len(before))
	for _, f := range before {
		if f.GeneratedFrom == "" {
			authored[f.Path] = f.Content
		}
	}
	if len(authored) != len(after) {
		return false
	}
	for _, f := range after {
		content, ok := authored[f.Path]
		if !ok || !bytes.Equal(content, f.Content) {
			return false
		}
	}
	return true
}

// BackfillExampleTemplateOrigins records the template origin of the examples created
// before template upgrades existed: base files are the authored files of version 1, the
// title is recovered from its <title> element when the template renders {{title}} there,
// else the current title. It never overwrites an origin, so it is safe to run on every
// backend replica at start-up, and returns how many origins it created. Artefacts that
// cannot be read (trashed, purged) are skipped.
func (a *App) BackfillExampleTemplateOrigins(ctx context.Context) (int, error) {
	if a.templateOrigins == nil {
		return 0, nil
	}
	var (
		after   domain.ArtefactID
		created int
	)
	for {
		batch, err := a.templateOrigins.ListExamplesWithoutOrigin(ctx, after, templateOriginBackfillBatch)
		if err != nil {
			return created, err
		}
		for _, e := range batch {
			after = e.ArtefactID
			ok, err := a.backfillExampleOrigin(ctx, e.ArtefactID, e.TemplateKey)
			if err != nil {
				if ctx.Err() != nil {
					return created, ctx.Err()
				}
				logger.FromContext(ctx).Warn("artefacts: template origin backfill skipped an example", slog.String("artefact_id", string(e.ArtefactID)), slog.Any("error", err))
				continue
			}
			if ok {
				created++
			}
		}
		if len(batch) < templateOriginBackfillBatch {
			return created, nil
		}
	}
}

func (a *App) backfillExampleOrigin(ctx context.Context, id domain.ArtefactID, key string) (bool, error) {
	art, err := a.artefacts.FindByID(ctx, id)
	if errors.Is(err, domain.ErrArtefactNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	ver, err := a.artefacts.FindVersion(ctx, art.ID(), 1)
	if err != nil {
		return false, err
	}
	files, err := a.files.ListVersionFiles(ctx, ver.ID())
	if err != nil {
		return false, err
	}
	title := art.Title()
	if tpl, err := a.findTemplate(ctx, key); err == nil {
		title = domain.ExampleTitleUsed(fileContent(tpl.Files, tpl.EntryFile), fileContent(files, tpl.EntryFile), title)
	} else if !errors.Is(err, domain.ErrTemplateNotFound) {
		return false, err
	}
	authored := make([]domain.ArtefactFile, 0, len(files))
	for _, f := range files {
		if f.GeneratedFrom == "" {
			authored = append(authored, f)
		}
	}
	return a.templateOrigins.PutIfAbsent(ctx, domain.NewTemplateOrigin(art.ID(), "", key, title, authored, a.now()))
}

func fileContent(files []domain.ArtefactFile, p string) []byte {
	for _, f := range files {
		if f.Path == p {
			return f.Content
		}
	}
	return nil
}
