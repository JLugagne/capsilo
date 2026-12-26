// Package converters maps identity domain values to public v1 DTOs.
package converters

import (
	"time"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
	v1 "github.com/JLugagne/capsilo/pkg/identity/http/v1"
)

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func optTS(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := ts(*t)
	return &s
}

func ToPublicUser(u *domain.User) v1.User {
	groups := u.Groups()
	if groups == nil {
		groups = []string{}
	}
	return v1.User{
		ID:          string(u.ID()),
		Provider:    u.Provider(),
		Email:       u.Email(),
		DisplayName: u.DisplayName(),
		Groups:      groups,
		CreatedAt:   ts(u.CreatedAt()),
	}
}

func ToPublicPAT(p *domain.PersonalAccessToken) v1.PAT {
	return v1.PAT{
		ID:         string(p.ID()),
		Name:       p.Name(),
		Prefix:     p.Prefix(),
		Scopes:     p.Scopes(),
		ExpiresAt:  optTS(p.ExpiresAt()),
		LastUsedAt: optTS(p.LastUsedAt()),
		RevokedAt:  optTS(p.RevokedAt()),
		CreatedAt:  ts(p.CreatedAt()),
	}
}

func ToPublicSecurityEventPage(page authuc.SecurityEventPage) v1.SecurityEventPage {
	out := v1.SecurityEventPage{Items: make([]v1.SecurityEvent, 0, len(page.Events)), NextBefore: page.NextBefore}
	for _, ev := range page.Events {
		details := ev.Details
		if details == nil {
			details = map[string]string{}
		}
		out.Items = append(out.Items, v1.SecurityEvent{
			ID:        string(ev.ID),
			Action:    string(ev.Action),
			Details:   details,
			CreatedAt: ts(ev.CreatedAt),
		})
	}
	return out
}
