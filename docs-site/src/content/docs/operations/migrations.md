---
title: Database migrations
description: Running and managing SQLite migrations.
---

This project uses goose for SQLite migrations. Migrations are embedded into the `migrate` binary at build time.

## Quick start

```bash
# Apply all pending migrations (builds ./bin/migrate first)
export DATABASE_URL=./database.db
make migrate-up

# Check status
make migrate-status

# Roll back last migration
make migrate-down
```

## Key details

- Migration files live in `internal/migrations/sqlite/`.
- The `make migrate-*` targets rebuild `./bin/migrate` first (`make build-migrate`), because migrations are embedded into the binary.
- `DATABASE_URL` must be a **file path** for SQLite (URL-like values containing `://` are rejected).

## Migration 00005

The upgrade builds indexes over existing URLs and clicks. Allow time and
disk space for the index build on large databases. Stop the server before
rolling back. The rollback finishes pending deletions before removing the
deletion marker, so it may take time for links with many clicks.

## Creating a new migration

```bash
make migrate-create NAME=add_feature_x
# edit the generated file in internal/migrations/sqlite/
make migrate-up
```

To create a migration in an existing custom directory, pass `-dir` before the command. The CLI also requires `DATABASE_URL` or `-url`.

```bash
./bin/migrate -dir ./custom create add_feature_x sql
```
