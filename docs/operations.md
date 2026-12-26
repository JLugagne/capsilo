# Operations Guide

This guide covers the **v1.0 compatibility contract**, **backup & restore**, **upgrading**, **rotating `security.master_key`**, **observability (`/metrics`)**, and **publishing a release without GitHub Actions** for self-hosted Capsilo deployments.

For initial setup, see [production-docker-compose.md](production-docker-compose.md) or [deployment-k3s.md](deployment-k3s.md).

---

## 1. v1.0 Compatibility & SemVer Stability Contract

Starting with **`v1.0.0`**, Capsilo follows [Semantic Versioning](https://semver.org/) (`vMAJOR.MINOR.PATCH`).

Within any **`v1.x`** series, the following interfaces are **stable**:

| Surface | Stability Guarantee in `v1.x` |
|---|---|
| **REST API (`/api/v1/*`)** | Additive changes only in minor/patch releases. Existing endpoints, required parameters, response fields, and status/error code contracts will not break. |
| **Browser SDK** (`window.artefactDB`, `window.artefactFiles`, `window.__artefact`) | Backwards compatible across `v1.x`, including `export`, `presence`, and `yjs`. |
| **`artefact.json` manifest** | Existing fields (`docdb.rules`, `files`, pages) and policy names (`open`, `owner_write`, `append_only`, `read_own`, `editor_only`) remain supported. |
| **MCP server (`/mcp`)** | Existing tool names (65 tools in `v1.0`), resources (`artefact://sdk-docs`, `skill://capsilo-mcp/*`), and required parameter semantics remain compatible. New tools and optional parameters may be added. |
| **`CAPSILO_*` configuration keys** | Existing env vars and YAML keys remain supported. Any deprecated key stays functional with a warning through at least one minor release and is only removed in a major version. |
| **PostgreSQL migrations** | Forward-only and non-destructive across `v1.x` (no dropping columns/tables still needed by the previous minor release). Per-context version tables are `goose_db_version_identity`, `goose_db_version_docdb`, `goose_db_version_artefacts`, and `goose_db_version_admin`. |

**Outside the SemVer contract:** Go packages under `internal/`, admin UI layout details, internal database table layouts, and undocumented `/_r/*` internals (use the browser SDK inside artefacts).

---

## 2. Backup & Restore

Capsilo stores **all** durable state inside PostgreSQL 18:
- Application data, versions, deduplicated blobs (`artefacts_blobs`), and visitor files (`artefacts_visitor_files` as `BYTEA`) in schema `public`.
- Per-artefact DocumentDB data in dynamically provisioned `art_<uuid_hex>` schemas.
- Database roles: `capsilo_renderer` (frontend least-privilege role) and one `art_rw_<uuid_hex>` role per DocumentDB-enabled artefact.

There is no separate object store to keep in sync.

> **WARNING — Back up `CAPSILO_SECURITY__MASTER_KEY` separately!**
> DocumentDB role passwords stored in `docdb_schemas` are encrypted with AES-256-GCM using a subkey derived from `CAPSILO_SECURITY__MASTER_KEY`. If you lose `CAPSILO_SECURITY__MASTER_KEY`, restoring the database alone will **not** restore access to existing DocumentDB schemas (and public-link unlock cookies will stop verifying). Store the master key in a separate encrypted vault/backup outside the database dump.

### 2.1 Taking a backup

Always back up **both** cluster roles (`pg_dumpall --roles-only`) and the database (`pg_dump -Fc`), plus record your `CAPSILO_SECURITY__MASTER_KEY` version:

```bash
BACKUP_DIR="/backups/capsilo-$(date -u +%Y%m%dT%H%M%SZ)"
mkdir -p "$BACKUP_DIR"

# 1. Roles (preserves capsilo_renderer and every art_rw_<uuid_hex> role)
docker compose -f docker-compose.prod.yml exec -T postgres \
  pg_dumpall -U capsilo_admin --roles-only > "$BACKUP_DIR/roles.sql"

# 2. Full database in custom format (preserves public + all art_* schemas + goose version tables)
docker compose -f docker-compose.prod.yml exec -T postgres \
  pg_dump -U capsilo_admin -Fc -d capsilo > "$BACKUP_DIR/capsilo.dump"

# 3. Verify the archive is readable before relying on it
docker compose -f docker-compose.prod.yml exec -T postgres \
  pg_restore --list < "$BACKUP_DIR/capsilo.dump" > /dev/null
```

For Kubernetes / k3s, run the same `pg_dumpall --roles-only` and `pg_dump -Fc` commands against your PostgreSQL StatefulSet / CloudNativePG cluster (or configure Barman/WAL-G PITR alongside periodic `roles.sql` exports).

### 2.2 Restoring from backup

1. **Stop write traffic** (`backend` and `frontend`) so the restore starts cleanly:
   ```bash
   docker compose -f docker-compose.prod.yml stop backend frontend
   ```
2. **Restore roles** on the target PostgreSQL 18 instance (ignoring errors for an already-existing bootstrap superuser role if restoring into a fresh cluster):
   ```bash
   psql "$ADMIN_PG_URL" -v ON_ERROR_STOP=0 -f "$BACKUP_DIR/roles.sql"
   ```
   *(If restoring onto a managed PostgreSQL instance without superuser rights, create `capsilo_renderer` via `capsilo migrate --frontend-role=capsilo_renderer` in step 4; per-artefact `art_rw_*` role definitions require a role that can create roles and set passwords.)*
3. **Create the empty database and restore the dump** (preserving `public` and every `art_*` schema):
   ```bash
   createdb "$TARGET_DB"
   pg_restore --no-owner --role=capsilo_admin -d "$ADMIN_PG_URL" "$BACKUP_DIR/capsilo.dump"
   ```
   *(If you restore into an instance with identical role names and ownership, you can omit `--no-owner` to preserve exact `art_rw_<id>` schema ownership automatically. Ensure the `unaccent` extension is available — it is a trusted extension bundled with official and CloudNativePG PostgreSQL 18 images.)*
4. **Re-run migrations and reconcile `capsilo_renderer` grants**:
   ```bash
   docker compose -f docker-compose.prod.yml run --rm migrate
   ```
5. **Start `backend` and `frontend`** configured with the **matching `CAPSILO_SECURITY__MASTER_KEY`**:
   ```bash
   docker compose -f docker-compose.prod.yml up -d backend frontend
   ```

### 2.3 Verifying a restore

- `curl -fsS https://<APP_HOST>/readyz` returns `200`.
- `frontend` logs show no least-privilege refusal from `VerifyFrontendRoleLeastPrivilege`.
- Sign in and confirm existing artefacts, version history, and full-text search results appear.
- Open an artefact with **DocumentDB** enabled and verify existing documents load and save (proves `art_*` schema, `art_rw_*` role, and `CAPSILO_SECURITY__MASTER_KEY` all match).
- Open an artefact with **visitor files** and verify attachments download cleanly.
- Call MCP `whoami` and `list_artefacts`.

---

## 3. Upgrading (`v0.29.x` → `v1.0.0`)

Follow this checklist for a zero-surprise upgrade:

1. **Read [CHANGELOG.md](../CHANGELOG.md)** for any release notes, deprecations, or new optional env vars.
2. **Back up PostgreSQL** (`roles.sql` + `capsilo.dump`) and confirm your `CAPSILO_SECURITY__MASTER_KEY` backup is current.
3. **Check production safety flags**:
   - `CAPSILO_AUTH__DEV_LOGIN_ENABLED` must be `false`.
   - `CAPSILO_SECURITY__MASTER_KEY` must **not** be the example key (`0123456789abcdef...`) — `serve-backend` and `serve-frontend` refuse to start with it when dev login is disabled.
   - `CAPSILO_SERVER__APP_HOST` and `CAPSILO_SERVER__ARTEFACT_HOST` must be on different registrable domains.
   - `CAPSILO_SERVER__COOKIE_SECURE` must be `true` on HTTPS deployments.
   - `CAPSILO_SERVER__TRUSTED_PROXY_HOPS` matches the number of reverse proxies appending to `X-Forwarded-For`.
4. **Pull the new image**: `ghcr.io/jlugagne/capsilo:1.0.0` (update `CAPSILO_IMAGE_TAG` in `.env` or the image tags in `deploy/k3s/*.yaml`).
5. **Run migrations BEFORE rolling `backend` / `frontend`**:
   - Docker Compose:
     ```bash
     docker compose -f docker-compose.prod.yml run --rm migrate
     ```
   - k3s:
     ```bash
     kubectl -n capsilo delete job capsilo-migrate --ignore-not-found
     kubectl apply -k deploy/k3s/
     kubectl -n capsilo wait --for=condition=complete job/capsilo-migrate --timeout=120s
     ```
   Re-running `migrate` is mandatory on every upgrade: it applies new migrations (including `00031_visitor_files_bytes_search_path.sql` and `00008_auth_expiry_indexes.sql`) and refreshes the exact least-privilege grants on `capsilo_renderer`.
6. **Roll `backend`, then `frontend`**:
   - Docker Compose:
     ```bash
     docker compose -f docker-compose.prod.yml up -d backend frontend
     # If using the Nginx dev gateway, restart it so it refreshes container DNS:
     # docker compose restart gateway
     ```
   - k3s: `kubectl -n capsilo rollout status deploy/capsilo-backend deploy/capsilo-frontend`.
7. **Smoke-test**:
   - Check version: `capsilo --version` prints `1.0.0` (and MCP agents automatically notice the updated `capsilo-mcp` skill version via `get_skill`).
   - Verify `/readyz`, SSO login, artefact iframe rendering on `*.<ARTEFACT_HOST>`, DocumentDB read/write, and `/mcp`.

**Rollback:** If you need to roll back across a database migration change, stop `backend`/`frontend`, restore the pre-upgrade `roles.sql` and `capsilo.dump`, and redeploy the previous image tag.

---

## 4. Rotating `security.master_key`

Capsilo derives purpose-bound subkeys from `CAPSILO_SECURITY__MASTER_KEY` using HKDF-SHA256:
- DocumentDB role password encryption (AES-256-GCM in `docdb_schemas`).
- Public-link unlock cookie signing (`__Secure-capsilo_unlock`, keyed with `HMAC(master_key, "capsilo-public-unlock-v1")`).
- OAuth / SSO CSRF and auth-flow cookies.

### Impact of rotation

| Credential / Session | Affected by rotation? |
|---|---|
| DocumentDB role passwords (`docdb_schemas`) | Re-encrypted by `rotate-master-key` (zero data loss) |
| Public-link unlock cookies (`__Secure-capsilo_unlock`) | **Invalidated** — visitors re-enter the public link password once |
| In-flight OAuth / SSO auth-flow cookies | **Invalidated** — users mid-login restart sign-in |
| Active browser sessions (`capsilo_session`), PATs, public link hashes | **Unaffected** |

### Rotation procedure

1. **Take a fresh database backup** (`roles.sql` + `capsilo.dump`) and keep the old key safe until verification succeeds.
2. **Generate a new 32-byte key**:
   ```bash
   openssl rand -hex 32
   ```
3. **Dry-run the rotation** against your database (reads and verifies every ciphertext with the old key without writing):
   ```bash
   CAPSILO_SECURITY__OLD_MASTER_KEY="<OLD_KEY>" \
   CAPSILO_SECURITY__NEW_MASTER_KEY="<NEW_KEY>" \
   capsilo rotate-master-key --dry-run
   ```
   *(Keys must always be supplied via environment variables, never CLI flags. Pass `--config` or set `CAPSILO_POSTGRES__DSN` as needed so the command connects to the primary database. The command refuses to rotate to the example master key unless `--allow-example-key` is set.)*
4. **Pause `backend` and `frontend` writes** (recommended brief maintenance window so no new DocDB role is provisioned under the old key mid-rotation), then run the rotation live:
   ```bash
   CAPSILO_SECURITY__OLD_MASTER_KEY="<OLD_KEY>" \
   CAPSILO_SECURITY__NEW_MASTER_KEY="<NEW_KEY>" \
   capsilo rotate-master-key
   ```
5. **Update `CAPSILO_SECURITY__MASTER_KEY`** to `<NEW_KEY>` in **both** the `backend` and `frontend` secrets / `.env`, then restart / roll **both** `backend` and `frontend` pods:
   - Docker Compose: `docker compose -f docker-compose.prod.yml up -d backend frontend`
   - k3s: `kubectl -n capsilo rollout restart deploy/capsilo-backend deploy/capsilo-frontend`
6. **Verify**:
   - Open an existing artefact with DocumentDB enabled and confirm reads and writes succeed.
   - Confirm a password-protected public link accepts the password and issues a fresh unlock cookie.
   - Once verified, back up `<NEW_KEY>` and retire `<OLD_KEY>` from your secrets store.

---

## 5. Observability (`/metrics`)

Both `serve-backend` and `serve-frontend` support a dedicated Prometheus exposition listener configured via:

```env
CAPSILO_SERVER__METRICS_ADDR=:9090
```

When unset or empty, the metrics listener is disabled.

> **Internal-only security rule:** NEVER expose `:9090` or proxy `/metrics` through Caddy, Traefik, Nginx, or a public IngressRoute. Bind scraping strictly to the internal Docker network or Kubernetes cluster network.

### Metric catalog (`/metrics`, Prometheus text exposition 0.0.4)

| Metric | Type | Labels | Description |
|---|---|---|---|
| `capsilo_build_info` | gauge | `version` | Build version information (`1`) |
| `capsilo_go_goroutines` | gauge | — | Number of goroutines that currently exist |
| `capsilo_go_mem_alloc_bytes` | gauge | — | Bytes allocated and still in use |
| `capsilo_go_mem_heap_inuse_bytes` | gauge | — | Heap bytes currently in use |
| `capsilo_go_gc_cycles_total` | counter | — | Completed GC cycles |
| `capsilo_http_requests_in_flight` | gauge | — | HTTP requests currently being served |
| `capsilo_http_requests_total` | counter | `method`, `route`, `status_class` | Total HTTP requests processed |
| `capsilo_http_request_duration_seconds` | histogram | `method`, `route`, `le` | HTTP request latency in seconds (`0.005`..`10`, `+Inf`) |
| `capsilo_pg_pool_acquired_conns` | gauge | `pool` | Currently acquired PostgreSQL pool connections |
| `capsilo_pg_pool_idle_conns` | gauge | `pool` | Currently idle PostgreSQL pool connections |
| `capsilo_pg_pool_total_conns` | gauge | `pool` | Total PostgreSQL pool connections |
| `capsilo_pg_pool_max_conns` | gauge | `pool` | Maximum PostgreSQL pool size |
| `capsilo_pg_pool_acquire_count_total` | counter | `pool` | Total successful connection acquires |

Metric labels never contain artefact IDs, titles, tokens, passwords, or visitor IP addresses.

### Prometheus scrape config (Docker Compose)

Run Prometheus on `edge_net` (or an internal monitoring network shared with `backend` and `frontend`):

```yaml
scrape_configs:
  - job_name: capsilo-backend
    metrics_path: /metrics
    static_configs:
      - targets: ["backend:9090"]

  - job_name: capsilo-frontend
    metrics_path: /metrics
    static_configs:
      - targets: ["frontend:9090"]
```

### Kubernetes `ServiceMonitor` (Prometheus Operator)

Expose port `9090` (`name: metrics`) on your `backend` and `frontend` Services (do **not** add it to any `IngressRoute`), allow ingress from your monitoring namespace in `deploy/k3s/networkpolicy.yaml`, and apply:

```yaml
apiVersion: monitoring.coreos.com/v1
kind: ServiceMonitor
metadata:
  name: capsilo
  namespace: capsilo
spec:
  selector:
    matchExpressions:
      - key: app
        operator: In
        values:
          - capsilo-backend
          - capsilo-frontend
  endpoints:
    - port: metrics
      path: /metrics
      interval: 30s
```

---

## 6. Publishing a Release Without GitHub Actions

`scripts/push-images-on-tag.sh` replaces the `publish-ghcr` CI job when Actions minutes are exhausted. It builds the single `ghcr.io/jlugagne/capsilo` image (the same binary serves the `backend`, `frontend`, and `migrate` pods) and pushes the tags produced by `docker/metadata-action` on a `v*` tag push: `X.Y.Z`, `X.Y`, and `sha-<shortsha>`.

```bash
docker login ghcr.io   # the PAT needs the write:packages scope
git tag v1.0.0
./scripts/push-images-on-tag.sh --latest v1.0.0
```

Pass `--latest` to also update `:latest`, which the manifests under `deploy/k3s/` pin; CI only publishes `latest` on `main` pushes. The script requires a clean tracked tree and that `HEAD` is the tag commit, and it runs the local verification battery by default (`go vet`, unit tests, linters, and the SPA build). Useful flags:

- `--with-e2e` — run the Playwright suite before pushing
- `--security` — run vulnerability gates
- `--dry-run` — preview every command
- `--push-tag` — also push the git tag
- `--install-hook` — publish automatically when `v*` tags are pushed

`make release-images TAG=v1.0.0` is an alias. When building a standalone image manually, pass `--build-arg VERSION=x.y.z` (CI derives it from the git tag) so the server version and companion `capsilo-mcp` skill version stay in sync:

```bash
docker build --build-arg VERSION=1.0.0 -t capsilo .
```
