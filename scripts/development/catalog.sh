#!/usr/bin/env bash
# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.

set -uo pipefail

script_dir="$(cd "$(dirname "$0")" && pwd)"
REPO_ROOT="${MCHARBOR_REPO_ROOT:-$(cd "${script_dir}/../.." && pwd)}"
PLUGIN_LIST="${MCHARBOR_PLUGIN_LIST:-${script_dir}/plugins.list}"
CATALOG_DIR="${MCHARBOR_PLUGIN_OUTPUT_DIR:-${REPO_ROOT}/mnt/plugin-catalog}"
export MCHARBOR_PLUGIN_OUTPUT_DIR="${CATALOG_DIR}"
CATALOG_URL="${MCHARBOR_CATALOG_URL:-https://raw.githubusercontent.com/therealmcsparrow/McHarbor-Catalog/main/Plugins}"
SIGNING_KEY="${MCHARBOR_PLUGIN_SIGNING_KEY:-${REPO_ROOT}/signing/plugin-signing.key}"
TIMESTAMP_KEY="${MCHARBOR_CATALOG_TIMESTAMP_KEY:-}"
TRUST_DIR="${MCHARBOR_TRUST_DIR:-${REPO_ROOT}/src/backend/modules/appstore/plugins/trust}"
ROOT_PUBKEY="${MCHARBOR_CATALOG_ROOT_PUBKEY:-}"
EXPIRY_WARN_DAYS=10
STALE_WINDOW_MIN="${MCHARBOR_STALE_WINDOW_MIN:-120}"
BUILD_JOBS="${MCHARBOR_CATALOG_JOBS:-6}"
BUILD_TIMEOUT_MIN="${MCHARBOR_CATALOG_TIMEOUT_MIN:-10}"

if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
    C_RESET=$'\033[0m'; C_DIM=$'\033[2m';  C_BOLD=$'\033[1m'
    C_RED=$'\033[31m';  C_GRN=$'\033[32m'; C_YEL=$'\033[33m'
    C_BLU=$'\033[34m';  C_CYA=$'\033[36m'
else
    C_RESET=''; C_DIM=''; C_BOLD=''; C_RED=''; C_GRN=''; C_YEL=''; C_BLU=''; C_CYA=''
fi

usage() {
    cat <<EOF
${C_BOLD}catalog.sh${C_RESET} - build, sign and index McHarbor's plugin catalog

  Wraps build-plugin.sh with progress you can watch, and a status view that
  says which plugins are already current.

${C_BOLD}USAGE${C_RESET}
  catalog.sh status                 show every plugin's catalog state
  catalog.sh build [--stale|--all]  build plugins (default: --stale)
  catalog.sh build <slug>...        build only the named plugins
  catalog.sh index [--rebuilt "<slug>..."]
                                    regenerate index.json, check it against the
                                    published signed index, sign snapshot.json
                                    (release key) and timestamp.json (--timestamp-key)
  catalog.sh refresh --timestamp-key <path>
                                    re-sign timestamp.json alone: same index, new
                                    version, a fresh 30-day expiry
  catalog.sh seed                   download the published index, snapshot,
                                    timestamp, root/<n>.json and <slug>.json files
  catalog.sh pin [--root-pubkey <pem>]
                                    copy the newest root and the published index
                                    version into the host build (before a release);
                                    the first pin needs the offline root public key
  catalog.sh root --root-key <path> [--root-key <path>]
                  --root-pub <pem> --release-pub <pem> --timestamp-pub <pem>
                                    sign the next root/<n>.json; every key flag
                                    repeats, and a rotation passes old and new root keys

${C_BOLD}OPTIONS${C_RESET}
  --all              build every plugin in plugins.list
  --stale            build only entries the last sweep left behind (default)
  --keep-going       do not stop after the first failure
  --index-anyway     write index.json even when a plugin failed
  --catalog <url>    catalog url baked into each entry
                     (default: ${CATALOG_URL})
  --window <min>     how far behind the newest entry counts as stale
                     (default: ${STALE_WINDOW_MIN})
  -j, --jobs <n>     plugins built at the same time
                     (default: ${BUILD_JOBS}, env MCHARBOR_CATALOG_JOBS)
  --timeout <min>    stop a single plugin build after this long, counted
                     as a failure (default: ${BUILD_TIMEOUT_MIN},
                     env MCHARBOR_CATALOG_TIMEOUT_MIN; 0 = no limit)
  --dry-run          print the resolved settings and the plugins that would
                     be built, then stop
  --no-cache         build without the BuildKit cache (a cache record
                     BuildKit never finished makes every cached build hang)
  --timestamp-key <path>
                     timestamp role key for index/build/refresh
                     (env MCHARBOR_CATALOG_TIMESTAMP_KEY)
  --no-metadata      index only, no snapshot/timestamp (a local dev catalog;
                     never publish one)
  --rebuilt "<slug>..."
                     index: the plugins this run built; every other entry must
                     equal the published signed index (build passes it itself)
  --root-pubkey <pem>
                     trust anchor while no root is pinned in the host tree: the
                     offline root public key root/1.json must be signed with
                     (env MCHARBOR_CATALOG_ROOT_PUBKEY)
  --first-signed-publish
                     index: allow signing when no snapshot.json was ever published
  -h, --help         this text

${C_BOLD}WHAT "STALE" MEANS${C_RESET}
  An entry left behind by the last build sweep: its stamp is more than
  --window minutes older than the newest entry in the catalog. That is the
  set a partial or interrupted run leaves broken, because the host's
  reconciler only repairs a plugin whose catalog stamp CHANGED - one still
  carrying its old stamp stays unloadable and silent.

  Stamps cannot tell you that a source change invalidated every .so. After
  editing core/plugin/** or core/compute/**, run ${C_BOLD}build --all${C_RESET}.

${C_BOLD}AFTER A BUILD${C_RESET}
  docker compose up -d --force-recreate mcharbor

${C_BOLD}ENVIRONMENT${C_RESET}
  MCHARBOR_PYTHON             interpreter for the catalog entry (stdlib only)
  MCHARBOR_PLUGIN_OUTPUT_DIR  ${CATALOG_DIR}
  MCHARBOR_PLUGIN_SIGNING_KEY ${SIGNING_KEY}
  MCHARBOR_CATALOG_TIMESTAMP_KEY  timestamp role key (no default)
  NO_COLOR                    disable colour

${C_BOLD}BEFORE SIGNING${C_RESET}
  index, build and refresh verify the seeded metadata from the pinned
  ${TRUST_DIR}/root.json (or --root-pubkey) and refuse to sign when an entry
  this run did not build differs from the published signed index, a rebuilt
  row is below a signed version, or its tarball is not signed by a release key.

${C_BOLD}KEYS${C_RESET}
  release key    signs tarballs, SBOMs and snapshot.json (the index contents)
  timestamp key  signs timestamp.json only: "this snapshot is current until ..."
  root key       signs root/<n>.json only; kept offline, never a default path
EOF
}

die() { printf '%serror:%s %s\n' "${C_RED}${C_BOLD}" "${C_RESET}" "$*" >&2; exit 1; }
info() { printf '%s==>%s %s\n' "${C_BLU}${C_BOLD}" "${C_RESET}" "$*"; }

host_build() {
    tr -d '[:space:]' < "${REPO_ROOT}/BUILD" 2>/dev/null
}

newest_entry_build() {
    "${PYTHON_BIN}" - "${CATALOG_DIR}" <<'PY' 2>/dev/null
import glob, io, json, os, sys
newest = ""
for path in glob.glob(os.path.join(sys.argv[1], "*.json")):
    if os.path.basename(path) == "index.json":
        continue
    try:
        doc = json.load(io.open(path, encoding="utf-8"))
        rows = (doc.get("versions") or []) + (doc.get("prerelease_versions") or [])
        builds = [str(v.get("build") or "") for v in rows]
        build = max([b for b in builds if b.isdigit()] or [""])
    except Exception:
        continue
    if build.isdigit() and build > newest:
        newest = build
print(newest)
PY
}

is_stale() {
    "${PYTHON_BIN}" - "$1" "$2" "${STALE_WINDOW_MIN}" <<'PY' 2>/dev/null
import sys
from datetime import datetime

entry, newest, window = sys.argv[1], sys.argv[2], int(sys.argv[3])
fmt = "%Y%m%d%H%M"
try:
    delta = datetime.strptime(newest, fmt) - datetime.strptime(entry, fmt)
except Exception:
    sys.exit(0)
sys.exit(0 if delta.total_seconds() > window * 60 else 1)
PY
}

entry_build() {
    local slug="$1" file="${CATALOG_DIR}/$1.json"
    [ -f "${file}" ] || { printf 'missing'; return; }
    local manifest="${REPO_ROOT}/src/plugins/Plugins/${slug}/plugin.yaml"
    "${PYTHON_BIN:-python}" - "${file}" "${manifest}" <<'PY' 2>/dev/null || printf 'unreadable'
import io, json, re, sys
try:
    doc = json.load(io.open(sys.argv[1], encoding="utf-8"))
    rows = [v for key in ("versions", "prerelease_versions") for v in (doc.get(key) or [])]
    want = ""
    try:
        for line in io.open(sys.argv[2], encoding="utf-8"):
            m = re.match(r'version:\s*"?([^"\s#]+)', line)
            if m:
                want = m.group(1)
                break
    except Exception:
        pass
    if want:
        rows = [v for v in rows if str(v.get("version") or "") == want]
    digits = [b for b in (str(v.get("build") or "") for v in rows) if b.isdigit()]
    print(max(digits) if digits else "none")
except Exception:
    print("unreadable")
PY
}

all_slugs() {
    grep -vE '^[[:space:]]*(#|$)' "${PLUGIN_LIST}"
}

pick_python() {
    local candidate
    for candidate in "${MCHARBOR_PYTHON:-}" python3 python py; do
        [ -n "${candidate}" ] || continue
        command -v "${candidate}" >/dev/null 2>&1 || continue
        if "${candidate}" -c 'import json' >/dev/null 2>&1; then
            PYTHON_BIN="${candidate}"
            return 0
        fi
    done
    return 1
}

signing_ready() {
    command -v go >/dev/null 2>&1
}

fmt_duration() {
    local s="$1"
    if [ "${s}" -ge 60 ]; then printf '%dm%02ds' "$((s / 60))" "$((s % 60))"
    else printf '%ds' "${s}"; fi
}

cmd_status() {
    local reference; reference="$(newest_entry_build)"
    local total=0 fresh=0 stale=0 missing=0

    printf '%s%-34s %-16s %s%s\n' "${C_BOLD}" "PLUGIN" "CATALOG BUILD" "STATE" "${C_RESET}"
    printf '%s%s%s\n' "${C_DIM}" "$(printf '%.0s-' $(seq 1 62))" "${C_RESET}"

    local slug build state colour
    while read -r slug; do
        [ -n "${slug}" ] || continue
        total=$((total + 1))
        build="$(entry_build "${slug}")"
        case "${build}" in
            missing|unreadable|none)
                state="MISSING"; colour="${C_RED}"; missing=$((missing + 1)) ;;
            *)
                if [ -n "${reference}" ] && is_stale "${build}" "${reference}"; then
                    state="STALE"; colour="${C_YEL}"; stale=$((stale + 1))
                else
                    state="current"; colour="${C_GRN}"; fresh=$((fresh + 1))
                fi ;;
        esac
        printf '%-34s %-16s %s%s%s\n' "${slug}" "${build}" "${colour}" "${state}" "${C_RESET}"
    done <<< "$(all_slugs)"

    printf '%s%s%s\n' "${C_DIM}" "$(printf '%.0s-' $(seq 1 62))" "${C_RESET}"
    printf '  %s%d current%s   %s%d stale%s   %s%d missing%s   of %d\n' \
        "${C_GRN}" "${fresh}" "${C_RESET}" \
        "${C_YEL}" "${stale}" "${C_RESET}" \
        "${C_RED}" "${missing}" "${C_RESET}" "${total}"
    printf '  newest entry: %s%s%s   host BUILD: %s%s%s\n' "${C_CYA}" "${reference:-unknown}" "${C_RESET}" "${C_CYA}" "$(host_build)" "${C_RESET}"

    if [ -f "${CATALOG_DIR}/index.json" ]; then
        printf '  index.json: %s\n' "$(date -r "${CATALOG_DIR}/index.json" '+%Y-%m-%d %H:%M' 2>/dev/null || echo present)"
    else
        printf '  index.json: %sabsent%s\n' "${C_RED}" "${C_RESET}"
    fi

    local meta state expires days tsv idxv
    meta="$(metadata_expiry)"
    if [ "${meta}" = "absent" ] || [ -z "${meta}" ]; then
        printf '  timestamp.json: %sabsent or unreadable%s\n' "${C_YEL}" "${C_RESET}"
        return 0
    fi
    read -r state expires days tsv idxv <<< "${meta}"
    case "${state}" in
        EXPIRED) colour="${C_RED}${C_BOLD}" ;;
        WARN) colour="${C_YEL}${C_BOLD}" ;;
        *) colour="${C_GRN}" ;;
    esac
    printf '  timestamp.json: %s%s%s, expires %s (%s days left), version %s, index %s\n' \
        "${colour}" "${state}" "${C_RESET}" "${expires}" "${days}" "${tsv}" "${idxv}"
    if [ "${state}" != "ok" ]; then
        printf '  %srun catalog.sh refresh --timestamp-key <path> and publish timestamp.json%s\n' "${C_YEL}" "${C_RESET}"
    fi
}

abs_path() {
    printf '%s/%s' "$(cd "$(dirname "$1")" && pwd)" "$(basename "$1")"
}

anchor_args() {
    if [ -f "${TRUST_DIR}/root.json" ]; then
        printf '%s\n' -trusted-root "${TRUST_DIR}/root.json"
    elif [ -n "${ROOT_PUBKEY}" ]; then
        [ -f "${ROOT_PUBKEY}" ] || die "root public key not found: ${ROOT_PUBKEY}"
        printf '%s\n' -root-pubkey "$(abs_path "${ROOT_PUBKEY}")"
    fi
}

trust_floor() {
    local f
    f="$(tr -d '[:space:]' < "${TRUST_DIR}/floor" 2>/dev/null)"
    case "${f}" in ''|*[!0-9]*) printf '0' ;; *) printf '%s' "${f}" ;; esac
}

guard_publish() {
    local signed="$1" first="$2"; shift 2
    local -a anchor=() extra=()
    mapfile -t anchor < <(anchor_args)
    [ "${first}" -eq 1 ] && extra+=(-first-signed-publish)
    [ "$#" -gt 0 ] && extra+=(-rebuilt "$*")
    signer -guard-publish "${CATALOG_DIR}" -signed-index "${signed}" -catalog "${CATALOG_URL}" \
        -floor "$(trust_floor)" "${anchor[@]}" "${extra[@]}"
}

verify_metadata() {
    local -a anchor=()
    mapfile -t anchor < <(anchor_args)
    signer -verify-metadata "${CATALOG_DIR}" "${anchor[@]}"
}

signer() {
    ( cd "${REPO_ROOT}/src/backend" && GOWORK=off GOTOOLCHAIN="${MCHARBOR_GOTOOLCHAIN:-auto}" go run ./cmd/pluginsigner "$@" )
}

metadata_expiry() {
    "${PYTHON_BIN}" - "${CATALOG_DIR}/timestamp.json" "${EXPIRY_WARN_DAYS}" <<'PY' 2>/dev/null
import base64, io, json, sys
from datetime import datetime, timezone
try:
    env = json.load(io.open(sys.argv[1], encoding="utf-8"))
    ts = json.loads(base64.b64decode(env["payload"]))
    expires = datetime.strptime(ts["expires"], "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=timezone.utc)
except Exception:
    print("absent")
    sys.exit(0)
left = (expires - datetime.now(timezone.utc)).total_seconds() / 86400
state = "EXPIRED" if left <= 0 else ("WARN" if left < int(sys.argv[2]) else "ok")
print("%s %s %.1f %s %s" % (state, ts["expires"], left, ts["version"], ts["index"]["version"]))
PY
}

require_timestamp_key() {
    [ -n "${TIMESTAMP_KEY}" ] || die "no timestamp key: pass --timestamp-key <path> or set MCHARBOR_CATALOG_TIMESTAMP_KEY (a snapshot without a matching timestamp is refused by every host)"
    [ -f "${TIMESTAMP_KEY}" ] || die "timestamp key not found: ${TIMESTAMP_KEY}"
    TIMESTAMP_KEY="$(abs_path "${TIMESTAMP_KEY}")"
}

cmd_index() {
    local metadata=1 first=0 signed=""
    local -a more=()
    local -a rebuilt=()
    while [ $# -gt 0 ]; do
        case "$1" in
            --timestamp-key) shift; TIMESTAMP_KEY="${1:-}" ;;
            --no-metadata) metadata=0 ;;
            --rebuilt) shift; read -r -a more <<< "${1:-}"; rebuilt+=("${more[@]}") ;;
            --root-pubkey) shift; ROOT_PUBKEY="${1:-}" ;;
            --first-signed-publish) first=1 ;;
            *) die "unknown option for index: $1" ;;
        esac
        shift
    done
    if [ "${metadata}" -eq 1 ] && [ -f "${TRUST_DIR}/root.json" ] && [ ! -f "${CATALOG_DIR}/root/1.json" ]; then
        die "a root is pinned in ${TRUST_DIR} but ${CATALOG_DIR} has no root/1.json: run catalog.sh seed (an unsigned index would be refused by every pinned host)"
    fi
    if [ "${metadata}" -eq 1 ] && [ -f "${CATALOG_DIR}/root/1.json" ]; then
        [ -f "${SIGNING_KEY}" ] || die "release key not found: ${SIGNING_KEY} (or pass --no-metadata for a local dev catalog)"
        [ -z "${TIMESTAMP_KEY}" ] || require_timestamp_key
        signed="$(mktemp)"
        if [ -f "${CATALOG_DIR}/index.json" ]; then
            cp "${CATALOG_DIR}/index.json" "${signed}"
        fi
    fi
    info "regenerating index.json"
    "${script_dir}/build-plugin-catalog-index.sh" || { [ -z "${signed}" ] || rm -f "${signed}"; die "indexing failed"; }
    printf '%s  index.json written%s\n' "${C_GRN}" "${C_RESET}"
    if [ "${metadata}" -eq 0 ]; then
        printf '%s  no snapshot/timestamp signed (--no-metadata): do not publish this catalog%s\n' "${C_YEL}" "${C_RESET}"
        return 0
    fi
    if [ ! -f "${CATALOG_DIR}/root/1.json" ]; then
        printf '%s  no root/1.json in %s: run catalog.sh seed first; index left unsigned%s\n' "${C_YEL}" "${CATALOG_DIR}" "${C_RESET}"
        return 0
    fi
    info "checking the new index against the published signed index"
    if ! guard_publish "${signed}" "${first}" "${rebuilt[@]}"; then
        [ -s "${signed}" ] && cp "${signed}" "${CATALOG_DIR}/index.json"
        rm -f "${signed}"
        die "refusing to sign: the seeded catalog does not verify, or entries changed that this run did not build (re-seed, or name the rebuilt plugins with --rebuilt); index.json is back to the seeded copy"
    fi
    rm -f "${signed}"
    info "signing snapshot.json (release key)"
    signer -snapshot "${CATALOG_DIR}" -key "${SIGNING_KEY}" || die "signing snapshot.json failed"
    if [ -z "${TIMESTAMP_KEY}" ]; then
        printf '%s  timestamp.json NOT re-signed (no --timestamp-key): until it names this snapshot,%s\n' "${C_YEL}${C_BOLD}" "${C_RESET}"
        printf '  hosts keep serving their last accepted copy. Run catalog.sh refresh --timestamp-key <path>,\n'
        printf '  before publishing (the Catalog and Prerelease workflows sign it in a job of their own).\n'
        return 0
    fi
    info "signing timestamp.json (timestamp key)"
    signer -timestamp "${CATALOG_DIR}" -key "${TIMESTAMP_KEY}" || die "signing timestamp.json failed"
    verify_metadata || die "the signed metadata does not verify"
}

cmd_refresh() {
    while [ $# -gt 0 ]; do
        case "$1" in
            --timestamp-key) shift; TIMESTAMP_KEY="${1:-}" ;;
            --root-pubkey) shift; ROOT_PUBKEY="${1:-}" ;;
            *) die "unknown option for refresh: $1" ;;
        esac
        shift
    done
    require_timestamp_key
    [ -f "${CATALOG_DIR}/snapshot.json" ] || die "no snapshot.json in ${CATALOG_DIR}: run catalog.sh seed first"
    info "checking the published snapshot before vouching for it"
    guard_publish "${CATALOG_DIR}/index.json" 0 || die "the published catalog does not verify; refusing to re-sign its timestamp"
    info "re-signing timestamp.json for the published snapshot"
    signer -timestamp "${CATALOG_DIR}" -key "${TIMESTAMP_KEY}" || die "signing timestamp.json failed"
    verify_metadata || die "the refreshed metadata does not verify"
    printf '  publish %stimestamp.json%s alone; nothing else changed\n' "${C_BOLD}" "${C_RESET}"
}

cmd_seed() {
    local base="${CATALOG_URL%/}" n slug
    command -v curl >/dev/null 2>&1 || die "curl is required for seed"
    mkdir -p "${CATALOG_DIR}/root"
    info "seeding ${CATALOG_DIR} from ${base}"
    for f in index.json snapshot.json timestamp.json; do
        if curl -fsSL "${base}/${f}" -o "${CATALOG_DIR}/${f}.part"; then
            mv "${CATALOG_DIR}/${f}.part" "${CATALOG_DIR}/${f}"
            printf '  %s\n' "${f}"
        else
            rm -f "${CATALOG_DIR}/${f}.part"
            [ "${f}" = index.json ] && die "could not download ${base}/index.json"
            printf '  %s%s not published yet%s\n' "${C_YEL}" "${f}" "${C_RESET}"
        fi
    done
    n=1
    while curl -fsSL "${base}/root/${n}.json" -o "${CATALOG_DIR}/root/${n}.json.part"; do
        mv "${CATALOG_DIR}/root/${n}.json.part" "${CATALOG_DIR}/root/${n}.json"
        printf '  root/%s.json\n' "${n}"
        n=$((n + 1))
    done
    rm -f "${CATALOG_DIR}/root/${n}.json.part"
    while read -r slug; do
        slug="${slug%$'\r'}"
        [ -n "${slug}" ] || continue
        curl -fsSL "${base}/${slug}.json" -o "${CATALOG_DIR}/${slug}.json" || printf '  %s%s.json not published%s\n' "${C_YEL}" "${slug}" "${C_RESET}"
    done <<< "$("${PYTHON_BIN}" -c 'import io,json,sys
j=json.load(io.open(sys.argv[1],encoding="utf-8"))
for p in (j if isinstance(j,list) else j.get("plugins",[])): print(p.get("slug",""))' "${CATALOG_DIR}/index.json")"
    local name
    mkdir -p "${CATALOG_DIR}/files"
    while read -r name; do
        name="${name%$'\r'}"
        [ -n "${name}" ] || continue
        curl -fsSL "${base}/files/${name}" -o "${CATALOG_DIR}/files/${name}" || die "could not download files/${name}: the index cannot be re-signed without every listed tarball"
        for side in .sig .spdx.json .spdx.json.sig; do
            curl -fsSL "${base}/files/${name}${side}" -o "${CATALOG_DIR}/files/${name}${side}" 2>/dev/null || rm -f "${CATALOG_DIR}/files/${name}${side}"
        done
    done <<< "$("${PYTHON_BIN}" -c 'import io,json,re,sys
j=json.load(io.open(sys.argv[1],encoding="utf-8")); pre=sys.argv[2].rstrip("/")+"/files/"
for p in (j if isinstance(j,list) else j.get("plugins",[])):
    for v in (p.get("versions") or [])+(p.get("prerelease_versions") or []):
      for b in [v]+list((v.get("platforms") or {}).values()):
        u=str(b.get("download_url") or "")
        if u.startswith(pre) and re.fullmatch(r"[A-Za-z0-9._-]+\.tar\.gz", u[len(pre):]): print(u[len(pre):])' "${CATALOG_DIR}/index.json" "${base}")"
    printf '  files/: every tarball the index lists\n'
}

cmd_pin() {
    local n=1 newest="" floor old
    while [ $# -gt 0 ]; do
        case "$1" in
            --root-pubkey) shift; ROOT_PUBKEY="${1:-}" ;;
            *) die "unknown option for pin: $1" ;;
        esac
        shift
    done
    while [ -f "${CATALOG_DIR}/root/${n}.json" ]; do newest="${n}"; n=$((n + 1)); done
    [ -n "${newest}" ] || die "no root/<n>.json in ${CATALOG_DIR}: run catalog.sh seed first"
    if [ ! -f "${TRUST_DIR}/root.json" ] && [ -z "${ROOT_PUBKEY}" ]; then
        die "nothing is pinned yet: the first pin needs --root-pubkey <pem>, the offline root public key root/1.json must be signed with"
    fi
    verify_metadata || die "the published metadata does not verify from the pinned root; refusing to pin it"
    floor="$("${PYTHON_BIN}" -c 'import base64,io,json,sys
e=json.load(io.open(sys.argv[1],encoding="utf-8"))
print(json.loads(base64.b64decode(e["payload"]))["version"])' "${CATALOG_DIR}/snapshot.json")" || die "cannot read the snapshot version"
    case "${floor}" in ''|*[!0-9]*) die "snapshot version is not a number: ${floor}" ;; esac
    old="$(trust_floor)"
    [ "${floor}" -ge "${old}" ] || die "published index version ${floor} is below the pinned floor ${old}: refusing to lower it"
    cp "${CATALOG_DIR}/root/${newest}.json" "${TRUST_DIR}/root.json"
    printf '%s\n' "${floor}" > "${TRUST_DIR}/floor"
    printf '%s  pinned root %s and index floor %s into %s%s\n' "${C_GRN}" "${newest}" "${floor}" "${TRUST_DIR}" "${C_RESET}"
    printf '  hosts built from this tree require signed catalog metadata from first boot\n'
}

cmd_root() {
    local -a root_keys=() signer_args=()
    local n=1 payload
    while [ $# -gt 0 ]; do
        case "$1" in
            --root-key) shift; root_keys+=("${1:-}") ;;
            --root-pub) shift; signer_args+=(-root-pub "${1:-}") ;;
            --release-pub) shift; signer_args+=(-release-pub "${1:-}") ;;
            --timestamp-pub) shift; signer_args+=(-timestamp-pub "${1:-}") ;;
            *) die "unknown option for root: $1" ;;
        esac
        shift
    done
    [ "${#root_keys[@]}" -gt 0 ] || die "root needs --root-key <path> (the offline root key; there is no default path)"
    while [ -f "${CATALOG_DIR}/root/${n}.json" ]; do n=$((n + 1)); done
    mkdir -p "${CATALOG_DIR}/root"
    payload="$(mktemp)"
    signer -root-init "${payload}" -version "${n}" -catalog "${CATALOG_URL}" "${signer_args[@]}" || { rm -f "${payload}"; die "root payload failed"; }
    local -a key_args=()
    local k
    for k in "${root_keys[@]}"; do key_args+=(-key "${k}"); done
    signer -root-sign "${payload}" -out "${CATALOG_DIR}/root/${n}.json" "${key_args[@]}" || { rm -f "${payload}"; die "root signing failed"; }
    rm -f "${payload}"
    printf '%s  wrote root/%s.json%s; re-sign the snapshot and timestamp (catalog.sh index) before publishing\n' "${C_GRN}" "${n}" "${C_RESET}"
}

cmd_build() {
    local mode="stale" keep_going=0 index_anyway=0 dry_run=0
    local -a selected=() index_args=()

    while [ $# -gt 0 ]; do
        case "$1" in
            --all) mode="all" ;;
            --stale) mode="stale" ;;
            --keep-going) keep_going=1 ;;
            --index-anyway) index_anyway=1 ;;
            --catalog) shift; CATALOG_URL="${1:-}" ;;
            --window) shift; STALE_WINDOW_MIN="${1:-120}" ;;
            -j|--jobs) shift; BUILD_JOBS="${1:-1}" ;;
            --timeout) shift; BUILD_TIMEOUT_MIN="${1:-0}" ;;
            --no-cache) export MCHARBOR_PLUGIN_NO_CACHE=1 ;;
            --dry-run) dry_run=1 ;;
            --timestamp-key) shift; TIMESTAMP_KEY="${1:-}"; index_args+=(--timestamp-key "${TIMESTAMP_KEY}") ;;
            --no-metadata) index_args+=(--no-metadata) ;;
            --root-pubkey) shift; ROOT_PUBKEY="${1:-}" ;;
            --first-signed-publish) index_args+=(--first-signed-publish) ;;
            -*) die "unknown option: $1" ;;
            *) selected+=("$1"); mode="named" ;;
        esac
        shift
    done

    local -a targets=()
    local reference; reference="$(newest_entry_build)"

    if [ "${mode}" = "named" ]; then
        targets=("${selected[@]}")
    else
        local slug build
        while read -r slug; do
            [ -n "${slug}" ] || continue
            if [ "${mode}" = "all" ]; then
                targets+=("${slug}")
                continue
            fi
            build="$(entry_build "${slug}")"
            case "${build}" in
                missing|unreadable|none) targets+=("${slug}") ;;
                *) if [ -n "${reference}" ] && is_stale "${build}" "${reference}"; then
                       targets+=("${slug}")
                   fi ;;
            esac
        done <<< "$(all_slugs)"
    fi

    local count="${#targets[@]}"
    if [ "${dry_run}" -eq 0 ] && [ -n "${TIMESTAMP_KEY}" ]; then
        require_timestamp_key
    fi
    if [ "${count}" -eq 0 ]; then
        printf '%severything is current - nothing to build%s\n' "${C_GRN}" "${C_RESET}"
        return 0
    fi

    info "building ${C_BOLD}${count}${C_RESET} plugin(s) into ${CATALOG_DIR}"
    printf '  catalog url: %s%s%s\n' "${C_CYA}" "${CATALOG_URL}" "${C_RESET}"
    printf '  signing key: %s\n\n' "${SIGNING_KEY}"

    local log_dir; log_dir="${CATALOG_DIR}/.build-logs"
    mkdir -p "${log_dir}"

    case "${BUILD_JOBS}" in ''|*[!0-9]*|0) die "--jobs needs a positive number, got: ${BUILD_JOBS}" ;; esac
    case "${BUILD_TIMEOUT_MIN}" in ''|*[!0-9]*) die "--timeout needs minutes, got: ${BUILD_TIMEOUT_MIN}" ;; esac
    printf '  jobs: %s, timeout per plugin: %s\n\n' "${BUILD_JOBS}" \
        "$( [ "${BUILD_TIMEOUT_MIN}" -eq 0 ] && echo none || echo "${BUILD_TIMEOUT_MIN}m" )"
    printf '  cache: %s\n' "$( [ "${MCHARBOR_PLUGIN_NO_CACHE:-0}" = 1 ] && echo off || echo on )"
    if [ "${dry_run}" -eq 1 ]; then
        printf '  dry run: %s\n' "${targets[*]}"
        return 0
    fi

    local -a failed=()
    local index=0 slug width
    width="${#count}"
    local run_started; run_started="$(date +%s)"
    local state_dir; state_dir="$(mktemp -d)"
    local -a pending=("${targets[@]}") running=()
    local stop_launching=0

    build_one() {
        local one="$1" t0 rc
        t0="$(date +%s)"
        if [ "${BUILD_TIMEOUT_MIN}" -gt 0 ]; then
            timeout "$(( BUILD_TIMEOUT_MIN * 60 ))" "${script_dir}/build-plugin.sh" "${one}" "${CATALOG_URL}" \
                > "${log_dir}/${one}.log" 2>&1
        else
            "${script_dir}/build-plugin.sh" "${one}" "${CATALOG_URL}" > "${log_dir}/${one}.log" 2>&1
        fi
        rc=$?
        printf '%s %s\n' "${rc}" "$(( $(date +%s) - t0 ))" > "${state_dir}/${one}.done"
    }

    report_one() {
        local one="$1" rc elapsed
        read -r rc elapsed < "${state_dir}/${one}.done"
        index=$((index + 1))
        printf '%s[%*d/%d]%s %-32s ' \
            "${C_DIM}" "${width}" "${index}" "${count}" "${C_RESET}" "${one}"
        if [ "${rc}" -eq 0 ]; then
            printf '%sok%s %s(%s)%s\n' \
                "${C_GRN}" "${C_RESET}" "${C_DIM}" "$(fmt_duration "${elapsed}")" "${C_RESET}"
            return 0
        fi
        local why=""
        [ "${rc}" -eq 124 ] && why="timed out, "
        printf '%sFAILED%s %s(%s%s, %s)%s\n' \
            "${C_RED}${C_BOLD}" "${C_RESET}" \
            "${C_DIM}" "${why}" "$(fmt_duration "${elapsed}")" "${log_dir}/${one}.log" "${C_RESET}"
        tail -n 3 "${log_dir}/${one}.log" 2>/dev/null \
            | sed "s/^/      ${C_DIM}/; s/\$/${C_RESET}/"
        failed+=("${one}")
        if [ "${keep_going}" -eq 0 ] && [ "${stop_launching}" -eq 0 ]; then
            stop_launching=1
            printf '\n%sstopping after first failure%s (use --keep-going to continue); letting running builds finish\n' \
                "${C_YEL}" "${C_RESET}"
        fi
    }

    while [ "${#pending[@]}" -gt 0 ] || [ "${#running[@]}" -gt 0 ]; do
        while [ "${stop_launching}" -eq 0 ] && [ "${#pending[@]}" -gt 0 ] \
              && [ "${#running[@]}" -lt "${BUILD_JOBS}" ]; do
            slug="${pending[0]}"
            pending=("${pending[@]:1}")
            build_one "${slug}" &
            running+=("${slug}")
        done
        [ "${stop_launching}" -eq 1 ] && pending=()
        [ "${#running[@]}" -gt 0 ] || break
        wait -n 2>/dev/null || true
        local -a still=()
        for slug in "${running[@]}"; do
            if [ -f "${state_dir}/${slug}.done" ]; then
                report_one "${slug}"
            else
                still+=("${slug}")
            fi
        done
        running=("${still[@]}")
    done
    rm -rf "${state_dir}"

    local total_elapsed=$(( $(date +%s) - run_started ))
    printf '\n%s%s%s\n' "${C_DIM}" "$(printf '%.0s-' $(seq 1 62))" "${C_RESET}"
    printf '  built %s%d%s of %d in %s\n' \
        "${C_GRN}" "$(( index - ${#failed[@]} ))" "${C_RESET}" "${count}" \
        "$(fmt_duration "${total_elapsed}")"

    if [ "${#failed[@]}" -gt 0 ]; then
        printf '  %sfailed:%s %s\n' "${C_RED}${C_BOLD}" "${C_RESET}" "${failed[*]}"
        printf '  retry with: %scatalog.sh build %s%s\n' "${C_CYA}" "${failed[*]}" "${C_RESET}"
        if [ "${index_anyway}" -eq 0 ]; then
            printf '\n  %sindex.json NOT regenerated%s - the host would advertise\n' \
                "${C_YEL}" "${C_RESET}"
            printf '  entries whose artifacts were never rebuilt. Fix the above, or\n'
            printf '  pass --index-anyway if you know what you are doing.\n'
            return 1
        fi
    fi

    local -a built=()
    for slug in "${targets[@]}"; do
        case " ${failed[*]} " in *" ${slug} "*) ;; *) built+=("${slug}") ;; esac
    done
    printf '\n'
    cmd_index "${index_args[@]}" --rebuilt "${built[*]}" || return 1
    printf '\n%sNext:%s docker compose up -d --force-recreate mcharbor\n' \
        "${C_BOLD}" "${C_RESET}"
}

[ -f "${PLUGIN_LIST}" ] || die "plugin list not found: ${PLUGIN_LIST}"
pick_python || die "no usable python found - set MCHARBOR_PYTHON"

case "${1:-}" in
    -h|--help|help|'') usage; exit 0 ;;
    status) shift; cmd_status "$@" ;;
    index)  shift; cmd_index "$@" ;;
    refresh) shift; cmd_refresh "$@" ;;
    seed)   shift; cmd_seed "$@" ;;
    pin)    shift; cmd_pin "$@" ;;
    root)   shift; cmd_root "$@" ;;
    build)
        shift
        if ! signing_ready; then
            printf '%swarning:%s go not found on PATH - signing will fail.
' \
                "${C_YEL}${C_BOLD}" "${C_RESET}"
            printf '  Signing runs through %ssrc/backend/cmd/pluginsigner%s.

' "${C_CYA}" "${C_RESET}"
        fi
        cmd_build "$@"
        ;;
    *) die "unknown command: $1 (try --help)" ;;
esac
