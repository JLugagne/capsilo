// Package statsadapter bridges the admin stats ports to the identity, artefacts and
// docdb aggregate use cases.
package statsadapter

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/admin/domain"
	"github.com/JLugagne/capsilo/internal/admin/domain/statsport"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/docdb/domain/usecases/docdbuc"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
)

type Users struct{ q authuc.InstanceStatsQueries }

var _ statsport.Users = Users{}

func NewUsers(q authuc.InstanceStatsQueries) Users { return Users{q: q} }

func (u Users) UserStats(ctx context.Context, activeSince time.Time) (domain.UserStats, error) {
	c, err := u.q.UserCounts(ctx, activeSince)
	if err != nil {
		return domain.UserStats{}, err
	}
	return domain.UserStats{Total: c.Total, Active: c.Active}, nil
}

func (u Users) SecurityEventCounts(ctx context.Context, since time.Time) (map[string]int64, error) {
	c, err := u.q.SecurityEventCounts(ctx, since)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(c))
	for action, n := range c {
		out[string(action)] = n
	}
	return out, nil
}

type Artefacts struct {
	q artefactuc.InstanceStatsQueries
}

var _ statsport.Artefacts = Artefacts{}

func NewArtefacts(q artefactuc.InstanceStatsQueries) Artefacts { return Artefacts{q: q} }

func (a Artefacts) ArtefactAggregates(ctx context.Context) (domain.ArtefactAggregates, error) {
	s, err := a.q.InstanceStats(ctx)
	if err != nil {
		return domain.ArtefactAggregates{}, err
	}
	byKind := make(map[string]int64, len(s.ByKind))
	for k, n := range s.ByKind {
		byKind[string(k)] = n
	}
	events := make(map[string]int64, len(s.EventCounts))
	for action, n := range s.EventCounts {
		events[string(action)] = n
	}
	return domain.ArtefactAggregates{
		Events: events,
		Artefacts: domain.ArtefactStats{
			Total:            s.Artefacts,
			Trashed:          s.Trashed,
			ByKind:           byKind,
			DBEnabled:        s.DBEnabled,
			Versions:         s.Versions,
			LogicalBytes:     s.LogicalBytes,
			StoredBlobs:      s.StoredBlobs,
			StoredBytes:      s.StoredBytes,
			Shares:           s.Shares,
			Comments:         s.Comments,
			Webhooks:         s.Webhooks,
			Notifications:    s.Notifications,
			VisitorFiles:     s.VisitorFiles,
			VisitorFileBytes: s.VisitorFileBytes,
		},
		Exposure: domain.ExposureStats{PublicRead: s.PublicRead, PublicWrite: s.PublicWrite, Org: s.OrgAccess},
		Realtime: domain.RealtimeStats{CRDTDocs: s.CRDTDocs, CRDTBytes: s.CRDTBytes},
	}, nil
}

type DocDBs struct{ q docdbuc.InstanceStatsQueries }

var _ statsport.DocDBs = DocDBs{}

func NewDocDBs(q docdbuc.InstanceStatsQueries) DocDBs { return DocDBs{q: q} }

func (d DocDBs) DocDBStats(ctx context.Context) (domain.DocDBStats, error) {
	s, err := d.q.InstanceStats(ctx)
	if err != nil {
		return domain.DocDBStats{}, err
	}
	return domain.DocDBStats{
		Databases:       s.Databases,
		UsedBytes:       s.UsedBytes,
		QuotaBytes:      s.QuotaBytes,
		UsageBuckets:    s.UsageBuckets,
		MaxUsagePercent: s.MaxUsagePercent,
	}, nil
}
