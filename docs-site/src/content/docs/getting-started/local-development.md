---
title: Local development
description: Run mjr.wtf locally without Docker.
---

## Prerequisites

- Go toolchain (see `go.mod`), a C compiler and CGO enabled
- Make, Node.js and npm for generation and the locked Tailwind build
- Code generation tools:
  - `sqlc` (v1.30.0)
  - `templ` (v0.3.1100)

```bash
# Install sqlc (for database code generation)
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0

# Install templ (for template code generation)
go install github.com/a-h/templ/cmd/templ@v0.3.1100
```

## Quick start

```bash
# Install dependencies
go mod download

# Generate code (sqlc, templ and CSS)
make generate

# Run database migrations
export DATABASE_URL=./database.db
# Generate a fresh token for this local shell
export AUTH_TOKENS="$(openssl rand -hex 32)"
make migrate-up

# Build and run the server
make build-server
./bin/server
```

## Verify

```bash
curl http://localhost:8080/health
curl http://localhost:8080/ready
curl -H "Authorization: Bearer $AUTH_TOKENS" http://localhost:8080/api/urls
```

See the [configuration guide](../configuration/) for available settings.
