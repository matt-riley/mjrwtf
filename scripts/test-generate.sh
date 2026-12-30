#!/usr/bin/env bash
set -euo pipefail

# Reproduce the old global lock without touching another checkout's /tmp.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/mjrwtf-generate.lock"
sed "s|/tmp/mjrwtf-generate.lock|$tmp/mjrwtf-generate.lock|g" generate.sh > "$tmp/generate.sh"
for tool in sqlc templ; do
    printf '#!/bin/sh\necho "%s $*" >> calls\n' "$tool" > "$tmp/$tool"
    chmod +x "$tmp/$tool"
done
PATH="$tmp:$PATH" bash "$tmp/generate.sh"
printf 'sqlc generate\ntempl generate\n' | diff - "$tmp/calls"
