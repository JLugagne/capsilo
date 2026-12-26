package app

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/repositories/searchrepo"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/usecases/artefactuc"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
)

const searchBackfillBatch = 50

var errSearchUnavailable = errors.New("artefacts: full-text search is not available on this pod")

func (a *App) SearchArtefacts(ctx context.Context, actor *domain.Actor, in artefactuc.SearchInput) (artefactuc.SearchPage, error) {
	if err := requireActor(actor); err != nil {
		return artefactuc.SearchPage{}, err
	}
	text, err := domain.ParseSearchQuery(in.Query)
	if err != nil {
		return artefactuc.SearchPage{}, err
	}
	offset, err := domain.DecodeSearchCursor(in.Cursor)
	if err != nil {
		return artefactuc.SearchPage{}, err
	}
	if a.search == nil {
		return artefactuc.SearchPage{}, errSearchUnavailable
	}
	limit := domain.ClampSearchLimit(in.Limit)
	nonce := rand.Text()
	start, stop := "oaHLs"+nonce, "oaHLe"+nonce
	hits, err := a.search.Search(ctx, searchrepo.Query{
		Text: text, UserID: actor.UserID, Groups: actor.Groups,
		Limit: limit + 1, Offset: offset,
		HeadlineStart: start, HeadlineStop: stop,
	})
	if err != nil {
		return artefactuc.SearchPage{}, err
	}
	now := a.now()
	page := artefactuc.SearchPage{Results: make([]artefactuc.SearchResult, 0, min(len(hits), limit))}
	for i, h := range hits {
		if i == limit {
			if next := offset + limit; next <= domain.SearchMaxOffset {
				page.NextCursor = domain.EncodeSearchCursor(next)
			}
			break
		}
		role := h.ShareRole
		if h.Artefact.OwnerID() == actor.UserID {
			role = domain.RoleOwner
		}
		role = domain.MaxRole(role, h.Artefact.OrgAccess().ToRole())
		if role == domain.RoleNone {
			continue
		}
		page.Results = append(page.Results, artefactuc.SearchResult{
			Artefact: h.Artefact,
			Role:     domain.MaxRole(role, h.Artefact.OpenPublicAccessAt(now).ToRole()),
			Rank:     h.Rank,
			Snippet:  domain.SplitHeadline(h.Headline, start, stop),
		})
	}
	return page, nil
}

// BackfillSearchIndex indexes the current version of every artefact, trashed ones
// included, that has no search entry yet (artefacts created before full-text search).
// It never overwrites an entry, so it is safe to run while artefacts are published,
// and returns how many artefacts it indexed. Failures are logged and skipped.
func (a *App) BackfillSearchIndex(ctx context.Context) (int, error) {
	if a.search == nil {
		return 0, errSearchUnavailable
	}
	var (
		after   domain.ArtefactID
		indexed int
	)
	for {
		batch, err := a.search.ListUnindexed(ctx, after, searchBackfillBatch)
		if err != nil {
			return indexed, err
		}
		for _, u := range batch {
			after = u.ID
			if err := a.indexCurrentVersion(ctx, u); err != nil {
				if ctx.Err() != nil {
					return indexed, ctx.Err()
				}
				logger.FromContext(ctx).Warn("artefacts: search backfill skipped an artefact", slog.String("artefact_id", string(u.ID)), slog.Any("error", err))
				continue
			}
			indexed++
		}
		if len(batch) < searchBackfillBatch {
			return indexed, nil
		}
	}
}

func (a *App) indexCurrentVersion(ctx context.Context, u searchrepo.Unindexed) error {
	ver, err := a.artefacts.FindVersion(ctx, u.ID, u.CurrentVersion)
	if err != nil {
		return err
	}
	files, err := a.files.ListVersionFiles(ctx, ver.ID())
	if err != nil {
		return err
	}
	return a.search.IndexMissing(ctx, u.ID, domain.SearchableText(files, u.EntryFile))
}
