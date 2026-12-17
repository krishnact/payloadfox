# Security Policy

## Supported versions

| Version | Supported |
|---|---|
| latest release | ✅ |
| `main` branch | ✅ (development) |

## Reporting a vulnerability

Please report security issues **privately**, not via a public GitHub issue:

- Use [GitHub Security Advisories](https://github.com/stacklab-cs/payloadfox/security/advisories/new), or
- email security@stacklab.dev with the word `payloadfox` in the subject.

We acknowledge reports within 3 business days and aim for a fix or a
mitigation plan within 30 days for confirmed issues. You will be credited in
the release notes unless you prefer anonymity.

## Scope highlights

PayloadFox takes several trust boundaries seriously. Reports that target
these are especially welcome:

- **SSRF**: the worker must never dial private IP ranges directly; only
  `PF_ALLOW_PRIVATE=true` or a registered tunnel agent may reach them
  (`internal/connector/policy.go`).
- **Tenant isolation**: every query, job and secret must be scoped to
  organization/project/environment.
- **Session & key handling**: API keys/source secrets are stored hashed
  (SHA-256) and shown once; session cookies are HttpOnly and origin-gated
  by a strict CORS allowlist.
- **Tunnel**: the agent CA, bootstrap tokens (single-use) and the
  service-alias allowlist are the security model — bypasses of any of the
  three are high severity.
- **Payment webhooks**: the Stripe (`/v1/billing/webhook`) and Doku
  (`/v1/billing/doku/webhook`) notification routes are public URLs by design —
  providers cannot present a tenant credential. Authentication is the HMAC
  signature header on every request; a delivery that fails signature or
  timestamp-tolerance verification must never change subscription state.

## Hardening guidance for self-hosters

- Run Postgres/Redis/MinIO with non-default credentials
  (`POSTGRES_PASSWORD`, `MINIO_ROOT_PASSWORD` in `.env`).
- Set `COOKIE_SECURE=true` and a restrictive `ALLOWED_ORIGINS` behind HTTPS.
- Keep `TUNNEL_CA_DIR` storage backed up but access-restricted — it can mint
  agent certificates.
- Pin release images by digest instead of `latest`.
