package app

import (
	"context"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/uow"
)

type quotaGuard struct {
	owner  domain.UserID
	limit  int64
	data   int64
	before int64
}

func (a *App) quotaGuardFor(ctx context.Context, owner domain.UserID) (*quotaGuard, error) {
	if a.quotas == nil {
		return nil, nil
	}
	limit, err := a.quotaLimit(ctx, owner)
	if err != nil || limit == 0 {
		return nil, err
	}
	docdb, err := a.docDBBytes(ctx, []domain.UserID{owner})
	if err != nil {
		return nil, err
	}
	visitor, err := a.quotas.VisitorFileBytes(ctx, []domain.UserID{owner})
	if err != nil {
		return nil, err
	}
	return &quotaGuard{owner: owner, limit: limit, data: docdb[owner] + visitor[owner]}, nil
}

func (g *quotaGuard) begin(ctx context.Context, r uow.Repositories) error {
	if g == nil {
		return nil
	}
	if err := r.Quotas().LockOwner(ctx, g.owner); err != nil {
		return err
	}
	files, err := r.Quotas().FileBytes(ctx, []domain.UserID{g.owner})
	if err != nil {
		return err
	}
	g.before = files[g.owner]
	return nil
}

func (g *quotaGuard) verify(ctx context.Context, r uow.Repositories) error {
	if g == nil {
		return nil
	}
	files, err := r.Quotas().FileBytes(ctx, []domain.UserID{g.owner})
	if err != nil {
		return err
	}
	after := files[g.owner]
	if after > g.before && domain.Exceeds(g.limit, after+g.data) {
		return domain.ErrStorageQuotaExceeded
	}
	return nil
}

func (a *App) requireStorageHeadroom(ctx context.Context, owner domain.UserID) error {
	if a.quotas == nil {
		return nil
	}
	st, err := a.usersStorage(ctx, []domain.UserID{owner})
	if err != nil {
		return err
	}
	if s := st[owner]; s.Quota > 0 && s.Usage.Total() >= s.Quota {
		return domain.ErrStorageQuotaExceeded
	}
	return nil
}

// runWithOwnerQuotaDelta serializes storage-adding operations outside uow (such as user
// template publication) against the owner's advisory quota lock and rejects writes whose
// added bytes would exceed the owner's effective storage quota.
func (a *App) runWithOwnerQuotaDelta(ctx context.Context, owner domain.UserID, addedBytes int64, fn func() error) error {
	if a.quotas == nil || addedBytes <= 0 {
		return fn()
	}
	limit, err := a.quotaLimit(ctx, owner)
	if err != nil {
		return err
	}
	if limit == 0 {
		return fn()
	}
	docdb, err := a.docDBBytes(ctx, []domain.UserID{owner})
	if err != nil {
		return err
	}
	visitor, err := a.quotas.VisitorFileBytes(ctx, []domain.UserID{owner})
	if err != nil {
		return err
	}
	data := docdb[owner] + visitor[owner]
	if a.uow == nil {
		files, err := a.quotas.FileBytes(ctx, []domain.UserID{owner})
		if err != nil {
			return err
		}
		if domain.Exceeds(limit, files[owner]+data+addedBytes) {
			return domain.ErrStorageQuotaExceeded
		}
		return fn()
	}
	return a.uow.Do(ctx, func(txCtx context.Context, r uow.Repositories) error {
		if err := r.Quotas().LockOwner(txCtx, owner); err != nil {
			return err
		}
		files, err := r.Quotas().FileBytes(txCtx, []domain.UserID{owner})
		if err != nil {
			return err
		}
		if domain.Exceeds(limit, files[owner]+data+addedBytes) {
			return domain.ErrStorageQuotaExceeded
		}
		return fn()
	})
}

func (a *App) quotaLimit(ctx context.Context, owner domain.UserID) (int64, error) {
	overrides, err := a.quotas.Overrides(ctx, []domain.UserID{owner})
	if err != nil {
		return 0, err
	}
	var override *int64
	if v, ok := overrides[owner]; ok {
		override = &v
	}
	return domain.EffectiveQuota(a.defaultQuota, override), nil
}

func (a *App) docDBBytes(ctx context.Context, owners []domain.UserID) (map[domain.UserID]int64, error) {
	out := make(map[domain.UserID]int64, len(owners))
	if a.docdb == nil {
		return out, nil
	}
	byOwner, err := a.quotas.DocDBArtefacts(ctx, owners)
	if err != nil {
		return nil, err
	}
	var ids []domain.ArtefactID
	for _, list := range byOwner {
		ids = append(ids, list...)
	}
	if len(ids) == 0 {
		return out, nil
	}
	sizes, err := a.docdb.UsedBytes(ctx, ids)
	if err != nil {
		return nil, err
	}
	for owner, list := range byOwner {
		for _, id := range list {
			out[owner] += sizes[id]
		}
	}
	return out, nil
}

func (a *App) usersStorage(ctx context.Context, users []domain.UserID) (map[domain.UserID]domain.UserStorage, error) {
	files, err := a.quotas.FileBytes(ctx, users)
	if err != nil {
		return nil, err
	}
	docdb, err := a.docDBBytes(ctx, users)
	if err != nil {
		return nil, err
	}
	visitor, err := a.quotas.VisitorFileBytes(ctx, users)
	if err != nil {
		return nil, err
	}
	overrides, err := a.quotas.Overrides(ctx, users)
	if err != nil {
		return nil, err
	}
	out := make(map[domain.UserID]domain.UserStorage, len(users))
	for _, u := range users {
		st := domain.UserStorage{Usage: domain.StorageUsage{Files: files[u], DocDB: docdb[u], VisitorFiles: visitor[u]}}
		if v, ok := overrides[u]; ok {
			st.Override = &v
		}
		st.Quota = domain.EffectiveQuota(a.defaultQuota, st.Override)
		out[u] = st
	}
	return out, nil
}

func (a *App) MyStorage(ctx context.Context, actor *domain.Actor) (domain.UserStorage, error) {
	if err := requireActor(actor); err != nil {
		return domain.UserStorage{}, err
	}
	if a.quotas == nil {
		return domain.UserStorage{}, domain.ErrForbidden
	}
	st, err := a.usersStorage(ctx, []domain.UserID{actor.UserID})
	if err != nil {
		return domain.UserStorage{}, err
	}
	return st[actor.UserID], nil
}

func (a *App) DefaultUserQuota() int64 { return max(a.defaultQuota, 0) }

func (a *App) UsersStorage(ctx context.Context, users []domain.UserID) (map[domain.UserID]domain.UserStorage, error) {
	if a.quotas == nil {
		return nil, domain.ErrForbidden
	}
	if len(users) == 0 {
		return map[domain.UserID]domain.UserStorage{}, nil
	}
	return a.usersStorage(ctx, users)
}

func (a *App) SetUserQuota(ctx context.Context, user domain.UserID, maxBytes int64) error {
	if a.quotas == nil {
		return domain.ErrForbidden
	}
	if err := domain.ValidateUserQuota(maxBytes); err != nil {
		return err
	}
	return a.quotas.SetOverride(ctx, user, maxBytes, a.now())
}

func (a *App) DeleteUserQuota(ctx context.Context, user domain.UserID) error {
	if a.quotas == nil {
		return domain.ErrForbidden
	}
	return a.quotas.DeleteOverride(ctx, user)
}
