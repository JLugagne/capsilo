package app

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/JLugagne/capsilo/internal/artefacts/domain"
)

func (a *App) ListShares(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID) ([]*domain.Share, error) {
	if _, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleOwner); err != nil {
		return nil, err
	}
	return a.shares.ListByArtefact(ctx, artefactID)
}

func (a *App) SearchShareCandidates(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, query string) ([]domain.ShareCandidate, error) {
	if _, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleOwner); err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) < 2 {
		return []domain.ShareCandidate{}, nil
	}
	if runes := []rune(query); len(runes) > 100 {
		query = string(runes[:100])
	}

	needle := strings.ToLower(query)

	// Groups come from the actor's own groups; a member may only see and share with groups
	// they belong to, never the whole directory.
	seen := make(map[string]struct{}, len(actor.Groups))
	groupNames := make([]string, 0, len(actor.Groups))
	for _, g := range actor.Groups {
		if _, ok := seen[g]; ok {
			continue
		}
		if !strings.Contains(strings.ToLower(g), needle) {
			continue
		}
		seen[g] = struct{}{}
		groupNames = append(groupNames, g)
	}
	sort.Strings(groupNames)
	if len(groupNames) > 8 {
		groupNames = groupNames[:8]
	}

	users, err := a.identity.SearchDirectory(ctx, query, 8)
	if err != nil {
		return nil, err
	}

	out := make([]domain.ShareCandidate, 0, len(groupNames)+len(users))
	for _, g := range groupNames {
		out = append(out, domain.ShareCandidate{
			PrincipalType: domain.PrincipalGroup,
			Principal:     g,
			Label:         g,
			Detail:        "",
		})
	}
	// The same email may exist once per identity provider: suggest it only once.
	seenEmails := make(map[string]struct{}, len(users))
	for _, u := range users {
		key := strings.ToLower(u.Email)
		if _, ok := seenEmails[key]; ok {
			continue
		}
		seenEmails[key] = struct{}{}
		label := strings.TrimSpace(u.DisplayName)
		if label == "" {
			label = u.Email
		}
		out = append(out, domain.ShareCandidate{
			PrincipalType: domain.PrincipalUser,
			Principal:     u.Email,
			Label:         label,
			Detail:        u.Email,
		})
	}
	return out, nil
}

func (a *App) SetShare(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, principalType domain.PrincipalType, principalIdentifier string, role domain.Role) (*domain.Share, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleOwner)
	if err != nil {
		return nil, err
	}
	principalID := strings.TrimSpace(principalIdentifier)
	principalLabel := principalID

	if principalType == domain.PrincipalGroup {
		// A member may only share with groups they belong to.
		if !slices.Contains(actor.Groups, principalID) {
			return nil, domain.ErrGroupNotMember
		}
	}

	if principalType == domain.PrincipalUser {
		// Allow specifying a user either by email or by UUID.
		if strings.Contains(principalID, "@") {
			u, err := a.identity.FindUserByEmail(ctx, principalID)
			if err != nil {
				return nil, err
			}
			principalID = string(u.ID)
			principalLabel = u.Email
		} else {
			uid, err := domain.ParseUserID(principalID)
			if err != nil {
				return nil, domain.ErrUserNotFound
			}
			u, err := a.identity.FindUserByID(ctx, uid)
			if err != nil {
				return nil, err
			}
			principalID = string(u.ID)
			principalLabel = u.Email
		}
	}

	sh, err := domain.NewShare(artefactID, principalType, principalID, principalLabel, role, actor.UserID, a.now())
	if err != nil {
		return nil, err
	}
	if err := a.shares.Upsert(ctx, sh); err != nil {
		return nil, err
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventShareSet, map[string]string{
		"principal_type": string(sh.PrincipalType()),
		"principal":      principalLabel,
		"role":           string(sh.Role()),
	})
	a.afterShare(ctx, art, actor, sh)
	a.notifyArtefactChange(ctx, art, "share.set", nil, nil)
	return sh, nil
}

func (a *App) RemoveShare(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, principalType domain.PrincipalType, principalID string) error {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleOwner)
	if err != nil {
		return err
	}
	principalID = strings.TrimSpace(principalID)
	label := a.shareLabel(ctx, artefactID, principalType, principalID)
	if err := a.shares.Delete(ctx, artefactID, principalType, principalID); err != nil {
		return err
	}
	a.recordEvent(ctx, artefactID, actor, domain.EventShareRemove, map[string]string{
		"principal_type": string(principalType),
		"principal":      label,
	})
	a.afterUnshare(ctx, artefactID, principalType, principalID)
	// The removed principal is no longer in the share list: target it explicitly so
	// its dashboard drops the artefact without a manual refresh.
	switch principalType {
	case domain.PrincipalUser:
		a.notifyArtefactChange(ctx, art, "share.removed", []string{principalID}, nil)
	case domain.PrincipalGroup:
		a.notifyArtefactChange(ctx, art, "share.removed", nil, []string{principalID})
	default:
		a.notifyArtefactChange(ctx, art, "share.removed", nil, nil)
	}
	return nil
}

func (a *App) shareLabel(ctx context.Context, artefactID domain.ArtefactID, principalType domain.PrincipalType, principalID string) string {
	if a.events == nil {
		return principalID
	}
	shares, err := a.shares.ListByArtefact(ctx, artefactID)
	if err != nil {
		return principalID
	}
	for _, sh := range shares {
		if sh.PrincipalType() == principalType && sh.PrincipalID() == principalID && sh.PrincipalLabel() != "" {
			return sh.PrincipalLabel()
		}
	}
	return principalID
}

func (a *App) SetPublicAccess(ctx context.Context, actor *domain.Actor, artefactID domain.ArtefactID, change domain.PublicAccessChange) (*domain.Artefact, error) {
	art, _, err := a.authorizeArtefact(ctx, actor, artefactID, domain.RoleOwner)
	if err != nil {
		return nil, err
	}
	policy, err := a.publicAccessPolicy(ctx)
	if err != nil {
		return nil, err
	}
	change.GrantRestricted = !policy.MayGrant(actor.Groups)
	if err := art.SetPublicAccess(change, a.now()); err != nil {
		return nil, err
	}
	if err := a.artefacts.Update(ctx, art); err != nil {
		return nil, err
	}
	details := map[string]string{
		"public_access": string(art.PublicAccess()),
		"org_access":    string(art.OrgAccess()),
	}
	if exp := art.PublicAccessExpiresAt(); exp != nil {
		details["expires_at"] = exp.UTC().Format(time.RFC3339)
	}
	a.recordEvent(ctx, art.ID(), actor, domain.EventPublicAccessSet, details)
	a.notifyArtefactChange(ctx, art, "artefact.public_access", nil, nil)
	return art, nil
}
