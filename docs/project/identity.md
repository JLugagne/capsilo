---
watches:
  - "internal/identity/**"
ignore:
  - "**/*_test.go"
  - "**/testdata/**"
  - "**/*test/**"
  - "**/migrations/**"
hash_mode: surface
code_hash: sha256:9e7c81aebd655223f011237a888e5a2ab72c2321f969afc263ccf4d00eeb720b
---
# Identity bounded context

## Role
Handles authentication and authorization primitives: local/dev login, OIDC and SAML 2.0 SSO, group sync, host-only cookie sessions, OAuth 2.1 + PKCE for MCP, personal access tokens (PATs), render tickets, and HTTP guards (`RequireUser`, `OptionalUser`, `RequireAdmin`, `RequireBearer`).

## Layout
- Domain: `internal/identity/domain/user.go`, `internal/identity/domain/session.go`, `internal/identity/domain/security_event.go`, `internal/identity/domain/admin.go`, `internal/identity/domain/sso/sso.go`, repositories under `internal/identity/domain/repositories/`
- Use cases: `internal/identity/domain/usecases/authuc/auth.go`
- App: `internal/identity/app/app.go`, `internal/identity/app/auth.go`, `internal/identity/app/oauth.go`, `internal/identity/app/pat.go`, `internal/identity/app/render_auth.go`, `internal/identity/app/directory.go`, `internal/identity/app/security_events.go`
- Inbound HTTP: `internal/identity/inbound/http/router.go`, `internal/identity/inbound/http/commands/commands.go`, `internal/identity/inbound/http/queries/queries.go`, `internal/identity/inbound/http/shared/shared.go`
- Outbound: `internal/identity/outbound/pgadapter/repositories.go`, `internal/identity/outbound/pgadapter/security_events.go`, `internal/identity/outbound/oidcadapter/oidc.go`, `internal/identity/outbound/samladapter/saml.go`, `internal/identity/outbound/samladapter/store.go`
- Composition root: `internal/identity/init.go`
- Migration: `internal/identity/outbound/pgadapter/migrations/`

## Public contracts and wiring
- `identity.Module` exposes `AuthQueries`, `RenderAuthCommands`, `RenderAuthQueries`, `InstanceStatsQueries`, `UserDirectory`, and the middleware constructors to `cmd/capsilo/root.go`.
- `RequireUser` / `RequireBearer` reject `Origin: null`, cross-site cookie requests, and any artefact/CDN/foreign origin with `403`, and set `Cross-Origin-Resource-Policy: same-origin` on `/api/v1/*` and `/mcp`.
- `RequireAdmin` admits only cookie sessions of `auth.admin_groups` members (no PATs/OAuth) and is consumed by `internal/admin/init.go`.
- `NewRenderOnlyModule` wires only ticket/session repositories on the restricted frontend pool; it has zero access to users, sessions, PATs or OAuth tables.
- Single-use render tickets become render sessions and capability `asset_token`s; ticket TTL is `auth.ticket_ttl` and session expiry is re-checked by the renderer.

## Non-obvious gotchas
- Admin group membership is not a content role; never add admin bypasses to artefact authorization.
- `identity_render_tickets` and `identity_render_sessions` are consumed by the frontend pod with exact narrow grants (see `internal/pkg/postgres/frontend_role.go`).
- Security events are recorded and periodically purged by `RunSecurityEventPurger`; expiry indexes are in migration 00008.
- OAuth discovery endpoints live on the backend (`/.well-known/oauth-protected-resource`, `/.well-known/oauth-authorization-server`, `/oauth/register`, `/oauth/authorize`, `/oauth/token`).
- The `__Secure-capsilo_unlock` public-link unlock cookie is signed using a key derived from `security.master_key`; rotation invalidates it (see `docs/operations.md`).
