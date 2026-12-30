#!/usr/bin/env bash
set -euo pipefail

[[ $TAG =~ ^mjrwtf-v[0-9]+\.[0-9]+\.[0-9]+$ ]]
version=${TAG#mjrwtf-v}
exact="$IMAGE:$version"

verify_manifest() {
    docker buildx imagetools inspect "$1" --raw |
        jq -e '[.manifests[].platform | select(.os=="linux") | .architecture] | contains(["amd64","arm64"])'
}

case "$1" in
    build)
        docker buildx build --platform linux/amd64,linux/arm64 --build-arg "VERSION=$version" -t "$exact" --push "${BUILD_CONTEXT:-.}"
        verify_manifest "$exact"
        for arch in amd64 arm64; do
            export DOCKER_DEFAULT_PLATFORM="linux/$arch"
            docker pull --platform "$DOCKER_DEFAULT_PLATFORM" "$exact"
            sh scripts/test-image-health.sh "$exact"
        done
        ;;
    promote)
        # This phase runs under one repository-wide lock. A failed API call
        # must fail the job rather than look like a successful older rebuild.
        latest=$(gh api "repos/$GITHUB_REPOSITORY/releases/latest" --jq .tag_name)
        if [[ "$latest" != "$TAG" ]]; then
            echo "Keeping $exact only. Current release is $latest."
            exit 0
        fi
        docker buildx imagetools create -t "$IMAGE:${version%.*}" -t "$IMAGE:${version%%.*}" -t "$IMAGE:latest" "$exact"
        for tag in "${version%.*}" "${version%%.*}" latest; do
            verify_manifest "$IMAGE:$tag"
        done
        ;;
    *) exit 2 ;;
esac
