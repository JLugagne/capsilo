package pgadapter

import (
	"context"
	"encoding/json"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/eventrepo"
)

type eventRepository struct{ db DBTX }

func NewEventRepository(db DBTX) eventrepo.EventRepository { return &eventRepository{db: db} }

func (r *eventRepository) Record(ctx context.Context, ev domain.Event) error {
	details := ev.Details
	if details == nil {
		details = map[string]string{}
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return wrap("marshal event details", err)
	}
	var actorID *string
	if ev.ActorID != "" {
		id := string(ev.ActorID)
		actorID = &id
	}
	if _, err := r.db.Exec(ctx, `INSERT INTO artefacts_events (id, artefact_id, actor_id, actor_name, action, details, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		string(ev.ID), string(ev.ArtefactID), actorID, ev.ActorName, string(ev.Action), raw, ev.CreatedAt); err != nil {
		return wrap("insert event", err)
	}
	return nil
}

func (r *eventRepository) List(ctx context.Context, artefactID domain.ArtefactID, before *domain.EventID, limit int) ([]domain.Event, error) {
	var cursor *string
	if before != nil {
		c := string(*before)
		cursor = &c
	}
	rows, err := r.db.Query(ctx, `SELECT id::text, artefact_id::text, COALESCE(actor_id::text, ''), actor_name, action, details, created_at
		FROM artefacts_events
		WHERE artefact_id = $1 AND ($2::uuid IS NULL OR id < $2::uuid)
		ORDER BY id DESC
		LIMIT $3`, string(artefactID), cursor, limit)
	if err != nil {
		return nil, wrap("list events", err)
	}
	defer rows.Close()
	out := []domain.Event{}
	for rows.Next() {
		var (
			ev                         domain.Event
			id, artID, actorID, action string
			raw                        []byte
		)
		if err := rows.Scan(&id, &artID, &actorID, &ev.ActorName, &action, &raw, &ev.CreatedAt); err != nil {
			return nil, wrap("scan event", err)
		}
		ev.ID, ev.ArtefactID, ev.ActorID, ev.Action = domain.EventID(id), domain.ArtefactID(artID), domain.UserID(actorID), domain.EventAction(action)
		if err := json.Unmarshal(raw, &ev.Details); err != nil {
			return nil, wrap("unmarshal event details", err)
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap("iterate events", err)
	}
	return out, nil
}

func (r *eventRepository) Purge(ctx context.Context, before time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM artefacts_events WHERE created_at < $1`, before)
	if err != nil {
		return 0, wrap("purge events", err)
	}
	return tag.RowsAffected(), nil
}
