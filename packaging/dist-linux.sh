#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
release=${1:?release version required}
[[ "$release" =~ ^[0-9][0-9.a-zA-Z-]*$ ]]
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
cp Makefile README.md README.tr.md LICENSE "$stage/"
mkdir "$stage/bin"
for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="-s -w -X github.com/kaset-player/kaset/internal/core/version.Number=$release" -o "$stage/bin/kaset" ./cmd/kaset
    tar -C "$stage" -czf "packaging/kaset-$release-linux-$arch.tar.gz" Makefile README.md README.tr.md LICENSE bin/kaset
done
