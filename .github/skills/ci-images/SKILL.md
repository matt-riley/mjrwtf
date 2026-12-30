---
name: ci-images
description: Work with this repo’s GitHub Actions CI and GHCR Docker image publishing workflow. Use when changing generation checks, tests, formatting, or when preparing a release and validating image tags.
license: MIT
compatibility: Local validation requires bash, git, Go, make; Docker publishing runs in GitHub Actions.
metadata:
  repo: mjrwtf
  runner: github-copilot-cli
  version: 1.1
allowed-tools: Bash(git:*) Bash(make:*) Bash(go:*) Bash(docker:*) Read
---

## Tooling assumptions

- Use a terminal runner with bash and git available.
- Prefer `make` targets when available; fall back to direct CLI commands when needed.

## CI overview (local equivalents)

CI checks generated sqlc, templ and Tailwind files, module tidiness, formatting, lint, Go race tests, browser tests, OpenAPI and container startup. Run from the repository root with Node.js, npm and the pinned Go tools available.

```bash
make check
go mod tidy -diff
go test -race ./...
bash scripts/test-release-images.sh
make docker-build
sh scripts/test-image-health.sh
```

## Docker image publishing

After a successful main push check, Release Please passes a newly published Git tag (`mjrwtf-vX.Y.Z`) to `.github/workflows/goreleaser.yml`. To retry an existing release, dispatch **Release artifacts** on main with the published tag. The tagged commit must have successful main CI.

The reusable `.github/workflows/docker-publish.yml` builds the exact GHCR tag `X.Y.Z`. After both architectures pass health checks, a serialized job checks the latest release again before moving `X.Y`, `X` and `latest`. Rebuilding an older release changes only the exact tag.

## Suggested pre-release checklist

```bash
make test
make validate-openapi
```

If you changed SQL/templ, ensure `make generate` output is committed.
