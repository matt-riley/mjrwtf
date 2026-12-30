#!/bin/sh
set -eu

# Ensure the SQLite schema exists before starting the server.
# Uses embedded goose migrations; requires DATABASE_URL to be set.
case "${1:-}" in
    ./server|/app/server) ./migrate up ;;
esac

exec "$@"
