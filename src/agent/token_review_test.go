// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestNoSealWhereItCannotBeProtected covers a host that cannot seal (Windows): an env token is
// used but never adopted, `token seal` refuses with the reason, and nothing is written.
func TestNoSealWhereItCannotBeProtected(t *testing.T) {
	dir := t.TempDir()
	h := fakeTokenHost(map[string]string{agentTokenEnv: testTokenA, "MCHARBOR_DATA_DIR": dir}, nil)
	h.canSeal = false

	res, err := resolveAgentToken(context.Background(), h, dir)
	if err != nil || res.Source != tokenSourceEnv {
		t.Fatalf("resolve = %+v, %v", res, err)
	}
	if res.NeedsSeal() {
		t.Fatal("an env token must not be adopted where the seal cannot be protected")
	}
	if _, err := sealAgentToken(context.Background(), h, dir, testTokenA); !errors.Is(err, errSealUnsupported) {
		t.Fatalf("sealAgentToken = %v, want errSealUnsupported", err)
	}
	adoptAgentToken(context.Background(), h, dir, res, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))

	var out, errOut bytes.Buffer
	code := runTokenCLIWith(context.Background(), []string{"seal", "--stdin"}, h, strings.NewReader(testTokenA), &out, &errOut)
	if code != 1 || !strings.Contains(errOut.String(), "not possible for this Windows account") || !strings.Contains(errOut.String(), "MCHARBOR_AGENT_TOKEN_FILE") {
		t.Fatalf("token seal = %d %q", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, tokenSealName)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a seal was written where sealing is unsupported: %v", err)
	}

	var logs bytes.Buffer
	logTokenSource(slog.New(slog.NewTextHandler(&logs, nil)), res)
	if !strings.Contains(logs.String(), "cannot seal") || strings.Contains(logs.String(), "sealed after the next") {
		t.Fatalf("the start log must not promise a seal: %s", logs.String())
	}
}

// TestStaleEnvTokenLosesToANewerSeal: a token sealed with `token seal` replaces the one the seal
// held, and that older token, still in the unit's environment, must not win at start. A token the
// seal has never seen (a regenerated one pasted into the unit) still does.
func TestStaleEnvTokenLosesToANewerSeal(t *testing.T) {
	dir := t.TempDir()
	h := fakeTokenHost(nil, nil)
	mustSeal(t, h, dir, testTokenA)

	var out, errOut bytes.Buffer
	if code := runTokenCLIWith(context.Background(), []string{"seal", "--stdin", "--data-dir", dir}, h, strings.NewReader(testTokenB), &out, &errOut); code != 0 {
		t.Fatalf("token seal = %d %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "overrides the seal") {
		t.Fatalf("token seal must warn that a unit Environment= token overrides it: %s", out.String())
	}

	stale := fakeTokenHost(map[string]string{agentTokenEnv: testTokenA}, nil)
	res, err := resolveAgentToken(context.Background(), stale, dir)
	if err != nil || res.Source != tokenSourceSealed || res.Token != testTokenB || !res.EnvStale || res.NeedsSeal() {
		t.Fatalf("a superseded env token must lose to the seal: %+v, %v", res, err)
	}

	const testTokenC = "agt_c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0"
	fresh := fakeTokenHost(map[string]string{agentTokenEnv: testTokenC}, nil)
	res, err = resolveAgentToken(context.Background(), fresh, dir)
	if err != nil || res.Source != tokenSourceEnv || !res.EnvReplacesSeal || !res.NeedsSeal() {
		t.Fatalf("a token new to the seal must still win and be adopted: %+v, %v", res, err)
	}
	mustSeal(t, fresh, dir, testTokenC)
	_, info, _, err := openTokenSeal(context.Background(), h, dir)
	if err != nil || len(info.Supersedes) != 2 || info.Supersedes[0] != tokenDigest(testTokenB) || info.Supersedes[1] != tokenDigest(testTokenA) {
		t.Fatalf("the supersedes list must carry forward, newest first: %+v %v", info, err)
	}
}

// TestLegacySaltFileStillOpens: a seal written before the salt moved inside it keeps opening,
// and the next seal drops the separate file.
func TestLegacySaltFileStillOpens(t *testing.T) {
	dir := t.TempDir()
	h := fakeTokenHost(nil, nil)
	mustSeal(t, h, dir, testTokenA)
	sealPath := filepath.Join(dir, tokenSealName)
	raw, err := os.ReadFile(sealPath)
	if err != nil {
		t.Fatal(err)
	}
	var seal tokenSealFile
	if err := json.Unmarshal(raw, &seal); err != nil {
		t.Fatal(err)
	}
	salt, err := base64.StdEncoding.DecodeString(seal.Salt)
	if err != nil {
		t.Fatal(err)
	}
	seal.Salt = ""
	legacy, err := json.Marshal(seal)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sealPath, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, tokenSaltName), salt, 0o600); err != nil {
		t.Fatal(err)
	}
	if tok, _, _, err := openTokenSeal(context.Background(), h, dir); err != nil || tok != testTokenA {
		t.Fatalf("a legacy seal with token.salt must open: %q %v", tok, err)
	}
	mustSeal(t, h, dir, testTokenB)
	if _, err := os.Stat(filepath.Join(dir, tokenSaltName)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("re-sealing must remove the legacy salt: %v", err)
	}
}

func TestDataDirMustBeTheAgentsAlone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix modes do not apply on Windows")
	}
	dir := t.TempDir()
	h := fakeTokenHost(nil, nil)
	mustSeal(t, h, dir, testTokenA)
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:errcheck // test cleanup
	if _, _, _, err := openTokenSeal(context.Background(), h, dir); err == nil || !strings.Contains(err.Error(), "writable by group or others") {
		t.Fatalf("a seal in a world-writable data directory must be refused, got %v", err)
	}
	if _, err := sealAgentToken(context.Background(), h, dir, testTokenB); err == nil {
		t.Fatal("sealing into a world-writable data directory must be refused")
	}
}

func TestMachineIDShape(t *testing.T) {
	for id, want := range map[string]bool{
		"0123456789abcdef0123456789abcdef":  true,
		"uninitialized":                     false,
		"":                                  false,
		"0123456789ABCDEF0123456789ABCDEF":  false,
		"0123456789abcdef0123456789abcdef0": false,
	} {
		if validMachineID(id) != want {
			t.Errorf("validMachineID(%q) = %v, want %v", id, !want, want)
		}
	}
}

func TestDirectoryAtTheTokenPathIsNamed(t *testing.T) {
	dir := t.TempDir()
	h := fakeTokenHost(map[string]string{agentTokenFileEnv: dir}, nil)
	if _, err := resolveAgentToken(context.Background(), h, t.TempDir()); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Fatalf("a directory where the token file should be must be named as such, got %v", err)
	}
}

func TestChildProcessesNeverInheritTheToken(t *testing.T) {
	env := []string{"PATH=/usr/bin", agentTokenEnv + "=" + testTokenA, agentTokenFileEnv + "=/x", credentialsDirectoryEnv + "=/run/credentials/a", "HOME=/root"}
	got := strings.Join(scrubAgentSecrets(env), "\n")
	if strings.Contains(got, "MCHARBOR_AGENT_TOKEN") || strings.Contains(got, "CREDENTIALS_DIRECTORY") || !strings.Contains(got, "HOME=/root") {
		t.Fatalf("scrubbed env = %q", got)
	}
	if composed := strings.Join(composeCommandEnv(scrubAgentSecrets(env), nil, "unix:///var/run/docker.sock"), "\n"); strings.Contains(composed, testTokenA) {
		t.Fatalf("the compose child environment carries the token: %q", composed)
	}
}
