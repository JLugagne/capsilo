---
watches:
  - "internal/renderer/**"
ignore:
  - "**/*_test.go"
  - "**/testdata/**"
  - "**/*test/**"
  - "**/migrations/**"
  - "internal/renderer/inbound/http/libs/**"
hash_mode: surface
code_hash: sha256:f9e5b3e9a160588bcde41bce56f1a5c1abd5f26fe27c34ad6d707f5c77e2d07a
---
# Renderer bounded context

## Role
Serves artefact content on per-artefact origins (`<uuid>.<artefact_host>`), provides the app-host Host-Shell APIs (`/_r/<uuid>/*`), the shared CDN host (`cdn.<artefact_host>`), runtime injection, CSP, capability-token admission, WebSocket live reload/presence, and CRDT/DocumentDB/files proxying.

## Layout
- Domain: `internal/renderer/domain/host.go` (CSP, host parsing), `anon.go`, `unlock.go`, `feed.go`, `presence.go`, `crdt.go`, `errors.go`
- Ports: `internal/renderer/domain/artefactport/artefact.go`, `internal/renderer/domain/identityport/identity.go`, `internal/renderer/domain/eventbus/eventbus.go`
- App: `internal/renderer/app/app.go`
- Inbound HTTP: `internal/renderer/inbound/http/handler.go`, `internal/renderer/inbound/http/files.go`, `internal/renderer/inbound/http/cdn.go`, `internal/renderer/inbound/http/hub.go`, `internal/renderer/inbound/http/caching.go`, `internal/renderer/inbound/http/anonlimit.go`, `internal/renderer/inbound/http/runtime.js`
- Outbound: `internal/renderer/outbound/pglistener/listener.go`, `internal/renderer/outbound/pglistener/publisher.go`
- Composition root: `internal/renderer/init.go`; embedded runtime/lib assets: `internal/renderer/inbound/http/libs/`

## Public contracts and wiring
- `renderer.New` takes identity render-auth ports, artefact render ports, listen DSN, config and master key; `WrapRouter` dispatches artefact hosts and app-host `/_r/*` to the handler and everything else to the SPA fallback.
- Three host classes: artefact host serves only GET/HEAD `/t/<token>/...` (including `_files/`) and `/_runtime/...`; CDN host serves only `/libs/`; app host serves Host-Shell APIs under `/_r/<id>/_auth/exchange|_auth/me|_ws|_db/*|_files/*`.
- `BuildArtefactCSP` in `internal/renderer/domain/host.go` locks every fetch directive to the render token prefix plus the CDN origin; invariants are enumerated in `docs/project/guardrails.md` and `docs/architecture-security.md`.
- WebSocket/CRDT/presence events originate from PostgreSQL LISTEN/NOTIFY (`pglistener`) and fan out through `hub.go`.

## Non-obvious gotchas
- Never widen the CSP, sandbox attributes, Host-Shell RPC allow-list, or proxy `/api/v1/*`, `/auth/*`, `/oauth/*`, `/mcp` from artefacts.
- `runtime.js` and `inbound/http/libs/` are embedded runtime assets; changes affect every artefact and require build/web verification and security review.
- Only `POST /_r/<id>/_auth/exchange` may set the single `__Secure-capsilo_unlock` cookie after a correct public-link password; it must never be set on artefact/CDN hosts or other routes.
- Paths containing dot segments, empty segments or encoded separators must return `404`, never be cleaned/redirected.
- `handler.MatchesRequest` decides host/route ownership; preserve the boundary between app host, artefact hosts, and CDN host.
