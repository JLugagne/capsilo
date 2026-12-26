# SSO Providers Configuration (OIDC)

Capsilo supports any standards-compliant **OpenID Connect (OIDC)** identity provider using Authorization Code Flow with **PKCE (`S256`)** and mandatory nonce validation. Email, display name, and **groups** are synchronized on every login.

> For **SAML 2.0** or the dedicated **Authentik** walkthrough, see [docs/authentik-sso.md](./authentik-sso.md).

---

## Supported Providers at a Glance

| Provider | Recommended `CAPSILO_AUTH__OIDC__GROUPS_CLAIM` | Recommended `CAPSILO_AUTH__OIDC__SCOPES` | Client type | Notes |
|---|---|---|---|---|
| **[Pocket ID](#1-pocket-id-recommended-for-self-hosters)** | `groups` | `openid,profile,email,groups` | Public (PKCE) or Confidential | Passkey-first, tiny footprint — ideal if you have no IdP yet |
| **[Keycloak](#2-keycloak)** | `groups` or `realm_access.roles` | `openid,profile,email` | Confidential or Public (PKCE) | Supports Group Membership mapper and nested dot-paths |
| **[Authentik](#3-authentik)** | `groups` | `openid,profile,email` | Confidential | Full guide in [authentik-sso.md](./authentik-sso.md); trailing `/` auto-handled |
| **[Authelia](#4-authelia)** | `groups` | `openid,profile,email,groups` | Confidential | Lightweight self-hosted SSO with file/LDAP backends |
| **[Zitadel](#5-zitadel)** | `urn:zitadel:iam:org:project:roles` | `openid,profile,email` | Confidential or Public (PKCE) | Role map keys extracted & sorted automatically |
| **[Microsoft Entra ID](#6-microsoft-entra-id)** | `groups` (or `roles`) | `openid,profile,email` | Confidential | Works with tenant v2.0 issuer URL |
| **[Okta](#7-okta)** | `groups` | `openid,profile,email,groups` | Confidential | Configure the `groups` claim on your auth server |
| **[Dex](#8-dex)** | `groups` | `openid,profile,email,groups` | Confidential | Great federation broker for LDAP/GitHub/GitLab |

---

## Common Settings

Regardless of provider, configure your IdP with this callback URL:

- **Production**: `https://app.<your-domain>/auth/oidc/callback`
- **Local Docker Compose**: `http://app.localhost:8080/auth/oidc/callback`

And configure the Capsilo `backend` service via environment variables (or matching keys in `config.yaml`):

```env
CAPSILO_AUTH__DEV_LOGIN_ENABLED=false
CAPSILO_AUTH__OIDC__ENABLED=true
CAPSILO_AUTH__OIDC__ISSUER_URL=<provider-issuer-url>
CAPSILO_AUTH__OIDC__CLIENT_ID=<client-id>
CAPSILO_AUTH__OIDC__CLIENT_SECRET=<client-secret> # omit or leave empty for public PKCE clients
CAPSILO_AUTH__OIDC__REDIRECT_URL=https://app.<your-domain>/auth/oidc/callback
CAPSILO_AUTH__OIDC__GROUPS_CLAIM=groups
CAPSILO_AUTH__OIDC__SCOPES=openid,profile,email
# Optional: comma-separated SSO groups allowed into the admin console (aggregates/quotas only, never content access)
CAPSILO_AUTH__ADMIN_GROUPS=capsilo-admins
```

Equivalent `config.yaml` structure:

```yaml
auth:
  dev_login_enabled: false
  admin_groups: ["capsilo-admins"]
  oidc:
    enabled: true
    issuer_url: "<provider-issuer-url>"
    client_id: "<client-id>"
    client_secret: "<client-secret>"
    redirect_url: "https://app.<your-domain>/auth/oidc/callback"
    groups_claim: "groups"
    scopes: ["openid", "profile", "email"]
```

After updating configuration, restart the `backend` service (`docker compose up -d backend` or redeploy the pod). The **"Continue with SSO (OIDC)"** button appears automatically on the sign-in screen.

---

## 1. Pocket ID (Recommended for Self-Hosters)

If you do not already run an identity provider, **[Pocket ID](https://pocket-id.org/)** is the simplest choice: it is a lightweight, passkey-first (WebAuthn) OIDC server with built-in user and group management and zero password database to maintain.

### Step 1 — Run Pocket ID with Docker Compose

Add Pocket ID to your stack (or run it as a separate Compose project):

```yaml
services:
  pocket-id:
    image: ghcr.io/pocket-id/pocket-id:latest
    container_name: pocket-id
    restart: unless-stopped
    environment:
      APP_URL: https://id.<your-domain>
      TRUST_PROXY: "true"
      # Optional: PUID=1000 / PGID=1000
    volumes:
      - pocket-id-data:/app/data
    ports:
      - "1411:1411"
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:1411/healthz"]
      interval: 1m30s
      timeout: 5s
      retries: 2
      start_period: 10s

volumes:
  pocket-id-data:
```

Put Pocket ID behind your reverse proxy with TLS at `https://id.<your-domain>` and complete the initial admin passkey setup at `https://id.<your-domain>/setup`.

### Step 2 — Create the OIDC Client in Pocket ID

1. Open **Administration → User Groups** and create groups as needed (e.g. `capsilo-admins`, `engineering`).
2. Open **Administration → OIDC Clients → Add OIDC Client**:
   - **Name**: `Capsilo`
   - **Callback URLs**: `https://app.<your-domain>/auth/oidc/callback` *(locally: `http://app.localhost:8080/auth/oidc/callback`)*
   - **PKCE**: enabled (Pocket ID enforces PKCE `S256` cleanly).
   - **Client type**:
     - **Public client** *(recommended if you do not want to manage a secret)*: toggle **Public Client** on and leave `CAPSILO_AUTH__OIDC__CLIENT_SECRET` empty. Capsilo sends `client_id` in the token form body without an `Authorization: Basic` header.
     - **Confidential client**: leave **Public Client** off and copy the generated **Client Secret** into `CAPSILO_AUTH__OIDC__CLIENT_SECRET`.
3. Copy the **Client ID** and optionally restrict access to specific **User Groups** in Pocket ID.

### Step 3 — Configure Capsilo

```env
CAPSILO_AUTH__DEV_LOGIN_ENABLED=false
CAPSILO_AUTH__OIDC__ENABLED=true
CAPSILO_AUTH__OIDC__ISSUER_URL=https://id.<your-domain>
CAPSILO_AUTH__OIDC__CLIENT_ID=<pocket-id-client-id>
# Leave empty/unset for a public PKCE client, or set it for a confidential client:
CAPSILO_AUTH__OIDC__CLIENT_SECRET=
CAPSILO_AUTH__OIDC__REDIRECT_URL=https://app.<your-domain>/auth/oidc/callback
CAPSILO_AUTH__OIDC__GROUPS_CLAIM=groups
CAPSILO_AUTH__OIDC__SCOPES=openid,profile,email,groups
CAPSILO_AUTH__ADMIN_GROUPS=capsilo-admins
```

> Pocket ID exposes `given_name`/`family_name`, `email`, and `groups` (when the `groups` scope is requested). If `email_verified` is omitted by your Pocket ID version, Capsilo allows it; if explicitly `false`, login is rejected.

---

## 2. Keycloak

### Step 1 — Create the Client in Keycloak

In your realm → **Clients → Create client**:

1. **General settings**:
   - **Client type**: `OpenID Connect`
   - **Client ID**: `capsilo`
2. **Capability config**:
   - **Client authentication**: `On` (confidential, recommended) or `Off` (public PKCE).
   - **Standard flow**: `On` (leave Implicit and Direct access grants `Off`).
3. **Login settings**:
   - **Valid redirect URIs**: `https://app.<your-domain>/auth/oidc/callback`
   - **Web origins**: `https://app.<your-domain>`
4. **Advanced → Proof Key for Code Exchange Code Challenge Method**: `S256`.
5. If confidential, copy the secret from **Credentials → Client secret**.

### Step 2 — Expose Groups or Roles

Choose either **Keycloak Groups** or **Realm / Client Roles**:

- **Option A — Group Membership mapper (recommended for teams/groups)**
  1. Go to **Clients → `capsilo` → Client scopes → `capsilo-dedicated` → Add mapper → By configuration → Group Membership**.
  2. Set **Name**: `groups`, **Token Claim Name**: `groups`.
  3. Set **Full group path**: **`Off`** (so groups are emitted as `engineering` rather than `/engineering`), unless you want leading slashes in your group names.
  4. Enable **Add to ID token** and **Add to userinfo**.
  5. Use `CAPSILO_AUTH__OIDC__GROUPS_CLAIM=groups`.

- **Option B — Realm roles (zero mapper needed)**
  Keycloak emits realm roles under the nested object `realm_access.roles`. Capsilo resolves nested dot-paths automatically:
  ```env
  CAPSILO_AUTH__OIDC__GROUPS_CLAIM=realm_access.roles
  ```

- **Option C — Client roles (nested 3-level path)**
  ```env
  CAPSILO_AUTH__OIDC__GROUPS_CLAIM=resource_access.capsilo.roles
  ```

### Step 3 — Configure Capsilo

```env
CAPSILO_AUTH__DEV_LOGIN_ENABLED=false
CAPSILO_AUTH__OIDC__ENABLED=true
CAPSILO_AUTH__OIDC__ISSUER_URL=https://<your-keycloak>/realms/<your-realm>
CAPSILO_AUTH__OIDC__CLIENT_ID=capsilo
CAPSILO_AUTH__OIDC__CLIENT_SECRET=<client-secret> # leave empty if Client authentication is Off
CAPSILO_AUTH__OIDC__REDIRECT_URL=https://app.<your-domain>/auth/oidc/callback
CAPSILO_AUTH__OIDC__GROUPS_CLAIM=groups # or realm_access.roles
CAPSILO_AUTH__OIDC__SCOPES=openid,profile,email
```

---

## 3. Authentik

Authentik works out of the box over both **OIDC** (recommended) and **SAML 2.0**.

See the complete step-by-step guide in **[docs/authentik-sso.md](./authentik-sso.md)**.

Quick summary for OIDC:

```env
CAPSILO_AUTH__DEV_LOGIN_ENABLED=false
CAPSILO_AUTH__OIDC__ENABLED=true
CAPSILO_AUTH__OIDC__ISSUER_URL=https://<your-authentik>/application/o/capsilo/
CAPSILO_AUTH__OIDC__CLIENT_ID=<app-client-id>
CAPSILO_AUTH__OIDC__CLIENT_SECRET=<app-client-secret>
CAPSILO_AUTH__OIDC__REDIRECT_URL=https://app.<your-domain>/auth/oidc/callback
CAPSILO_AUTH__OIDC__GROUPS_CLAIM=groups
CAPSILO_AUTH__OIDC__SCOPES=openid,profile,email
```

---

## 4. Authelia

### Step 1 — Add the Client in Authelia's `configuration.yml`

Generate a client secret hash with `authelia crypto hash generate pbkdf2 --variant sha512 --random --random.length 72 --random.charset rfc3986`, then add the client under `identity_providers.oidc.clients`:

```yaml
identity_providers:
  oidc:
    # Ensure claims_policies includes groups in id_token if you prefer not to rely on /userinfo
    clients:
      - client_id: capsilo
        client_name: Capsilo
        client_secret: '<pbkdf2-hashed-secret>'
        public: false
        authorization_policy: two_factor # or one_factor
        require_pkce: true
        pkce_challenge_method: S256
        redirect_uris:
          - https://app.<your-domain>/auth/oidc/callback
        scopes:
          - openid
          - profile
          - email
          - groups
        response_types:
          - code
        grant_types:
          - authorization_code
        userinfo_signed_response_alg: none
        token_endpoint_auth_method: client_secret_basic
```

### Step 2 — Configure Capsilo

```env
CAPSILO_AUTH__DEV_LOGIN_ENABLED=false
CAPSILO_AUTH__OIDC__ENABLED=true
CAPSILO_AUTH__OIDC__ISSUER_URL=https://auth.<your-domain>
CAPSILO_AUTH__OIDC__CLIENT_ID=capsilo
CAPSILO_AUTH__OIDC__CLIENT_SECRET=<plaintext-client-secret>
CAPSILO_AUTH__OIDC__REDIRECT_URL=https://app.<your-domain>/auth/oidc/callback
CAPSILO_AUTH__OIDC__GROUPS_CLAIM=groups
CAPSILO_AUTH__OIDC__SCOPES=openid,profile,email,groups
```

> Capsilo reads `groups` from `id_token` and automatically falls back to `/userinfo` when absent.

---

## 5. Zitadel

### Step 1 — Create the Project, Roles, and Application

1. In your Zitadel organization, create a **Project** (e.g. `Capsilo`) and define your roles (e.g. `capsilo-admins`, `engineering`).
2. Under **General**, enable **Assert Roles on Authentication** so Zitadel includes granted roles in the `id_token` and `/userinfo` response.
3. Add a **Web** application (Authentication Method: **Code**, or **PKCE** for a public client):
   - **Redirect URIs**: `https://app.<your-domain>/auth/oidc/callback`
   - **Grant Types**: `Authorization Code`
   - **Response Types**: `Code`
4. Copy the **Client ID** (and **Client Secret** if using a confidential Web app).

### Step 2 — Configure Capsilo

Zitadel emits project roles as a JSON map:

```json
{
  "urn:zitadel:iam:org:project:roles": {
    "capsilo-admins": { "<org-id>": "<org-domain>" },
    "engineering": { "<org-id>": "<org-domain>" }
  }
}
```

Capsilo checks exact top-level claim names first (preserving dots/colons) and automatically extracts **sorted object keys** (`["engineering", "capsilo-admins"]`):

```env
CAPSILO_AUTH__DEV_LOGIN_ENABLED=false
CAPSILO_AUTH__OIDC__ENABLED=true
CAPSILO_AUTH__OIDC__ISSUER_URL=https://<your-zitadel-domain>
CAPSILO_AUTH__OIDC__CLIENT_ID=<zitadel-client-id>
CAPSILO_AUTH__OIDC__CLIENT_SECRET=<zitadel-client-secret> # empty if using PKCE public app
CAPSILO_AUTH__OIDC__REDIRECT_URL=https://app.<your-domain>/auth/oidc/callback
CAPSILO_AUTH__OIDC__GROUPS_CLAIM=urn:zitadel:iam:org:project:roles
CAPSILO_AUTH__OIDC__SCOPES=openid,profile,email
```

---

## 6. Microsoft Entra ID

### Step 1 — Register the Application

1. In the Microsoft Entra admin center → **App registrations → New registration**:
   - **Name**: `Capsilo`
   - **Redirect URI**: **Web** → `https://app.<your-domain>/auth/oidc/callback`
2. Go to **Certificates & secrets → New client secret** and copy the secret **Value**.
3. Go to **Token configuration → Add groups claim**:
   - Select the group types to emit (e.g. *Security groups*).
   - Under **ID**, choose **Group ID** (or `sAMAccountName` / `Cloud-only group display names` if synced).
   - *(Alternatively, define **App roles** and set `CAPSILO_AUTH__OIDC__GROUPS_CLAIM=roles`.)*
4. Note your **Directory (tenant) ID** and **Application (client) ID**.

### Step 2 — Configure Capsilo

```env
CAPSILO_AUTH__DEV_LOGIN_ENABLED=false
CAPSILO_AUTH__OIDC__ENABLED=true
CAPSILO_AUTH__OIDC__ISSUER_URL=https://login.microsoftonline.com/<tenant-id>/v2.0
CAPSILO_AUTH__OIDC__CLIENT_ID=<application-client-id>
CAPSILO_AUTH__OIDC__CLIENT_SECRET=<client-secret-value>
CAPSILO_AUTH__OIDC__REDIRECT_URL=https://app.<your-domain>/auth/oidc/callback
CAPSILO_AUTH__OIDC__GROUPS_CLAIM=groups # or roles if using App roles
CAPSILO_AUTH__OIDC__SCOPES=openid,profile,email
```

---

## 7. Okta

### Step 1 — Create the OIDC App & Groups Claim

1. In Okta Admin Console → **Applications → Create App Integration**:
   - **Sign-in method**: `OIDC - OpenID Connect`
   - **Application type**: `Web Application`
   - **Grant type**: `Authorization Code`
   - **Sign-in redirect URIs**: `https://app.<your-domain>/auth/oidc/callback`
2. Under **Security → API → Authorization Servers → `default` → Claims → Add Claim**:
   - **Name**: `groups`
   - **Include in token type**: `ID Token` (Always) — or include in `groups` scope.
   - **Value type**: `Groups`
   - **Filter**: e.g. `Matches regex` `.*` (or scope to your app's prefix).
3. Assign users/groups to the application and copy the **Client ID** and **Client secret**.

### Step 2 — Configure Capsilo

```env
CAPSILO_AUTH__DEV_LOGIN_ENABLED=false
CAPSILO_AUTH__OIDC__ENABLED=true
CAPSILO_AUTH__OIDC__ISSUER_URL=https://<your-org>.okta.com/oauth2/default
CAPSILO_AUTH__OIDC__CLIENT_ID=<okta-client-id>
CAPSILO_AUTH__OIDC__CLIENT_SECRET=<okta-client-secret>
CAPSILO_AUTH__OIDC__REDIRECT_URL=https://app.<your-domain>/auth/oidc/callback
CAPSILO_AUTH__OIDC__GROUPS_CLAIM=groups
CAPSILO_AUTH__OIDC__SCOPES=openid,profile,email,groups
```

---

## 8. Dex

### Step 1 — Add a Static Client in Dex

In your Dex config YAML:

```yaml
issuer: https://dex.<your-domain>

staticClients:
  - id: capsilo
    secret: '<client-secret>'
    name: Capsilo
    redirectURIs:
      - https://app.<your-domain>/auth/oidc/callback
```

Make sure your configured Dex connector (LDAP, GitHub, GitLab, OIDC, etc.) requests and maps groups (for example, `loadAllGroups: true` for GitHub or a `groupSearch` block for LDAP).

### Step 2 — Configure Capsilo

```env
CAPSILO_AUTH__DEV_LOGIN_ENABLED=false
CAPSILO_AUTH__OIDC__ENABLED=true
CAPSILO_AUTH__OIDC__ISSUER_URL=https://dex.<your-domain>
CAPSILO_AUTH__OIDC__CLIENT_ID=capsilo
CAPSILO_AUTH__OIDC__CLIENT_SECRET=<client-secret>
CAPSILO_AUTH__OIDC__REDIRECT_URL=https://app.<your-domain>/auth/oidc/callback
CAPSILO_AUTH__OIDC__GROUPS_CLAIM=groups
CAPSILO_AUTH__OIDC__SCOPES=openid,profile,email,groups
```

---

## How Capsilo Reads OIDC Claims

- **Security invariants**: Authorization Code Flow with **PKCE (`S256`)**, mandatory non-empty **nonce** verified in constant time, 10 s HTTP timeout on discovery/token/userinfo requests, and strict **`sub` matching** (`userinfo.sub == id_token.sub` per OIDC Core §5.3.4) before trusting `/userinfo` claims.
- **Claim lookup (`CAPSILO_AUTH__OIDC__GROUPS_CLAIM`)**: Checks the exact top-level claim key first (preserving flat dotted or namespaced keys like `https://example.com/groups` or `urn:zitadel:iam:org:project:roles`), then walks nested JSON objects by `.` (like Keycloak's `realm_access.roles` or `resource_access.capsilo.roles`).
- **Accepted group claim formats**:
  - Array of strings: `["engineering", "admins"]`
  - Array of objects: `[{"name": "ops"}, {"id": "grp-2"}]` (`name` preferred, `id` fallback)
  - Object map (e.g. Zitadel roles): `{"admin": {...}, "viewer": {...}}` → sorted keys
  - Single string: `"engineering"`
  - Values are trimmed, empty entries dropped, and duplicates removed deterministically.
- **Display name fallback**: `name` → `given_name + " " + family_name` → `preferred_username` → `nickname` (checked in `id_token` first, then `/userinfo`).
- **`/userinfo` fallback**: Triggered automatically if `email`, display name, or groups are missing from `id_token`.
- **Public PKCE clients**: Leave `CAPSILO_AUTH__OIDC__CLIENT_SECRET` empty (or whitespace-only) to send `client_id` in the token form body without an `Authorization: Basic` header.

---

## Troubleshooting

| Symptom | Common cause & fix |
|---|---|
| `redirect_uri_mismatch` | `CAPSILO_AUTH__OIDC__REDIRECT_URL` must match the IdP's configured redirect URI exactly (scheme, host, port, and `/auth/oidc/callback` path). |
| `401 Unauthorized` on callback | Open the dashboard on the exact host of `CAPSILO_AUTH__OIDC__REDIRECT_URL` (e.g. `app.localhost:8080`, not `localhost:8080`) so the temporary PKCE flow cookie is sent back to `/auth/oidc/callback`. |
| Discovery error on issuer URL | Capsilo automatically retries discovery once with/without a trailing `/` (needed for Authentik and similar IdPs). Verify `/.well-known/openid-configuration` is reachable from the `backend` container/pod. |
| `oidcadapter: email is not verified` | Your IdP explicitly returned `email_verified: false` (in `id_token`, or in `/userinfo` when `email` came from `/userinfo`). Verify the user's email in the IdP; omitting `email_verified` is allowed, explicit `false` is always rejected. |
| Empty group list in `/api/v1/me` | Confirm the required scope (`groups` for Pocket ID, Authelia, Okta, Dex) is in `CAPSILO_AUTH__OIDC__SCOPES`, and that `CAPSILO_AUTH__OIDC__GROUPS_CLAIM` matches either the exact top-level claim name or nested dot-path (e.g. `realm_access.roles`). |
| `CAPSILO_AUTH__ADMIN_GROUPS` does not grant admin console | `CAPSILO_AUTH__ADMIN_GROUPS` is comma-separated and matches group names exactly (case-sensitive). Check your exact groups via `GET /api/v1/me`. Note: admin groups grant access only to the admin console (aggregates, templates, quotas), **never** to other users' artefacts or content. |
| Public PKCE client rejected at token endpoint | Ensure `CAPSILO_AUTH__OIDC__CLIENT_SECRET` is empty/unset so Capsilo sends `client_id` in the form body without an `Authorization: Basic` header. |
| TLS / self-signed CA error | If your IdP uses an internal or self-signed CA, mount your CA bundle into `/etc/ssl/certs/` (or set `SSL_CERT_FILE`) on the `backend` container/pod. |
