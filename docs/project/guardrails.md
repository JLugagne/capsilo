---
watches:
  - "tests/e2e-playwright/specs/00-security-invariants.spec.ts"
  - "web/src/components/SandboxedArtefactFrame.tsx"
  - "web/src/preview.ts"
  - "web/embed.go"
  - "internal/renderer/**"
  - "internal/pkg/renderhost/**"
  - "internal/identity/inbound/http/router.go"
  - "internal/artefacts/domain/**"
  - "internal/artefacts/inbound/http/uploads/**"
ignore:
  - "**/*_test.go"
  - "**/testdata/**"
  - "**/*test/**"
  - "internal/renderer/inbound/http/libs/**"
hash_mode: surface
code_hash: sha256:1c78c5ba0ce23c4092f7e0f0ba145a3563eed5e9f952c7071bd5291791a115d4
---
# Capsilo Security & Engineering Guardrails

This repository is a security-sensitive, self-hosted interactive artefacts platform.
Every AI coding agent and contributor MUST obey the invariants below.

---

## IMMUTABLE SECURITY TESTS & SANDBOX INVARIANTS (CRITICAL)

**THE FOLLOWING RULES ARE IMMUTABLE. NO AI AGENT MAY EVER DELETE, SKIP, WEAKEN, OR BYPASS THEM WITHOUT EXPLICIT WRITTEN CONFIRMATION FROM A HUMAN DEVELOPER:**

1. **`tests/e2e-playwright/specs/00-security-invariants.spec.ts` IS IMMUTABLE**:
   - NEVER delete this file or remove any test or assertion from it.
   - NEVER add `.skip`, `.fixme`, `test.skip(...)`, or relax expected status codes / regexes.
   - If a code change breaks `00-security-invariants.spec.ts`, **the code change is wrong — fix the code, NEVER weaken the security test!**
   - Only a human developer explicitly confirming the change in writing may authorize editing or relaxing any assertion in `00-security-invariants.spec.ts`.

2. **Per-Artefact Origin Sandbox — every artefact on its OWN origin, on a DIFFERENT SITE than the app**:
   - Artefact `<id>` is served ONLY from `<id>.<server.artefact_host>` (canonical lowercase UUID label). `server.artefact_host` MUST be a different registrable domain than `server.app_host`; `config.Load` refuses same-site configurations (`internal/pkg/renderhost`). NEVER relax that check.
   - In `web/src/components/SandboxedArtefactFrame.tsx`, the artefact `<iframe>` MUST load from the `render_origin` validated by `validateRenderOrigin` (never the app origin) with EXACTLY `sandbox="allow-scripts allow-forms allow-popups allow-downloads allow-same-origin"`. `allow-same-origin` is allowed ONLY because the origin is unique and cross-site with the app. NEVER add `allow-top-navigation*`, `allow-popups-to-escape-sandbox` or `allow-modals`, and NEVER point the iframe at the app origin.
   - In `internal/renderer/domain/host.go`, `BuildArtefactCSP` MUST keep every fetch directive locked to `<render_origin>/t/<token>/` (+ `/_runtime/`) and, as the ONLY other source, the shared CDN origin `cdn.<server.artefact_host>` in `script-src`, `style-src`, `img-src`, `font-src` and `connect-src` (`worker-src` stays `<render_origin>/t/<token>/ blob:`). `script-src` may carry `'wasm-unsafe-eval'` (WebAssembly libraries) and MUST NEVER carry `'unsafe-eval'`. It MUST keep `frame-src 'none'`, `object-src 'none'`, `form-action 'none'`, `base-uri` locked, and `frame-ancestors` = the app origin only (never `'self'`).
   - `internal/renderer/inbound/http/handler.go` serves exactly three host types: artefact hosts (`<uuid>.<server.artefact_host>`) serve ONLY GET/HEAD `/t/<token>/...` and `/_runtime/...` (CORP `same-origin`, no CORS, never cookies, top-level document navigation → 303 to `<app>/a/<id>`); the CDN host (below) serves ONLY `/libs/`; the app host serves ONLY the Host-Shell APIs `/_r/{id}/_auth/exchange|_auth/me|_ws|_db/*|_files/*`. Artefact content MUST NEVER be served from the app host or the CDN host, and the app/API MUST NEVER be served from an artefact or CDN host.
   - Visitor files (bytes uploaded by visitors through `/_r/{id}/_files/*`) are served ONLY by GET/HEAD `<render_origin>/t/<token>/_files/<file-id>` on the artefact's own host (`internal/renderer/inbound/http/files.go`), after the same token check as other `/t/` files and the bucket read rules (`read_own` included), with forced headers: the type stored after server-side sniffing (allowlist in `internal/artefacts/domain/visitor_file_sniff.go`, NEVER SVG, HTML, XML or script), `X-Content-Type-Options: nosniff`, `Content-Security-Policy: sandbox; default-src 'none'`, CORP `same-origin`, `Cache-Control: private, no-cache`, `X-Robots-Tag: noindex`, `Content-Disposition: attachment` for everything but image/audio/video, and never cookies. A single `Range` (`206`/`416`) keeps every one of these headers and checks; multi-range requests get the whole body. Bucket rules are set by the OWNER only (REST, MCP, studio, or the owner's own `artefact.json`), exactly like DocumentDB rules. `_files/` is reserved in bundles. The app host and the CDN host MUST NEVER serve visitor file bytes (`/t/*` is 404 there), and visitor files add NO source to the artefact CSP.
   - The CDN host `cdn.<server.artefact_host>` (`renderhost.CDNLabel`, matched exactly by `Host.IsCDNHost`; the label `cdn` can never be an artefact id, which is always a lowercase UUID) is served by `internal/renderer/inbound/http/cdn.go`. It serves ONLY GET/HEAD of the platform's OWN static runtime libraries under `/libs/` (embedded `internal/pkg/cdnlibs`, or the operator's `CAPSILO_RUNTIME__EXTRA_LIBS_DIR`), with `Access-Control-Allow-Origin: *`, CORP `cross-origin`, `X-Content-Type-Options: nosniff`, `X-Robots-Tag: noindex`, a long immutable cache on versioned paths, and 404 for every other path (405 for other methods). It MUST NEVER serve anything user-provided: no artefact files, no TSX/JSX build outputs (they are artefact files under `/t/<token>/`), no templates, no `/t/`, `/_r/`, app or API paths, and it MUST NEVER read or set cookies. Every artefact can script it, so anything served there runs in every artefact.
   - The CDN origin and `'wasm-unsafe-eval'` exist ONLY in the artefact CSP: the SPA CSP (`web/embed.go`) MUST NOT list the CDN host (no `script-src`, `worker-src` or `connect-src`) and MUST NEVER allow `'unsafe-eval'` or `'wasm-unsafe-eval'`.
   - The SPA (`web/embed.go`) MUST send `frame-ancestors 'none'` + `X-Frame-Options: DENY` and `frame-src` = the artefact wildcard only.
   - The trusted Host Shell MUST authenticate the `MessageChannel` handshake via `ev.source === iframeRef.current?.contentWindow` AND `ev.origin === render_origin`, bind every RPC strictly to `props.artefactId`, use `credentials: 'omit'`, keep the `tab_token` out of the artefact, and NEVER proxy `/api/v1/*`, `/auth/*`, `/oauth/*`, or `/mcp`. The runtime (`runtime.js`) MUST post its bridge port only to the app origin (never `'*'`).
   - **Single exception to `credentials: 'omit'` (confirmed in writing by the human developer, 2026-12-16)**: ONLY the Host Shell's public-link exchange (`POST /_r/{id}/_auth/exchange` without a ticket, never triggered by the artefact) may use `credentials: 'include'`, so the browser sends the unlock cookie of §3 (it also attaches the app session cookie, `Path=/`, which the renderer NEVER reads); if it is refused (generic `401 UNAUTHORIZED`), the Host Shell retries once with `credentials: 'omit'`. Ticket and preview exchanges and every other `/_r/*` call keep `credentials: 'omit'`.
   - The ONLY app API calls an artefact can cause are exports (`__artefact.export`, RPC `export:start`): the Host Shell itself calls `POST /api/v1/artefacts/{props.artefactId}/exports` and, for `slides.json` decks, `GET /api/v1/artefacts/{props.artefactId}/export.pptx`, for signed-in sessions only (anonymous sessions are refused before any request). The artefact chooses ONLY the format (`pdf` | `pptx`); the page and the version come from the Host Shell, and the artefact receives ONLY an opaque ticket and the file name, never an API response body. Both endpoints stay behind `RequireUser` (read access, `404` otherwise, rate limited per user) and refuse `Origin: null`, artefact, CDN and foreign origins. NEVER widen this to other endpoints or let the artefact pass ids, paths or query parameters.

3. **Backend rejection of sandbox and artefact origins**:
   - `internal/identity/inbound/http/router.go` (`RequireUser` & `RequireBearer`) MUST reject `Origin: null` and ANY artefact origin (`*.<artefact_host>`, with or without a bearer) with `403`, reject cookie requests with `Sec-Fetch-Site: cross-site`, and emit `Cross-Origin-Resource-Policy: same-origin` on all `/api/v1/*` and `/mcp` endpoints.
   - `internal/renderer/inbound/http/handler.go` MUST reject `Origin: null`, artefact origins and foreign origins on `/_r/{id}/_auth/exchange`, `/_r/{id}/_auth/me`, `/_r/{id}/_db/*`, `/_r/{id}/_files/*`, and `/_r/{id}/_ws`, and MUST NEVER set cookies on `/_r/*` or on artefact hosts.
   - **Single exception to "never set cookies on `/_r/*`" (confirmed in writing by the human developer, 2026-12-16)**: a SUCCESSFUL public-link password exchange on `POST /_r/{id}/_auth/exchange` (app host only) sets exactly one cookie, `__Secure-capsilo_unlock`, with `HttpOnly`, `Secure`, `SameSite=Strict`, `Path=/_r/<id>/_auth/exchange` (canonical lowercase id), NO `Domain`, and `Max-Age` = min(7 days, time left before the public link expires). It is never set on a failed exchange, on any other route, on artefact hosts or on the CDN host. The only other `Set-Cookie` allowed is the same cookie cleared (empty value, `Max-Age=0`, same name, path and flags) when a received unlock cookie is refused. The origin checks (`Origin: null`, artefact, CDN and foreign origins, a present `Sec-Fetch-Site` other than `same-origin`) run BEFORE the cookie is read, and that handler reads no other cookie.

3b. **Capability URLs (presigned uploads & preview links)**:
   - `POST /api/v1/uploads/{token}` (`internal/artefacts/inbound/http/uploads`) is authenticated ONLY by its single-use URL token and is mounted outside `RequireUser`. It MUST refuse every request carrying an `Origin` header (including `null`, artefact origins and the app origin) or a `Sec-Fetch-Site` other than `none`, BEFORE looking the token up; it MUST NEVER read or set cookies, MUST send `Cross-Origin-Resource-Policy: same-origin` and `Cache-Control: no-store`, and MUST answer `404` for invalid, expired and used tokens alike. Only the token SHA-256 is stored (`artefacts_upload_grants`, never granted to the renderer role); the editor role and current groups are re-checked when the grant is consumed. The token MUST stay redacted from request logs and excluded from gateway access logs.
   - Preview tickets (MCP `create_preview_url`) MUST stay single-use, read-only (role `read`, whatever the issuer's role) and short-lived, and MUST travel only in the URL fragment (`#capsilo-preview=`), never in a path or query. The SPA (`web/src/preview.ts`) MUST strip the fragment before rendering and exchange it once via `/_r/{id}/_auth/exchange`; the ticket MUST NEVER be passed to the artefact frame.

3c. **Public access guardrails**:
   - Anonymous WRITE access (`public_access = contribute`) MUST require an explicit confirmation (`confirm_anonymous_write`, a checkbox in the UI) and MUST always expire (24h by default, at most 30 days). Expired public access MUST be enforced as `none` everywhere it is evaluated (`domain.PublicAccessAt`, `AuthorizeAt`, renderer public checks, listings). NEVER add a way to grant non-expiring anonymous writes.
   - Anonymous DocumentDB writes on the renderer MUST stay rate limited per client and per artefact.
   - The SPA and every renderer response MUST send `X-Robots-Tag: noindex`.
   - Public link passwords (`PUT/DELETE /api/v1/artefacts/{id}/public-password`, owner only) are stored ONLY as an argon2id PHC hash (`public_password_hash`) that NO API ever returns. The password travels ONLY in the JSON body of `/_r/{id}/_auth/exchange` (never a URL, log, storage or the artefact frame), answers a generic `401 UNAUTHORIZED` (`PASSWORD_REQUIRED` / `PASSWORD_INVALID` internally) that NEVER reveals whether a private or unknown artefact exists, and MUST stay rate limited per client and per artefact. A password-protected public level MUST grant nothing through `EffectiveRoleAt`, listings, search or tabless renderer access (`domain.OpenPublicAccessAt`); owners, shares, groups and org access never need it; preview tickets are unaffected. Anonymous render sessions MUST carry the password binding and be re-checked on every use, so changing, removing or closing the link ends them. Render tickets and sessions of signed-in users record the role they hold WITHOUT public access (`own_role`, `domain.OwnRole`); a session above it MUST be re-checked against the public link on every use (`internal/renderer/app` (`admitSignedIn`)), keeping the extra role only while the link is open without a password and falling back to `own_role` (or refused when `none`) once a password is set or the link is lowered, expires or closes.
   - **Remembered public link passwords (unlock cookie, confirmed in writing by the human developer, 2026-12-16)**: the `__Secure-capsilo_unlock` cookie of §3 holds ONLY a stateless server-signed unlock token (`internal/renderer/domain` (`UnlockKeys`)): version, artefact id, expiry and a keyed fingerprint of the CURRENT password (HMAC over the artefact id and the binding of `public_password_hash`), under an HMAC-SHA256 tag with a key derived from `security.master_key` with its own label. It MUST NEVER contain the password, the hash or the binding itself, and every comparison is constant time. It lives at most 7 days and never past the link's expiry. An exchange without a password or ticket that carries a valid cookie opens the same anonymous session as the password (same password binding, same per-use re-checks) without counting a password try; a refused cookie (tampered, expired, other artefact, password changed or removed, link lowered to `none`, closed or expired) counts as a password try, answers the generic `401 UNAUTHORIZED` and is cleared. Any password change or removal and any closed or expired link ends it. The cookie value is never logged, never returned in a body and never reaches the artefact frame.
   - View counts (`artefacts_view_counts`) store ONLY `(artefact_id, day, views)`: NEVER an IP, user agent, cookie or visitor identifier. The renderer role may only upsert them (column SELECT required by `ON CONFLICT`, INSERT, UPDATE; never DELETE/TRUNCATE); `GET /api/v1/artefacts/{id}/views` is owner only.

4. **Pod & Database Least Privilege**:
   - `frontend` pod (`serve-frontend`) connects ONLY with the restricted PostgreSQL role `capsilo_renderer` (zero access to `identity_users`, `identity_sessions`, `identity_pats`, `identity_oauth_*`, `artefacts_shares`, `artefacts_folders`, `artefacts_comments`, or DDL). On `artefacts_visitor_files` it holds ONLY SELECT, INSERT and DELETE (never UPDATE or TRUNCATE), plus EXECUTE on the SECURITY DEFINER size probe `docdb_used_bytes(text)` (never access to DocumentDB schemas). DocumentDB documents and visitor files share ONE data quota (`db_max_size_bytes`), enforced by the DocumentDB trigger and the upload transaction under the same per-artefact advisory lock (`capsilo_data_quota:<id>`); NEVER check one side without the other.
   - `/mcp` MUST ALWAYS remain exclusively on the `backend` pod.
   - Anti-IDOR: unauthorized users MUST receive `404 Not Found` (never `403`) on artefacts and folders they cannot access.

5. **Administrators are not a content role**:
   - Admins (members of `auth.admin_groups`) MUST NEVER get access to artefacts, DocumentDBs, comments, shares or files they were not granted as a user. NEVER add an admin bypass to `AuthorizeAt`, renderer checks or DocumentDB access.
   - `/api/v1/admin/*` MUST stay behind `RequireAdmin` (cookie sessions only, never PATs, OAuth tokens or MCP) and MUST expose aggregates only: no artefact ids, titles, descriptions or content. Every admin write MUST be recorded in `admin_audit`.
   - The ONLY exception to "aggregates only" is the per-user storage quota console (`/api/v1/admin/users`): admins may see each user's id, email, display name, storage usage and quota, and NEVER their artefact ids, titles, descriptions or content.

---

## Architecture & Verification Commands

- **Hexagonal DDD**: enforced by `.go-arch-lint.yml` (`go-arch-lint check`).
- **Build & Test**:
  - `npm --prefix web run build`
  - `go vet ./...`
  - `golangci-lint run ./...`
  - `go-arch-lint check`
  - `go test -race -short -count=1 ./...`
  - `npm --prefix tests/e2e-playwright test` (MUST run and pass `00-security-invariants.spec.ts` against the live e2e Docker Compose stack: `docker compose -f docker-compose.yml -f docker-compose.e2e.yml up -d --build` — app on `app.example.com`, artefacts on `*.u.example.net`, both mapped to 127.0.0.1 by the Playwright config only)
- **Local Docker Compose**: NEVER run `docker compose down -v` on a developer's local stack (preserves the PostgreSQL volume). After rebuilding `backend`/`frontend`, run `docker compose restart gateway` so Nginx refreshes container DNS.
