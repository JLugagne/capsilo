package controladapter_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/bridge/controladapter"
	"github.com/JLugagne/capsilo/internal/admin/domain"
	artdomain "github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	iddomain "github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeInstance struct {
	artefactuc.InstanceAdmin
	setPolicyFn    func(ctx context.Context, mode string, groups []string) (artdomain.PublicAccessPolicy, error)
	usersStorageFn func(ctx context.Context, users []artdomain.UserID) (map[artdomain.UserID]artdomain.UserStorage, error)
	setQuotaFn     func(ctx context.Context, user artdomain.UserID, maxBytes int64) error
}

func (f *fakeInstance) SetPublicAccessPolicy(ctx context.Context, mode string, groups []string) (artdomain.PublicAccessPolicy, error) {
	if f.setPolicyFn == nil {
		panic("fakeInstance.setPolicyFn not set")
	}
	return f.setPolicyFn(ctx, mode, groups)
}

func (f *fakeInstance) UsersStorage(ctx context.Context, users []artdomain.UserID) (map[artdomain.UserID]artdomain.UserStorage, error) {
	if f.usersStorageFn == nil {
		panic("fakeInstance.usersStorageFn not set")
	}
	return f.usersStorageFn(ctx, users)
}

func (f *fakeInstance) SetUserQuota(ctx context.Context, user artdomain.UserID, maxBytes int64) error {
	if f.setQuotaFn == nil {
		panic("fakeInstance.setQuotaFn not set")
	}
	return f.setQuotaFn(ctx, user, maxBytes)
}

type fakeDirectory struct {
	authuc.UserDirectoryAdmin
	findFn func(ctx context.Context, id iddomain.UserID) (*iddomain.User, error)
	listFn func(ctx context.Context, query, cursor string, limit int) (authuc.UserPage, error)
}

func (f *fakeDirectory) FindUserByID(ctx context.Context, id iddomain.UserID) (*iddomain.User, error) {
	if f.findFn == nil {
		panic("fakeDirectory.findFn not set")
	}
	return f.findFn(ctx, id)
}

func (f *fakeDirectory) ListUsers(ctx context.Context, query, cursor string, limit int) (authuc.UserPage, error) {
	if f.listFn == nil {
		panic("fakeDirectory.listFn not set")
	}
	return f.listFn(ctx, query, cursor, limit)
}

const userID = "0190f1f2-0000-7000-8000-000000000042"

func TestPolicyErrorsKeepTheirCode(t *testing.T) {
	p := controladapter.NewPolicy(&fakeInstance{setPolicyFn: func(context.Context, string, []string) (artdomain.PublicAccessPolicy, error) {
		return artdomain.PublicAccessPolicy{}, artdomain.ErrInvalidPublicAccessMode
	}})
	_, err := p.Set(context.Background(), domain.PublicAccessPolicy{Mode: "x"})
	require.ErrorIs(t, err, domain.ErrValidation)
	var derr *domain.Error
	require.ErrorAs(t, err, &derr)
	assert.Equal(t, "INVALID_PUBLIC_ACCESS_MODE", derr.Code)
}

func TestQuotasReportEffectiveFiguresAndRejectMalformedIDs(t *testing.T) {
	override := int64(0)
	q := controladapter.NewQuotas(&fakeInstance{
		usersStorageFn: func(_ context.Context, users []artdomain.UserID) (map[artdomain.UserID]artdomain.UserStorage, error) {
			assert.Equal(t, []artdomain.UserID{userID}, users, "malformed ids never reach the artefacts context")
			return map[artdomain.UserID]artdomain.UserStorage{
				userID: {Usage: artdomain.StorageUsage{Files: 10, DocDB: 5}, Quota: 0, Override: &override},
			}, nil
		},
		setQuotaFn: func(context.Context, artdomain.UserID, int64) error { return artdomain.ErrInvalidUserQuota },
	})
	figures, err := q.Storage(context.Background(), []string{userID, "not-a-uuid"})
	require.NoError(t, err)
	assert.Equal(t, map[string]domain.StorageFigures{userID: {UsageBytes: 15, QuotaBytes: 0, Override: &override}}, figures)

	assert.ErrorIs(t, q.Set(context.Background(), "nope", 1), domain.ErrUserNotFound)
	assert.ErrorIs(t, q.Set(context.Background(), userID, -1), domain.ErrValidation)
}

func TestDirectoryExposesEmailAndNameOnly(t *testing.T) {
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	u := iddomain.ReconstituteUser(userID, "oidc", "sub", "ada@example.com", "Ada", []string{"secret-group"}, now, now)
	d := controladapter.NewDirectory(&fakeDirectory{
		findFn: func(_ context.Context, id iddomain.UserID) (*iddomain.User, error) {
			if id == userID {
				return u, nil
			}
			return nil, iddomain.ErrUserNotFound
		},
		listFn: func(_ context.Context, query, cursor string, limit int) (authuc.UserPage, error) {
			if cursor == "bad" {
				return authuc.UserPage{}, iddomain.ErrInvalidID
			}
			return authuc.UserPage{Users: []*iddomain.User{u}, NextCursor: "c"}, nil
		},
	})

	got, err := d.Find(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, domain.DirectoryUser{ID: userID, Email: "ada@example.com", DisplayName: "Ada"}, got)
	_, err = d.Find(context.Background(), "0190f1f2-0000-7000-8000-000000000099")
	assert.ErrorIs(t, err, domain.ErrUserNotFound)
	_, err = d.Find(context.Background(), "../etc")
	assert.ErrorIs(t, err, domain.ErrUserNotFound)

	list, next, err := d.List(context.Background(), "", "", 10)
	require.NoError(t, err)
	assert.Equal(t, "c", next)
	assert.Equal(t, []domain.DirectoryUser{got}, list)
	_, _, err = d.List(context.Background(), "", "bad", 10)
	assert.ErrorIs(t, err, domain.ErrValidation)
}
