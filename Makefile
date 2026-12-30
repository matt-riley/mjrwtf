.PHONY: \
    help test test-unit test-integration lint fmt vet clean \
    build build-server build-migrate build-mjr \
    migrate-up migrate-down migrate-status migrate-create migrate-reset \
    generate templ-generate templ-watch \
    validate-openapi \
    docker-build docker-run docker-compose-up docker-compose-down docker-compose-logs docker-compose-ps

export VERSION ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
IMAGE ?= mjrwtf:latest
CONTAINER_NAME ?= mjrwtf
HOST_PORT ?= 8080
DATA_DIR ?= ./data

# Default target
help:
	@echo "Available targets:"
	@echo "  generate          - Run code generation (sqlc + templ + Tailwind)"
	@echo "  test              - Run all tests (unit + integration)"
	@echo "  test-unit         - Run Go tests in short mode"
	@echo "  test-integration  - Run integration tests only"
	@echo "  lint              - Run golangci-lint"
	@echo "  fmt               - Format code with gofmt"
	@echo "  vet               - Run go vet"
	@echo "  build             - Build all binaries"
	@echo "  build-server      - Build the HTTP server binary"
	@echo "  build-migrate     - Build the migration tool"
	@echo "  build-mjr         - Build the mjr CLI (includes tui)"
	@echo "  clean             - Clean build artifacts and coverage files"
	@echo "  templ-generate    - Generate Go code from Templ templates"
	@echo "  templ-watch       - Watch and auto-regenerate Templ templates"
	@echo "  validate-openapi  - Validate OpenAPI specification"
	@echo ""
	@echo "Migration targets:"
	@echo "  migrate-up        - Apply all pending migrations"
	@echo "  migrate-down      - Rollback the most recent migration"
	@echo "  migrate-status    - Show migration status"
	@echo "  migrate-create NAME=<name> - Create a new migration"
	@echo "  migrate-reset     - Rollback all migrations"
	@echo ""
	@echo "Docker targets:"
	@echo "  docker-build      - Build Docker image"
	@echo "  docker-run        - Run Docker container (requires .env file)"
	@echo ""
	@echo "Docker Compose targets:"
	@echo "  docker-compose-up - Start all services with Docker Compose"
	@echo "  docker-compose-down - Stop all services and remove containers"
	@echo "  docker-compose-logs - View logs from all services"
	@echo "  docker-compose-ps - List running services"

# Tailwind is locked separately from the browser test dependencies.
.PHONY: generate-css
generate-css: internal/adapters/http/templates/node_modules/.package-lock.json
	npm --prefix internal/adapters/http/templates run build

internal/adapters/http/templates/node_modules/.package-lock.json: internal/adapters/http/templates/package-lock.json internal/adapters/http/templates/package.json
	npm --prefix internal/adapters/http/templates ci --ignore-scripts --no-audit

# Generate all code (sqlc + templ + Tailwind)
generate: generate-css
	@echo "Running code generation..."
	@if command -v sqlc >/dev/null 2>&1; then \
		sqlc generate; \
	else \
		echo "Error: sqlc not installed. Install with:"; \
		echo "  go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0"; \
		exit 1; \
	fi
	@if command -v templ >/dev/null 2>&1; then \
		templ generate; \
	else \
		echo "Error: templ not installed. Install with:"; \
		echo "  go install github.com/a-h/templ/cmd/templ@v0.3.1100"; \
		exit 1; \
	fi
	@echo "Code generation complete!"

# Run all tests
test: generate
	go test -v ./...

# Run Go tests in short mode (tests may include integration workflows)
test-unit: generate
	go test -v -short ./...

# Run integration tests
test-integration: generate
	go test -v ./internal/infrastructure/http/server/...

# Run linter
lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run; \
	else \
		echo "golangci-lint not installed. Install with:"; \
		echo "  go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0"; \
		exit 1; \
	fi

# Format code
fmt:
	go fmt ./...

# Run go vet
vet:
	go vet ./...

# Build all binaries
build: generate build-server build-migrate build-mjr

# Build server binary
build-server: generate
	go build -ldflags "-X main.version=$$VERSION" -o bin/server ./cmd/server

# Build migrate tool
build-migrate: generate
	go build -o bin/migrate ./cmd/migrate

# Build mjr CLI binary
build-mjr: generate
	go build -o bin/mjr ./cmd/mjr

# Clean build artifacts and coverage files
clean:
	rm -rf bin/

# Migration commands
migrate-up: build-migrate
	./bin/migrate up

migrate-down: build-migrate
	./bin/migrate down

migrate-status: build-migrate
	./bin/migrate status

migrate-create: build-migrate
	@if [ -z "$(NAME)" ]; then \
		echo "Error: NAME is required. Usage: make migrate-create NAME=my_migration"; \
		exit 1; \
	fi
	./bin/migrate create $(NAME)

migrate-reset: build-migrate
	./bin/migrate reset

# Run all checks (generate, fmt, vet, lint, test)
check: generate fmt vet lint test validate-openapi
	@echo "All checks passed!"

# Validate OpenAPI specification
validate-openapi:
	@if command -v swagger-cli >/dev/null 2>&1; then \
		swagger-cli validate openapi.yaml; \
	else \
		echo "swagger-cli not installed. Install with:"; \
		echo "  npm install -g @apidevtools/swagger-cli"; \
		exit 1; \
	fi

# Generate Go code from Templ templates
templ-generate: generate-css
	@if command -v templ >/dev/null 2>&1; then \
		templ generate; \
	else \
		echo "templ not installed. Install with:"; \
		echo "  go install github.com/a-h/templ/cmd/templ@v0.3.1100"; \
		exit 1; \
	fi

# Watch and auto-regenerate Templ templates
templ-watch:
	@if command -v templ >/dev/null 2>&1; then \
		templ generate --watch; \
	else \
		echo "templ not installed. Install with:"; \
		echo "  go install github.com/a-h/templ/cmd/templ@v0.3.1100"; \
		exit 1; \
	fi

# Docker targets
docker-build:
	docker build --build-arg VERSION="$$VERSION" -t "$(IMAGE)" .

docker-run:
	@if [ ! -f .env ]; then \
		echo "Error: .env file not found. Copy .env.example to .env and configure it."; \
		exit 1; \
	fi
	mkdir -p "$(DATA_DIR)"
	docker run -d \
		--name "$(CONTAINER_NAME)" \
		--stop-timeout 35 \
		-p "$(HOST_PORT):8080" \
		--env-file .env \
		--mount type=bind,src="$(abspath $(DATA_DIR))",dst=/app/data \
		-e DATABASE_URL=/app/data/database.db \
		"$(IMAGE)"

# Docker Compose targets
docker-compose-up:
	@if [ ! -f .env ]; then \
		echo "Warning: .env file not found. Using defaults from docker-compose.yml"; \
		echo "For production, copy .env.example to .env and configure it."; \
	fi
	docker compose up -d --build

docker-compose-down:
	docker compose down

docker-compose-logs:
	docker compose logs -f

docker-compose-ps:
	docker compose ps
