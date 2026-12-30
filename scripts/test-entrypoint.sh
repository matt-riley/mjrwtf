#!/bin/sh
set -eu

# Run from the repository root with a built migrator.
migrate=$(realpath "${1:-bin/migrate}")
schema=$(realpath internal/migrations/sqlite)
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
cp docker-entrypoint.sh "$dir"
cd "$dir"
ln -s "$migrate" migrate
export DATABASE_URL="$dir/test.db"
printf '#!/bin/sh\ntouch started\n' >server
chmod +x server

mkdir initial
cp "$schema"/00001_*.sql initial/
sh docker-entrypoint.sh ./migrate -dir initial up
sh docker-entrypoint.sh ./migrate status
test "$(sqlite3 test.db 'select max(version_id) from goose_db_version')" = 1
sh docker-entrypoint.sh ./migrate down
test "$(sqlite3 test.db 'select max(version_id) from goose_db_version')" = 0

sh docker-entrypoint.sh ./server
test -f started
test "$(sqlite3 test.db 'select max(version_id) from goose_db_version')" -gt 1

rm started
if DATABASE_URL="$dir" sh docker-entrypoint.sh ./server; then
    echo "Expected migration failure" >&2
    exit 1
fi
test ! -f started

if DATABASE_URL="$dir/missing/db.sqlite?mode=rwc" sh docker-entrypoint.sh ./server 2>error; then
    echo "Expected unwritable database directory" >&2
    exit 1
fi
grep -F "$dir/missing" error >/dev/null
grep -F 'UID 1000' error >/dev/null
test ! -f started
