#!/usr/bin/env bash
# Copyright (c) 2026 McSparrow. All rights reserved.
# McHarbor is licensed under the McHarbor License. See LICENSE for details.

set -euo pipefail

: "${HA_DB_DRIVER:?set HA_DB_DRIVER to postgres, mysql or mssql}"
: "${HA_DB_DSN:?set HA_DB_DSN to a DSN for an existing, dedicated database}"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PORT_A="${HA_PORT_A:-18711}"
PORT_B="${HA_PORT_B:-18712}"
BOOT_BUDGET="${HA_BOOT_BUDGET:-600}"
TAKEOVER_BUDGET="${HA_TAKEOVER_BUDGET:-30}"
WORK="$(mktemp -d)"
BIN="${MCHARBOR_BIN:-}"
MODE="${HA_MODE:-active-passive}"
OWNER="${HA_AGENT_OWNER:-a}"
AUTH_HEADER="${HA_AUTH_HEADER:-}"
PAUSE="${HA_PAUSE:-0}"
EVIDENCE="${HA_EVIDENCE_DIR:-}"

declare -A PIDS=()
declare -A PORTS=([a]="$PORT_A" [b]="$PORT_B")
FAILED=1

cleanup() {
  for node in "${!PIDS[@]}"; do
    kill -9 "${PIDS[$node]}" 2>/dev/null || true
  done
  wait 2>/dev/null || true
  if [[ "$FAILED" == 1 ]]; then
    for node in a b; do
      if [[ -f "$WORK/$node.log" ]]; then
        echo "---- last lines of node $node ----"
        tail -n 40 "$WORK/$node.log"
      fi
    done
  fi
  rm -rf "$WORK"
}
trap cleanup EXIT

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

now() { date +%s.%N; }
since() { awk -v a="$1" -v b="$(now)" 'BEGIN { printf "%.1f", b - a }'; }

if [[ -z "$BIN" ]]; then
  echo "building the backend"
  (cd "$ROOT/src/backend" && GOWORK=off go build -buildvcs=false -o "$WORK/mcharbor" .)
  BIN="$WORK/mcharbor"
fi

ENCRYPTION_KEY="$(head -c 32 /dev/urandom | base64)"
MCHARBOR_SECRET="$(head -c 32 /dev/urandom | base64 | tr -d '=+/')"

advertise() {
  case "$1" in
    a) echo "${HA_ADVERTISE_A:-}" ;;
    b) echo "${HA_ADVERTISE_B:-}" ;;
  esac
}

start() {
  local node="$1"
  mkdir -p "$WORK/data-$node"
  env -i PATH="$PATH" HOME="$WORK" \
    MCHARBOR_DB_DRIVER="$HA_DB_DRIVER" MCHARBOR_DB_DSN="$HA_DB_DSN" \
    MCHARBOR_HA_MODE="$MODE" MCHARBOR_NODE_ID="ha-$node" \
    MCHARBOR_ADVERTISE_URL="$(advertise "$node")" \
    ENCRYPTION_KEY="$ENCRYPTION_KEY" MCHARBOR_SECRET="$MCHARBOR_SECRET" \
    DATA_DIR="$WORK/data-$node" PORT="${PORTS[$node]}" HOST=127.0.0.1 \
    TLS_ENABLED=false TRANSFER_PORT=":0" DOCKER_HOST="unix://$WORK/no-docker.sock" \
    BACKUP_ENCRYPTION_KEY_FILE="" MCHARBOR_RECONCILE_INTERVAL=0 \
    "$BIN" >>"$WORK/$node.log" 2>&1 &
  PIDS[$node]=$!
}

role() {
  curl -fsS --max-time 2 "http://127.0.0.1:${PORTS[$1]}/api/health" 2>/dev/null |
    sed -n 's/.*"role":"\([a-z]*\)".*/\1/p'
}

ready() {
  curl -s -o /dev/null -w '%{http_code}' --max-time 2 "http://127.0.0.1:${PORTS[$1]}/api/readyz" 2>/dev/null || true
}

wait_role() {
  local node="$1" want="$2" budget="$3" started
  started="$(now)"
  while true; do
    if [[ "$(role "$node")" == "$want" ]]; then
      since "$started"
      return 0
    fi
    if [[ -n "${PIDS[$node]:-}" ]] && ! kill -0 "${PIDS[$node]}" 2>/dev/null; then
      fail "node $node exited while waiting to become $want"
    fi
    if awk -v a="$started" -v b="$(now)" -v n="$budget" 'BEGIN { exit !(b - a > n) }'; then
      fail "node $node did not become $want within ${budget}s (role: '$(role "$node")')"
    fi
    sleep 0.5
  done
}

exactly_one_active() {
  local active="$1" standby="$2" ra rb
  ra="$(role "$active")"
  rb="$(role "$standby")"
  [[ "$ra" == active && "$rb" == standby ]] ||
    fail "expected $active active and $standby standby, got $active=$ra $standby=$rb"
  [[ "$(ready "$active")" == 200 ]] || fail "the active node $active is not ready"
  [[ "$(ready "$standby")" == 503 ]] || fail "the standby node $standby reports ready"
}

case "$MODE" in
  active-passive | active-active) ;;
  *) fail "HA_MODE must be active-passive or active-active, got '$MODE'" ;;
esac

api() {
  local node="$1" method="$2" path="$3"
  local -a args=(-fsS --max-time 30 -X "$method")
  [[ -n "$AUTH_HEADER" ]] && args+=(-H "$AUTH_HEADER")
  curl "${args[@]}" "http://127.0.0.1:${PORTS[$node]}$path"
}

record() {
  local name="$1"
  if [[ -n "$EVIDENCE" ]]; then
    mkdir -p "$EVIDENCE"
    cat >"$EVIDENCE/$name"
  else
    cat >/dev/null
  fi
}

wait_ready() {
  local node="$1" budget="$2" started
  started="$(now)"
  while [[ "$(ready "$node")" != 200 ]]; do
    if [[ -n "${PIDS[$node]:-}" ]] && ! kill -0 "${PIDS[$node]}" 2>/dev/null; then
      fail "node $node exited while waiting to become ready"
    fi
    if awk -v a="$started" -v b="$(now)" -v n="$budget" 'BEGIN { exit !(b - a > n) }'; then
      fail "node $node was not ready within ${budget}s"
    fi
    sleep 0.5
  done
  since "$started"
}

gate_status() {
  tr '{' '\n' | grep '"id":"agentRouting"' | grep -o '"status":"[a-z]*"' | head -n 1 | cut -d'"' -f4
}

pause_for() {
  echo
  echo "$*"
  if [[ "$PAUSE" == 1 ]]; then
    read -r -p "press Enter to continue " _ </dev/tty
  fi
}

run_active_active() {
  local other gate body
  [[ "$OWNER" == a ]] && other=b || other=a
  start a
  t="$(wait_ready a "$BOOT_BUDGET")"
  echo "node a ready after ${t}s (includes migrations)"
  start b
  t="$(wait_ready b "$BOOT_BUDGET")"
  echo "node b ready after ${t}s"
  [[ "$(role a)" == active && "$(role b)" == active ]] || fail "expected both nodes active in active-active mode, got a=$(role a) b=$(role b)"

  echo "owning node: $OWNER at http://127.0.0.1:${PORTS[$OWNER]}"
  echo "non-owning node: $other at http://127.0.0.1:${PORTS[$other]}"
  pause_for "connect ONE native agent to the owning node ($OWNER), then open a terminal, a guest console and host logs for that environment through the non-owning node ($other) in a browser."

  if [[ -n "$AUTH_HEADER" ]]; then
    api "$other" POST /api/cluster/agent-routing-check | record agent-routing-check.json
    body="$(api "$other" GET '/api/cluster/readiness?target=active-active')"
    printf '%s' "$body" | record readiness.json
    gate="$(printf '%s' "$body" | gate_status)"
    echo "agentRouting gate read from node $other: '$gate'"
    [[ "$gate" == pass ]] || fail "the agentRouting gate reads '$gate', want pass"
  else
    echo "HA_AUTH_HEADER is not set: skipping the agentRouting gate read (check it in the UI or set the header)"
  fi

  pause_for "relayed sessions are open through $other. The next step SIGKILLs the owning node ($OWNER): each relayed session must end with the reason 'left node ...; reopen to reach it where it reconnected'."
  kill -9 "${PIDS[$OWNER]}"
  wait "${PIDS[$OWNER]}" 2>/dev/null || true
  unset "PIDS[$OWNER]"
  echo "owning node $OWNER killed at $(date -u +%FT%TZ)"
  [[ "$(ready "$other")" == 200 ]] || fail "the surviving node $other stopped being ready"
  if [[ -n "$EVIDENCE" ]]; then
    tail -n 200 "$WORK/$other.log" | record "node-$other-after-kill.log"
    echo "evidence written to $EVIDENCE"
  fi
  pause_for "confirm each open terminal, console and host-log view closed with the 'left node' reason, then record the outcome in the checklist."
  FAILED=0
  echo "RESULT pass mode=active-active driver=$HA_DB_DRIVER owner=$OWNER survivor=$other (session reasons are confirmed by hand)"
}

echo "driver: $HA_DB_DRIVER mode: $MODE"

if [[ "$MODE" == active-active ]]; then
  run_active_active
  exit 0
fi

start a
t="$(wait_role a active "$BOOT_BUDGET")"
echo "node a active after ${t}s (includes migrations)"

start b
t="$(wait_role b standby "$BOOT_BUDGET")"
echo "node b standby after ${t}s"
exactly_one_active a b

kill -9 "${PIDS[a]}"
wait "${PIDS[a]}" 2>/dev/null || true
unset 'PIDS[a]'
KILL_TAKEOVER="$(wait_role b active "$TAKEOVER_BUDGET")"
echo "node a killed (SIGKILL); node b active after ${KILL_TAKEOVER}s"

start a
t="$(wait_role a standby "$BOOT_BUDGET")"
echo "node a restarted and came back as standby after ${t}s"
exactly_one_active b a

kill -TERM "${PIDS[b]}"
TERM_TAKEOVER="$(wait_role a active "$TAKEOVER_BUDGET")"
wait "${PIDS[b]}" 2>/dev/null || true
unset 'PIDS[b]'
echo "node b stopped (SIGTERM); node a active after ${TERM_TAKEOVER}s"

start b
t="$(wait_role b standby "$BOOT_BUDGET")"
echo "node b restarted and came back as standby after ${t}s"
exactly_one_active a b

FAILED=0
echo "RESULT pass driver=$HA_DB_DRIVER takeover_after_kill=${KILL_TAKEOVER}s takeover_after_stop=${TERM_TAKEOVER}s budget=${TAKEOVER_BUDGET}s"
