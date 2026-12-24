#!/usr/bin/env bash
# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.
set -euo pipefail

machines="${1:-1}"
request="${2:-all}"
list="${3:-$(cd "$(dirname "$0")/../development" && pwd)/plugins.list}"

case "$machines" in
  1|4|8) ;;
  *) echo "::error::plugin_machines must be 1, 4 or 8, got '$machines'." >&2; exit 2 ;;
esac
if [ -z "${request//[[:space:]]/}" ] || [ "$request" = all ]; then
  mapfile -t slugs < <(tr -d '\r' < "$list" | grep -vE '^[[:space:]]*(#|$)')
else
  mapfile -t slugs < <(tr -s '[:space:]' '\n' <<< "$request" | grep .)
fi
[ "${#slugs[@]}" -gt 0 ] || { echo "::error::No plugin slug given." >&2; exit 1; }
for slug in "${slugs[@]}"; do
  [[ "$slug" =~ ^[a-z0-9][a-z0-9-]*$ ]] || { echo "::error::'$slug' is not a plugin slug." >&2; exit 1; }
done
twice="$(printf '%s\n' "${slugs[@]}" | sort | uniq -d | tr '\n' ' ')"
[ -z "$twice" ] || { echo "::error::Named more than once: $twice" >&2; exit 1; }

if [ "$machines" -gt "${#slugs[@]}" ]; then machines="${#slugs[@]}"; fi
parts=()
for i in "${!slugs[@]}"; do
  part=$((i % machines))
  parts[part]="${parts[part]:-}${parts[part]:+ }${slugs[i]}"
done
out=""
index=0
for target in "linux/amd64 ubuntu-latest" "linux/arm64 ubuntu-24.04-arm"; do
  for part in "${parts[@]}"; do
    out+="${out:+,}{\"index\":$index,\"slugs\":\"$part\",\"platform\":\"${target% *}\",\"runner\":\"${target#* }\"}"
    index=$((index + 1))
  done
done
printf '[%s]\n' "$out"
