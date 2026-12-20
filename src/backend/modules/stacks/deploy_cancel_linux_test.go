// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package stacks

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// processGone reports whether pid has exited: no /proc entry, or a zombie nobody reaped yet.
func processGone(pid int) bool {
	stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	return len(fields) > 0 && fields[0] == "Z"
}

// runCancelledTree starts an up whose compose is a shell that starts a grandchild, cancels it
// once the grandchild runs, and returns the grandchild's pid, the result and how long the
// deploy took to end after the cancel.
func runCancelledTree(t *testing.T, script string) (int, *ComposeResult, time.Duration, *deployHarness) {
	t.Helper()
	h := newDeployHarness(t)
	h.stack(t, "web")
	pidFile := filepath.Join(t.TempDir(), "pid")
	h.svc.composeRunner = func(cmd *exec.Cmd) error {
		// The command line is swapped; the context, process group and cancel McHarbor set stay.
		cmd.Path = "/bin/sh"
		// CommandContext recorded the failed docker lookup; the stand-in replaces that binary.
		cmd.Err = nil
		cmd.Args = []string{"sh", "-c", script, "sh", pidFile}
		return cmd.Run()
	}
	done := make(chan *ComposeResult, 1)
	go func() { done <- h.svc.Up(asUser(context.Background()), "web") }()

	var pid int
	deadline := time.Now().Add(10 * time.Second)
	for pid == 0 {
		if raw, err := os.ReadFile(pidFile); err == nil && strings.HasSuffix(string(raw), "\n") {
			n, convErr := strconv.Atoi(strings.TrimSpace(string(raw)))
			if convErr != nil {
				t.Fatalf("the stand-in wrote a pid that is not a number: %v", convErr)
			}
			pid = n
		}
		if time.Now().After(deadline) {
			t.Fatal("the compose stand-in never started its child")
		}
		time.Sleep(10 * time.Millisecond)
	}
	id := mustHistory(t, h.svc, "web")[0].ID
	cancelled := time.Now()
	if _, _, err := h.svc.CancelDeploy(context.Background(), "web", id, "ada"); err != nil {
		t.Fatal(err)
	}
	select {
	case res := <-done:
		return pid, res, time.Since(cancelled), h
	case <-time.After(deployCancelGrace + 15*time.Second):
		t.Fatal("the cancelled deploy never ended")
	}
	return 0, nil, 0, nil
}

func assertCancelledAndReleased(t *testing.T, h *deployHarness, pid int, res *ComposeResult) {
	t.Helper()
	if res.HookRefusal == nil || res.HookRefusal.Code != ErrStackDeployCancelled {
		t.Fatalf("result = %+v", res)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !processGone(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("compose's child %d outlived the cancel", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if rec := mustHistory(t, h.svc, "web")[0]; rec.Status != deployCancelled {
		t.Fatalf("history row = %+v", rec)
	}
	stackID := mustStackID(t, h.svc, "web")
	if !h.hub.beginScale(stackID) {
		t.Fatal("the cancelled deploy still holds the stack")
	}
	h.hub.endScale(stackID)
}

// TestCancelKillsTheWholeComposeProcessTree: SIGTERM goes to compose's process group, so the
// child the docker CLI starts (the compose plugin) dies with it, and the stack is free again.
func TestCancelKillsTheWholeComposeProcessTree(t *testing.T) {
	pid, res, took, h := runCancelledTree(t, `sleep 300 & echo $! > "$1"; wait`)
	assertCancelledAndReleased(t, h, pid, res)
	if took > deployCancelGrace {
		t.Fatalf("a process that obeys SIGTERM must not wait out the grace: %s", took)
	}
}

// TestCancelKillsAComposeThatIgnoresSIGTERMAfterTheGrace: a tree that ignores SIGTERM is killed
// with SIGKILL once the grace has passed, and Wait still reaps it.
func TestCancelKillsAComposeThatIgnoresSIGTERMAfterTheGrace(t *testing.T) {
	orig := deployCancelGrace
	deployCancelGrace = 300 * time.Millisecond
	t.Cleanup(func() { deployCancelGrace = orig })
	pid, res, took, h := runCancelledTree(t, `trap '' TERM; sleep 300 & echo $! > "$1"; wait`)
	assertCancelledAndReleased(t, h, pid, res)
	if took < deployCancelGrace {
		t.Fatalf("SIGKILL came before the grace: %s", took)
	}
}
