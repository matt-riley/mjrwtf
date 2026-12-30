#!/usr/bin/env bash
set -euo pipefail

version=$(awk '/golangci-version:/ {print $2}' .github/workflows/ci.yml)
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
for file in Makefile .github/workflows/copilot-setup-steps.yml; do
    grep -F 'golangci/golangci-lint/' "$file" | grep -F " $version" | grep -E " ${version//./\\.}(\"|$)"
done
grep -Fx "golangci-lint = \"${version#v}\"" mise.toml
