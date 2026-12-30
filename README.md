# mjr.wtf

A simple URL shortener written in Go with SQLite storage, built for speed and ease of deployment.

## 🎬 See It In Action

![mjr.wtf TUI Demo - Interactive terminal UI showing URL list, creation, analytics, and vim-like navigation](./docs-site/public/images/tui/demo-light.gif)

*The Terminal UI in action: list URLs, create short links, view analytics, all from your terminal with vim-like keybindings.*

## ✨ Key Features

- **Fast & Lightweight** - Minimal dependencies, SQLite database, sub-millisecond redirects
- **RESTful API** - OpenAPI 3.0 documented HTTP API with Bearer token authentication
- **Web Dashboard** - Create and manage URLs with a dashboard session. Outside a session, use an API token or Tailscale identity to create a link.
- **Terminal UI** - Run `mjr tui --help` for options. Set `MJR_BASE_URL` to the final API address so create and delete requests avoid redirects.
- **Click Analytics** - Track clicks with timestamps, user agents, referrers, and optional GeoIP
- **URL Health Checks** - Optional periodic checks for dead links with opt-in Wayback Machine lookups. Disabling checks restores redirects and retains stored status for later use.
- **Rate Limiting** - Redirects, API requests and form submissions use the direct peer IP. Clients behind a proxy share its budget. See [security settings](SECURITY.md) for limits, Tailscale browser restrictions and background status checks.
- **Production Ready** - Prometheus metrics, structured logging, health checks, CORS, security headers
- **Easy Deployment** - Docker images (multi-arch), Docker Compose, or standalone binaries

## 🚀 Quick Start

```bash
git clone https://github.com/matt-riley/mjrwtf.git
cd mjrwtf

# 1. Copy and configure environment variables
cp .env.example .env
# Generate a fresh token with openssl rand -hex 32
# Edit .env and set AUTH_TOKENS (preferred) or AUTH_TOKEN (legacy, leave AUTH_TOKENS unset)
# Compose forwards the settings in .env.example and fixes the container database path and port.

# Set BASE_URL to an HTTP(S) origin such as https://sho.rt with no path, query or fragment.
# Otherwise Compose uses http://localhost on HOST_PORT (default 8080).

# 2. Create a persistent data directory (SQLite database will live here)
mkdir -p data
# Linux only, if UID 1000 lacks write access
sudo chown 1000:1000 data

# 3. Start the server (Docker Compose runs migrations automatically on startup via docker-entrypoint.sh)
make docker-compose-up

# 4. Verify it's running
curl http://localhost:8080/health
```

Visit `http://localhost:8080` to access the web dashboard.

For upgrades, follow the [backup and restore steps](https://docs.mjr.wtf/operations/docker/#upgrade-and-restore). The Compose target rebuilds the image and logs its version at startup.

### Checking existing SQLite databases

The server enforces foreign keys on each connection. This protects future deletions.
To check an existing database without modifying it, substitute its path below.

```sh
sqlite3 -readonly ./data/database.db 'PRAGMA foreign_key_check;'
```

An empty result indicates no foreign key violations. Each reported row identifies
the child table, row ID, parent table and constraint index. Before repairing
violations, stop writers and back up the database. Review the affected clicks
and URL statuses, restore verified missing parents from backup or remove confirmed
orphans in a transaction, then repeat the check.

## 📚 Documentation

For detailed documentation, visit **[docs.mjr.wtf](https://docs.mjr.wtf)**:

- **[Getting Started](https://docs.mjr.wtf/getting-started/overview/)** - Installation, deployment, and initial setup
- **[Configuration](https://docs.mjr.wtf/getting-started/configuration/)** - Environment variables and configuration options
- **[Authentication](https://docs.mjr.wtf/security/)** - Bearer tokens, sessions, and security settings
- **[API Reference](https://docs.mjr.wtf/api/)** - OpenAPI 3.0 specification ([SwaggerUI](https://petstore.swagger.io/?url=https://raw.githubusercontent.com/matt-riley/mjrwtf/main/openapi.yaml) | [ReDoc](https://redocly.github.io/redoc/?url=https://raw.githubusercontent.com/matt-riley/mjrwtf/main/openapi.yaml))
- **[Database Migrations](https://docs.mjr.wtf/operations/migrations/)** - Managing schema changes
- **[Testing](https://docs.mjr.wtf/operations/integration-testing/)** - Running unit and integration tests
- **[Docker Guide](https://docs.mjr.wtf/operations/docker/)** - Container deployment and production setup
- **[Local Development](https://docs.mjr.wtf/getting-started/local-development/)** - Code generation, building, and contributing

### SQLite timestamps and cleanup

Migration 00004 builds an index over UTC instants calculated from existing click
timestamps. It preserves the original rows and fractional seconds. The server
stores new clicks in UTC and converts both inclusive range bounds to UTC.

Migration 00005 indexes URL creation times in UTC and adds covering indexes
for click analytics. The server lists equal creation times by descending ID.
For file-backed WAL databases, analytics uses separate read-only connections.
If an analytics request exceeds the database timeout, it returns HTTP 503
with `{"error":"analytics timed out"}`.

A successful delete stops redirects immediately. The server removes clicks
in batches and resumes any unfinished cleanup on restart.

## 📦 Releases

- Git tags are created by Release Please and use the format `mjrwtf-vX.Y.Z`.
- GitHub Releases include attached `server` + `migrate` binaries (and checksums).
- Docker images are published to GHCR and tagged with `X.Y.Z`, `X.Y`, `X`, and `latest`.

## 🤝 Contributing

Contributions are welcome! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

## 📄 License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
