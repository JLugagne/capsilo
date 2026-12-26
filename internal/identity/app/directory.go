package app

import (
	"context"
	"encoding/base64"
	"strings"

	"github.com/JLugagne/capsilo/internal/identity/domain"
	"github.com/JLugagne/capsilo/internal/identity/domain/usecases/authuc"
)

const (
	defaultUserPage = 50
	maxUserPage     = 100
	maxUserQuery    = 200
)

func (a *App) ListUsers(ctx context.Context, query, cursor string, limit int) (authuc.UserPage, error) {
	query = strings.TrimSpace(query)
	if r := []rune(query); len(r) > maxUserQuery {
		query = string(r[:maxUserQuery])
	}
	if limit <= 0 {
		limit = defaultUserPage
	}
	limit = min(limit, maxUserPage)
	afterEmail, afterID, err := decodeUserCursor(cursor)
	if err != nil {
		return authuc.UserPage{}, err
	}
	users, err := a.users.ListPage(ctx, query, afterEmail, afterID, limit+1)
	if err != nil {
		return authuc.UserPage{}, err
	}
	page := authuc.UserPage{Users: users}
	if len(users) > limit {
		page.Users = users[:limit]
		last := page.Users[limit-1]
		page.NextCursor = encodeUserCursor(last.Email(), last.ID())
	}
	return page, nil
}

func encodeUserCursor(email string, id domain.UserID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(email + "\n" + string(id)))
}

func decodeUserCursor(cursor string) (string, domain.UserID, error) {
	if cursor == "" {
		return "", "", nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return "", "", domain.ErrInvalidID
	}
	email, id, ok := strings.Cut(string(raw), "\n")
	if !ok || id == "" {
		return "", "", domain.ErrInvalidID
	}
	return email, domain.UserID(id), nil
}
