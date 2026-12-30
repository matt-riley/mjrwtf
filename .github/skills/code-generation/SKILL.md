---
name: code-generation
description: Run and troubleshoot project code generation (sqlc, templ and Tailwind).
license: MIT
compatibility: Requires bash, git, Go, make, sqlc v1.30.0, templ v0.3.1100, Node.js and npm.
metadata:
  repo: mjrwtf
  runner: github-copilot-cli
  version: 1.2
allowed-tools: Bash(git:*) Bash(make:*) Bash(go:*) Bash(sqlc:*) Bash(templ:*) Bash(curl:*) Read
---

## What this skill covers

This repo relies on generated code for:

- **sqlc**: generates DB access code into `internal/adapters/repository/sqlc/sqlite/`
- **Tailwind** builds the embedded `internal/adapters/http/templates/site.css` from templ sources
- **templ**: generates Go code from `.templ` templates

## Standard commands

```bash
make generate
```

Manual equivalents:

```bash
sqlc generate
templ generate
make generate-css
```

## When to run generation

Run `make generate` when you change:
- `internal/adapters/repository/sqlc/sqlite/queries.sql`
- `sqlc.yaml`
- migration files referenced by `sqlc.yaml` under `schema:`
- any `.templ` files

## Troubleshooting

If you see compile errors referencing missing generated code, re-run:

```bash
make generate
```
