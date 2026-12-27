# Security Policy

Capsilo is a self-hosted interactive artefacts platform with a security-sensitive isolation model. We appreciate responsible disclosure of security issues.

## Reporting a Vulnerability

**Do not open a public GitHub issue, pull request, or discussion for a security vulnerability.**

Please report vulnerabilities privately through GitHub Security Advisories:

- **https://github.com/JLugagne/capsilo/security/advisories/new**

Include as much detail as possible to help reproduce and assess the issue:

- Affected version or commit SHA
- Deployment mode (Docker Compose, k3s, or custom reverse proxy) and relevant non-secret configuration
- Step-by-step reproduction instructions or a minimal proof of concept
- Expected security boundary vs. actual behavior
- Potential impact (e.g. sandbox escape, cross-artefact access, privilege escalation, anti-IDOR bypass, data exposure)

If you cannot use GitHub Security Advisories, please open a minimal issue stating only that you need a private contact channel — do not include vulnerability details.

## Supported Versions

Only the latest minor release receives security fixes (currently `1.0.x`).

| Version | Supported |
| --- | --- |
| Latest minor release (`1.0.x`) | Yes |
| Older releases (`< 1.0.0`) | No |

Please upgrade to the latest release before reporting a suspected vulnerability.

## Response Targets

Capsilo is maintained on personal time, so response times are **best-effort** rather than backed by a formal SLA:

| Milestone | Target (best-effort) |
| --- | --- |
| Initial acknowledgement | Within 5 business days |
| Triage & severity assessment | Within 10 business days |
| Fix & advisory coordination (accepted issues) | Depends on severity and complexity; we will keep you updated in the advisory thread |

We follow coordinated disclosure and will credit reporters in the advisory unless they prefer to remain anonymous.

## Security Architecture Summary

For full technical details, see [docs/architecture-security.md](docs/architecture-security.md) and [docs/project/guardrails.md](docs/project/guardrails.md). Key security boundaries include:

- **Cross-site per-artefact origin sandbox**: artefacts run only on `<uuid>.<server.artefact_host>` (a different registrable domain than `server.app_host`) inside a restricted `<iframe sandbox="allow-scripts allow-forms allow-popups allow-downloads allow-same-origin">` with a locked-down CSP (`frame-src 'none'`, `object-src 'none'`, `form-action 'none'`, `'wasm-unsafe-eval'` only — never `'unsafe-eval'`).
- **Static shared library CDN host**: `cdn.<server.artefact_host>` serves only platform-owned static libraries under `/libs/`, never user content or cookies.
- **Origin & CSRF defenses**: `/api/v1/*`, `/mcp`, and `/_r/*` reject `Origin: null`, artefact/CDN origins, foreign origins, and cross-site cookie requests; `/api/v1/*` and `/mcp` emit `Cross-Origin-Resource-Policy: same-origin`.
- **Pod & PostgreSQL least privilege**: `serve-frontend` connects only with the restricted `capsilo_renderer` role; `/mcp` stays exclusively on `serve-backend`; per-artefact DocumentDBs run in isolated schemas and roles with shared size quotas.
- **Anti-IDOR & non-content admins**: unauthorized users receive `404 Not Found` (never `403`); administrators (`auth.admin_groups`) have no bypass to read user artefacts, DocumentDBs, comments, shares, or files.
- **Capability URLs & public link hardening**: single-use presigned uploads, short-lived fragment-only read-only preview tickets, argon2id public link passwords, and stateless HMAC-signed unlock cookies (`__Secure-capsilo_unlock`).
- **Immutable security invariant tests**: `tests/e2e-playwright/specs/00-security-invariants.spec.ts` verifies the browser-level isolation barriers in Chromium.

## Scope

### In Scope

- Bypassing the per-artefact origin sandbox, CSP, or Host Shell `MessageChannel` bridge (e.g. reading app cookies/DOM, calling `/api/v1/*` or `/mcp` from an artefact, or running arbitrary scripts on the app or CDN host)
- Cross-artefact data leaks, DocumentDB schema/role escapes, or visitor file serving bypasses (including MIME sniffing / stored XSS via `_files/`)
- Authentication, SSO (OIDC / SAML 2.0), OAuth 2.1, PAT, session, or unlock-cookie vulnerabilities
- Anti-IDOR bypasses (reading, listing, or modifying resources without access, or admin access to user content)
- Privilege escalation between `read`, `contribute`, `editor`, `owner`, or `capsilo_renderer`
- Server-side vulnerabilities in the Go backend, renderer, MCP server, TSX/JSX build worker, PPTX export, or outbound webhook SSRF protections
- Supply-chain or dependency vulnerabilities that are demonstrably exploitable in a default production configuration

### Out of Scope

- Automated scanner / fuzzer output without a concrete, reproducible security impact
- Development-only or intentionally insecure configurations, such as:
  - Running with `auth.dev_login_enabled: true` (`CAPSILO_AUTH__DEV_LOGIN_ENABLED=true`)
  - Using the placeholder `security.master_key` from `configs/config.example.yaml` (`0123456789abcdef...`) or example passwords from `docker-compose.yml`
  - Disabling TLS / HTTPS in production, or misconfigured reverse proxies / missing wildcard DNS or certificates
  - Same-site `app_host` / `artefact_host` setups (which `config.Load` refuses)
- Known, documented residual risk: cross-artefact cookie *integrity* when operators do not list their artefact domain on the Public Suffix List (see [docs/architecture-security.md](docs/architecture-security.md) §3.7)
- Social engineering, phishing, or denial-of-service against third-party infrastructure
- Vulnerabilities requiring physical access, database superuser access, or already-compromised host/cluster administration
