package app

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
)

func (a *App) CreateFolder(ctx context.Context, actor *domain.Actor, parentID *domain.FolderID, name string) (*domain.Folder, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	if parentID != nil {
		if _, err := a.folders.FindByIDForOwner(ctx, *parentID, actor.UserID); err != nil {
			return nil, err
		}
	}
	f, err := domain.NewFolder(actor.UserID, parentID, name, a.now())
	if err != nil {
		return nil, err
	}
	if err := a.folders.Create(ctx, f); err != nil {
		return nil, err
	}
	a.notifyUserChange(ctx, actor.UserID)
	return f, nil
}

func (a *App) UpdateFolder(ctx context.Context, actor *domain.Actor, id domain.FolderID, name string, parentID *domain.FolderID, moveParent bool) (*domain.Folder, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	f, err := a.folders.FindByIDForOwner(ctx, id, actor.UserID)
	if err != nil {
		return nil, err
	}
	now := a.now()
	if name != "" {
		if err := f.Rename(name, now); err != nil {
			return nil, err
		}
	}
	if moveParent {
		if parentID != nil {
			// Verify ownership AND prevent cycles by walking ancestor chain.
			all, err := a.folders.ListByOwner(ctx, actor.UserID)
			if err != nil {
				return nil, err
			}
			byID := make(map[domain.FolderID]*domain.Folder, len(all))
			for _, item := range all {
				byID[item.ID()] = item
			}
			if _, ok := byID[*parentID]; !ok {
				return nil, domain.ErrFolderNotFound
			}
			cur := parentID
			for cur != nil {
				if *cur == id {
					return nil, domain.ErrFolderCycle
				}
				next := byID[*cur]
				if next == nil {
					break
				}
				cur = next.ParentID()
			}
		}
		if err := f.Move(parentID, now); err != nil {
			return nil, err
		}
	}
	if err := a.folders.Update(ctx, f); err != nil {
		return nil, err
	}
	a.notifyUserChange(ctx, actor.UserID)
	return f, nil
}

func (a *App) DeleteFolder(ctx context.Context, actor *domain.Actor, id domain.FolderID) error {
	if err := requireActor(actor); err != nil {
		return err
	}
	err := a.uow.Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		if _, err := r.Folders().FindByIDForOwner(ctx, id, actor.UserID); err != nil {
			return err
		}
		// Detach artefacts in this folder back to root so user data is never lost.
		if err := r.Artefacts().DetachFolder(ctx, id, actor.UserID); err != nil {
			return err
		}
		return r.Folders().Delete(ctx, id, actor.UserID)
	})
	if err != nil {
		return err
	}
	a.notifyUserChange(ctx, actor.UserID)
	return nil
}

func (a *App) DeleteFolderAndContents(ctx context.Context, actor *domain.Actor, id domain.FolderID) (int, error) {
	if err := requireActor(actor); err != nil {
		return 0, err
	}
	if _, err := a.folders.FindByIDForOwner(ctx, id, actor.UserID); err != nil {
		return 0, err
	}
	all, err := a.folders.ListByOwner(ctx, actor.UserID)
	if err != nil {
		return 0, err
	}
	subtree := domain.FolderSubtree(all, id)
	deleted := 0
	for _, fid := range subtree {
		arts, err := a.artefacts.ListOwned(ctx, actor.UserID, &fid, false)
		if err != nil {
			return deleted, err
		}
		for _, art := range arts {
			if err := a.DeleteArtefact(ctx, actor, art.ID()); err != nil {
				return deleted, err
			}
			deleted++
		}
	}
	err = a.uow.Do(ctx, func(ctx context.Context, r uow.Repositories) error {
		for i := len(subtree) - 1; i >= 0; i-- {
			if err := r.Artefacts().DetachFolder(ctx, subtree[i], actor.UserID); err != nil {
				return err
			}
			if err := r.Folders().Delete(ctx, subtree[i], actor.UserID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return deleted, err
	}
	a.notifyUserChange(ctx, actor.UserID)
	return deleted, nil
}

func (a *App) ListFolders(ctx context.Context, actor *domain.Actor) ([]*domain.Folder, error) {
	if err := requireActor(actor); err != nil {
		return nil, err
	}
	return a.folders.ListByOwner(ctx, actor.UserID)
}
