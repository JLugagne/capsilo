# Capsilo — Feature Reference

Complete feature reference for **Capsilo v1.0.0**. For a high-level overview and quick start, see [README.md](../README.md). For architectural invariants and threat modeling, see [architecture-security.md](architecture-security.md).

---

## Studio & Authoring

- **Single app origin with three modes**:
  - Dashboard: `https://app.example.com/`
  - Full-screen read mode: `https://app.example.com/a/<uuid>` (anonymous public or authenticated SSO)
  - Studio editor mode: `https://app.example.com/edit/a/<uuid>` (CodeMirror 6, TipTap documents, Slides presentations, located comments, DocumentDB)
- **TSX / JSX / TypeScript without a Node toolchain**: `.tsx`, `.jsx`, and `.ts` files are bundled on publish by the esbuild Go API (no Node runtime) into read-only `.js` outputs, with Preact (and React aliases) plus other platform libraries imported from the shared library host. Each build runs in an isolated one-shot child process with in-memory module resolution — never touching the server disk or network — and the output runs only inside the sandboxed artefact frame.
- **Full SPA & Webapp support**: History API fallback to `index.html` for extensionless routes (`/dashboard/42`), ES modules (`.mjs`), WebAssembly (`'wasm-unsafe-eval'`), Web Workers (`blob:`), images, and fonts.
- **Studio ergonomics**:
  - Live **Console & CSP violation panel** relayed over the authenticated bridge (`console.*`, uncaught errors, unhandled rejections, `securitypolicyviolation`), rendered strictly as text.
  - **Find-in-files** (`Ctrl+Shift+F`), **file rename/move** with server-side re-validation, and on-demand **Prettier** formatting (loaded via dynamic `import()` only when clicked).
  - **State-preserving CSS soft reload** in the studio preview: CSS-only edits update in place without losing form inputs, scroll position, or JS state.
- **WebSocket live-reload & form protection**: multi-replica broadcast via PostgreSQL `LISTEN/NOTIFY`; auto-reload runs only when the page is clean, otherwise a discreet Shadow DOM banner appears when a form or `window.__artefact.setDirty(true)` is active.

## Cross-Site Sandbox & Security

- **One origin per artefact on a separate registrable domain**: every artefact is served exclusively from `<uuid>.<artefact domain>`, on a **different registrable domain** than the app (startup refuses same-site configurations). The artefact domain uses wildcard DNS and TLS; the app keeps a standard single-host certificate.
- **Strict iframe sandbox & CSP**: artefacts render inside `<iframe sandbox="allow-scripts allow-forms allow-popups allow-downloads allow-same-origin">`. Because the origin is unique and cross-site, artefacts can use `localStorage`/`IndexedDB` without ever accessing app cookies (`capsilo_session`), parent/popup DOM, or `/api/v1/*`. HTTP CSP locks documents to `<render_origin>/t/<token>/` + `/_runtime/` (plus `cdn.<artefact domain>/libs/`), with `frame-src 'none'`, `object-src 'none'`, `form-action 'none'`, no `'unsafe-eval'`, and `frame-ancestors` restricted to the app origin. Top-level navigations to an artefact document redirect (`303`) to the app viewer.
- **Private `MessageChannel` Host-Shell bridge**: SDK calls (`window.artefactDB`, `window.artefactFiles`, `window.__artefact`, live-reload, annotations) pass only through a private `MessageChannel` authenticated by `ev.source` and `ev.origin`, locked to the displayed `artefactId`. The Host Shell performs ticket exchange and keeps `tab_token` out of the artefact frame. Backend endpoints reject `Origin: null`, `Sec-Fetch-Site: cross-site`, and every artefact origin.
- **Least-privilege pod separation**:
  - **`backend`** (`serve-backend`): control-plane API, SSO/SAML, OAuth 2.1, PATs, DocumentDB provisioning, admin APIs, and the **MCP server (`/mcp`)** always co-located.
  - **`frontend`** (`serve-frontend`): connects as the minimal-privilege PostgreSQL role `capsilo_renderer` (zero access to sessions, PATs, OAuth tokens, shares, or DDL) and serves the SPA, artefact origins, CDN library host, WebSockets, `/_r/*`, `/_db/*`, and `/_files/*`.
- **Multi-IdP SSO (OIDC & SAML 2.0)**: supports **Pocket ID**, **Keycloak**, **Authentik**, **Zitadel**, **Authelia**, **Entra ID**, **Okta**, **Dex**, and SAML 2.0 — including public PKCE clients, nested dot-path `groups_claim` lookup, literal flat claim precedence, map/object/string group parsing, display-name fallbacks, and strict `email_verified: false` rejection. See [sso-providers.md](sso-providers.md) and [authentik-sso.md](authentik-sso.md).
- **Immutable E2E security suite**: `tests/e2e-playwright/specs/00-security-invariants.spec.ts` runs against the HTTPS e2e Docker Compose stack as a blocking CI gate on every PR, `main` push, and `v*` tag (see [docs/project/guardrails.md](project/guardrails.md)). Cross-browser Playwright support covers Chromium, Firefox, and WebKit via `./scripts/run-playwright-docker.sh --cross-browser`.

## Storage, DocumentDB & Visitor Files

- **Content-addressed storage & HTTP caching**: deduplicated `sha256`-keyed blobs in PostgreSQL (`artefacts_blobs`), `ETag` revalidation, and stdlib gzip compression for text assets.
- **Per-artefact isolated PostgreSQL 19 DocumentDB**: lazy provisioning of an `art_<id>` schema and a dedicated `art_rw_<id>` PostgreSQL role (isolated from other schemas and system tables), JSONB API with GIN index, real-time change feed (`artefactDB.subscribe`), and configurable per-collection access policies (`open`, `owner_write`, `append_only`, `read_own`, `editor_only`) set via studio, MCP, or `artefact.json`.
- **Visitor file uploads (`window.artefactFiles`)**: off by default; editors enable uploads so signed-in `contribute`+ users can store images, audio, video, PDF, text, CSV, and JSON. Bytes are sniffed against an allowlist (never SVG, HTML, XML, or script), served only from `<render_origin>/t/<token>/_files/<id>` with `nosniff`, `Content-Security-Policy: sandbox; default-src 'none'`, `attachment` for non-media types, and single-range (`206`/`416`) support. Bucket policies mirror DocumentDB rules (`read_own` included).
- **Shared artefact & per-user quotas**: DocumentDB documents and visitor files share a single per-artefact data quota (`db_max_size_bytes`) enforced under one advisory lock. Per-user storage quotas (`CAPSILO_ARTEFACTS__USER_QUOTA_BYTES`, with admin overrides) block only writes that add stored bytes; users view their usage on the dashboard.

## Collaboration, Sharing & Publishing

- **Sharing & anti-IDOR**: share with users (email/ID) or **SSO/SAML groups** across 4 levels (`read`, `contribute`, `editor`, `owner`). Unauthorized access always returns `404 Not Found` (never `403`).
- **Threaded comments & change requests**: anchored comments with single-level replies and thread resolution. Any signed-in reader can submit a **change request** (`kind: "request"`, assignee hint `any_agent` or an editor); editors and AI agents claim, complete (linking to a resolved version), decline, or reopen requests with full notification and event tracking.
- **Real-time collaboration primitives**:
  - DocumentDB change feed (`artefactDB.subscribe`) fanned out via PostgreSQL `LISTEN/NOTIFY`.
  - Ephemeral presence & cursors (`__artefact.presence`), showing display name, colour, and opaque per-artefact ID (never email or groups).
  - Generic Yjs CRDT co-editing relay (`__artefact.yjs(docName)`) with bounded update logs and client snapshots.
- **Mentions & notifications**: watch artefacts for new versions, comments, replies, mentions, change requests, shares, and expiring anonymous write access. In-app inbox plus per-user Slack-compatible outbound webhooks (admin host allowlist, SSRF-safe dialer).
- **Full-text search**: dashboard search bar, `GET /api/v1/search`, and MCP `search_artefacts` search titles, descriptions, and current-version text (PostgreSQL `simple` + `unaccent`, accent- and case-insensitive, ranked with highlighted snippets) scoped strictly to readable artefacts.
- **Version history, diff, restore & pinned links**: every artefact retains all versions with optional labels (`label_version`), server-side unified line diffs (`diff_versions`), non-destructive restore as a new version, and read-only pinned links (`/a/<id>?v=<n>`).
- **Trash, fork & zip round-trips**: configurable 30-day trash with restore and scheduled purge (trashed artefacts are `404` everywhere); fork/duplicate governed by `allow_remix`; zip export (editor+) and zip import via single-use presigned upload links.
- **Vanity links**: owners can assign a readable `/a/<slug>` link while keeping the artefact sandboxed on its `<uuid>.<artefact domain>` origin; unknown and unauthorized slugs return the same `404`.
- **Protected public links & view counts**: optional public-link password stored only as an argon2id PHC hash (never returned). Valid unlocks issue a host-only `HttpOnly`, `Secure`, `SameSite=Strict` cookie (`__Secure-capsilo_unlock`, scoped to `/_r/<id>/_auth/exchange`, up to 7 days and never past link expiry), invalidated immediately on password change, removal, or link closure. Anonymous write links (`contribute`) always require explicit confirmation and always expire. Daily view counts store only `(artefact_id, day, views)` — never IPs, user agents, or visitor identifiers.
- **Activity & security log**: owners inspect sharing, public-link, version, upload, trash, and export events (`GET /api/v1/artefacts/{id}/events`); users inspect their own sign-ins, PATs, and MCP authorizations (`GET /api/v1/me/security-events`). Entries are retained 180 days with no content, tokens, or IP addresses.

## Templates, Libraries & Exports

- **25 built-in offline starter templates** (no external URLs, no `eval`, no HTML injection; DOM built safely with `textContent`):
  - **Docs & Presentations (10)**: `document`, `presentation` (with `slides.json`), `motion`, `scrolly`, `postmortem`, `adr`, `tutorial`, `quiz`, `review`, `blank`.
  - **Whiteboards & Diagrams (3)**: `whiteboard` (real-time Excalidraw/Yjs co-editing), `mindmap` (mind map & org chart via Yjs), `roadmap` (Gantt lanes & progress).
  - **Team Collaboration (6)**: `kanban`, `poll`, `retro`, `availability`, `okr`, `status` (powered by DocumentDB with per-collection rules & live updates).
  - **Data & Dev Tools (6)**: `app-db`, `csv` (PapaParse + charts + optional DuckDB-WASM SQL), `sheet` (shared grid + safe formula engine), `calculator` (pricing/ROI), `openapi` (OpenAPI 3 viewer), `notebook` (markdown + sandboxed expression engine + Observable Plot).
- **Examples folder**: every user's dashboard starts once with a private "Examples" folder containing one ready-to-use artefact per enabled built-in and admin template. Deleting it never auto-recreates it; "Add examples" restores missing ones.
- **Template gallery**: owners publish a snapshot as an org or group template without admin approval (with explicit source-visibility confirmation). Admins can disable any template without viewing group template content.
- **Template updates**: artefacts created from templates track their rendered origins. When a built-in, admin, or gallery template updates, editors see a "Template update available" banner, inspect diffs/conflicts per file ("Keep mine" or "Take template"), and apply as a single new version (`check_template_update` / `apply_template_update`).
- **Shared static library CDN (`cdn.<artefact domain>/libs/`)**: serves pinned, platform-owned runtime libraries with no cookies and no user content — including Preact/htm, D3, Observable Plot, Three.js, Leaflet, PDF.js, sql.js, Shiki, Apache Arrow, Mermaid, Chart.js, KaTeX, Rough.js, Yjs, OAMotion, marked, DOMPurify, PapaParse, Lucide, html2canvas-pro, jsPDF, pptxgenjs, and optional Docker-image DuckDB-WASM & Pyodide.
- **Cross-browser PDF, PowerPoint & WebM exports**: signed-in readers export the current page via the viewer "Export" menu or `window.__artefact.export('pdf' | 'pptx')` (rate limited per user, recorded in the activity log; anonymous visitors cannot export). Decks (`section.slide`) render one page/slide per slide; other pages export as A4 PDF; `slides.json` decks produce an editable `.pptx` generated in Go. Client-side PDF/PPTX exports, `window.artefactFiles.download`, and `motion.js` WebM exports validate and transfer bytes through the Host Shell over the authenticated `MessageChannel`, working cleanly across **Chromium, Firefox, and WebKit** without relaxing the CSP or sandbox.

## MCP & AI Agent Loop

- **65 MCP tools over Streamable HTTP (`/mcp`)**: OAuth 2.1 + PKCE and PAT authentication, co-located on `serve-backend`. Covers authoring (`create_artefact`, `update_artefact_files`, `add_page`, `update_page`, `fork_artefact`), discovery (`search_artefacts`, `list_artefacts`, `list_templates`, `diff_versions`, `label_version`), review & change requests (`read_all_comments`, `reply_comment`, `resolve_comment`, `list_change_requests`, `claim_change_request`, `complete_change_request`, `decline_change_request`), notifications (`watch_artefact`, `unwatch_artefact`, `list_notifications`), DocumentDB & visitor files (`docdb_*`, `files_*`, `list_visitor_files`, `read_visitor_file`, `delete_visitor_file`, `set_data_quota`), template upgrades (`check_template_update`, `apply_template_update`), and single-use preview links (`create_preview_url`). See [mcp-and-artefacts.md](mcp-and-artefacts.md).
- **Companion `capsilo-mcp` skill**: versioned with the server (`metadata.version` always matches server semver). Agents fetch it via `get_skill`, or users download the zip from the "Access tokens & MCP" page (`/api/v1/skills/capsilo-mcp.zip`). Sources live in `skills/capsilo-mcp/`. When building Docker images manually, pass `--build-arg VERSION=x.y.z` (CI derives it from the git tag).

## Administration & Governance

- **Aggregates-only admin console**: admins (members of `auth.admin_groups`) have **no bypass access** to artefacts, DocumentDBs, comments, shares, or files. `/api/v1/admin/*` accepts cookie sessions only (never PATs, OAuth tokens, or MCP), logs every write to `admin_audit`, and exposes global counts/stats plus per-user storage usage & quota (never artefact IDs, titles, descriptions, or content).
- **Runtime public link policy**: caps public links instance-wide (`all`, `read_only`, `off`) without rewriting owners' stored configurations, with optional SSO group restrictions and pre-change impact counts.
- **Template catalogue management**: upload custom zip templates, copy from an artefact the admin can edit as a regular user, or enable/disable built-in and gallery templates.
- **Observability & key rotation**:
  - Zero-dependency Prometheus `/metrics` endpoint via `CAPSILO_SERVER__METRICS_ADDR` (internal-only; route-template labels, HTTP stats, `pgxpool` stats).
  - Atomic `capsilo rotate-master-key` CLI to re-encrypt DocumentDB credentials in a single transaction.
  - Multi-arch container images (`linux/amd64`, `linux/arm64`).
  - See [operations.md](operations.md) for backup/restore, upgrades, key rotation, and `/metrics`.
