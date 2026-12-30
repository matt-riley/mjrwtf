#!/usr/bin/env bash
set -euo pipefail

# Stub only the external commands. Run the same phases as the workflow.
export GITHUB_REPOSITORY=matt-riley/mjrwtf IMAGE=ghcr.io/matt-riley/mjrwtf
export TAG=mjrwtf-v1.2.3
dir=$(mktemp -d)
export dir
trap 'rm -rf "$dir"' EXIT
gh() { cat "$dir/latest"; }
docker() {
    echo "$*" >> "$dir/calls"
    case "$1 $2" in
        "buildx build") echo "$after_build" > "$dir/latest" ;;
        "buildx imagetools") echo '{"manifests":[{"platform":{"os":"linux","architecture":"amd64"}},{"platform":{"os":"linux","architecture":"arm64"}}]}' ;;
        "pull --platform") ;;
        *) return 1 ;;
    esac
}
sh() {
    [[ $1 == scripts/test-image-health.sh && $2 == "$IMAGE:1.2.3" ]]
    echo "health $DOCKER_DEFAULT_PLATFORM" >> "$dir/calls"
    [[ $DOCKER_DEFAULT_PLATFORM != "$fail_platform" ]]
}
export -f gh docker sh
export after_build fail_platform=
for after_build in "$TAG" mjrwtf-v1.2.4; do
    echo "$TAG" > "$dir/latest"
    : > "$dir/calls"
    bash scripts/release-images.sh build
    bash scripts/release-images.sh promote
    grep -Fx "buildx build --platform linux/amd64,linux/arm64 --build-arg VERSION=1.2.3 -t $IMAGE:1.2.3 --push ." "$dir/calls"
    grep -Fx "health linux/amd64" "$dir/calls"
    grep -Fx "health linux/arm64" "$dir/calls"
    if [[ $after_build == "$TAG" ]]; then
        grep -Fx "buildx imagetools create -t $IMAGE:1.2 -t $IMAGE:1 -t $IMAGE:latest $IMAGE:1.2.3" "$dir/calls"
    elif grep -q 'imagetools create' "$dir/calls"; then
        echo 'Older build moved floating tags' >&2
        exit 1
    fi
done
after_build=$TAG
fail_platform=linux/arm64
if bash scripts/release-images.sh build; then
    echo 'Failed arm64 probe did not fail the build' >&2
    exit 1
fi
