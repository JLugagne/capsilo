package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/app"
	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/repositories/auditrepo/auditrepotest"
	"github.com/JLugagne/capsilo/internal/admin/domain/statsport/statsporttest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var admin = &domain.Actor{UserID: "0190f1f2-0000-7000-8000-000000000001", DisplayName: "Root", Admin: true}

func TestListAuditRefusesNonAdminsAndClampsTheLimit(t *testing.T) {
	var gotLimit int
	a := app.New(app.Deps{Audit: &auditrepotest.MockAuditRepository{
		ListFn: func(_ context.Context, _ *time.Time, limit int) ([]domain.AuditEntry, error) {
			gotLimit = limit
			return []domain.AuditEntry{}, nil
		},
	}})

	_, err := a.ListAudit(context.Background(), nil, nil, 10)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)
	_, err = a.ListAudit(context.Background(), &domain.Actor{UserID: "u", DisplayName: "Bob"}, nil, 10)
	assert.ErrorIs(t, err, domain.ErrAdminRequired)
	assert.Zero(t, gotLimit, "the repository is never reached for non-admins")

	_, err = a.ListAudit(context.Background(), admin, nil, 10_000)
	require.NoError(t, err)
	assert.Equal(t, 200, gotLimit)
	_, err = a.ListAudit(context.Background(), admin, nil, 25)
	require.NoError(t, err)
	assert.Equal(t, 25, gotLimit)
}

func TestStatsAggregatesTheContextsForAdminsOnly(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	var since, eventsSince time.Time
	a := app.New(app.Deps{
		Users: &statsporttest.MockUsers{
			UserStatsFn: func(_ context.Context, s time.Time) (domain.UserStats, error) {
				since = s
				return domain.UserStats{Total: 7, Active: 3}, nil
			},
			SecurityEventCountsFn: func(_ context.Context, s time.Time) (map[string]int64, error) {
				eventsSince = s
				return map[string]int64{"login": 9}, nil
			},
		},
		Artefacts: &statsporttest.MockArtefacts{ArtefactAggregatesFn: func(context.Context) (domain.ArtefactAggregates, error) {
			return domain.ArtefactAggregates{
				Artefacts: domain.ArtefactStats{Total: 12, ByKind: map[string]int64{"code": 12}},
				Exposure:  domain.ExposureStats{PublicRead: 2},
				Realtime:  domain.RealtimeStats{CRDTDocs: 1},
				Events:    map[string]int64{"share.set": 5},
			}, nil
		}},
		DocDBs: &statsporttest.MockDocDBs{DocDBStatsFn: func(context.Context) (domain.DocDBStats, error) {
			return domain.DocDBStats{Databases: 4}, nil
		}},
		Settings: []domain.Setting{{Section: "auth", Key: "admin_groups", Value: "oa-admins"}},
		Version:  "v1.2.3",
		Now:      func() time.Time { return now },
	})

	_, err := a.Stats(context.Background(), &domain.Actor{UserID: "u"})
	require.ErrorIs(t, err, domain.ErrAdminRequired)
	_, _, err = a.Settings(context.Background(), &domain.Actor{UserID: "u"})
	require.ErrorIs(t, err, domain.ErrAdminRequired)

	st, err := a.Stats(context.Background(), admin)
	require.NoError(t, err)
	assert.Equal(t, now.Add(-30*24*time.Hour), since)
	assert.Equal(t, now, st.GeneratedAt)
	assert.Equal(t, int64(7), st.Users.Total)
	assert.Equal(t, int64(12), st.Artefacts.Total)
	assert.Equal(t, int64(2), st.Exposure.PublicRead)
	assert.Equal(t, int64(4), st.DocDB.Databases)
	assert.Equal(t, int64(1), st.Realtime.CRDTDocs)
	assert.Equal(t, now.Add(-30*24*time.Hour), eventsSince)
	assert.Equal(t, 30*24*time.Hour, st.Events.Window)
	assert.Equal(t, map[string]int64{"share.set": 5}, st.Events.Artefacts)
	assert.Equal(t, map[string]int64{"login": 9}, st.Events.Security)

	settings, version, err := a.Settings(context.Background(), admin)
	require.NoError(t, err)
	assert.Equal(t, "v1.2.3", version)
	assert.Equal(t, "oa-admins", settings[0].Value)
}
