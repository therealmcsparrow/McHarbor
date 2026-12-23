#!/usr/bin/env bash
# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.
set -euo pipefail

dir="${1:-}"
root="$(cd "$(dirname "$0")/../.." && pwd)"
skip() { echo "skip=$1" >> "${GITHUB_OUTPUT:-/dev/null}"; }

if [ ! -f "$dir/root/1.json" ] || [ ! -f "$dir/snapshot.json" ]; then
  echo "Catalog trust metadata is not published yet; there is no timestamp to sign."
  skip true
  exit 0
fi
if [ -z "${CATALOG_TIMESTAMP_KEY:-}" ]; then
  echo "::error::Secret CATALOG_TIMESTAMP_KEY (base64 of the 32-byte timestamp key) is required in the catalog-timestamp environment." >&2
  exit 1
fi
umask 077
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
printf '%s' "$CATALOG_TIMESTAMP_KEY" | base64 -d > "$work/timestamp.key"
unset CATALOG_TIMESTAMP_KEY
if [ "$(wc -c < "$work/timestamp.key")" -ne 32 ]; then
  echo "::error::CATALOG_TIMESTAMP_KEY must be the base64 of a 32-byte ed25519 seed." >&2
  exit 1
fi
if [ ! -f "$root/src/backend/modules/appstore/plugins/trust/root.json" ]; then
  if [ -z "${CATALOG_ROOT_PUBKEY_PEM:-}" ]; then
    echo "::error::No catalog root is pinned (catalog.sh pin) and the repository variable CATALOG_ROOT_PUBKEY_PEM is empty: the published root/1.json cannot be trusted on its own, so the timestamp is not signed." >&2
    exit 1
  fi
  printf '%s\n' "$CATALOG_ROOT_PUBKEY_PEM" > "$work/catalog-root.pub"
  export MCHARBOR_CATALOG_ROOT_PUBKEY="$work/catalog-root.pub"
fi
MCHARBOR_PLUGIN_OUTPUT_DIR="$dir" NO_COLOR=1 bash "$root/scripts/development/catalog.sh" refresh --timestamp-key "$work/timestamp.key"
skip false
