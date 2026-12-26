# Authentik SSO Configuration (OIDC & SAML 2.0)

> Looking to configure another identity provider (**Pocket ID**, **Keycloak**, **Authelia**, **Zitadel**, **Microsoft Entra ID**, **Okta**, or **Dex**)? See the full multi-IdP guide in [docs/sso-providers.md](./sso-providers.md).

Capsilo natively supports **OIDC** (recommended for Authentik) and **SAML 2.0**, with automatic synchronization of the email, display name and **groups** on every login.

---

## 1. Connect Authentik over OIDC (recommended)

### Step 1 — Create the Provider in Authentik

In the Authentik admin interface → **Applications → Providers → Create** → choose **OAuth2/OpenID Provider**:

| Authentik field | Value |
|---|---|
| **Name** | `Capsilo` |
| **Authorization flow** | `default-provider-authorization-implicit-consent` (or explicit) |
| **Client type** | **`Confidential`** |
| **Client ID** | Copy this value → `CAPSILO_AUTH__OIDC__CLIENT_ID` |
| **Client Secret** | Copy this value → `CAPSILO_AUTH__OIDC__CLIENT_SECRET` |
| **Redirect URIs / Origins (Strict)** | `https://app.<your-domain>/auth/oidc/callback` *(locally: `http://app.localhost:8080/auth/oidc/callback`)* |
| **Signing Key** | Choose an RSA certificate (e.g. `authentik Self-signed Certificate`) |
| **Advanced protocol settings → Scopes** | Select **`openid`**, **`email`**, **`profile`** |

> **Authentik group synchronization**: in Authentik, the default mapping `authentik default OAuth Mapping: OpenID 'profile'` automatically includes the user's group list in the `groups` claim. Capsilo reads `groups` from the `id_token` **and automatically falls back to `/userinfo`** when it is absent from the `id_token`.

### Step 2 — Create the Application in Authentik

In **Applications → Applications → Create**:
- **Name**: `Capsilo`
- **Slug**: `capsilo`
- **Provider**: select the `Capsilo` provider created above.

Note the **OpenID Configuration Issuer** on the provider page:
```
https://<your-authentik>/application/o/capsilo/
```
*(Capsilo automatically handles the presence or absence of the trailing `/`.)*

### Step 3 — Configure the Capsilo `backend` pod

#### Via environment variables (k3s / Docker)

```env
CAPSILO_AUTH__DEV_LOGIN_ENABLED=false
CAPSILO_AUTH__OIDC__ENABLED=true
CAPSILO_AUTH__OIDC__ISSUER_URL=https://<your-authentik>/application/o/capsilo/
CAPSILO_AUTH__OIDC__CLIENT_ID=<your_app_id>
CAPSILO_AUTH__OIDC__CLIENT_SECRET=<your_app_secret>
CAPSILO_AUTH__OIDC__REDIRECT_URL=https://app.<your-domain>/auth/oidc/callback
CAPSILO_AUTH__OIDC__GROUPS_CLAIM=groups
CAPSILO_AUTH__OIDC__SCOPES=openid,profile,email
```

#### Or via YAML (`config.yaml`)

```yaml
auth:
  dev_login_enabled: false
  oidc:
    enabled: true
    issuer_url: "https://<your-authentik>/application/o/capsilo/"
    client_id: "<your_app_id>"
    client_secret: "<your_app_secret>"
    redirect_url: "https://app.<your-domain>/auth/oidc/callback"
    groups_claim: "groups"
    scopes: ["openid", "profile", "email"]
```

### Test Authentik locally with Docker Compose

Create a `.env` file (git-ignored) or edit the `backend` service variables in `docker-compose.yml`:
- Redirect URI in Authentik: `http://app.localhost:8080/auth/oidc/callback`
- `CAPSILO_AUTH__OIDC__ENABLED=true`
- `CAPSILO_AUTH__OIDC__ISSUER_URL=https://<your-authentik>/application/o/capsilo/`
- `CAPSILO_AUTH__OIDC__CLIENT_ID=<app_id>`
- `CAPSILO_AUTH__OIDC__CLIENT_SECRET=<app_secret>`
- `CAPSILO_AUTH__OIDC__REDIRECT_URL=http://app.localhost:8080/auth/oidc/callback`

Restart the backend:
```bash
docker compose up -d backend
```
The **"Continue with SSO (OIDC)"** button appears automatically on `http://app.localhost:8080`. Once logged in, check your groups in the user panel at the bottom left (or via `GET /api/v1/me`).

---

## 2. Connect Authentik over SAML 2.0 (alternative)

If you prefer SAML 2.0:

1. Generate an RSA key/certificate pair for the Service Provider (mounted as a Secret on the `backend` pod):
   ```bash
   openssl req -x509 -newkey rsa:2048 -keyout saml.key -out saml.crt -days 3650 -nodes -subj "/CN=capsilo"
   ```
2. Configure the `backend` pod:
   ```env
   CAPSILO_AUTH__SAML__ENABLED=true
   CAPSILO_AUTH__SAML__ENTITY_ID=https://app.<your-domain>/auth/saml/metadata
   CAPSILO_AUTH__SAML__ACS_URL=https://app.<your-domain>/auth/saml/acs
   CAPSILO_AUTH__SAML__IDP_METADATA_URL=https://<your-authentik>/api/v3/providers/saml/<provider-id>/metadata/?download
   CAPSILO_AUTH__SAML__CERT_PATH=/etc/capsilo/saml/saml.crt
   CAPSILO_AUTH__SAML__KEY_PATH=/etc/capsilo/saml/saml.key
   CAPSILO_AUTH__SAML__GROUPS_ATTRIBUTE=http://schemas.xmlsoap.org/claims/Group
   CAPSILO_AUTH__SAML__EMAIL_ATTRIBUTE=http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress
   CAPSILO_AUTH__SAML__NAME_ATTRIBUTE=http://schemas.xmlsoap.org/ws/2005/05/identity/claims/name
   ```
3. In Authentik (SAML Provider):
   - **ACS URL**: `https://app.<your-domain>/auth/saml/acs`
   - **Issuer / Audience**: `https://app.<your-domain>/auth/saml/metadata`
   - **Service Provider Binding**: `Post`
   - The SP metadata is exposed at `GET https://app.<your-domain>/auth/saml/metadata`.

---

## 3. SSO troubleshooting

| Symptom | Common cause & fix |
|---|---|
| `redirect_uri_mismatch` on the Authentik side | Make sure `CAPSILO_AUTH__OIDC__REDIRECT_URL` matches exactly (scheme + host + port + `/auth/oidc/callback` path) the Redirect URI in Authentik. |
| `401 Unauthorized` when returning from the callback | Make sure you open the dashboard on the same host as `CAPSILO_AUTH__OIDC__REDIRECT_URL` (`app.localhost:8080`, not `localhost:8080`) so the temporary PKCE cookie `capsilo_oidc_flow` is sent back to the callback. |
| Empty group list in `/api/v1/me` | In Authentik → Provider → *Property Mappings*, make sure `OpenID 'profile'` (or a mapping exposing `groups`) is selected, and that `CAPSILO_AUTH__OIDC__GROUPS_CLAIM` matches the claim name. |
| TLS / self-signed certificate error | If your Authentik uses an internal CA, mount the CA certificate in `/etc/ssl/certs/` on the `backend` pod. |
