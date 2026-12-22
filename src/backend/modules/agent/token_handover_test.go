// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/modules/agentreleases"
)

const handoverTestToken = "agt_0123456789abcdef0123456789abcdef"

// renderedScripts is every script that installs or deploys an agent, rendered with a binary to serve.
func renderedScripts(t *testing.T) map[string]string {
	t.Helper()
	inTempWorkdir(t)
	restore := agentreleases.SetCurrentForTest(nil)
	t.Cleanup(restore)
	writeBinary(t, localAgentDir, "mcharbor-agent-linux-amd64")
	scripts := map[string]string{
		"binary deploy": buildBinaryDeployCmd(t.Context(), "https://mcharbor.example", handoverTestToken, "linux", "amd64", true, "", ""),
		"docker deploy": buildDockerDeployCmd(t.Context(), "https://mcharbor.example", handoverTestToken, legacyDefaultAgentImage, "linux", "amd64", true, "", ""),
	}
	for _, method := range []string{"auto", "docker", "binary"} {
		scripts["install "+method] = renderInstallScript(handoverTestToken, "https://mcharbor.example:8705", true, false, method, "", "")
	}
	return scripts
}

func TestScriptsHandTheTokenOverOutsideTheEnvironment(t *testing.T) {
	for name, script := range renderedScripts(t) {
		if strings.Contains(script, "__MCHARBOR_TOKEN_") {
			t.Errorf("%s: a token hand-over marker was left unfilled", name)
		}
		for _, line := range strings.Split(script, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "Environment=MCHARBOR_AGENT_TOKEN=") ||
				strings.HasPrefix(trimmed, "-e MCHARBOR_AGENT_TOKEN=") ||
				strings.HasPrefix(trimmed, "MCHARBOR_AGENT_TOKEN=\"$MCHARBOR_AGENT_TOKEN\"") {
				t.Errorf("%s: the token is still handed over as environment unconditionally: %q", name, trimmed)
			}
		}
		if strings.Contains(name, "binary") || name == "install auto" {
			unit := strings.Index(script, "install -m 600 /dev/null /etc/systemd/system/mcharbor-agent.service")
			if unit < 0 || unit > strings.Index(script, "cat > /etc/systemd/system/mcharbor-agent.service") {
				t.Errorf("%s: the unit is not created 0600 before the token is written into it", name)
			}
			if !strings.Contains(script, "LoadCredentialEncrypted=mcharbor_agent_token:") || !strings.Contains(script, "LoadCredential=mcharbor_agent_token:") {
				t.Errorf("%s: the unit does not prefer a systemd credential", name)
			}
		}
		if strings.Contains(name, "docker") || name == "install auto" {
			if !strings.Contains(script, "token seal --stdin") || !strings.Contains(script, "token status") || !strings.Contains(script, "$TOKEN_ARGS") {
				t.Errorf("%s: the container agent does not get its token sealed into its data directory", name)
			}
		}
	}
}

func TestScriptsParseUnderBash(t *testing.T) {
	bash := requireBash(t)
	for name, script := range renderedScripts(t) {
		if out, err := exec.Command(bash, "-n", "-c", script).CombinedOutput(); err != nil {
			t.Errorf("%s does not parse: %v\n%s", name, err, out)
		}
	}
}

// requireBash skips where the hand-over steps cannot run as they would on an agent host.
func requireBash(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the hand-over steps run on Linux hosts; Windows has no POSIX modes to check")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	return bash
}

// handoverHost is a scratch agent host: stub commands first on PATH, a token directory and a data
// directory, and a log the stub agent appends its arguments to.
type handoverHost struct {
	t        *testing.T
	bin      string
	tokenDir string
	dataDir  string
	agentLog string
}

func newHandoverHost(t *testing.T) *handoverHost {
	t.Helper()
	root := t.TempDir()
	h := &handoverHost{t: t, bin: filepath.Join(root, "bin"), tokenDir: filepath.Join(root, "etc"),
		dataDir: filepath.Join(root, "data"), agentLog: filepath.Join(root, "agent.log")}
	if err := os.MkdirAll(h.bin, 0o755); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *handoverHost) stub(name, body string) {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.bin, name), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		h.t.Fatal(err)
	}
}

// agent installs a stub agent: a new one answers `token help`, an old one fails it as an agent
// without MCHARBOR_URL does. Every call is logged, with stdin for `token seal`.
func (h *handoverHost) agent(sealable bool) {
	code := "1"
	if sealable {
		code = "0"
	}
	h.stub("mcharbor-agent", `echo "$*" >> "`+h.agentLog+`"
case "$2" in seal) printf 'stdin=%s\n' "$(cat)" >> "`+h.agentLog+`" ;; esac
exit `+code)
}

// run executes steps and prints the named variables, one per line.
func (h *handoverHost) run(steps string, vars ...string) map[string]string {
	h.t.Helper()
	bash := requireBash(h.t)
	var printVars strings.Builder
	for _, v := range vars {
		printVars.WriteString(`printf '%s=%s\n' ` + v + ` "$` + v + `"` + "\n")
	}
	cmd := exec.Command(bash, "-c", "set -e\n"+steps+printVars.String())
	cmd.Env = []string{
		"PATH=" + h.bin + ":/usr/bin:/bin",
		"MCHARBOR_AGENT_BIN=" + filepath.Join(h.bin, "mcharbor-agent"),
		"MCHARBOR_TOKEN_DIR=" + h.tokenDir,
		"MCHARBOR_DATA_DIR=" + h.dataDir,
		"MCHARBOR_AGENT_TOKEN=" + handoverTestToken,
		"AGENT_RUN_IMAGE=mcharbor-agent:test",
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.t.Fatalf("steps failed: %v\n%s", err, out)
	}
	got := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			got[k] = v
		}
	}
	return got
}

func (h *handoverHost) assertSecretFile(name, want string) {
	h.t.Helper()
	path := filepath.Join(h.tokenDir, name)
	raw, err := os.ReadFile(path)
	if err != nil {
		h.t.Fatalf("%s: %v", name, err)
	}
	if string(raw) != want {
		h.t.Fatalf("%s holds %q, want %q", name, raw, want)
	}
	for p, mode := range map[string]os.FileMode{path: 0o600, h.tokenDir: 0o700} {
		fi, err := os.Stat(p)
		if err != nil || fi.Mode().Perm() != mode {
			h.t.Fatalf("%s: mode %v (%v), want %04o", p, fi.Mode().Perm(), err, mode)
		}
	}
}

func (h *handoverHost) agentCalls() string {
	raw, err := os.ReadFile(h.agentLog)
	if err != nil && !os.IsNotExist(err) {
		h.t.Fatal(err)
	}
	return string(raw)
}

func TestTokenUnitStepPrefersEncryptedCredential(t *testing.T) {
	h := newHandoverHost(t)
	h.agent(true)
	h.stub("systemctl", `echo "systemd 255 (255.4-1)"`)
	h.stub("systemd-creds", `case "$1" in
encrypt) [ "$2 $3 $4" = "--name=mcharbor_agent_token --tpm2-pcrs= -" ] || exit 9; printf 'ENC:%s' "$(cat)" > "$5" ;;
decrypt) [ "$2" = --name=mcharbor_agent_token ] && grep -q '^ENC:' "$3" ;;
*) exit 9 ;;
esac`)
	got := h.run(agentTokenProbeShell+agentTokenUnitShell, "TOKEN_UNIT_LINE")
	if want := "LoadCredentialEncrypted=mcharbor_agent_token:" + h.tokenDir + "/agent-token.cred"; got["TOKEN_UNIT_LINE"] != want {
		t.Fatalf("TOKEN_UNIT_LINE = %q, want %q", got["TOKEN_UNIT_LINE"], want)
	}
	h.assertSecretFile("agent-token.cred", "ENC:"+handoverTestToken)
	if _, err := os.Stat(filepath.Join(h.tokenDir, "agent-token")); !os.IsNotExist(err) {
		t.Fatalf("a plain token file was left beside the encrypted one: %v", err)
	}
	if calls := h.agentCalls(); !strings.Contains(calls, "token forget --yes --data-dir "+h.dataDir) {
		t.Fatalf("a stale seal must be forgotten once the credential takes over; agent calls:\n%s", calls)
	}
}

func TestTokenUnitStepFallsBackToPlainCredential(t *testing.T) {
	h := newHandoverHost(t)
	h.agent(true)
	h.stub("systemctl", `echo "systemd 247 (247.3-7)"`)
	h.stub("systemd-creds", `exit 1`)
	got := h.run(agentTokenProbeShell+agentTokenUnitShell, "TOKEN_UNIT_LINE")
	if want := "LoadCredential=mcharbor_agent_token:" + h.tokenDir + "/agent-token"; got["TOKEN_UNIT_LINE"] != want {
		t.Fatalf("TOKEN_UNIT_LINE = %q, want %q", got["TOKEN_UNIT_LINE"], want)
	}
	h.assertSecretFile("agent-token", handoverTestToken+"\n")
	if _, err := os.Stat(filepath.Join(h.tokenDir, "agent-token.cred")); !os.IsNotExist(err) {
		t.Fatalf("a failed encrypt left a credential behind: %v", err)
	}
}

func TestTokenUnitStepKeepsEnvironmentWhenItMust(t *testing.T) {
	cases := map[string]struct {
		sealable bool
		systemd  string
	}{
		"an agent that cannot read a credential": {sealable: false, systemd: "systemd 255"},
		"a systemd older than LoadCredential":    {sealable: true, systemd: "systemd 245"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHandoverHost(t)
			h.agent(tc.sealable)
			h.stub("systemctl", `echo "`+tc.systemd+`"`)
			h.stub("systemd-creds", `exit 1`)
			got := h.run(agentTokenProbeShell+agentTokenUnitShell, "TOKEN_UNIT_LINE")
			if want := "Environment=MCHARBOR_AGENT_TOKEN=" + handoverTestToken; got["TOKEN_UNIT_LINE"] != want {
				t.Fatalf("TOKEN_UNIT_LINE = %q, want %q", got["TOKEN_UNIT_LINE"], want)
			}
			if strings.Contains(h.agentCalls(), "forget") {
				t.Fatal("the seal must not be forgotten while the environment still carries the token")
			}
		})
	}
}

// dockerStub records every docker call, and the stdin of token seal, and exits with sealExit for
// the seal run and statusExit for the verification run.
func (h *handoverHost) dockerStub(sealExit, statusExit string) {
	h.stub("docker", `echo "$*" >> "`+h.agentLog+`"
case "$*" in
*"token seal --stdin") printf 'stdin=%s\n' "$(cat)" >> "`+h.agentLog+`"; exit `+sealExit+` ;;
*"token status") exit `+statusExit+` ;;
esac
exit 7`)
}

func TestTokenDockerStepSealsIntoTheDataDirectory(t *testing.T) {
	h := newHandoverHost(t)
	h.dockerStub("0", "0")
	got := h.run(agentTokenDockerShell, "TOKEN_ARGS")
	if got["TOKEN_ARGS"] != "" {
		t.Fatalf("TOKEN_ARGS = %q, want empty once the seal is verified", got["TOKEN_ARGS"])
	}
	calls := h.agentCalls()
	mount := "-v " + h.dataDir + ":" + h.dataDir + " -e MCHARBOR_DATA_DIR=" + h.dataDir + " mcharbor-agent:test"
	if strings.Count(calls, mount) != 2 || !strings.Contains(calls, "stdin="+handoverTestToken) {
		t.Fatalf("seal and verification must both run through the agent's own data mount, the token on stdin:\n%s", calls)
	}
	if strings.Count(calls, handoverTestToken) != 1 {
		t.Fatalf("the token reached a docker command line:\n%s", calls)
	}
	if _, err := os.Stat(h.tokenDir); !os.IsNotExist(err) {
		t.Fatalf("the container path must write nothing on the host outside the data directory: %v", err)
	}

	for name, exits := range map[string][2]string{"an image too old to seal": {"1", "0"}, "a seal the agent cannot read back": {"0", "1"}} {
		t.Run(name, func(t *testing.T) {
			f := newHandoverHost(t)
			f.dockerStub(exits[0], exits[1])
			if got := f.run(agentTokenDockerShell, "TOKEN_ARGS"); got["TOKEN_ARGS"] != "-e MCHARBOR_AGENT_TOKEN="+handoverTestToken {
				t.Fatalf("TOKEN_ARGS = %q, want the env token fallback", got["TOKEN_ARGS"])
			}
		})
	}
}

// TestTokenUnitStepFallsBackWhenItCannotWrite: under set -e, a token directory that cannot be
// created must fall back to the environment line instead of aborting the whole install.
func TestTokenUnitStepFallsBackWhenItCannotWrite(t *testing.T) {
	h := newHandoverHost(t)
	h.agent(true)
	h.stub("systemctl", `echo "systemd 255"`)
	h.stub("systemd-creds", `exit 1`)
	blocker := filepath.Join(filepath.Dir(h.tokenDir), "blocker")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.tokenDir = filepath.Join(blocker, "etc")
	got := h.run(agentTokenProbeShell+agentTokenUnitShell, "TOKEN_UNIT_LINE")
	if want := "Environment=MCHARBOR_AGENT_TOKEN=" + handoverTestToken; got["TOKEN_UNIT_LINE"] != want {
		t.Fatalf("TOKEN_UNIT_LINE = %q, want %q", got["TOKEN_UNIT_LINE"], want)
	}
}

// TestMarkersAreFilledBeforeArguments: a CA certificate (or any other argument) holding a marker
// line must stay inert, because the steps are spliced into the template, not the result.
func TestMarkersAreFilledBeforeArguments(t *testing.T) {
	script := renderInstallScript(handoverTestToken, "https://mcharbor.example:8705", true, true, "auto", "",
		"-----BEGIN CERTIFICATE-----\n__MCHARBOR_TOKEN_UNIT__\n-----END CERTIFICATE-----\n")
	if n := strings.Count(script, "TOKEN_UNIT_LINE=\"Environment=MCHARBOR_AGENT_TOKEN="); n != 1 {
		t.Fatalf("the unit step appears %d times; an argument must not be able to add one", n)
	}
	if !strings.Contains(script, "printf '%s' \"$MCHARBOR_AGENT_TOKEN\"") {
		t.Fatal("the steps' printf patterns must survive fmt.Sprintf unescaped")
	}
}

func TestTokenSealStepSealsForAgentsWithoutSystemd(t *testing.T) {
	h := newHandoverHost(t)
	h.agent(true)
	got := h.run(agentTokenProbeShell+agentTokenSealShell, "START_TOKEN")
	if got["START_TOKEN"] != "" {
		t.Fatalf("START_TOKEN = %q, want empty once sealed", got["START_TOKEN"])
	}
	if calls := h.agentCalls(); !strings.Contains(calls, "token seal --stdin --data-dir "+h.dataDir) || !strings.Contains(calls, "stdin="+handoverTestToken) {
		t.Fatalf("the token was not sealed through stdin; agent calls:\n%s", calls)
	}

	old := newHandoverHost(t)
	old.agent(false)
	if got := old.run(agentTokenProbeShell+agentTokenSealShell, "START_TOKEN"); got["START_TOKEN"] != handoverTestToken {
		t.Fatalf("an agent that cannot seal must keep the env token, got %q", got["START_TOKEN"])
	}
}
