#!/usr/bin/env bash
# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.
set -euo pipefail

stage="${1:-}"
shards="${2:-}"
[ -d "$stage" ] || { echo "::error::No plugin stage at '$stage'." >&2; exit 2; }
[ -n "${SUMS_JSON:-}" ] || { echo "::error::The build jobs published no hashes." >&2; exit 1; }

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
machines="$(jq -er 'length' <<< "$shards")"
jq -r '.[].slugs' <<< "$shards" | tr ' ' '\n' | tr -d '\r' | grep . > "$work/slugs"

: > "$work/sums"
for ((i = 0; i < machines; i++)); do
  part="$(jq -r --arg key "sums_$i" '.[$key] // ""' <<< "$SUMS_JSON" | tr -d '\r')"
  [ -n "$part" ] || { echo "::error::Build machine $i published no hashes." >&2; exit 1; }
  printf '%s' "$part" | base64 -d >> "$work/sums"
done

sed -E 's/^[0-9a-f]{64} [ *]//' "$work/sums" | LC_ALL=C sort > "$work/hashed"
twice="$(uniq -d "$work/hashed")"
[ -z "$twice" ] || { echo "::error::Built on more than one machine: $twice" >&2; exit 1; }
(cd "$stage" && find . -type f | LC_ALL=C sort) > "$work/found"
if ! diff "$work/hashed" "$work/found" >&2; then
  echo "::error::The stage does not hold exactly the files the build machines hashed." >&2
  exit 1
fi
(cd "$stage" && sha256sum -c --strict --quiet "$work/sums")

while read -r slug; do
  count="$(find "$stage" -maxdepth 1 -name "$slug-[0-9]*.tar.gz" | wc -l)"
  [ "$count" -eq 1 ] || { echo "::error::$count tarballs for $slug, expected 1." >&2; exit 1; }
done < "$work/slugs"
for tarball in "$stage"/*.tar.gz; do
  [ -s "$tarball.spdx.json" ] || { echo "::error::No SBOM for ${tarball##*/}." >&2; exit 1; }
done
tarballs="$(find "$stage" -maxdepth 1 -name '*.tar.gz' | wc -l)"
if [ "$tarballs" -ne "$(wc -l < "$work/slugs")" ]; then
  echo "::error::The stage holds $tarballs tarballs for $(wc -l < "$work/slugs") requested plugins." >&2
  exit 1
fi
echo "$tarballs plugins from $machines build machines, every hash checked"
