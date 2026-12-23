#!/usr/bin/env bash
# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.
set -euo pipefail

version="${1:-}"
file="${2:-CHANGELOG.md}"
limit=120000

if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]]; then
  echo "::error::'$version' is not a version." >&2
  exit 2
fi
[ -f "$file" ] || { echo "::error::$file not found." >&2; exit 2; }

work="$(mktemp)"
trap 'rm -f "$work"' EXIT
tr -d '\r' < "$file" | awk -v head="## [${version}]" '
  index($0, head) == 1 { on = 1; next }
  on && index($0, "## [") == 1 { on = 0 }
  on && (seen || NF) { seen = 1; print }
' > "$work"

if [ ! -s "$work" ]; then
  echo "::error::No text under '## [${version}]' in $file." >&2
  exit 1
fi
if [ "$(wc -c < "$work")" -gt "$limit" ]; then
  head -c "$limit" "$work" | sed '$d'
  printf '\nThe rest of the list is in CHANGELOG.md.\n'
else
  cat "$work"
fi
