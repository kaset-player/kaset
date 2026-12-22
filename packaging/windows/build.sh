#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
release=${1:?release version required}
[[ "$release" =~ ^[0-9][0-9.a-zA-Z-]*$ ]]
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
cp packaging/windows/{setup.go,install.ps1} "$stage/"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w -X github.com/kaset-player/kaset/internal/core/version.Number=$release" -o "$stage/kaset.exe" ./cmd/kaset
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags kaset_installer -trimpath -buildvcs=false -ldflags="-s -w -X main.release=$release" -o "$PWD/packaging/Kaset-Setup-$release-x64.exe" "$stage/setup.go"
