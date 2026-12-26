package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/app"
	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/controlport/controlporttest"
	"github.com/JLugagne/capsilo/internal/admin/domain/repositories/auditrepo/auditrepotest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type controlsFixture struct {
	app       *app.App
	recorded  []domain.AuditEntry
	policy    domain.PublicAccessPolicy
	overrides map[string]int64
	usage     map[string]int64
	users     map[string]domain.DirectoryUser
}

func newControlsFixture() *controlsFixture {
	fx := &controlsFixture{
		policy:    domain.PublicAccessPolicy{Mode: "all", Groups: []string{}},
		overrides: map[string]int64{},
		usage:     map[string]int64{"u1": 700, "u2": 50},
		users: map[string]domain.DirectoryUser{
			"u1": {ID: "u1", Email: "ada@example.com", DisplayName: "Ada"},
			"u2": {ID: "u2", Email: "bob@example.com", DisplayName: "Bob"},
		},
	}
	fx.app = app.New(app.Deps{
		Policy: &controlporttest.MockPolicy{
			GetFn: func(context.Context) (domain.PublicAccessPolicy, error) { return fx.policy, nil },
			SetFn: func(_ context.Context, p domain.PublicAccessPolicy) (domain.PublicAccessPolicy, error) {
				fx.policy = p
				return p, nil
			},
			ImpactFn: func(_ context.Context, mode string) (domain.PublicAccessImpact, error) {
				return domain.PublicAccessImpact{Cut: 3, Capped: 1}, nil
			},
		},
		Quotas: &controlporttest.MockQuotas{
			DefaultQuotaFn: func() int64 { return 1000 },
			StorageFn: func(_ context.Context, ids []string) (map[string]domain.StorageFigures, error) {
				out := map[string]domain.StorageFigures{}
				for _, id := range ids {
					f := domain.StorageFigures{UsageBytes: fx.usage[id], QuotaBytes: 1000}
					if v, ok := fx.overrides[id]; ok {
						f.Override = &v
						f.QuotaBytes = v
					}
					out[id] = f
				}
				return out, nil
			},
			SetFn: func(_ context.Context, id string, maxBytes int64) error {
				fx.overrides[id] = maxBytes
				return nil
			},
			DeleteFn: func(_ context.Context, id string) error {
				delete(fx.overrides, id)
				return nil
			},
		},
		Directory: &controlporttest.MockDirectory{
			ListFn: func(_ context.Context, query, cursor string, limit int) ([]domain.DirectoryUser, string, error) {
				return []domain.DirectoryUser{fx.users["u1"], fx.users["u2"]}, "next", nil
			},
			FindFn: func(_ context.Context, id string) (domain.DirectoryUser, error) {
				u, ok := fx.users[id]
				if !ok {
					return domain.DirectoryUser{}, domain.ErrUserNotFound
				}
				return u, nil
			},
		},
		Audit: &auditrepotest.MockAuditRepository{RecordFn: func(_ context.Context, e domain.AuditEntry) error {
			fx.recorded = append(fx.recorded, e)
			return nil
		}},
		Now: func() time.Time { return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) },
	})
	return fx
}

func TestControlsRefuseNonAdmins(t *testing.T) {
	fx := newControlsFixture()
	ctx := context.Background()
	bob := &domain.Actor{UserID: "u2", DisplayName: "Bob"}

	_, err := fx.app.GetPublicAccessPolicy(ctx, bob)
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	_, err = fx.app.SetPublicAccessPolicy(ctx, bob, domain.PublicAccessPolicy{Mode: "off"})
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	_, err = fx.app.PublicAccessImpact(ctx, bob, "off")
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	_, err = fx.app.ListUserQuotas(ctx, bob, "", "", 0)
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	_, err = fx.app.SetUserQuota(ctx, bob, "u2", 1<<40)
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	_, err = fx.app.DeleteUserQuota(ctx, nil, "u2")
	assert.ErrorIs(t, err, domain.ErrUnauthorized)

	assert.Equal(t, "all", fx.policy.Mode)
	assert.Empty(t, fx.overrides)
	assert.Empty(t, fx.recorded)
}

func TestSetPublicAccessPolicyIsAudited(t *testing.T) {
	fx := newControlsFixture()
	p, err := fx.app.SetPublicAccessPolicy(context.Background(), admin, domain.PublicAccessPolicy{Mode: "read_only", Groups: []string{"publishers"}})
	require.NoError(t, err)
	assert.Equal(t, "read_only", p.Mode)

	require.Len(t, fx.recorded, 1)
	e := fx.recorded[0]
	assert.Equal(t, domain.ActionPublicAccessPolicySet, e.Action)
	assert.Equal(t, admin.UserID, e.ActorID)
	assert.Equal(t, "read_only", e.Details["mode"])
	assert.Equal(t, "all", e.Details["previous_mode"])
	assert.Equal(t, "true", e.Details["lowered"])
	assert.Equal(t, "publishers", e.Details["groups"])
}

func TestListUserQuotasCombinesDirectoryAndStorage(t *testing.T) {
	fx := newControlsFixture()
	fx.overrides["u2"] = 0
	page, err := fx.app.ListUserQuotas(context.Background(), admin, "a", "", 10)
	require.NoError(t, err)
	assert.Equal(t, "next", page.NextCursor)
	assert.Equal(t, int64(1000), page.DefaultQuotaBytes)
	require.Len(t, page.Items, 2)
	assert.Equal(t, domain.UserQuota{ID: "u1", Email: "ada@example.com", DisplayName: "Ada", UsageBytes: 700, QuotaBytes: 1000}, page.Items[0])
	require.NotNil(t, page.Items[1].Override)
	assert.Zero(t, *page.Items[1].Override)
	assert.Zero(t, page.Items[1].QuotaBytes, "a zero override is unlimited")
	assert.Empty(t, fx.recorded, "reads are not audited")
}

func TestUserQuotaWritesAreValidatedAndAudited(t *testing.T) {
	fx := newControlsFixture()
	ctx := context.Background()

	_, err := fx.app.SetUserQuota(ctx, admin, "u1", -5)
	assert.ErrorIs(t, err, domain.ErrInvalidQuota)
	_, err = fx.app.SetUserQuota(ctx, admin, "missing", 10)
	assert.ErrorIs(t, err, domain.ErrUserNotFound)
	assert.Empty(t, fx.recorded)

	u, err := fx.app.SetUserQuota(ctx, admin, "u1", 5000)
	require.NoError(t, err)
	assert.Equal(t, int64(5000), u.QuotaBytes)
	require.NotNil(t, u.Override)

	u, err = fx.app.DeleteUserQuota(ctx, admin, "u1")
	require.NoError(t, err)
	assert.Nil(t, u.Override)
	assert.Equal(t, int64(1000), u.QuotaBytes)

	require.Len(t, fx.recorded, 2)
	assert.Equal(t, domain.ActionUserQuotaSet, fx.recorded[0].Action)
	assert.Equal(t, "u1", fx.recorded[0].Target)
	assert.Equal(t, "5000", fx.recorded[0].Details["max_bytes"])
	assert.Equal(t, domain.ActionUserQuotaDelete, fx.recorded[1].Action)
	assert.Equal(t, "u1", fx.recorded[1].Target)
}

func TestPublicAccessImpactIsAnUnauditedAggregate(t *testing.T) {
	fx := newControlsFixture()
	im, err := fx.app.PublicAccessImpact(context.Background(), admin, "off")
	require.NoError(t, err)
	assert.Equal(t, domain.PublicAccessImpact{Cut: 3, Capped: 1}, im)
	assert.Empty(t, fx.recorded)
}
