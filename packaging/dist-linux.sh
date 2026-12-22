#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
release=${1:?release version required}
[[ "$release" =~ ^[0-9][0-9.a-zA-Z-]*$ ]]
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT

mkdir -p "$stage/kaset/bin" "$stage/kaset-gui/bin" "$stage/kaset-gui/share/applications"
cp packaging/linux/Makefile.kaset "$stage/kaset/Makefile"
cp README.md README.tr.md LICENSE "$stage/kaset/"

cp packaging/linux/Makefile.kaset-gui "$stage/kaset-gui/Makefile"
cp packaging/linux/kaset-gui.desktop "$stage/kaset-gui/share/applications/kaset-gui.desktop"
cp README.md README.tr.md LICENSE "$stage/kaset-gui/"

ldflag="-s -w -X github.com/kaset-player/kaset/internal/core/version.Number=$release"

for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="$ldflag" -o "$stage/kaset/bin/kaset" ./cmd/kaset
    tar -C "$stage/kaset" -czf "packaging/kaset-$release-linux-$arch.tar.gz" Makefile README.md README.tr.md LICENSE bin/kaset

    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="$ldflag" -o "$stage/kaset-gui/bin/kaset-gui" ./cmd/kaset-gui
    tar -C "$stage/kaset-gui" -czf "packaging/kaset-gui-$release-linux-$arch.tar.gz" Makefile README.md README.tr.md LICENSE bin/kaset-gui share/applications/kaset-gui.desktop
done
