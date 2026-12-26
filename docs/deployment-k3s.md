# Docker & k3s deployment (GHCR)

## 1. Docker images (`ghcr.io`)

Every push to `main` and every `v*` tag runs `.github/workflows/ci-and-release.yml` (Go tests + `go-arch-lint` + React SPA build + vulnerability scans + GHCR push). The Playwright suite runs locally before every merge and in CI only on manual dispatch:

- `ghcr.io/jlugagne/capsilo:latest`
- `ghcr.io/jlugagne/capsilo:main`
- `ghcr.io/jlugagne/capsilo:sha-<commit>`

The release workflow passes `--build-arg VERSION=<tag without v>` on tag builds (and `0.0.0-dev+<sha>` otherwise). That version is the server version, the MCP `serverInfo.version` and the version stamped into the distributed `capsilo-mcp` skill. When building the image yourself, pass `--build-arg VERSION=x.y.z`.

### Pulling the GHCR image in k3s

The `ghcr.io/jlugagne/capsilo` image is published publicly on GitHub Container Registry, so k3s can pull it without authentication.

*(Optional — private forks or mirrors)*: if you publish to a private registry or private GHCR package, create an `imagePullSecret` in the `capsilo` namespace (with a GitHub PAT holding the `read:packages` scope):

```bash
kubectl create namespace capsilo --dry-run=client -o yaml | kubectl apply -f -

kubectl -n capsilo create secret docker-registry ghcr-pull-secret \
  --docker-server=ghcr.io \
  --docker-username=<GITHUB_USERNAME> \
  --docker-password=<GITHUB_PAT_READ_PACKAGES>
```

Then add under `spec.template.spec` in `deploy/k3s/migrate-job.yaml`, `deploy/k3s/backend-deployment.yaml` and `deploy/k3s/frontend-deployment.yaml`:

```yaml
imagePullSecrets:
  - name: ghcr-pull-secret
```

---

## 2. Network & TLS prerequisites (k3s + Traefik)

Artefacts are isolated by giving each one its own origin on a **separate artefact domain**:

- **App host**: `app.artefacts.example.com` → k3s ingress IP (Dashboard `/`, viewer `/a/<uuid>`, studio `/edit/a/<uuid>`, Host-Shell render APIs `/_r/<uuid>/*`, API `/api/*`, auth `/auth/*`, MCP `/mcp`). One single-host TLS certificate (`capsilo-tls`).
- **Artefact domain**: `u.example-usercontent.com` → every artefact is served from `<uuid>.u.example-usercontent.com`. Requires:
  - **wildcard DNS** `*.u.example-usercontent.com` pointing to the ingress IP (and the bare domain);
  - a **wildcard TLS certificate** for `*.u.example-usercontent.com` (DNS-01 challenge via `cert-manager`), stored in the `capsilo-artefact-tls` secret placeholder.
- **Library host**: `cdn.u.example-usercontent.com`, derived from the artefact domain (no extra setting). The frontend pod serves there only `GET/HEAD /libs/<name>@<version>/...`, the platform's static runtime libraries (Preact, D3, Plot, PDF.js, sql.js, Shiki, ...; DuckDB-WASM and Pyodide from the image). The wildcard DNS record and certificate above already cover it; no new secret is needed. Enabling Traefik's `compress` middleware on that route is optional (large JavaScript and WASM files).

> The artefact domain **MUST be a different registrable domain (site)** than the app: `config.Load` refuses a same-site artefact host. That separation is what keeps app cookies/storage and the API unreachable from artefacts. Listing the domain on the **Public Suffix List** is **optional hardening** for large multi-tenant public instances: without it, artefact A can set a `Domain=<artefact domain>` cookie that artefact B's JavaScript can read (an integrity concern for artefacts that trust their own cookies; it never affects the server or the app). The project does not submit domains to the PSL — operators choose their domain, and only its owner can submit it. See [architecture-security.md](architecture-security.md) §3.7.

---

## 3. k3s configuration & deployment

1. **Generate an AES-256-GCM master key (32 bytes hex)** to encrypt DocumentDB role passwords:
   ```bash
   openssl rand -hex 32
   ```
2. **Edit `deploy/k3s/configmap-secret.yaml`**:
   - Replace `CAPSILO_SERVER__APP_HOST` with your real app host.
   - Replace `CAPSILO_SERVER__ARTEFACT_HOST` with your real artefact domain (a different registrable domain, e.g. `u.example-usercontent.com`).
   - Set `CAPSILO_SERVER__TRUSTED_PROXY_HOPS` to the number of reverse proxies that append to `X-Forwarded-For` before the app (default `1`). The visitor IP used to rate-limit anonymous writes, anonymous render exchanges, public link password attempts and anonymous slug lookups is that many entries from the right. Use `2` when a tunnel or second ingress sits behind the visitor-facing proxy (for example Traefik forwarding through a tunnel pod); otherwise all visitors share one budget.
   - Fill in the Authentik OIDC settings (see [docs/authentik-sso.md](authentik-sso.md)).
   - Replace the passwords in:
     - `capsilo-postgres-secret` (mounted **only** on `postgres`)
     - `capsilo-migrate-secret` (mounted **only** on the `migrate` Job: admin PG DSN + `CAPSILO_POSTGRES__FRONTEND_PASSWORD`, no master key or OIDC client secret)
     - `capsilo-backend-secret` (mounted **only** on `backend`)
     - `capsilo-frontend-secret` (mounted **only** on `frontend`, with the limited PG role `capsilo_renderer`)
   - Review `deploy/k3s/networkpolicy.yaml` (included by `kustomization.yaml`): it enforces default-deny ingress/egress, restricts `postgres:5432` to `backend`/`frontend`/`migrate`, limits `frontend` egress strictly to `postgres:5432` + DNS, and blocks private/link-local CIDRs on `backend` HTTPS egress. Adjust the Traefik `kube-system` selector if your ingress controller runs in a different namespace.
   - If Traefik access logs are enabled on your cluster, exclude `/api/v1/uploads/` and `/t/` (or drop `RequestPath` in Traefik's `accessLog.fields`) so presigned upload and render capability tokens are never persisted to log storage.
   - Adjust the storage ceilings if needed:
     - `CAPSILO_DOCDB__DEFAULT_MAX_SIZE_BYTES` (default 10 MiB)
     - `CAPSILO_DOCDB__HARD_MAX_SIZE_BYTES` (default 100 MiB)
     - `CAPSILO_ARTEFACTS__MAX_FILE_SIZE_BYTES` (default 5 MiB)
     - `CAPSILO_ARTEFACTS__MAX_VERSION_SIZE_BYTES` (default 20 MiB)
     - `CAPSILO_ARTEFACTS__VISITOR_FILE_MAX_BYTES` (default 10 MiB, at most 25 MiB): largest file a visitor can upload when an editor turns visitor uploads on. Visitor files share the artefact data quota with the DocumentDB (`CAPSILO_DOCDB__DEFAULT_MAX_SIZE_BYTES` or the per-artefact quota) and count toward the owner's storage. Uploads go through `/_r/<uuid>/_files/*` on the app host (already routed to `frontend`); any proxy body limit in front of it must allow this size. Files are served only from the artefact hosts.
     - `CAPSILO_ARTEFACTS__USER_QUOTA_BYTES` (default 0 = unlimited): default storage quota per user (deduplicated files of every owned artefact, trash included, plus their DocumentDB sizes). Administrators can override it per user in the admin console. Writes that would add stored bytes beyond it answer `409 QUOTA_EXCEEDED`; reads, writes adding no new bytes and visitor DocumentDB writes are never blocked, and gallery or administrator templates are not counted.
   - Optionally name the SSO/SAML groups whose members get the admin console with `CAPSILO_AUTH__ADMIN_GROUPS` (comma-separated, exact names as sent by the IdP, e.g. `capsilo-admins`). Membership is read from the groups stored at each login, so removing someone from the group at the IdP revokes admin at their next login. Admin features need a browser session (never a PAT or OAuth token) and give no access to content the admin was not granted. Administrators also set the public link policy (all / read only / off, optional groups allowed to create public links) and per-user storage quotas; the quota console shows each user's email, display name and storage usage, never their artefacts.
   - `CAPSILO_RUNTIME__EXTRA_LIBS_DIR` (default in the image: `/usr/share/capsilo/libs`) serves the heavy libraries baked into the image, DuckDB-WASM 1.32.0 and Pyodide 314.0.8 with NumPy, pandas and matplotlib (no micropip), from the library host. The directory is read-only and confined (`os.Root`). Set it to an empty value to turn them off: artefacts then get `404` ("not available"). The Dockerfile downloads them from their official releases and checks a pinned sha256 (Pyodide packages are checked against the verified `pyodide-lock.json`); nothing of it is stored in the repository.
   - Optionally allow personal notification webhooks with `CAPSILO_NOTIFICATIONS__WEBHOOK_HOSTS`, a comma-separated list of exact hosts or `*.` wildcards (e.g. `hooks.slack.com,*.chat.example.com`). Empty (the default) disables webhooks; the in-app inbox always works. Only `https://` on port 443 is accepted, and the sender refuses private, loopback and link-local addresses, proxies and redirects.
3. **Edit `deploy/k3s/ingress-traefik.yaml`** with your real domains (app host and artefact domain).
4. **Apply the manifests**:
   ```bash
   kubectl apply -k deploy/k3s/
   ```
5. **Check the deployment**:
   ```bash
   kubectl -n capsilo get pods,jobs,ingressroute
   kubectl -n capsilo logs job/capsilo-migrate
   ```

### Traefik routing applied (`deploy/k3s/ingress-traefik.yaml`)

- **App host** `app.artefacts.example.com` + `/api/*`, `/auth/*`, `/oauth/*`, `/.well-known/*`, `/mcp` → Service **`capsilo-backend`**
- **App host** `app.artefacts.example.com` + `/` (Dashboard `/`, viewer `/a/<uuid>`, studio `/edit/a/<uuid>`, Host-Shell APIs `/_r/<uuid>/*`) → Service **`capsilo-frontend`**
- **Artefact hosts** `<uuid>.u.example-usercontent.com` and the bare artefact domain → Service **`capsilo-frontend` ONLY** (never the backend, never `/mcp`)
- **Library host** `cdn.u.example-usercontent.com` + `GET/HEAD /libs/*` → Service **`capsilo-frontend` ONLY**; anything else on that host also reaches only the frontend, which answers `404`/`405` (the renderer refuses every path but `/libs/`, every method but GET/HEAD, and never serves artefact content or sets cookies)

### Multi-replica scaling

Both Deployments (`backend` and `frontend`) are stateless and default to `replicas: 2`:
- Sessions and tickets are stored in PostgreSQL.
- Real-time new-version notifications go through PostgreSQL `LISTEN/NOTIFY`: a publication on any `backend` pod (API or MCP) instantly refreshes the WebSockets of every `frontend` pod.

---

## 4. Docker Compose deployment

The `docker-compose.yml` stack mirrors the k3s architecture with 5 services:
- `postgres` (`postgres:19-alpine`, volume mounted on `/var/lib/postgresql`)
- `migrate` (migrations + `capsilo_renderer` role provisioning, re-run on each upgrade so the role gets new grants such as the upsert-only rights on `artefacts_view_counts` and the column read on `artefacts_instance_policy`, without which the renderer cannot load artefacts; the migrations install the `unaccent` extension used by full-text search, a trusted extension that the database owner can create without superuser rights, available in the official and CloudNativePG PostgreSQL images)
- `backend` (`serve-backend`, API + SSO + MCP on `:8081`)
- `frontend` (`serve-frontend`, limited PG role, SPA + artefact hosts + app-host `/_r/*` APIs on internal `:8080`)
- `gateway` (`nginx:1.27-alpine` on `:8080`):
  - app host `app.localhost` / `localhost`: `/api`, `/auth`, `/oauth`, `/.well-known`, `/mcp` → `backend`; `/_r/*` + `/` → `frontend`
  - artefact hosts `*.usercontent.localhost` → `frontend` only
- `dex` *(optional profile `--profile oidc`)* to test OIDC locally without an external IdP.

For the Playwright suite, `docker-compose.e2e.yml` serves the stack over **HTTPS on :8443** with the IANA-reserved cross-site names `app.example.com` and `u.example.net`, using a throwaway certificate generated locally:

```bash
bash tests/e2e-playwright/scripts/gen-e2e-certs.sh
docker compose -f docker-compose.yml -f docker-compose.e2e.yml up -d --build
E2E_APP_URL=https://app.example.com:8443 E2E_GATEWAY_PORT=8443 \
  npm --prefix tests/e2e-playwright test
```

The generated CA and server certificate live in the gitignored `deploy/nginx/e2e-certs/` directory (SANs: `app.example.com`, `u.example.net`, `*.u.example.net`); the gateway adds `X-Forwarded-Proto: https`, and app/artefact cookies are `Secure`.
