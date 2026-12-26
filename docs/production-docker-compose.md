# Production Docker Compose Deployment

Deploy Capsilo on a single Linux host with Docker Compose, automatic wildcard TLS via **Caddy** (DNS-01 ACME), internal-only PostgreSQL 19, and the full least-privilege split between `backend` and `frontend`.

For Kubernetes / k3s deployments, see [deployment-k3s.md](deployment-k3s.md). For backups, upgrades, master key rotation, and `/metrics` scraping, see [operations.md](operations.md).

---

## 1. Architecture Overview

| Service | Command / Image | Network | Purpose |
|---|---|---|---|
| `postgres` | `postgres:19-alpine` | `db_net` (internal only) | Primary database + isolated `art_<id>` DocumentDB schemas |
| `migrate` | `migrate --frontend-role=capsilo_renderer` | `db_net` | One-shot migrations & least-privilege role provisioning (no master key, no OIDC secret) |
| `backend` | `serve-backend` (`:8081`, metrics `:9090`) | `edge_net`, `db_net` | Control-plane API, SSO/SAML, OAuth 2.1, DocDB admin, `/mcp` |
| `frontend` | `serve-frontend` (`:8080`, metrics `:9090`) | `edge_net`, `db_net` | Least-privilege renderer, SPA, `/_r/*`, artefact & CDN hosts |
| `caddy` | Caddy with DNS-01 plugin (`:80`, `:443`) | `edge_net` | Wildcard TLS, host routing, cookie stripping, capability-URL log suppression |

> **Never publish ports `5432`, `8080`, `8081`, or `9090` to the internet.** Only Caddy binds `:80` and `:443`.

---

## 2. Two Separate Registrable Domains & Wildcard DNS

Capsilo isolates every artefact on its own dedicated origin on a **different registrable domain (site)** than the app:

| Role | Example | DNS record | TLS certificate |
|---|---|---|---|
| App origin | `app.example.com` | `A` / `AAAA` → server IP | Single-host cert (automatic HTTP-01/TLS-ALPN-01) |
| Artefact origins | `<uuid>.u.example-usercontent.net` | `*.u.example-usercontent.net` + `u.example-usercontent.net` → server IP | Wildcard cert (DNS-01 ACME required) |
| Library CDN host | `cdn.u.example-usercontent.net` | Covered by `*.u.example-usercontent.net` | Covered by wildcard cert above |

`config.Load` refuses to start if `CAPSILO_SERVER__ARTEFACT_HOST` shares a registrable domain with `CAPSILO_SERVER__APP_HOST` (for example `app.example.com` and `u.example.com` are **rejected**). You must use two distinct domains (e.g. `example.com` and `example-usercontent.net`).

---

## 3. Generate Secrets & `.env`

Copy the example Compose file and Caddyfile:

```bash
cp deploy/docker-compose.prod.example.yml docker-compose.prod.yml
cp deploy/caddy/Caddyfile.example deploy/caddy/Caddyfile
```

Generate a unique 32-byte AES-256-GCM master key and database passwords:

```bash
openssl rand -hex 32   # CAPSILO_SECURITY__MASTER_KEY
openssl rand -base64 24 # POSTGRES_PASSWORD
openssl rand -base64 24 # CAPSILO_FRONTEND_PG_PASSWORD
```

> **Important:** Back up `CAPSILO_SECURITY__MASTER_KEY` separately from PostgreSQL (in a password manager or secrets vault). The server refuses to start with the example key (`0123456789abcdef...`) whenever `CAPSILO_AUTH__DEV_LOGIN_ENABLED=false`.

Create `.env` and lock down its permissions (`chmod 600 .env`):

```dotenv
CAPSILO_IMAGE_TAG=1.0.0

APP_HOST=app.example.com
ARTEFACT_HOST=u.example-usercontent.net
TRUSTED_PROXY_HOPS=1

ACME_EMAIL=ops@example.com
CADDY_IMAGE=ghcr.io/caddybuilds/caddy-cloudflare:latest
CLOUDFLARE_API_TOKEN=your_dns_zone_edit_token

POSTGRES_DB=capsilo
POSTGRES_USER=capsilo_admin
POSTGRES_PASSWORD=replace_with_strong_password
CAPSILO_FRONTEND_PG_PASSWORD=replace_with_different_strong_password

CAPSILO_SECURITY__MASTER_KEY=<64-hex-chars>

# SSO OIDC (see Section 4 below)
CAPSILO_AUTH_OIDC_ENABLED=true
CAPSILO_AUTH_OIDC_ISSUER_URL=https://id.example.com
CAPSILO_AUTH_OIDC_CLIENT_ID=capsilo
CAPSILO_AUTH_OIDC_CLIENT_SECRET=replace_with_oidc_client_secret
CAPSILO_AUTH_OIDC_GROUPS_CLAIM=groups
CAPSILO_AUTH_OIDC_SCOPES=openid,profile,email,groups
CAPSILO_AUTH_ADMIN_GROUPS=capsilo-admins
```

> **Note on `CAPSILO_SERVER__TRUSTED_PROXY_HOPS`:** Leave `TRUSTED_PROXY_HOPS=1` when Caddy is directly exposed to clients. If you sit behind a second proxy or tunnel that appends to `X-Forwarded-For`, set it to the total proxy count (e.g. `2`) so anonymous rate limits stay per visitor.

---

## 4. Configure OIDC Identity Provider

Capsilo requires SSO (OIDC or SAML 2.0) in production with `CAPSILO_AUTH__DEV_LOGIN_ENABLED=false`.

- **No existing IdP?** Use **[Pocket ID](https://pocket-id.org/)** — a lightweight, passkey-first OIDC provider ideal for small teams and self-hosters that supports user groups out of the box.
- **Existing IdP?** Works cleanly with **Authentik**, **Keycloak**, **Dex**, and other standards-compliant OIDC or SAML 2.0 providers.

See **[sso-providers.md](sso-providers.md)** for step-by-step setup guides (including Pocket ID, Keycloak, and Authentik) and **[authentik-sso.md](authentik-sso.md)** for Authentik-specific details.

At minimum, register this callback URL in your IdP:

```text
https://app.example.com/auth/oidc/callback
```

And set the group claim (`CAPSILO_AUTH_OIDC_GROUPS_CLAIM`, default `groups`) if you plan to share artefacts with SSO groups or grant the aggregate-only admin console via `CAPSILO_AUTH_ADMIN_GROUPS`.

> **Admin is not a content role:** members of `CAPSILO_AUTH_ADMIN_GROUPS` get `/api/v1/admin/*` (aggregate stats, settings, template catalogue, public-link policy, per-user storage quotas) via browser cookie sessions only. They never gain access to artefacts they were not explicitly shared on.

---

## 5. Wildcard TLS via DNS-01 ACME

### Option A — Caddy (default example)

The stock `caddy` image does not ship DNS provider modules. Either use a community build for your DNS provider (e.g. `ghcr.io/caddybuilds/caddy-cloudflare:latest` shown in the example) or build your own with `xcaddy`:

```dockerfile
FROM caddy:2-builder-alpine AS builder
RUN xcaddy build --with github.com/caddy-dns/cloudflare
FROM caddy:2-alpine
COPY --from=builder /usr/bin/caddy /usr/bin/caddy
```

Swap `cloudflare` in `deploy/caddy/Caddyfile` and the env var in `docker-compose.prod.yml` if you use another provider (Route53, OVH, Hetzner, DigitalOcean, Porkbun, etc.).

Key security rules already built into `deploy/caddy/Caddyfile.example`:
- `cdn.<ARTEFACT_HOST>` serves **only** `GET`/`HEAD` `/libs/*` from `frontend:8080` with `Cookie` and `Set-Cookie` stripped (`405` on other methods, `404` on other paths).
- `*.<ARTEFACT_HOST>` and `<ARTEFACT_HOST>` route **only** to `frontend:8080` with `Cookie` and `Set-Cookie` stripped. They never reach `backend:8081` or `/mcp`.
- `log_skip` disables access logging on `/t/*` (render capability tokens) and `/api/v1/uploads/*` (single-use presigned upload tokens).
- `request_body { max_size 30MB }` covers version publishes and visitor uploads (up to 25 MiB).
- `flush_interval -1` keeps SSE (`/api/v1/changes`) and Streamable HTTP MCP (`/mcp`) unbuffered.

### Option B — Traefik alternative

If you already run Traefik with a DNS-01 `certResolver` (named `dns` below), apply the same routing invariants:

```yaml
# traefik.yml (excerpt)
certificatesResolvers:
  dns:
    acme:
      email: ops@example.com
      storage: /letsencrypt/acme.json
      dnsChallenge:
        provider: cloudflare

accessLog:
  fields:
    headers:
      defaultMode: drop
  filters:
    statusCodes:
      - "400-599"
```

> If you enable Traefik access logs for `2xx`/`3xx`, strip `RequestPath` or exclude `/t/` and `/api/v1/uploads/` so capability tokens are never persisted to logs.

Key Docker labels to attach to `backend` and `frontend`:

```yaml
# On backend:
labels:
  - "traefik.enable=true"
  - "traefik.http.routers.capsilo-backend.rule=Host(`app.example.com`) && PathPrefix(`/api`, `/auth`, `/oauth`, `/.well-known`, `/mcp`)"
  - "traefik.http.routers.capsilo-backend.entrypoints=websecure"
  - "traefik.http.routers.capsilo-backend.tls.certresolver=dns"
  - "traefik.http.services.capsilo-backend.loadbalancer.server.port=8081"

# On frontend (define strip-cookies middleware to drop Cookie & Set-Cookie):
labels:
  - "traefik.enable=true"
  - "traefik.http.middlewares.capsilo-strip-cookies.headers.customrequestheaders.Cookie="
  - "traefik.http.middlewares.capsilo-strip-cookies.headers.customresponseheaders.Set-Cookie="
  - "traefik.http.routers.capsilo-app.rule=Host(`app.example.com`)"
  - "traefik.http.routers.capsilo-app.entrypoints=websecure"
  - "traefik.http.routers.capsilo-app.tls.certresolver=dns"
  - "traefik.http.routers.capsilo-app.service=capsilo-frontend"
  - "traefik.http.routers.capsilo-artefacts.rule=HostRegexp(`^[a-z0-9-]+\\.u\\.example-usercontent\\.net$`) || Host(`u.example-usercontent.net`)"
  - "traefik.http.routers.capsilo-artefacts.entrypoints=websecure"
  - "traefik.http.routers.capsilo-artefacts.tls.certresolver=dns"
  - "traefik.http.routers.capsilo-artefacts.tls.domains[0].main=u.example-usercontent.net"
  - "traefik.http.routers.capsilo-artefacts.tls.domains[0].sans=*.u.example-usercontent.net"
  - "traefik.http.routers.capsilo-artefacts.middlewares=capsilo-strip-cookies"
  - "traefik.http.routers.capsilo-artefacts.service=capsilo-frontend"
  - "traefik.http.services.capsilo-frontend.loadbalancer.server.port=8080"
```

Attach a `404`-only router or verify that `cdn.u.example-usercontent.net` also passes through `capsilo-strip-cookies` to `capsilo-frontend` (the Go renderer itself enforces `GET`/`HEAD` `/libs/*` only on `cdn.*`). Never expose port `9090` via Traefik.

---

## 6. Start the Stack

```bash
docker compose -f docker-compose.prod.yml pull
docker compose -f docker-compose.prod.yml up -d
docker compose -f docker-compose.prod.yml logs -f migrate
```

Confirm `migrate` exited with code `0` and logged `provisioned least-privilege frontend postgres role`, and that both `backend` and `frontend` report `healthy`.

---

## 7. Verify the Deployment

Run these checks against your real domains (replace `app.example.com` and `u.example-usercontent.net`):

```bash
# 1. Health & readiness on the app host
curl -fsS https://app.example.com/readyz && echo " OK"

# 2. App host refuses /t/* (artefact capability paths)
curl -sS -o /dev/null -w "%{http_code}\n" https://app.example.com/t/test/
# Expected: 404

# 3. CDN host serves only /libs/* and sets no cookies
curl -sS -o /dev/null -w "%{http_code}\n" https://cdn.u.example-usercontent.net/
# Expected: 404
curl -sSI https://cdn.u.example-usercontent.net/libs/preact@11.3.0/preact.mjs | grep -iE '^(HTTP/|access-control-allow-origin|cross-origin-resource-policy|set-cookie)'
# Expected: 200, ACAO: *, CORP: cross-origin, NO Set-Cookie

# 4. Artefact host never exposes /api/v1/* or /mcp
curl -sS -o /dev/null -w "%{http_code}\n" https://00000000-0000-0000-0000-000000000000.u.example-usercontent.net/api/v1/artefacts
# Expected: 404
curl -sS -o /dev/null -w "%{http_code}\n" https://00000000-0000-0000-0000-000000000000.u.example-usercontent.net/mcp
# Expected: 404

# 5. Control plane rejects Origin: null and artefact origins (403)
curl -sS -o /dev/null -w "%{http_code}\n" -H "Origin: null" https://app.example.com/api/v1/artefacts
# Expected: 403
curl -sS -o /dev/null -w "%{http_code}\n" -H "Origin: https://00000000-0000-0000-0000-000000000000.u.example-usercontent.net" https://app.example.com/mcp
# Expected: 403

# 6. Metrics endpoint is NOT publicly reachable
curl -sS -o /dev/null -w "%{http_code}\n" https://app.example.com/metrics
# Expected: 404 (served on internal :9090 only)

# 7. Confirm least-privilege startup check & version
docker compose -f docker-compose.prod.yml exec backend capsilo --version
docker compose -f docker-compose.prod.yml logs frontend | head -n 30
```

Finally, sign in through your browser at `https://app.example.com/`, open an artefact from the dashboard, verify it loads inside `https://<uuid>.u.example-usercontent.net`, and check **MCP & API Keys** to connect an MCP client.

For day-2 operations (backups, upgrades, rotating `CAPSILO_SECURITY__MASTER_KEY`, Prometheus `/metrics`), continue to [operations.md](operations.md).
