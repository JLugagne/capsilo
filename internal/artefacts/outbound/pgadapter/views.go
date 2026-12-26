package pgadapter

import (
	"context"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/viewrepo"
)

type viewRepository struct{ db DBTX }

func NewViewRepository(db DBTX) viewrepo.ViewRepository { return &viewRepository{db: db} }

func (r *viewRepository) Increment(ctx context.Context, artefactID domain.ArtefactID, at time.Time) error {
	if _, err := r.db.Exec(ctx, `
		INSERT INTO artefacts_view_counts AS v (artefact_id, day, views) VALUES ($1, $2::date, 1)
		ON CONFLICT (artefact_id, day) DO UPDATE SET views = v.views + 1`,
		string(artefactID), domain.ViewDay(at).Format(time.DateOnly)); err != nil {
		return wrap("increment view count", err)
	}
	return nil
}

func (r *viewRepository) List(ctx context.Context, artefactID domain.ArtefactID, from, to time.Time) ([]domain.DailyViews, error) {
	rows, err := r.db.Query(ctx, `
		SELECT day, views FROM artefacts_view_counts
		WHERE artefact_id = $1 AND day BETWEEN $2::date AND $3::date
		ORDER BY day`,
		string(artefactID), domain.ViewDay(from).Format(time.DateOnly), domain.ViewDay(to).Format(time.DateOnly))
	if err != nil {
		return nil, wrap("list view counts", err)
	}
	defer rows.Close()
	out := []domain.DailyViews{}
	for rows.Next() {
		var d domain.DailyViews
		if err := rows.Scan(&d.Day, &d.Views); err != nil {
			return nil, wrap("scan view count", err)
		}
		d.Day = domain.ViewDay(d.Day)
		out = append(out, d)
	}
	return out, rows.Err()
}
