#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
release=${1:?release version required}
which_target=${2:-all}
[[ "$release" =~ ^[0-9][0-9.a-zA-Z-]*$ ]]
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT

build_installer() {
    local target="$1"
    local pkg="$2"
    local out_name="$3"
    local cgo="${CGO_ENABLED:-0}"
    local dir="$stage/$target"
    mkdir -p "$dir"
    cp packaging/windows/{setup.go,install.ps1} "$dir/"
    GOOS=windows GOARCH=amd64 CGO_ENABLED="$cgo" go build -trimpath -buildvcs=false \
        -ldflags="-s -w -X github.com/kaset-player/kaset/internal/core/version.Number=$release" \
        -o "$dir/payload.exe" "$pkg"
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags kaset_installer -trimpath -buildvcs=false \
        -ldflags="-s -w -X main.release=$release -X main.target=$target" \
        -o "$PWD/packaging/$out_name" "$dir/setup.go"
}

case "$which_target" in
    kaset)
        build_installer "kaset" "./cmd/kaset" "Kaset-Setup-$release-x64.exe"
        ;;
    kaset-gui)
        build_installer "kaset-gui" "./cmd/kaset-gui" "Kaset-GUI-Setup-$release-x64.exe"
        ;;
    all)
        build_installer "kaset" "./cmd/kaset" "Kaset-Setup-$release-x64.exe"
        build_installer "kaset-gui" "./cmd/kaset-gui" "Kaset-GUI-Setup-$release-x64.exe"
        ;;
    *)
        echo "unknown target: $which_target (expected kaset, kaset-gui, or all)" >&2
        exit 2
        ;;
esac
