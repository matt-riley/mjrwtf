---
title: Contributing
description: Development workflow, codegen, tests, and releases.
---


Thank you for your interest in contributing to mjr.wtf! This guide will help you get started.

## Releases

Release Please waits for successful CI on the current main commit, including race, browser and container tests.

- **Release Please** opens/updates a Release PR based on conventional commits.
- Merging that PR creates a semver tag (format: `mjrwtf-vX.Y.Z`) and publishes a GitHub Release.
- Release Please passes the published tag directly to **Release artifacts**. GoReleaser builds Linux amd64 binaries. The workflow runs migrations, checks server readiness, uploads both binaries and checksums, then downloads and verifies them. The image job publishes the exact version, starts both Linux architectures and checks their health. A separate job serializes floating tag updates and checks the latest release again.

To retry a failed publication, run **Actions → Release artifacts → Run workflow** on `main` with an existing published tag whose commit has a successful main CI run. This replaces the matching assets on that release and rebuilds the exact image tag. Only the latest release updates floating image tags. No new release is created.

To keep versioning predictable, prefer conventional commits (e.g. `feat: ...`, `fix: ...`). Use `feat!: ...` or a `BREAKING CHANGE:` footer for breaking changes.


## Development Workflow

### 1. Fork and Clone

```bash
git clone <your-fork-url>
cd mjrwtf
```

### 2. Setup Environment

#### Install Code Generation Tools

Use the Go version in `go.mod`, a C compiler with CGO enabled for SQLite, Make, Node.js and npm. Add `$(go env GOPATH)/bin` to your PATH. The stylesheet build installs its locked dependencies on first use. For `make check`, install the version of golangci-lint in `mise.toml` and `@apidevtools/swagger-cli`.

```bash
# Install sqlc (for database code generation, v1.30.0)
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0

# Install templ (for template code generation)
go install github.com/a-h/templ/cmd/templ@v0.3.1100
```

#### Initial Setup

```bash
# Copy environment configuration
cp .env.example .env

# Run tests to verify setup (this will automatically run code generation)
make test
```

**Note:** The `make test`, `make build`, and `make check` targets automatically run code generation, so you don't need to run `sqlc generate` or `templ generate` manually in most cases.

**Alternative:** You can also use `go generate ./...` to run code generation directly.

### 3. Create Feature Branch

```bash
git checkout -b feature/your-feature-name
# or
git checkout -b fix/bug-description
```

### 4. Make Changes

Follow these guidelines when making changes:

- **Hexagonal Architecture**: Keep domain logic in `internal/domain/`, implementations in `internal/adapters/`
- **After modifying SQL queries**: Run `make generate` or just `sqlc generate`
- **After modifying templates**: Run `make generate` or `make templ-generate` to rebuild the templates and stylesheet. The build uses npm and the locked Tailwind version.
- **Before committing**: Run `make check` (automatically runs code generation, formatting, linting, and tests)
- **Write tests**: All new features and bug fixes require tests

### 5. Commit Your Changes

Use conventional commit format:

```
feat: add URL expiration feature
fix: correct click count calculation
docs: update API documentation
test: add tests for URL validation
refactor: simplify repository error handling
```

### 6. Create Pull Request

- Describe the change, how you tested it and any upgrade steps
- Reference related issues (e.g., "Closes #123")
- Ensure all tests pass
- Request review from maintainers

## Code Quality Standards

### Tests Required

- All new features must have unit tests
- All bug fixes must have regression tests
- Aim for >80% test coverage
- Test both happy path and error cases
- Repository tests must cover SQLite behavior

### Linting

- Run `make lint` before committing
- Fix all linter warnings (except known false positives)
- Known false positive: "undefined: sqliterepo" - ignore if tests pass

### Documentation

- Update README.md for user-facing changes
- Update inline comments for complex logic
- Add GoDoc comments for exported functions
- Update schema/migration docs in `docs-site/` for database changes (see `docs-site/src/content/docs/operations/`)

### Commit Messages

Use conventional commits format:
- `feat:` - New feature
- `fix:` - Bug fix
- `docs:` - Documentation only
- `test:` - Adding or updating tests
- `refactor:` - Code change that neither fixes a bug nor adds a feature
- `chore:` - Maintenance tasks

## For GitHub Copilot

This project is optimized for GitHub Copilot coding agent assistance.

### Automated PR Generation

When creating issues for Copilot to work on:

1. **Use issue templates** (`.github/ISSUE_TEMPLATE/`)
2. **Provide clear acceptance criteria** using Given-When-Then format
3. **List files that need modification**
4. **Specify test requirements**
5. **Note any security implications**

### What Copilot Can Do

✅ **Excellent for:**
- Implementing new domain entities with validation
- Adding new repository methods with tests
- Creating database migrations (SQLite)
- Writing sqlc queries
- Adding test cases to existing test suites
- Fixing bugs with clear reproduction steps
- Updating documentation

⚠️ **Needs Human Guidance:**
- Complex architectural changes spanning multiple layers
- Performance optimization requiring profiling
- Security-critical code (always requires human review)
- Major refactoring (break into smaller issues)
- Production deployment decisions

### What Requires Human Review

Even when Copilot generates the PR, **always review**:

- [ ] Security implications of changes
- [ ] Performance impact of database queries
- [ ] Breaking changes to public APIs
- [ ] Migration safety (both up and down)
- [ ] Test coverage adequacy
- [ ] Documentation completeness

## Architecture Guidelines

### Hexagonal Architecture (Ports & Adapters)

**Domain Layer** (`internal/domain/`):
- Pure business logic, no external dependencies
- Define entities with validation
- Define repository interfaces (ports)
- Never import database, HTTP, or infrastructure packages

**Adapter Layer** (`internal/adapters/`):
- Implement repository interfaces
- Use sqlc-generated code for database access
- Map between domain entities and database models
- Handle database-specific error mapping

**Infrastructure Layer** (`internal/infrastructure/`):
- Configuration management
- Logging setup
- Database connection management
- Application initialization

### Critical Workflows

#### After Changing SQL Queries or Templates

```bash
make generate          # Regenerate database code, templates and CSS
go build ./...         # Verify compilation
make test              # Run all tests (automatically runs generation too)
```

**Note:** If you're running `make test` or `make build`, code generation is automatic.

#### After Creating a Migration

Add the new SQLite migration to the schema list in `sqlc.yaml`. The migration CLI reads the shell environment, so export a disposable database path even if you have a local `.env` file.

```bash
export DATABASE_URL="$(mktemp -d)/migration-test.db"
make build-migrate     # Rebuild migrate tool (migrations are embedded, automatically runs generation)
make migrate-up        # Apply migration
make migrate-status    # Verify migration applied
make migrate-down      # Test rollback
make migrate-up        # Re-apply for final state
```

#### Before Committing

```bash
make check             # Run generate, fmt, vet, lint, test, and validate-openapi
```

**Note:** `make check` automatically runs code generation, so you don't need to run it separately.

### Layer Boundaries

Dependencies flow inward toward the domain:

```
Infrastructure → Adapters → Domain
     ↓              ↓          ↑
  Config        Repositories  Entities
  Logging       (impl)        Interfaces
  Database                    Validation
```

**Rules:**
- Domain NEVER imports from adapters or infrastructure
- Adapters import domain interfaces
- Infrastructure wires everything together

## Getting Help

- **Read first**: `.github/copilot-instructions.md` has comprehensive project documentation
- **Check existing issues**: Someone may have already asked
- **Check existing PRs**: See how similar changes were implemented
- **Ask in discussions**: For questions before opening issues
- **Tag maintainers**: For urgent issues or clarifications

## Code of Conduct

Please read and follow the [Code of Conduct](https://github.com/matt-riley/mjrwtf/blob/main/CODE_OF_CONDUCT.md).

Quick expectations:
- Be respectful and inclusive
- Focus on constructive feedback
- Help others learn and grow
- Assume good intentions

## License

By contributing, you agree that your contributions will be licensed under the same license as the project.

---

Thank you for contributing to mjr.wtf! 🎉
