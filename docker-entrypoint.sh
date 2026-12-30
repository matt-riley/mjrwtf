#!/bin/sh
set -eu

# Ensure the SQLite schema exists before starting the server.
# Uses embedded goose migrations; requires DATABASE_URL to be set.
case "${1:-}" in
    ./server|/app/server)
        : "${DATABASE_URL:?DATABASE_URL is required}"
        path=${DATABASE_URL%%\?*}
        path=${path#file:}
        dir=$(dirname -- "$path")
        if [ ! -w "$dir" ] || [ ! -x "$dir" ]; then
            echo "SQLite directory $dir must be writable and accessible by UID 1000 (appuser)." >&2
            exit 1
        fi
        ./migrate up
        ;;
esac

exec "$@"
