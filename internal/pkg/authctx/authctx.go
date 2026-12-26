// Package authctx carries raw authenticated principal attributes on HTTP
// request contexts so inbound adapters in each bounded context can build
// their own domain.Actor without importing another context's domain.
package authctx

import (
	"context"
	"slices"
)

// Principal is the transport-level identity attached by auth middleware.
type Principal struct {
	UserID      string
	Email       string
	DisplayName string
	Groups      []string
	Scopes      []string
	AuthMethod  string // "session", "pat", "oauth"
	// Admin is true only for cookie sessions whose groups match the configured admin
	// groups; it never grants access to content.
	Admin bool
}

// HasScope reports whether p is authorized for scope. Browser sessions hold all user scopes.
func (p Principal) HasScope(scope string) bool {
	if p.AuthMethod == "session" {
		return true
	}
	return slices.Contains(p.Scopes, scope)
}

type ctxKey struct{}

// WithPrincipal stores a defensive copy of p on ctx.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	p.Groups = slices.Clone(p.Groups)
	p.Scopes = slices.Clone(p.Scopes)
	return context.WithValue(ctx, ctxKey{}, p)
}

// FromContext retrieves the Principal from ctx.
func FromContext(ctx context.Context) (Principal, bool) {
	if ctx == nil {
		return Principal{}, false
	}
	p, ok := ctx.Value(ctxKey{}).(Principal)
	if !ok || p.UserID == "" {
		return Principal{}, false
	}
	p.Groups = slices.Clone(p.Groups)
	p.Scopes = slices.Clone(p.Scopes)
	return p, true
}
