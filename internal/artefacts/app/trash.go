package app

import (
	"context"
	"errors"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
)

const purgeBatchSize = 50

func (a *App) trashCutoff() time.Time {
	return a.now().Add(-a.trashRetention)
}

func (a *App) ListTrash(ctx context.Context, actor *domain.Actor) ([]artefactuc.TrashItem, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	if a.trashRetention <= 0 {
		return []artefactuc.TrashItem{}, nil
	}
	list, err := a.artefacts.ListTrashed(ctx, actor.UserID, a.trashCutoff())
	if err != nil {
		return nil, err
	}
	out := make([]artefactuc.TrashItem, 0, len(list))
	for _, art := range list {
		item := artefactuc.TrashItem{Artefact: art}
		if d := art.DeletedAt(); d != nil {
			item.PurgeAt = d.Add(a.trashRetention)
		}
		out = append(out, item)
	}
	return out, nil
}

func (a *App) RestoreArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) (*domain.Artefact, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	if a.trashRetention <= 0 {
		return nil, domain.ErrArtefactNotFound
	}
	if err := a.artefacts.Restore(ctx, id, actor.UserID, a.trashCutoff(), a.now()); err != nil {
		return nil, err
	}
	a.recordEvent(ctx, id, actor, domain.EventArtefactRestore, nil)
	art, err := a.artefacts.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	a.notifyArtefactChange(ctx, art, "artefact.restored", nil, nil)
	return art, nil
}

func (a *App) PurgeTrashedArtefact(ctx context.Context, actor *domain.Actor, id domain.ArtefactID) error {
	if err := requireActor(actor); err != nil {
		return err
	}
	if a.trashRetention <= 0 {
		return domain.ErrArtefactNotFound
	}
	art, err := a.artefacts.FindTrashed(ctx, id, actor.UserID, a.trashCutoff())
	if err != nil {
		return err
	}
	return a.hardDelete(ctx, art)
}

func (a *App) EmptyTrash(ctx context.Context, actor *domain.Actor) (int, error) {
	if err := requireActor(actor); err != nil {
		return 0, err
	}
	if a.trashRetention <= 0 {
		return 0, nil
	}
	list, err := a.artefacts.ListTrashed(ctx, actor.UserID, a.trashCutoff())
	if err != nil {
		return 0, err
	}
	purged := 0
	var errs error
	for _, art := range list {
		if err := a.hardDelete(ctx, art); err != nil {
			errs = errors.Join(errs, err)
			continue
		}
		purged++
	}
	return purged, errs
}

// PurgeExpiredTrash deletes for good every artefact trashed longer than the retention
// and reports how many went. A failing artefact is skipped and reported in the joined
// error; the next run retries it.
func (a *App) PurgeExpiredTrash(ctx context.Context) (int, error) {
	if a.trashRetention <= 0 {
		return 0, nil
	}
	purged := 0
	var errs error
	for {
		batch, err := a.artefacts.ListTrashedBefore(ctx, a.trashCutoff(), purgeBatchSize)
		if err != nil {
			return purged, errors.Join(errs, err)
		}
		failed := false
		for _, art := range batch {
			if err := a.hardDelete(ctx, art); err != nil {
				errs = errors.Join(errs, err)
				failed = true
				continue
			}
			purged++
		}
		if failed || len(batch) < purgeBatchSize {
			return purged, errs
		}
	}
}
