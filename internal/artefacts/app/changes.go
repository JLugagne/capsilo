package app

import (
	"context"
	"slices"
	"time"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
	"github.com/JLugagne/capsilo/internal/artefacts/domain/publishers/changepub"
	"github.com/JLugagne/capsilo/internal/pkg/logger"
)

const changePublishTimeout = 3 * time.Second

// notifyArtefactChange publishes a dashboard invalidation to the artefact's current
// audience: its owner, direct user shares and shared groups (whose members match in
// the SSE hub). extraUsers/extraGroups cover audiences that just lost access.
func (a *App) notifyArtefactChange(ctx context.Context, art *domain.Artefact, reason string, extraUsers, extraGroups []string) {
	if a.changePublisher == nil || art == nil {
		return
	}
	users, groups := a.artefactAudience(ctx, art, extraUsers, extraGroups)
	a.publishChange(ctx, reason, users, groups)
}

func (a *App) notifyUserChange(ctx context.Context, owner domain.UserID) {
	if owner == "" {
		return
	}
	a.publishChange(ctx, "folder.changed", []string{string(owner)}, nil)
}

func (a *App) artefactAudience(ctx context.Context, art *domain.Artefact, extraUsers, extraGroups []string) ([]string, []string) {
	users := make(map[string]struct{})
	groups := make(map[string]struct{})
	if art.OwnerID() != "" {
		users[string(art.OwnerID())] = struct{}{}
	}
	add := func(set map[string]struct{}, entries []string) {
		for _, entry := range entries {
			if entry != "" {
				set[entry] = struct{}{}
			}
		}
	}
	add(users, extraUsers)
	add(groups, extraGroups)
	if a.shares != nil {
		shares, err := a.shares.ListByArtefact(ctx, art.ID())
		if err != nil {
			logger.FromContext(ctx).Warn("artefacts: list shares for change event failed", "error", err)
		} else {
			for _, sh := range shares {
				switch sh.PrincipalType() {
				case domain.PrincipalUser:
					add(users, []string{sh.PrincipalID()})
				case domain.PrincipalGroup:
					add(groups, []string{sh.PrincipalID()})
				}
			}
		}
	}
	return sortedStrings(users), sortedStrings(groups)
}

func sortedStrings(set map[string]struct{}) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for entry := range set {
		out = append(out, entry)
	}
	slices.Sort(out)
	return out
}

func (a *App) publishChange(ctx context.Context, reason string, users, groups []string) {
	if a.changePublisher == nil || (len(users) == 0 && len(groups) == 0) {
		return
	}
	// A client disconnect after the mutation commits must not suppress the refresh.
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), changePublishTimeout)
	defer cancel()
	err := a.changePublisher.PublishChange(cctx, changepub.Change{
		Kind:   changepub.KindArtefacts,
		Reason: reason,
		Users:  users,
		Groups: groups,
	})
	if err != nil {
		logger.FromContext(ctx).Warn("artefacts: publish change event failed", "error", err, "reason", reason)
	}
}
