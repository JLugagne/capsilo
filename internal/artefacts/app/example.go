package app

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/folderrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
)

func (a *App) EnsureExamples(ctx context.Context, actor *domain.Actor) (domain.ExamplesResult, error) {
	if err := a.requireExamples(actor); err != nil {
		return domain.ExamplesResult{}, err
	}
	if !a.exampleRuns.acquire(actor.UserID) {
		return domain.ExamplesResult{}, nil
	}
	defer a.exampleRuns.release(actor.UserID)
	ctx = context.WithoutCancel(ctx)
	tpls, err := a.exampleTemplates(ctx)
	if err != nil {
		return domain.ExamplesResult{}, err
	}
	var folder *domain.Folder
	var missing []domain.Template
	if err := a.uow.Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		claimed, err := r.Examples().ClaimSeed(ctx, actor.UserID, a.now())
		if err != nil || !claimed {
			return err
		}
		if err := r.Examples().LockFolder(ctx, actor.UserID); err != nil {
			return err
		}
		live, err := r.Examples().LiveTemplateKeys(ctx, actor.UserID)
		if err != nil {
			return err
		}
		missing = missingTemplates(tpls, live)
		folder, err = examplesFolder(ctx, r.Folders(), actor.UserID, a.now())
		return err
	}); err != nil {
		return domain.ExamplesResult{}, err
	}
	if folder == nil {
		return domain.ExamplesResult{}, nil
	}
	res := a.createExamples(ctx, actor, folder.ID(), missing)
	res.Seeded = true
	a.notifyUserChange(ctx, actor.UserID)
	return res, nil
}

func (a *App) AddExamples(ctx context.Context, actor *domain.Actor) (domain.ExamplesResult, error) {
	if err := a.requireExamples(actor); err != nil {
		return domain.ExamplesResult{}, err
	}
	if !a.exampleRuns.acquire(actor.UserID) {
		return domain.ExamplesResult{}, domain.ErrExamplesInProgress
	}
	defer a.exampleRuns.release(actor.UserID)
	ctx = context.WithoutCancel(ctx)
	tpls, err := a.exampleTemplates(ctx)
	if err != nil {
		return domain.ExamplesResult{}, err
	}
	var folder *domain.Folder
	var missing []domain.Template
	restored := 0
	if err := a.uow.Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		examples := r.Examples()
		if err := examples.LockFolder(ctx, actor.UserID); err != nil {
			return err
		}
		live, err := examples.LiveTemplateKeys(ctx, actor.UserID)
		if err != nil {
			return err
		}
		missing = missingTemplates(tpls, live)
		stray, err := examples.HasRootExamples(ctx, actor.UserID)
		if err != nil {
			return err
		}
		if len(missing) == 0 && !stray {
			return nil
		}
		folder, err = examplesFolder(ctx, r.Folders(), actor.UserID, a.now())
		if err != nil || !stray {
			return err
		}
		restored, err = examples.AdoptRootExamples(ctx, actor.UserID, folder.ID())
		return err
	}); err != nil {
		return domain.ExamplesResult{}, err
	}
	if folder == nil {
		return domain.ExamplesResult{}, nil
	}
	res := a.createExamples(ctx, actor, folder.ID(), missing)
	res.Restored = restored
	if restored > 0 {
		a.notifyUserChange(ctx, actor.UserID)
	}
	return res, nil
}

func (a *App) requireExamples(actor *domain.Actor) error {
	if err := requireActor(actor); err != nil {
		return err
	}
	if a.examples == nil || a.uow == nil {
		return domain.ErrForbidden
	}
	return nil
}

func (a *App) exampleTemplates(ctx context.Context) ([]domain.Template, error) {
	entries, err := a.allTemplateEntries(ctx)
	if err != nil {
		return nil, err
	}
	return domain.ExampleTemplates(entries), nil
}

func missingTemplates(tpls []domain.Template, live map[string]bool) []domain.Template {
	var out []domain.Template
	for _, tpl := range tpls {
		if !live[tpl.Key] {
			out = append(out, tpl)
		}
	}
	return out
}

func examplesFolder(ctx context.Context, folders folderrepo.FolderRepository, owner domain.UserID, now time.Time) (*domain.Folder, error) {
	list, err := folders.ListByOwner(ctx, owner)
	if err != nil {
		return nil, err
	}
	if f := domain.FindExamplesFolder(list); f != nil {
		return f, nil
	}
	f, err := domain.NewFolder(owner, nil, domain.ExamplesFolderName, now)
	if err != nil {
		return nil, err
	}
	if err := folders.Create(ctx, f); err != nil {
		return nil, err
	}
	return f, nil
}

func (a *App) createExamples(ctx context.Context, actor *domain.Actor, folderID domain.FolderID, tpls []domain.Template) domain.ExamplesResult {
	res := domain.ExamplesResult{FolderID: folderID}
	for _, tpl := range slices.Backward(tpls) {
		err := a.createExample(ctx, actor, folderID, tpl)
		switch {
		case err == nil:
			res.Added++
		case errors.Is(err, domain.ErrExampleExists):
		default:
			logger.FromContext(ctx).Warn("artefacts: example creation failed", slog.String("template", tpl.Key))
			res.Failed = append(res.Failed, tpl.Key)
		}
	}
	slices.Reverse(res.Failed)
	return res
}

func (a *App) createExample(ctx context.Context, actor *domain.Actor, folderID domain.FolderID, tpl domain.Template) error {
	var recorded *domain.Artefact
	_, err := a.createFromTemplate(ctx, actor, tpl.Key, artefactuc.CreateFromTemplateInput{
		Title:       tpl.Label,
		Description: domain.ExampleDescription(tpl.Label),
		FolderID:    &folderID,
		Origin:      domain.Origin{Source: domain.OriginExample},
	}, func(ctx context.Context, r uow.Repositories, art *domain.Artefact) error {
		if err := r.Examples().Record(ctx, actor.UserID, tpl.Key, art.ID(), a.now()); err != nil {
			return err
		}
		recorded = art
		return nil
	})
	if err == nil || recorded == nil {
		return err
	}
	return errors.Join(err, a.discardExample(ctx, recorded, tpl.DBEnabled))
}

func (a *App) discardExample(ctx context.Context, art *domain.Artefact, dbEnabled bool) error {
	if dbEnabled && a.docdb != nil {
		if err := a.docdb.Drop(ctx, art.ID()); err != nil {
			return err
		}
	}
	if err := a.purgeArtefactRows(ctx, art.ID()); err != nil && !errors.Is(err, domain.ErrArtefactNotFound) {
		return err
	}
	return nil
}
