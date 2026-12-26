// Package controladapter bridges the admin control ports to the artefacts instance
// administration use cases (public link policy, storage quotas) and to the identity
// user directory, translating their errors into admin errors.
package controladapter

import (
	"context"
	"errors"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/controlport"
	artdomain "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	iddomain "github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/google/uuid"
)

type Policy struct{ uc artefactuc.InstanceAdmin }

var _ controlport.Policy = Policy{}

func NewPolicy(uc artefactuc.InstanceAdmin) Policy { return Policy{uc: uc} }

func (p Policy) Get(ctx context.Context) (domain.PublicAccessPolicy, error) {
	pol, err := p.uc.PublicAccessPolicy(ctx)
	if err != nil {
		return domain.PublicAccessPolicy{}, translateArtefacts(err)
	}
	return toPolicy(pol), nil
}

func (p Policy) Set(ctx context.Context, in domain.PublicAccessPolicy) (domain.PublicAccessPolicy, error) {
	pol, err := p.uc.SetPublicAccessPolicy(ctx, in.Mode, in.Groups)
	if err != nil {
		return domain.PublicAccessPolicy{}, translateArtefacts(err)
	}
	return toPolicy(pol), nil
}

func (p Policy) Impact(ctx context.Context, mode string) (domain.PublicAccessImpact, error) {
	im, err := p.uc.PublicAccessImpact(ctx, mode)
	if err != nil {
		return domain.PublicAccessImpact{}, translateArtefacts(err)
	}
	return domain.PublicAccessImpact{Cut: im.Cut, Capped: im.Capped}, nil
}

func toPolicy(p artdomain.PublicAccessPolicy) domain.PublicAccessPolicy {
	groups := append([]string{}, p.Groups...)
	return domain.PublicAccessPolicy{Mode: string(p.Mode), Groups: groups}
}

type Quotas struct{ uc artefactuc.InstanceAdmin }

var _ controlport.Quotas = Quotas{}

func NewQuotas(uc artefactuc.InstanceAdmin) Quotas { return Quotas{uc: uc} }

func (q Quotas) DefaultQuota() int64 { return q.uc.DefaultUserQuota() }

func (q Quotas) Storage(ctx context.Context, ids []string) (map[string]domain.StorageFigures, error) {
	users := make([]artdomain.UserID, 0, len(ids))
	for _, id := range ids {
		uid, err := artdomain.ParseUserID(id)
		if err != nil {
			continue
		}
		users = append(users, uid)
	}
	st, err := q.uc.UsersStorage(ctx, users)
	if err != nil {
		return nil, translateArtefacts(err)
	}
	out := make(map[string]domain.StorageFigures, len(st))
	for id, s := range st {
		out[string(id)] = domain.StorageFigures{UsageBytes: s.Usage.Total(), QuotaBytes: s.Quota, Override: s.Override}
	}
	return out, nil
}

func (q Quotas) Set(ctx context.Context, userID string, maxBytes int64) error {
	uid, err := artdomain.ParseUserID(userID)
	if err != nil {
		return domain.ErrUserNotFound
	}
	return translateArtefacts(q.uc.SetUserQuota(ctx, uid, maxBytes))
}

func (q Quotas) Delete(ctx context.Context, userID string) error {
	uid, err := artdomain.ParseUserID(userID)
	if err != nil {
		return domain.ErrUserNotFound
	}
	return translateArtefacts(q.uc.DeleteUserQuota(ctx, uid))
}

type Directory struct{ uc authuc.UserDirectoryAdmin }

var _ controlport.Directory = Directory{}

func NewDirectory(uc authuc.UserDirectoryAdmin) Directory { return Directory{uc: uc} }

func (d Directory) List(ctx context.Context, query, cursor string, limit int) ([]domain.DirectoryUser, string, error) {
	page, err := d.uc.ListUsers(ctx, query, cursor, limit)
	if err != nil {
		return nil, "", translateIdentity(err)
	}
	out := make([]domain.DirectoryUser, 0, len(page.Users))
	for _, u := range page.Users {
		out = append(out, domain.DirectoryUser{ID: string(u.ID()), Email: u.Email(), DisplayName: u.DisplayName()})
	}
	return out, page.NextCursor, nil
}

func (d Directory) Find(ctx context.Context, id string) (domain.DirectoryUser, error) {
	if _, err := uuid.Parse(id); err != nil {
		return domain.DirectoryUser{}, domain.ErrUserNotFound
	}
	u, err := d.uc.FindUserByID(ctx, iddomain.UserID(id))
	if errors.Is(err, iddomain.ErrNotFound) {
		return domain.DirectoryUser{}, domain.ErrUserNotFound
	}
	if err != nil {
		return domain.DirectoryUser{}, translateIdentity(err)
	}
	return domain.DirectoryUser{ID: string(u.ID()), Email: u.Email(), DisplayName: u.DisplayName()}, nil
}

func translateArtefacts(err error) error {
	if err == nil {
		return nil
	}
	var aerr *artdomain.Error
	if !errors.As(err, &aerr) {
		return err
	}
	var category *domain.Error
	switch {
	case errors.Is(err, artdomain.ErrNotFound):
		category = domain.ErrNotFound
	case errors.Is(err, artdomain.ErrValidation):
		category = domain.ErrValidation
	case errors.Is(err, artdomain.ErrConflict):
		category = domain.ErrConflict
	case errors.Is(err, artdomain.ErrForbidden):
		category = domain.ErrForbidden
	default:
		return err
	}
	return domain.Wrap(category, aerr.Code, aerr.Message)
}

func translateIdentity(err error) error {
	if err == nil {
		return nil
	}
	var ierr *iddomain.Error
	if !errors.As(err, &ierr) {
		return err
	}
	var category *domain.Error
	switch {
	case errors.Is(err, iddomain.ErrNotFound):
		category = domain.ErrNotFound
	case errors.Is(err, iddomain.ErrValidation):
		category = domain.ErrValidation
	default:
		return err
	}
	return domain.Wrap(category, ierr.Code, ierr.Message)
}
