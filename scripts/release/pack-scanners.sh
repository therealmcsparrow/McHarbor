#!/usr/bin/env bash
# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.
set -euo pipefail

from="${1:?usage: pack-scanners.sh <exported stage> <arch> <output folder> [Dockerfile]}"
arch="${2:?no architecture}"
out="${3:?no output folder}"
dockerfile="${4:-docker/Dockerfile}"
export LC_ALL=C TZ=UTC

case "$arch" in
  amd64|arm64) ;;
  *) echo "::error::'$arch' is not an architecture McHarbor runs on." >&2; exit 2 ;;
esac
mkdir -p "$out"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
for name in trivy grype; do
  version="$(sed -n "s/^ARG ${name^^}_VERSION=\([0-9.]*\).*/\1/p" "$dockerfile")"
  [ -n "$version" ] || { echo "::error::No version of $name in $dockerfile." >&2; exit 1; }
  mkdir "$work/$name"
  install -m 0755 "$from/bin/$name" "$work/$name/$name"
  install -m 0644 "$from/licenses/$name/LICENSE" "$from/licenses/$name/BUILD-NOTE" "$work/$name/"
  tar -C "$work/$name" --sort=name --mtime=@0 --owner=0 --group=0 --numeric-owner --format=ustar \
    -cf - BUILD-NOTE LICENSE "$name" | gzip -9n > "$out/${name}_${version}_linux_${arch}.tar.gz"
done
