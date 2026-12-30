#!/usr/bin/env bash
# Code generation script for use with go generate
set -e

# Get the directory where this script lives (repository root)
SCRIPT_DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" && pwd )"

cd "$SCRIPT_DIR"

echo "Running code generation..."

# Run sqlc generate
if command -v sqlc >/dev/null 2>&1; then
    sqlc generate
else
    echo "Error: sqlc not installed. Install with:"
    echo "  go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0"
    exit 1
fi

# Run templ generate
if command -v templ >/dev/null 2>&1; then
    templ generate
else
    echo "Error: templ not installed. Install with:"
    echo "  go install github.com/a-h/templ/cmd/templ@v0.3.1100"
    exit 1
fi

make generate-css

echo "Code generation complete!"
