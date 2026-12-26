package app

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/JLugagne/capsilo/internal/admin/domain"
)

var modeRank = map[string]int{"off": 0, "read_only": 1, "all": 2}

func (a *App) GetPublicAccessPolicy(ctx context.Context, actor *domain.Actor) (domain.PublicAccessPolicy, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.PublicAccessPolicy{}, err
	}
	return a.policy.Get(ctx)
}

func (a *App) SetPublicAccessPolicy(ctx context.Context, actor *domain.Actor, in domain.PublicAccessPolicy) (domain.PublicAccessPolicy, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.PublicAccessPolicy{}, err
	}
	previous, err := a.policy.Get(ctx)
	if err != nil {
		return domain.PublicAccessPolicy{}, err
	}
	saved, err := a.policy.Set(ctx, in)
	if err != nil {
		return domain.PublicAccessPolicy{}, err
	}
	details := map[string]string{
		"mode":          saved.Mode,
		"previous_mode": previous.Mode,
		"groups":        strings.Join(saved.Groups, ", "),
	}
	if modeRank[saved.Mode] < modeRank[previous.Mode] {
		details["lowered"] = "true"
	}
	if !slices.Equal(saved.Groups, previous.Groups) {
		details["previous_groups"] = strings.Join(previous.Groups, ", ")
	}
	return saved, a.record(ctx, actor, domain.ActionPublicAccessPolicySet, "instance", details)
}

func (a *App) PublicAccessImpact(ctx context.Context, actor *domain.Actor, mode string) (domain.PublicAccessImpact, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.PublicAccessImpact{}, err
	}
	return a.policy.Impact(ctx, mode)
}

func (a *App) ListUserQuotas(ctx context.Context, actor *domain.Actor, query, cursor string, limit int) (domain.UserQuotaPage, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.UserQuotaPage{}, err
	}
	users, next, err := a.directory.List(ctx, query, cursor, limit)
	if err != nil {
		return domain.UserQuotaPage{}, err
	}
	ids := make([]string, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	figures, err := a.quotas.Storage(ctx, ids)
	if err != nil {
		return domain.UserQuotaPage{}, err
	}
	page := domain.UserQuotaPage{Items: make([]domain.UserQuota, 0, len(users)), NextCursor: next, DefaultQuotaBytes: a.quotas.DefaultQuota()}
	for _, u := range users {
		page.Items = append(page.Items, userQuota(u, figures[u.ID], page.DefaultQuotaBytes))
	}
	return page, nil
}

func (a *App) SetUserQuota(ctx context.Context, actor *domain.Actor, userID string, maxBytes int64) (domain.UserQuota, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.UserQuota{}, err
	}
	if maxBytes < 0 {
		return domain.UserQuota{}, domain.ErrInvalidQuota
	}
	u, err := a.directory.Find(ctx, userID)
	if err != nil {
		return domain.UserQuota{}, err
	}
	if err := a.quotas.Set(ctx, u.ID, maxBytes); err != nil {
		return domain.UserQuota{}, err
	}
	if err := a.record(ctx, actor, domain.ActionUserQuotaSet, u.ID, map[string]string{
		"email":     u.Email,
		"max_bytes": strconv.FormatInt(maxBytes, 10),
	}); err != nil {
		return domain.UserQuota{}, err
	}
	return a.userQuota(ctx, u)
}

func (a *App) DeleteUserQuota(ctx context.Context, actor *domain.Actor, userID string) (domain.UserQuota, error) {
	if err := domain.RequireAdmin(actor); err != nil {
		return domain.UserQuota{}, err
	}
	u, err := a.directory.Find(ctx, userID)
	if err != nil {
		return domain.UserQuota{}, err
	}
	if err := a.quotas.Delete(ctx, u.ID); err != nil {
		return domain.UserQuota{}, err
	}
	if err := a.record(ctx, actor, domain.ActionUserQuotaDelete, u.ID, map[string]string{"email": u.Email}); err != nil {
		return domain.UserQuota{}, err
	}
	return a.userQuota(ctx, u)
}

func (a *App) userQuota(ctx context.Context, u domain.DirectoryUser) (domain.UserQuota, error) {
	figures, err := a.quotas.Storage(ctx, []string{u.ID})
	if err != nil {
		return domain.UserQuota{}, err
	}
	return userQuota(u, figures[u.ID], a.quotas.DefaultQuota()), nil
}

func userQuota(u domain.DirectoryUser, f domain.StorageFigures, defaultQuota int64) domain.UserQuota {
	quota := f.QuotaBytes
	if f.Override == nil && quota == 0 {
		quota = defaultQuota
	}
	return domain.UserQuota{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName,
		UsageBytes: f.UsageBytes, QuotaBytes: quota, Override: f.Override,
	}
}
