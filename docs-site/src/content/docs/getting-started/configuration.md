---
title: Configuration
description: Environment variables and auth configuration.
---

mjr.wtf is configured via environment variables.

## Authentication tokens

At least one token must be set for the server to start:

Generate a fresh random token before startup. The old sample token is rejected, including during rotation.

- Preferred: `AUTH_TOKENS` (comma-separated, supports rotation)
- Legacy: `AUTH_TOKEN` (single token; used only if `AUTH_TOKENS` is unset)

Example:

```bash
export AUTH_TOKENS=token-current,token-next
# or:
export AUTH_TOKEN=token-current
```

## Common variables

- `DATABASE_URL` (required)
  - SQLite-only: set this to a **file path** (e.g. `./database.db`).
  - URL-form values (anything containing `://`) are rejected to avoid SQLite creating a local file literally named after the URL.
- `SERVER_PORT` (default: 8080)
- `BASE_URL` defaults to `http://localhost:8080`. Use a public HTTP or HTTPS origin with a host and optional port or trailing slash. Credentials, path prefixes, queries and fragments are rejected.
- `ALLOWED_ORIGINS` (default: `*`) applies only in standard mode. Tailscale mode disables CORS.
- `DB_TIMEOUT` must be a positive duration and defaults to `5s`.

## Rate limiting

- `REDIRECT_RATE_LIMIT_PER_MINUTE` (default: `120`)
- `API_RATE_LIMIT_PER_MINUTE` (default: `60`)

## Redirect click recording (async)

- `REDIRECT_CLICK_WORKERS` (default: `100`)
- `REDIRECT_CLICK_QUEUE_SIZE` (default: `REDIRECT_CLICK_WORKERS*2`)

## Tailscale access

Set `TAILSCALE_ENABLED=true`, `TAILSCALE_HOSTNAME` and a private, persistent
`TAILSCALE_STATE_DIR`. Supply `TAILSCALE_AUTH_KEY` for unattended registration
and optionally `TAILSCALE_CONTROL_URL` for a custom control plane.

Open `http://<tailscale-hostname>:<SERVER_PORT>/dashboard` from the tailnet.
The dashboard and URL API use Tailscale WhoIs instead of tokens or login sessions.
Restrict access with your tailnet policy. The ordinary HTTP port serves only the
home page, short-link redirects and health probes. Point `BASE_URL` at the
public redirect origin. Funnel is unsupported. If the private listener cannot
start, startup fails instead of falling back to public admin access.

## Observability + security

- `SECURE_COOKIES` (default: `false`; enable with HTTPS)
- `LOG_LEVEL` (default: `info`; debug, info, warn, error)
- `LOG_FORMAT` (default: `json`; json or pretty)
- `METRICS_AUTH_ENABLED` (default: `false`)
- `ENABLE_HSTS` (default: `false`; only enable behind HTTPS)
- `LOG_STACK_TRACES` (default: `true`; controls panic stack traces in logs)

## URL status checker (optional)

A background job can periodically check whether destination URLs are returning HTTP 404/410 and store the last seen status.

- Redirects **do not** perform a live/on-request destination check.
- Disabling the checker bypasses stored gone statuses without deleting them. Re-enabling it restores the stored decisions until a new check updates them.
- Timeouts, connection errors and HTTP 401, 403, 408, 425, 429 and 5xx responses preserve the last confirmed gone status and eligible archive. A 2xx or 3xx response clears it.
- When the checker is enabled and a short URL is marked as gone, `GET /{shortCode}` returns an HTML interstitial with the stored status code (404 or 410) and (when available) a Wayback Machine link.

Environment variables (Go duration format like `5m`, `6h`, `168h`):

- `URL_STATUS_CHECKER_ENABLED` (default: `false`)
- `URL_STATUS_CHECKER_POLL_INTERVAL` (default: `5m`)
- `URL_STATUS_CHECKER_ALIVE_RECHECK_INTERVAL` (default: `6h`)
- `URL_STATUS_CHECKER_GONE_RECHECK_INTERVAL` (default: `24h`)
- `URL_STATUS_CHECKER_BATCH_SIZE` (default: `100`)
- `URL_STATUS_CHECKER_CONCURRENCY` (default: `5`)
- `URL_STATUS_CHECKER_ARCHIVE_LOOKUP_ENABLED` (default: `false`)
- `URL_STATUS_CHECKER_ARCHIVE_RECHECK_INTERVAL` (default: `168h`)

**Privacy note:** Archive lookups disclose the full scheme, host, port and path for eligible gone links. URLs with a query, fragment or embedded credentials are excluded. When enabled, the checker makes outbound HTTP requests to destination URLs and (if archive lookup is enabled) to `https://archive.org/wayback/available`.

Example:

```bash
export DATABASE_URL=./database.db
```

## Optional integrations

- `DISCORD_WEBHOOK_URL` (default: empty) sets the Discord notification webhook.
- `GEOIP_ENABLED` (default: `false`) enables country lookup for redirect clicks.
- `GEOIP_DATABASE` (default: empty) is the required MaxMind database path when GeoIP is enabled.
