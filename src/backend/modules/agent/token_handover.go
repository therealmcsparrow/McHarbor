// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import "strings"

// The markers an install or deploy script template carries, each on a line of its own, where
// withAgentTokenHandover puts the token hand-over steps.
const (
	tokenProbeMarker  = "__MCHARBOR_TOKEN_PROBE__\n"  //nolint:gosec // G101: a marker, field name or script text, not a credential
	tokenUnitMarker   = "__MCHARBOR_TOKEN_UNIT__\n"   //nolint:gosec // G101: a marker, field name or script text, not a credential
	tokenDockerMarker = "__MCHARBOR_TOKEN_DOCKER__\n" //nolint:gosec // G101: a marker, field name or script text, not a credential
	tokenSealMarker   = "__MCHARBOR_TOKEN_SEAL__\n"   //nolint:gosec // G101: a marker, field name or script text, not a credential
)

// agentTokenProbeShell sets TOKEN_SEALABLE=1 when the agent binary just installed reads its token
// from a credential, a secret file or its seal. The agent McHarbor serves can be an older target
// release that only reads MCHARBOR_AGENT_TOKEN; without MCHARBOR_URL such a binary exits at once,
// so the probe never starts a second agent.
//
//nolint:gosec // G101: a marker, field name or script text, not a credential
const agentTokenProbeShell = `MCHARBOR_AGENT_BIN="${MCHARBOR_AGENT_BIN:-/usr/local/bin/mcharbor-agent}"
MCHARBOR_TOKEN_DIR="${MCHARBOR_TOKEN_DIR:-/etc/mcharbor-agent}"
TOKEN_SEALABLE=0
if env -u MCHARBOR_URL -u MCHARBOR_AGENT_TOKEN "$MCHARBOR_AGENT_BIN" token help >/dev/null 2>&1; then
  TOKEN_SEALABLE=1
fi
`

// agentTokenUnitShell sets TOKEN_UNIT_LINE, the systemd unit line that hands the agent its token:
// a credential encrypted with systemd-creds (systemd 250+, no PCR binding, verified by decrypting
// it back; the host key alone when the TPM form does not open, as on systemd 252), else a root-only credential file (systemd 247+). Every step is guarded, so a write that
// fails under set -e falls back instead of aborting the install, and the unit keeps the token in
// its environment only when nothing else worked. A seal left by an earlier env-token install is
// removed once a credential is in place, so no stale copy of the token stays on disk.
//
//nolint:gosec // G101: a marker, field name or script text, not a credential
const agentTokenUnitShell = `TOKEN_UNIT_LINE="Environment=MCHARBOR_AGENT_TOKEN=$MCHARBOR_AGENT_TOKEN"
if [ "$TOKEN_SEALABLE" = "1" ] && mkdir -p "$MCHARBOR_TOKEN_DIR" 2>/dev/null && chmod 700 "$MCHARBOR_TOKEN_DIR" 2>/dev/null; then
  SYSTEMD_VERSION="$(systemctl --version 2>/dev/null | awk 'NR == 1 { print $2 }' | tr -cd '0-9')"
  rm -f "$MCHARBOR_TOKEN_DIR/agent-token.cred.new" "$MCHARBOR_TOKEN_DIR/agent-token.new" 2>/dev/null || true
  TOKEN_CRED_OK=0
  if command -v systemd-creds >/dev/null 2>&1; then
    for TOKEN_CRED_KEY in --tpm2-pcrs= --with-key=host; do
      rm -f "$MCHARBOR_TOKEN_DIR/agent-token.cred.new" 2>/dev/null || true
      if (umask 077; printf '%s' "$MCHARBOR_AGENT_TOKEN" | systemd-creds encrypt --name=mcharbor_agent_token "$TOKEN_CRED_KEY" - "$MCHARBOR_TOKEN_DIR/agent-token.cred.new") >/dev/null 2>&1 && \
         systemd-creds decrypt --name=mcharbor_agent_token "$MCHARBOR_TOKEN_DIR/agent-token.cred.new" - >/dev/null 2>&1 && \
         mv -f "$MCHARBOR_TOKEN_DIR/agent-token.cred.new" "$MCHARBOR_TOKEN_DIR/agent-token.cred" 2>/dev/null; then
        TOKEN_CRED_OK=1
        break
      fi
    done
  fi
  if [ "$TOKEN_CRED_OK" = "1" ]; then
    rm -f "$MCHARBOR_TOKEN_DIR/agent-token" 2>/dev/null || true
    TOKEN_UNIT_LINE="LoadCredentialEncrypted=mcharbor_agent_token:$MCHARBOR_TOKEN_DIR/agent-token.cred"
  elif [ -n "$SYSTEMD_VERSION" ] && [ "$SYSTEMD_VERSION" -ge 247 ] && \
     (umask 077; printf '%s\n' "$MCHARBOR_AGENT_TOKEN" > "$MCHARBOR_TOKEN_DIR/agent-token.new") 2>/dev/null && \
     [ -s "$MCHARBOR_TOKEN_DIR/agent-token.new" ] && \
     mv -f "$MCHARBOR_TOKEN_DIR/agent-token.new" "$MCHARBOR_TOKEN_DIR/agent-token" 2>/dev/null; then
    rm -f "$MCHARBOR_TOKEN_DIR/agent-token.cred" 2>/dev/null || true
    TOKEN_UNIT_LINE="LoadCredential=mcharbor_agent_token:$MCHARBOR_TOKEN_DIR/agent-token"
  fi
  rm -f "$MCHARBOR_TOKEN_DIR/agent-token.cred.new" "$MCHARBOR_TOKEN_DIR/agent-token.new" 2>/dev/null || true
  case "$TOKEN_UNIT_LINE" in
    LoadCredential*)
      env -u MCHARBOR_URL -u MCHARBOR_AGENT_TOKEN "$MCHARBOR_AGENT_BIN" token forget --yes --data-dir "$MCHARBOR_DATA_DIR" >/dev/null 2>&1 || true
      ;;
  esac
fi
`

// agentTokenDockerShell sets TOKEN_ARGS, the docker run arguments that hand the container agent
// its token. The image itself seals the token into the data directory the agent container mounts
// (persistent, and written through the same mount and user mapping the agent will have), then a
// second run proves the seal opens there. Nothing is written on the host outside that directory,
// so a non-root docker-group deploy works too. TOKEN_ARGS is empty when both runs succeed; an
// image too old to seal, or any failure, keeps passing MCHARBOR_AGENT_TOKEN.
//
//nolint:gosec // G101: a marker, field name or script text, not a credential
const agentTokenDockerShell = `TOKEN_ARGS="-e MCHARBOR_AGENT_TOKEN=$MCHARBOR_AGENT_TOKEN"
if printf '%s' "$MCHARBOR_AGENT_TOKEN" | docker run --rm -i --entrypoint /usr/local/bin/mcharbor-agent \
     -v "$MCHARBOR_DATA_DIR":"$MCHARBOR_DATA_DIR" -e MCHARBOR_DATA_DIR="$MCHARBOR_DATA_DIR" \
     "$AGENT_RUN_IMAGE" token seal --stdin >/dev/null 2>&1 && \
   docker run --rm --entrypoint /usr/local/bin/mcharbor-agent \
     -v "$MCHARBOR_DATA_DIR":"$MCHARBOR_DATA_DIR" -e MCHARBOR_DATA_DIR="$MCHARBOR_DATA_DIR" \
     "$AGENT_RUN_IMAGE" token status >/dev/null 2>&1; then
  TOKEN_ARGS=""
fi
`

// agentTokenSealShell sets START_TOKEN for an agent started without systemd: empty once the
// token is sealed into the data directory, else the token itself for an agent too old to seal.
//
//nolint:gosec // G101: a marker, field name or script text, not a credential
const agentTokenSealShell = `START_TOKEN="$MCHARBOR_AGENT_TOKEN"
if [ "$TOKEN_SEALABLE" = "1" ] && printf '%s' "$MCHARBOR_AGENT_TOKEN" | \
   env -u MCHARBOR_URL -u MCHARBOR_AGENT_TOKEN "$MCHARBOR_AGENT_BIN" token seal --stdin --data-dir "$MCHARBOR_DATA_DIR" >/dev/null 2>&1; then
  START_TOKEN=""
fi
`

// agentTokenHandover replaces each marker with its step, its printf patterns escaped for the
// fmt.Sprintf the template goes through next. Filling the template before Sprintf means no
// argument value (a URL, a pin, a CA certificate) can ever carry a marker into the script.
var agentTokenHandover = strings.NewReplacer(
	tokenProbeMarker, sprintfLiteral(agentTokenProbeShell),
	tokenUnitMarker, sprintfLiteral(agentTokenUnitShell),
	tokenDockerMarker, sprintfLiteral(agentTokenDockerShell),
	tokenSealMarker, sprintfLiteral(agentTokenSealShell),
)

// sprintfLiteral escapes s so fmt.Sprintf reproduces it unchanged.
func sprintfLiteral(s string) string { return strings.ReplaceAll(s, "%", "%%") }

// withAgentTokenHandover fills the token hand-over markers in an install or deploy script
// template, before the template is passed to fmt.Sprintf.
func withAgentTokenHandover(template string) string {
	return agentTokenHandover.Replace(template)
}
