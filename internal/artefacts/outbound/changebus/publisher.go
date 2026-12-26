// Package changebus relays dashboard list-change events between pods through
// PostgreSQL LISTEN/NOTIFY, the same mechanism as the renderer event fan-out.
package changebus

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
	"github.com/jackc/pgx/v5/pgconn"
)

// NotifyChannel carries list-change invalidations between backend pods. Payloads stay
// under PostgreSQL's 8000-byte NOTIFY limit by splitting large audiences.
const NotifyChannel = "artefact_changes"

// maxNotifyPayload leaves room under PostgreSQL's 8000-byte limit.
const maxNotifyPayload = 7000

type dbtx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type publisher struct{ db dbtx }

// NewPublisher returns the PostgreSQL NOTIFY change publisher.
func NewPublisher(db dbtx) changepub.Publisher { return &publisher{db: db} }

func (p *publisher) PublishChange(ctx context.Context, evt changepub.Change) error {
	for _, chunk := range splitChange(evt) {
		payload, err := json.Marshal(chunk)
		if err != nil {
			return fmt.Errorf("marshal change event: %w", err)
		}
		if _, err := p.db.Exec(ctx, `SELECT pg_notify($1, $2)`, NotifyChannel, string(payload)); err != nil {
			return fmt.Errorf("pg_notify change event: %w", err)
		}
	}
	return nil
}

// splitChange splits users and groups into separate NOTIFY payloads no larger than
// maxNotifyPayload. A subscriber matching both lists may receive two events, which
// the dashboard coalesces into one reload.
func splitChange(evt changepub.Change) []changepub.Change {
	base := changepub.Change{Kind: evt.Kind, Reason: evt.Reason}
	if base.Kind == "" {
		base.Kind = changepub.KindArtefacts
	}
	users := normalizeAudience(evt.Users)
	groups := normalizeAudience(evt.Groups)
	out := append(audienceChunks(base, users, false), audienceChunks(base, groups, true)...)
	return out
}

func normalizeAudience(entries []string) []string {
	out := make([]string, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if _, ok := seen[entry]; ok {
			continue
		}
		seen[entry] = struct{}{}
		out = append(out, entry)
	}
	slices.Sort(out)
	return out
}

func audienceChunks(base changepub.Change, entries []string, asGroups bool) []changepub.Change {
	if len(entries) == 0 {
		return nil
	}
	build := func(list []string) changepub.Change {
		evt := base
		if asGroups {
			evt.Groups = list
		} else {
			evt.Users = list
		}
		return evt
	}
	fits := func(list []string) bool {
		payload, err := json.Marshal(build(list))
		return err == nil && len(payload) <= maxNotifyPayload
	}
	var out []changepub.Change
	var current []string
	flush := func() {
		if len(current) > 0 {
			out = append(out, build(current))
			current = nil
		}
	}
	for _, entry := range entries {
		trial := append(append([]string(nil), current...), entry)
		if fits(trial) {
			current = trial
			continue
		}
		flush()
		if fits([]string{entry}) {
			current = []string{entry}
		}
		// An entry that alone exceeds the NOTIFY limit is dropped rather than failing
		// the whole mutation: an invalid audience identifier cannot match a subscriber.
	}
	flush()
	return out
}
