#!/usr/bin/env bash
# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.
set -euo pipefail

SHARD="${1:?usage: race-shard.sh <shard> <shards> [--list]}"
SHARDS="${2:?usage: race-shard.sh <shard> <shards> [--list]}"
SLOWEST="modules/gitops core/secrets modules/stacks modules/dataroot
  modules/encryptionkeys modules/updates modules/demo modules/containers
  modules/container_backups modules/approvals core/nodelink modules/envmigrate
  modules/appstore/plugins modules/versions modules/builds modules/identity"

cd "$(dirname "$0")/../../src/backend"
root="$(go list -m)"
all="$(go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./... | sort)"
slow="$(for p in $SLOWEST; do grep -Fx "$root/$p" <<<"$all" || true; done)"
rest="$(grep -vFx -f <(printf '%s\n' "$slow") <<<"$all")"
mine=()
i=0
for p in $slow; do
  row=$((i / SHARDS)); col=$((i % SHARDS))
  if (( row % 2 )); then col=$((SHARDS - 1 - col)); fi
  if (( col == SHARD )); then mine+=("$p"); fi
  i=$((i + 1))
done
i=0
for p in $rest; do
  if (( i % SHARDS == SHARD )); then mine+=("$p"); fi
  i=$((i + 1))
done
if [[ "${3:-}" == "--list" ]]; then
  printf '%s\n' "${mine[@]}"
  exit 0
fi
echo "shard $SHARD: ${#mine[@]} packages"
go test -race -count=1 -timeout 30m "${mine[@]}"
