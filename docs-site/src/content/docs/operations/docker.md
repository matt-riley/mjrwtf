---
title: Docker
description: Build and run mjr.wtf using Docker.
---


This guide explains how to build and run the mjr.wtf URL shortener using Docker.

## Quick Start with Pre-built Images

Copy `.env.example` to `.env` and set `AUTH_TOKENS` to a private value.
Create a dedicated directory for SQLite. On Linux the container runs as UID and GID 1000.
If your account uses a different UID, grant that user write access to this new directory
with `sudo chown 1000:1000 ./data` before starting the container.

```bash
mkdir -p ./data
# Linux only, if UID 1000 lacks write access
sudo chown 1000:1000 ./data

# Pull the latest version
docker pull ghcr.io/matt-riley/mjrwtf:latest

# Run with environment file
docker run -d \
  --stop-timeout 35 \
  --name mjrwtf \
  -p 8080:8080 \
  --env-file .env \
  --mount type=bind,src="$PWD/data",dst=/app/data \
  -e DATABASE_URL=/app/data/database.db \
  ghcr.io/matt-riley/mjrwtf:latest
```

The explicit database path overrides the local default in `.env`.
Restarting a container retains its writable layer. Removing the container discards that layer.
To keep links across replacement, run the same command from the same directory so the new
container mounts the existing `data` directory. Back up that directory before upgrades.

Available image tags:
- `latest` - Latest published release
- `1.2.3` - Specific semantic version (from the release tag `mjrwtf-v1.2.3`)
- `1.2` - Latest patch version in the 1.2.x series
- `1` - Latest minor and patch version in the 1.x series

All images support both `linux/amd64` and `linux/arm64` architectures.

## Overview

The project includes a multi-stage Dockerfile that:
- Uses `golang:1.27-alpine` for building (with CGO support for SQLite)
- Uses `alpine:latest` for the runtime image
- Creates a minimal, secure container (~20-30MB without GeoIP database)
- Runs as a non-root user for security
- Includes health checks

## Building the Docker Image

### Using Pre-built Images (Recommended)

Production-ready images are automatically built and published to GitHub Container Registry on each release.

To rebuild an existing published release, run **Actions → Release artifacts → Run workflow** on `main` with the full tag, such as `mjrwtf-v1.2.3`. This replaces the release assets and publishes the versioned image for both architectures. Only the latest release updates the major, minor and `latest` tags. Check the publishing step locally with `bash scripts/test-release-images.sh` using simulated registry calls.

```bash
# Pull a specific version
docker pull ghcr.io/matt-riley/mjrwtf:1.0.0

# Pull the latest version
docker pull ghcr.io/matt-riley/mjrwtf:latest

# Tag for local use
docker tag ghcr.io/matt-riley/mjrwtf:latest mjrwtf:latest
```

### Building Locally

```bash
# Build the image
docker build -t mjrwtf:latest .

# Build with a specific tag
docker build --build-arg VERSION=1.0.0 -t mjrwtf:1.0.0 .
```

The build process:
1. Installs build dependencies (gcc, musl-dev for CGO)
2. Downloads Go dependencies
3. Generates Templ templates
4. Compiles the server binary with CGO enabled
5. Creates a minimal runtime image with only the binary

## Running the Container

Prepare `./data` as in the quick start. On Linux, grant UID 1000 write access with
`sudo chown 1000:1000 ./data` if needed. These commands give Docker 35 seconds to
stop the service, allowing the server up to 30 seconds to drain requests and clicks.

### Basic Usage

```bash
docker run -d \
  --stop-timeout 35 \
  --name mjrwtf \
  -p 8080:8080 \
  -v ./data:/app/data \
  -e DATABASE_URL=/app/data/database.db \
  -e AUTH_TOKENS=your-secret-token \
  mjrwtf:latest
```

### With Environment File

Create a `.env` file (copy from `.env.example`):

```bash
docker run -d \
  --stop-timeout 35 \
  --name mjrwtf \
  -p 8080:8080 \
  --env-file .env \
  --mount type=bind,src="$PWD/data",dst=/app/data \
  -e DATABASE_URL=/app/data/database.db \
  mjrwtf:latest
```

### With SQLite and Persistent Storage

```bash
docker run -d \
  --stop-timeout 35 \
  --name mjrwtf \
  -p 8080:8080 \
  -v ./data:/app/data \
  -e DATABASE_URL=/app/data/database.db \
  -e AUTH_TOKENS=your-secret-token \
  mjrwtf:latest
```

### With GeoIP Database

```bash
docker run -d \
  --stop-timeout 35 \
  --name mjrwtf \
  -p 8080:8080 \
  -v ./data:/app/data \
  -v ./GeoLite2-Country.mmdb:/app/geoip.mmdb:ro \
  -e DATABASE_URL=/app/data/database.db \
  -e AUTH_TOKENS=your-secret-token \
  -e GEOIP_ENABLED=true \
  -e GEOIP_DATABASE=/app/geoip.mmdb \
  mjrwtf:latest
```

## Docker Compose

The project includes a `docker-compose.yml` file that runs the server with a persistent SQLite database in a bind-mounted `./data` directory.

### Quick Start

```bash
# 1. Copy environment variables
cp .env.example .env
# Edit .env to set AUTH_TOKENS (preferred) or AUTH_TOKEN (legacy)

# 2. Prepare a persistent data directory
mkdir -p data
# Linux only, if UID 1000 lacks write access
sudo chown 1000:1000 data

# 3. Start the server (Docker Compose runs migrations automatically on startup via docker-entrypoint.sh)
make docker-compose-up

# 4. Verify the application is ready
curl http://localhost:8080/health
curl http://localhost:8080/ready

# View logs
make docker-compose-logs

# Stop the service
make docker-compose-down
```

**Note:** The container uses `/app/data/database.db`; the bind mount maps that to `./data/database.db` on the host.

### Upgrade and restore

Run these commands from the Compose project directory. Keep the same `.env` and
data directory throughout. If you set `DATA_DIR`, substitute that path for `./data`.
Stop every writer before copying the directory so the backup includes any SQLite WAL files.

```bash
docker compose stop
previous=$(git rev-parse HEAD)
backup=$(mktemp -d ../mjrwtf-backup.XXXXXXXX)
cp -a ./data "$backup/data"
sqlite3 "$backup/data/database.db" 'PRAGMA integrity_check;'
echo "$previous $backup"
```

Continue only if the integrity check prints `ok`. Record the backup path and the
current revision from `git rev-parse HEAD`. Then upgrade and check the startup log.

```bash
git pull --ff-only
make docker-compose-up
docker compose logs --tail=100 mjrwtf | grep 'configuration loaded'
curl -fsS http://localhost:8080/ready
```

The Make target rebuilds the image and runs pending migrations on startup.
The logged `version` defaults to the short Git revision. Set `VERSION` to override
it. A direct Docker build defaults to `dev` unless you pass `--build-arg VERSION=...`.

To restore, stop the service, return to the recorded revision and replace the
entire data directory. Keep the upgraded copy separate so stale WAL files cannot
mix with the backup. Set `previous` and `backup` to the recorded values if using a new shell.

```bash
docker compose stop
git switch --detach "$previous"
mv ./data "$(mktemp -d ../mjrwtf-upgraded.XXXXXXXX)/data"
cp -a "$backup/data" ./data
# Older Make targets may reuse the upgraded image.
docker compose up -d --build
curl -fsS http://localhost:8080/ready
```

### Troubleshooting

**Services won't start:**
```bash
# Check service status
docker compose ps

# View logs
docker compose logs

# Rebuild containers
docker compose up -d --build
```

**Port already in use:**
```bash
# Check what's using port 8080
lsof -i :8080

# Use a different port (edit docker-compose.yml)
# Change "8080:8080" to "9090:8080"
```

## Environment Variables

Compose forwards the server settings listed in `.env.example` from the shell or project `.env` file. Shell values take precedence. Compose fixes `DATABASE_URL` at `/app/data/database.db` and `SERVER_PORT` at 8080. Use `HOST_PORT` to change the published port.

Compose forwards DB_TIMEOUT, REDIRECT_CLICK_WORKERS, REDIRECT_CLICK_QUEUE_SIZE and all URL_STATUS_CHECKER_* settings. Leave the queue size unset to use twice the worker count.

See `.env.example` for all available environment variables:

- `DATABASE_URL` - SQLite database file path (required)
- `AUTH_TOKENS` - API authentication tokens (recommended; comma-separated; takes precedence)
- `AUTH_TOKEN` - API authentication token (legacy; used only if AUTH_TOKENS is unset)
- `SERVER_PORT` - HTTP server port (default: 8080)
- `LOG_LEVEL` - Log level: debug, info, warn, error (default: info)
- `LOG_FORMAT` - Log format: json, pretty (default: json)
- `ALLOWED_ORIGINS` - CORS allowed origins (default: *)
- `GEOIP_ENABLED` - Enable GeoIP tracking (default: false)
- `GEOIP_DATABASE` - Path to GeoIP database (required if GEOIP_ENABLED=true)

## Health Checks

The container includes a health check that queries the `/health` endpoint (liveness) on the internal `SERVER_PORT`. For orchestrator-style readiness probes, use `/ready`.

```bash
# Check container health
docker ps

# View health check logs
docker inspect --format='{{json .State.Health}}' mjrwtf | jq
```

The health check configuration:
- **Interval:** 30 seconds
- **Timeout:** 3 seconds
- **Start Period:** 5 seconds
- **Retries:** 3

## Image Size

Expected image sizes:
- **Without GeoIP database:** ~20-30MB
- **With GeoIP database:** ~30-80MB (depending on database size)

Check image size:

```bash
docker images mjrwtf
```

## Security

The Docker image follows security best practices:

1. **Non-root User:** Runs as user `appuser` (UID 1000)
2. **Minimal Base:** Uses Alpine Linux for small attack surface
3. **No Secrets:** Secrets are passed via environment variables, not baked in
4. **Read-only GeoIP:** GeoIP database mounted read-only when used
5. **Health Checks:** Monitors application health

## Troubleshooting

### Container Won't Start

```bash
# Check logs
docker logs mjrwtf

# Common issues:
# - Missing AUTH_TOKENS/AUTH_TOKEN environment variable
# - Invalid DATABASE_URL
# - Database connection failed
```

### Health Check Failing

```bash
# Check if the service is responding
docker exec mjrwtf curl -f http://localhost:8080/health

# Check application logs
docker logs mjrwtf
```

### Port Already in Use

```bash
# Use a different port
docker run --stop-timeout 35 -p 9090:8080 --env-file .env \
  -v ./data:/app/data -e DATABASE_URL=/app/data/database.db mjrwtf:latest
```

### Database Migrations

The image runs migrations automatically on startup via `docker-entrypoint.sh` (it executes `./migrate up` before starting the server).

Ensure `DATABASE_URL` points to a writable SQLite file (for example `/app/data/database.db` with `-v ./data:/app/data`).

Only the server command runs automatic migrations. Command overrides such as `./migrate status` and `./migrate down` run directly, without applying pending upgrades first. To apply migrations explicitly:

```bash
docker run --rm --stop-timeout 35 \
  -v ./data:/app/data \
  -e DATABASE_URL=/app/data/database.db \
  mjrwtf:latest ./migrate up
```

## Development

For local development, prefer running the server directly on your host (e.g. `make build-server && ./bin/server`) rather than bind-mounting over `/app` (which would hide the container binaries).

## Production Deployment

For production:

1. Use specific image tags (not `latest`)
2. Set strong `AUTH_TOKENS` (recommended) or `AUTH_TOKEN`
3. Configure proper CORS (`ALLOWED_ORIGINS`)
4. Use `LOG_FORMAT=json` for structured logging
5. Mount a volume for persistent SQLite data
6. Use secrets management (Docker secrets, Kubernetes secrets, etc.)
7. Run behind a reverse proxy (nginx, Traefik, etc.)

Prepare the dedicated directory with `sudo mkdir -p /srv/mjrwtf` and, on Linux, `sudo chown 1000:1000 /srv/mjrwtf`.

Example production run:

```bash
docker run -d \
  --stop-timeout 35 \
  --name mjrwtf \
  --restart unless-stopped \
  -p 127.0.0.1:8080:8080 \
  -v /srv/mjrwtf:/app/data \
  -e DATABASE_URL=/app/data/database.db \
  -e AUTH_TOKENS=$(cat /run/secrets/auth_token) \
  -e LOG_LEVEL=info \
  -e LOG_FORMAT=json \
  -e ALLOWED_ORIGINS=https://mjr.wtf \
  mjrwtf:v1.0.0
```
