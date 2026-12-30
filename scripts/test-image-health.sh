#!/bin/sh
set -eu

# Run against a locally built image, with the probe from its health check.
image=${1:-mjrwtf:latest}
probe=$(docker image inspect --format '{{index .Config.Healthcheck.Test 1}}' "$image")
for port in 8080 9090; do
    id=$(docker run -d -e DATABASE_URL=/tmp/test.db -e AUTH_TOKEN=test -e SERVER_PORT="$port" "$image")
    trap 'docker rm -f "$id" >/dev/null' EXIT
    attempts=0
    until docker exec "$id" sh -c "$probe"; do
        attempts=$((attempts + 1))
        test "$attempts" -lt 30
        sleep 1
    done
    docker rm -f "$id" >/dev/null
    trap - EXIT
    if docker run --rm -e SERVER_PORT="$port" --entrypoint sh "$image" -c "$probe"; then
        echo "Unexpected success without a listener" >&2
        exit 1
    fi
done
