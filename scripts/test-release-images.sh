#!/usr/bin/env bash
set -euo pipefail

# Exercise the publish step without credentials or registry writes.
export GITHUB_REPOSITORY=matt-riley/mjrwtf IMAGE=ghcr.io/matt-riley/mjrwtf
gh() { echo mjrwtf-v1.2.3; }
docker() {
    case "$2" in
        build) printf '%s\n' "$*" > "$output" ;;
        imagetools) echo '{"manifests":[{"platform":{"os":"linux","architecture":"amd64"}},{"platform":{"os":"linux","architecture":"arm64"}}]}' ;;
        *) return 1 ;;
    esac
}
output=$(mktemp)
export output
export -f gh docker
trap 'rm -f "$output"' EXIT
step=$(sed -n '/^        run: |$/,$p' .github/workflows/docker-publish.yml | tail -n +2)
export TAG
for TAG in mjrwtf-v1.2.3 mjrwtf-v1.2.2; do
    : > "$output"
    bash -euo pipefail -c "$step" >/dev/null
    expected="buildx build --platform linux/amd64,linux/arm64 -t $IMAGE:${TAG#mjrwtf-v}"
    if [[ $TAG == mjrwtf-v1.2.3 ]]; then
        expected+=" -t $IMAGE:1.2 -t $IMAGE:1 -t $IMAGE:latest"
    fi
    test "$(cat "$output")" = "$expected --push ."
done
