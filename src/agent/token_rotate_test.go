// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rotatingAgent(h tokenHost, dir, token string) *Agent {
	a := &Agent{logger: slog.New(slog.NewTextHandler(io.Discard, nil)), tokenHost: &h}
	a.cfg.AgentToken, a.cfg.DataDir = token, dir
	return a
}

func rotatedTestToken(i int) string { return fmt.Sprintf("agt_%064d", i) }

// TestRotatedTokenSurvivesARestart: whatever still holds the first token on the host, the next start uses
// the rotated one, also after more rotations than the seal remembers.
func TestRotatedTokenSurvivesARestart(t *testing.T) {
	first := rotatedTestToken(0)
	secretFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(secretFile, []byte(first+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, h := range map[string]tokenHost{
		"environment":   fakeTokenHost(map[string]string{agentTokenEnv: first}, nil),
		"token file":    fakeTokenHost(map[string]string{agentTokenFileEnv: secretFile}, nil),
		"docker secret": fakeTokenHost(nil, map[string]string{agentTokenSecretPath: first}),
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			a := rotatingAgent(h, dir, first)
			for i := 1; i <= tokenSupersedesMax+4; i++ {
				if err := a.rotateToken(context.Background(), rotatedTestToken(i)); err != nil {
					t.Fatal(err)
				}
				res, err := resolveAgentToken(context.Background(), h, dir)
				if err != nil || res.Token != rotatedTestToken(i) || a.token() != rotatedTestToken(i) {
					t.Fatalf("after rotation %d the next start uses %s from %s (%v)", i, tokenFingerprint(res.Token), res.Source, err)
				}
			}
		})
	}
}

// TestAnOperatorsNewTokenStillWins: a token the seal never replaced is one somebody put there on purpose.
func TestAnOperatorsNewTokenStillWins(t *testing.T) {
	dir, files := t.TempDir(), map[string]string{agentTokenSecretPath: rotatedTestToken(0)}
	h := fakeTokenHost(nil, files)
	if err := rotatingAgent(h, dir, rotatedTestToken(0)).rotateToken(context.Background(), rotatedTestToken(1)); err != nil {
		t.Fatal(err)
	}
	files[agentTokenSecretPath] = rotatedTestToken(7)
	res, err := resolveAgentToken(context.Background(), h, dir)
	if err != nil || res.Token != rotatedTestToken(7) || res.Source != tokenSourceSecret || res.FileStale != "" {
		t.Fatalf("resolve = %s from %s, stale %q, %v", tokenFingerprint(res.Token), res.Source, res.FileStale, err)
	}
}

func TestRotationRefusesWhereTheTokenWouldBeLost(t *testing.T) {
	env := map[string]string{agentTokenEnv: rotatedTestToken(0)}
	noSeal, noVolume := fakeTokenHost(env, nil), fakeTokenHost(env, nil)
	noSeal.canSeal = false
	noVolume.persistent = func(string) bool { return false }
	for name, tc := range map[string]struct {
		h    tokenHost
		want error
		code string
	}{
		"cannot seal":         {noSeal, errRotateUnsupported, TokenRotateErrUnsupported},
		"container, no mount": {noVolume, errRotateNotPersistent, TokenRotateErrNotPersistent},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			a := rotatingAgent(tc.h, dir, rotatedTestToken(0))
			err := a.rotateToken(context.Background(), rotatedTestToken(1))
			if !errors.Is(err, tc.want) || rotateErrorCode(err) != tc.code || a.token() != rotatedTestToken(0) {
				t.Fatalf("rotateToken = %v (%s), token kept %v", err, rotateErrorCode(err), a.token() == rotatedTestToken(0))
			}
			if _, err := os.Stat(filepath.Join(dir, tokenSealName)); err == nil {
				t.Fatal("a refused rotation wrote a seal")
			}
		})
	}
	a := rotatingAgent(fakeTokenHost(env, nil), t.TempDir(), rotatedTestToken(0))
	if err := a.rotateToken(context.Background(), "bad token"); err == nil || a.token() != rotatedTestToken(0) {
		t.Fatalf("a malformed token = %v, want an error and the old token kept", err)
	}
}

func TestMountKeeps(t *testing.T) {
	table := strings.Join([]string{
		"600 500 0:90 / / rw,relatime master:1 - overlay overlay rw",
		"601 600 0:95 / /tmp rw - tmpfs tmpfs rw",
		"602 600 8:1 /v/_data /var/lib/mcharbor-agent rw - ext4 /dev/sda1 rw",
		"garbage",
	}, "\n")
	for dir, want := range map[string]bool{
		"/var/lib/mcharbor-agent": true, "/var/lib/mcharbor-agent/sub": true,
		"/var/lib/mcharbor-agent2": false, "/var/lib": false, "/tmp/agent": false, "/": false,
	} {
		if got := mountKeeps(table, dir); got != want {
			t.Errorf("mountKeeps(%s) = %v, want %v", dir, got, want)
		}
	}
	if mountKeeps("", "/var/lib/mcharbor-agent") {
		t.Error("an empty mount table must read as not kept")
	}
}
