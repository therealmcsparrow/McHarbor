#!/usr/bin/env bash
# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.
set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
pass=0
fail=0

ok() { pass=$((pass + 1)); }
bad() { fail=$((fail + 1)); echo "FAIL $1" >&2; }
expect() {
  local name="$1" want="$2"; shift 2
  "$@" >"$work/out" 2>"$work/err"
  local got=$?
  if [ "$got" -eq "$want" ]; then ok; else bad "$name: want exit $want, got $got: $(head -c 300 "$work/err")"; fi
}
same() { if [ "$2" = "$3" ]; then ok; else bad "$1: want '$2', got '$3'"; fi; }

printf '# Log\n\n## [2.0.0-rc.1] - x\n\nrc\n\n## [2.0.0] - x\n\n### Added\n- `$(id)` and "quotes" (a)\n- 100%%s\n\n## [1.0.0] - x\n\nold\n\n## [1x0.0] - x\n\nwrong\n' > "$work/log.md"
section() { bash "$here/changelog-section.sh" "$1" "$work/log.md"; }
same "section, shell characters untouched" $'### Added\n- `$(id)` and "quotes" (a)\n- 100%s' "$(section 2.0.0)"
same "a prerelease is not its final" rc "$(section 2.0.0-rc.1)"
same "last but one section stops at the next" old "$(section 1.0.0)"
expect "a missing version fails" 1 section 3.0.0
expect "not a version" 2 section '1.0.0;id'
sed 's/$/\r/' "$work/log.md" > "$work/crlf.md"
same "windows line ends" old "$(bash "$here/changelog-section.sh" 1.0.0 "$work/crlf.md")"
{ printf '## [1.0.0]\n'; yes 'a line of text' | head -n 20000; } > "$work/long.md"
bash "$here/changelog-section.sh" 1.0.0 "$work/long.md" > "$work/long.out"
if [ "$(wc -c < "$work/long.out")" -lt 125000 ] && [ "$(tail -n 1 "$work/long.out")" = "The rest of the list is in CHANGELOG.md." ]; then ok; else bad "a long section is cut below GitHub's limit"; fi
current="$(tr -d '[:space:]' < "$root/VERSION")"
expect "the current version has release text" 0 bash "$here/changelog-section.sh" "$current" "$root/CHANGELOG.md"

shards() { bash "$here/plugin-shards.sh" "$@"; }
same "one machine" '[{"index":0,"slugs":"a b c"}]' "$(shards 1 'a b  c')"
same "four machines" '[{"index":0,"slugs":"a e"},{"index":1,"slugs":"b"},{"index":2,"slugs":"c"},{"index":3,"slugs":"d"}]' "$(shards 4 'a b c d e')"
same "no more machines than plugins" '[{"index":0,"slugs":"a"},{"index":1,"slugs":"b"}]' "$(shards 8 'a b')"
expect "a slug twice" 1 shards 4 'a b a'
expect "not a slug" 1 shards 1 'a "b'
expect "an unsupported count" 2 shards 3 'a'
total="$(grep -cvE '^[[:space:]]*(#|$)' "$root/scripts/development/plugins.list")"
for n in 1 4 8; do
  same "$n machines cover plugins.list" "$total $n" "$(shards "$n" all | jq -r '"\([.[].slugs | split(" ")] | add | unique | length) \(length)"' | tr -d '\r')"
done

stage="$work/stage"
plan='[{"index":0,"slugs":"a c"},{"index":1,"slugs":"a-b"}]'
hash() { (cd "$stage" && find . -type f "$@" | sort | xargs sha256sum | base64 | tr -d '\n'); }
sums() {
  SUMS_JSON="$(jq -nc --arg a "$(hash ! -name 'a-b*')" --arg b "$(hash -name 'a-b*')" '{sums_0: $a, sums_1: $b}')"
  export SUMS_JSON
}
fill() {
  rm -rf "$stage"; mkdir -p "$stage"
  for s in a c a-b; do echo "$s" > "$stage/$s-1.0.0.tar.gz"; echo 1 > "$stage/$s.build"; echo "{}" > "$stage/$s-1.0.0.tar.gz.spdx.json"; done
  sums
}
check() { bash "$here/check-plugin-stage.sh" "$stage" "$plan"; }
fill; expect "a complete stage" 0 check
fill; rm "$stage/c-1.0.0.tar.gz.spdx.json"; sums; expect "a plugin without an SBOM" 1 check
fill; echo x >> "$stage/a-1.0.0.tar.gz"; expect "a changed tarball" 1 check
fill; echo x > "$stage/evil-1.0.0.tar.gz"; expect "a file nobody hashed" 1 check
fill; rm "$stage/a-b-1.0.0.tar.gz"; expect "a missing tarball" 1 check
fill; SUMS_JSON="$(jq -c 'del(.sums_1)' <<< "$SUMS_JSON")"; expect "a machine without hashes" 1 check
fill; SUMS_JSON="$(jq -c '.sums_1 = .sums_0' <<< "$SUMS_JSON")"; expect "a plugin from two machines" 1 check
fill; plan='[{"index":0,"slugs":"a c d"},{"index":1,"slugs":"a-b"}]'; expect "a plugin that was never built" 1 check

mkdir -p "$work/bare"
expect "no trust metadata yet" 0 bash "$here/sign-catalog-timestamp.sh" "$work/bare"
mkdir -p "$work/bare/root"; echo '{}' > "$work/bare/root/1.json"; echo '{}' > "$work/bare/snapshot.json"
expect "no timestamp key" 1 env -u CATALOG_TIMESTAMP_KEY bash "$here/sign-catalog-timestamp.sh" "$work/bare"
expect "a short timestamp key" 1 env CATALOG_TIMESTAMP_KEY=YWJj bash "$here/sign-catalog-timestamp.sh" "$work/bare"

echo "$pass passed, $fail failed"
[ "$fail" -eq 0 ]
