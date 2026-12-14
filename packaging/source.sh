#!/usr/bin/env bash
set -euo pipefail
cd -- "$(dirname -- "$0")/.."
version=$(sed -n 's/^pkgver=//p' packaging/PKGBUILD)
name="kaset-$version"
list=()
for path in cmd internal go.mod go.sum README.md README.tr.md LICENSE; do
  list+=("$path")
done
tar --sort=name --mtime='@0' --owner=0 --group=0 --numeric-owner \
  --transform="s,^,$name/," -cf - "${list[@]}" | gzip -n > "packaging/$name.tar.gz"
sum=$(sha256sum "packaging/$name.tar.gz")
sed -i "s/^sha256sums=.*/sha256sums=('${sum%% *}')/" packaging/PKGBUILD
