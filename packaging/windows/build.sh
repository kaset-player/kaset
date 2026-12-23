#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
release=${1:?release version required}
which_target=${2:-all}
[[ "$release" =~ ^[0-9][0-9.a-zA-Z-]*$ ]]
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT

host_os=$(go env GOOS)

build_installer() {
    local target="$1"
    local pkg="$2"
    local out_name="$3"
    local cgo="$4"
    local extra_ldflags="$5"
    local dir="$stage/$target"
    mkdir -p "$dir"
    cp packaging/windows/{setup.go,install.ps1} "$dir/"
    GOOS=windows GOARCH=amd64 CGO_ENABLED="$cgo" go build -trimpath -buildvcs=false \
        -ldflags="${extra_ldflags}-s -w -X github.com/kaset-player/kaset/internal/core/version.Number=$release" \
        -o "$dir/payload.exe" "$pkg"
    GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags kaset_installer -trimpath -buildvcs=false \
        -ldflags="-s -w -X main.release=$release -X main.target=$target" \
        -o "$PWD/packaging/$out_name" "$dir/setup.go"
}

can_build_gui_windows() {
    if [[ "$host_os" == "windows" ]]; then
        return 0
    fi
    if [[ -n "${CC:-}" ]] || command -v x86_64-w64-mingw32-gcc >/dev/null 2>&1; then
        return 0
    fi
    return 1
}

build_gui_windows() {
    if [[ "$host_os" != "windows" && -z "${CC:-}" ]] && command -v x86_64-w64-mingw32-gcc >/dev/null 2>&1; then
        export CC=x86_64-w64-mingw32-gcc
    fi
    build_installer "kaset-gui" "./cmd/kaset-gui" "Kaset-GUI-Setup-$release-x64.exe" "1" "-H=windowsgui "
}

case "$which_target" in
    kaset)
        build_installer "kaset" "./cmd/kaset" "Kaset-Setup-$release-x64.exe" "0" ""
        ;;
    kaset-gui)
        if ! can_build_gui_windows; then
            echo "kaset-gui Windows build requires a native Windows runner or x86_64-w64-mingw32-gcc (CC)" >&2
            exit 1
        fi
        build_gui_windows
        ;;
    all)
        build_installer "kaset" "./cmd/kaset" "Kaset-Setup-$release-x64.exe" "0" ""
        if can_build_gui_windows; then
            build_gui_windows
        else
            echo "skipping Kaset-GUI-Setup-$release-x64.exe: requires native Windows or x86_64-w64-mingw32-gcc" >&2
        fi
        ;;
    *)
        echo "unknown target: $which_target (expected kaset, kaset-gui, or all)" >&2
        exit 2
        ;;
esac
