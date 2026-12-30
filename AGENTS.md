# Agent Instructions

mjr.wtf is a Go URL shortener backed by SQLite. `cmd/server` serves the API
and dashboard, `cmd/migrate` runs embedded Goose migrations, and `cmd/mjr`
runs the terminal UI via `internal/client`.

## Development (repository root)

- Use the Go version in `go.mod` and `mise.toml`. Run `go mod download`.
  SQLite uses `go-sqlite3`: enable CGO and have a C compiler available.
- For generation, match `.github/workflows/ci.yml`: sqlc v1.30.0 and
  templ v0.3.1100 on PATH. The templ CLI pin differs from the Go module version.
- `make build` generates code and builds all three binaries in `bin/`.
  For a local server, export `DATABASE_URL` as a writable SQLite file path
  and set a nonempty `AUTH_TOKENS`. Run `./bin/migrate up` before `./bin/server`.
  Legacy `AUTH_TOKEN` works only if `AUTH_TOKENS` is **unset**, not empty.
- Never commit `.env` or log tokens. Report vulnerabilities privately per
  `SECURITY.md`, not in public issues.

## Editing and verification

- Keep validation and repository interfaces in `internal/domain`, use cases
  in `internal/application`, implementations in `internal/adapters`, and
  HTTP wiring in `internal/infrastructure/http`. Keep HTTP and SQL out of the domain.
- Edit `internal/adapters/repository/sqlc/sqlite/queries.sql` or the `.templ`
  sources under `internal/adapters/http/templates/`, not generated Go.
  Run `make generate` and include the generated changes; CI checks for drift.
- Add migrations under `internal/migrations/sqlite/` and update the explicit
  schema list in `sqlc.yaml`. Rebuild `bin/migrate` with `make build-migrate`;
  test up/down/up against a disposable SQLite file, never a shared database.
- With generated files current, use `go build ./...` for a compile/type check
  and `go test ./...` for the suite without regenerating. For the HTTP journey:
  `go test -count=1 -run TestE2E_FullWorkflow ./internal/infrastructure/http/server`.
  `make test-unit` uses `-short` and still runs some integration tests.
- Add regression tests for fixes and cover errors as well as success.
  Exercise SQLite for repository changes and run `go test -race ./...` for
  concurrency changes.
- Before committing, run `make check`. It regenerates and **formats files**,
  then runs vet, lint (golangci-lint v2), tests and OpenAPI validation
  (`swagger-cli`). Review the diff. For API changes keep `openapi.yaml`,
  the client and user documentation in sync.

## Browser tests and docs

These are separate npm projects with their own lockfiles. Run commands in
the indicated directory, not at the Go module root.

- `e2e/`: first run `make build-server build-migrate` at the root as CI does.
  With `sqlite3` on PATH, run `npm ci`, `npx playwright install chromium`,
  then `npm test` in `e2e/`.
- `docs-site/`: run `npm ci`, then `npm run dev` for preview or `npm run build`
  to verify the Astro site. Update the site and README for user-facing changes.

## Issues and pull requests

Use Conventional Commits; Release Please uses them for versioning. Reference
related issues in the PR (e.g. `Closes #123`) and request maintainer review.

This project uses **bd** (beads) for issue tracking. Run `bd onboard` to get started.

## Quick Reference

```bash
bd ready              # Find available work
bd show <id>          # View issue details
bd update <id> --status in_progress  # Claim work
bd close <id>         # Complete work
bd sync               # Sync with git
```

## Landing the Plane (Session Completion)

For an authorized landing, complete all steps below. If the task is read-only or local-only, do not publish changes; report what remains local.

**MANDATORY WORKFLOW:**

1. **File issues for remaining work** - Create issues for anything that needs follow-up
2. **Run quality gates** (if code changed) - Tests, linters, builds
3. **Update issue status** - Close finished work, update in-progress items
4. **PUSH TO REMOTE** - This is MANDATORY:
   ```bash
   git pull --rebase
   bd sync
   git push
   git status  # MUST show "up to date with origin"
   ```
5. **Clean up** - Clear only task-owned stashes and prune stale remote-tracking branches when authorized. Preserve unrelated work.
6. **Verify** - All changes committed AND pushed
7. **Hand off** - Provide context for next session

**CRITICAL RULES for authorized pushes:**
- Work is NOT complete until `git push` succeeds
- NEVER stop before pushing - that leaves work stranded locally
- NEVER say "ready to push when you are" - YOU must push
- If push fails, resolve and retry until it succeeds

