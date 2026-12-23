#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
release=${1:?release version required}
which_target=${2:-all}
[[ "$release" =~ ^[0-9][0-9.a-zA-Z-]*$ ]]
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT

ldflag="-s -w -X github.com/kaset-player/kaset/internal/core/version.Number=$release"
host_arch=$(go env GOARCH)

build_kaset() {
    mkdir -p "$stage/kaset/bin"
    cp packaging/linux/Makefile.kaset "$stage/kaset/Makefile"
    cp README.md README.tr.md LICENSE "$stage/kaset/"

    for arch in amd64 arm64; do
        CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="$ldflag" -o "$stage/kaset/bin/kaset" ./cmd/kaset
        tar -C "$stage/kaset" -czf "packaging/kaset-$release-linux-$arch.tar.gz" Makefile README.md README.tr.md LICENSE bin/kaset
    done
}

build_kaset_gui() {
    mkdir -p "$stage/kaset-gui/bin" "$stage/kaset-gui/share/applications" "$stage/kaset-gui/share/icons/hicolor/256x256/apps"
    cp packaging/linux/Makefile.kaset-gui "$stage/kaset-gui/Makefile"
    cp packaging/linux/kaset-gui.desktop "$stage/kaset-gui/share/applications/kaset-gui.desktop"
    cp packaging/linux/kaset-gui.png "$stage/kaset-gui/share/icons/hicolor/256x256/apps/kaset-gui.png"
    cp README.md README.tr.md LICENSE "$stage/kaset-gui/"

    # Fyne requires cgo + X11/OpenGL headers, so build natively for the host arch
    # (or additional arches explicitly requested via KASET_GUI_ARCHES with a C cross-compiler).
    local arches="${KASET_GUI_ARCHES:-$host_arch}"
    for arch in $arches; do
        CGO_ENABLED=1 GOOS=linux GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="$ldflag" -o "$stage/kaset-gui/bin/kaset-gui" ./cmd/kaset-gui
        tar -C "$stage/kaset-gui" -czf "packaging/kaset-gui-$release-linux-$arch.tar.gz" \
            Makefile README.md README.tr.md LICENSE \
            bin/kaset-gui \
            share/applications/kaset-gui.desktop \
            share/icons/hicolor/256x256/apps/kaset-gui.png
    done
}

case "$which_target" in
    kaset)
        build_kaset
        ;;
    kaset-gui)
        build_kaset_gui
        ;;
    all)
        build_kaset
        build_kaset_gui
        ;;
    *)
        echo "unknown target: $which_target (expected kaset, kaset-gui, or all)" >&2
        exit 2
        ;;
esac
