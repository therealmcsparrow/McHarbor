// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func composeTestAgent(t *testing.T) *Agent {
	t.Helper()
	return &Agent{cfg: Config{ComposeDir: t.TempDir(), DataDir: t.TempDir()}, logger: slog.New(slog.DiscardHandler)}
}

func composeTestPayload(stream bool) ComposePayload {
	return ComposePayload{ProjectName: "web", Files: map[string]string{"docker-compose.yml": "services: {}\n"}, Args: []string{"up", "-d"}, Stream: stream}
}

// swapCompose replaces the docker command line with a shell script, keeping the context, the
// process group and the cancel executeCompose set.
func swapCompose(t *testing.T, script string, args ...string) {
	t.Helper()
	orig := runComposeCmd
	t.Cleanup(func() { runComposeCmd = orig })
	runComposeCmd = func(cmd *exec.Cmd) error {
		cmd.Path = "/bin/sh"
		// CommandContext recorded the failed docker lookup; the stand-in replaces that binary.
		cmd.Err = nil
		cmd.Args = append([]string{"sh", "-c", script, "sh"}, args...)
		return cmd.Run()
	}
}

// TestComposeStreamsOutputInOrderAndKeepsItInTheResult: with Stream set every line compose
// prints reaches emit in order before the run returns, and the result still carries it all.
func TestComposeStreamsOutputInOrderAndKeepsItInTheResult(t *testing.T) {
	swapCompose(t, `for i in 1 2 3 4 5; do echo "step $i"; echo "warn $i" >&2; done`)
	var mu sync.Mutex
	var got strings.Builder
	res := composeTestAgent(t).executeCompose(context.Background(), composeTestPayload(true), func(chunk string) {
		mu.Lock()
		got.WriteString(chunk)
		mu.Unlock()
	})
	if !res.Success {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	streamed := got.String()
	mu.Unlock()
	last := -1
	for i := 1; i <= 5; i++ {
		at := strings.Index(streamed, "step "+strconv.Itoa(i)+"\n")
		if at < 0 || at < last {
			t.Fatalf("step %d missing or out of order in %q", i, streamed)
		}
		last = at
		if !strings.Contains(streamed, "warn "+strconv.Itoa(i)) {
			t.Fatalf("stderr line %d was not streamed: %q", i, streamed)
		}
	}
	if !strings.Contains(res.Output, "step 5") {
		t.Fatalf("the result must still carry the output: %q", res.Output)
	}
}

// TestComposeWithoutStreamEmitsNothing: an older host sends no Stream flag and gets no frames.
func TestComposeWithoutStreamEmitsNothing(t *testing.T) {
	swapCompose(t, `echo hello`)
	res := composeTestAgent(t).executeCompose(context.Background(), composeTestPayload(false), nil)
	if !res.Success || !strings.Contains(res.Output, "hello") {
		t.Fatalf("result = %+v", res)
	}
}

// TestComposeCancelKillsTheProcessGroup: compose_cancel ends the run's context, and SIGTERM goes
// to compose's whole process group, so the plugin the docker CLI started does not live on.
func TestComposeCancelKillsTheProcessGroup(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	swapCompose(t, `sleep 300 & echo $! > "$1"; wait`, pidFile)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan *ComposePayload, 1)
	go func() { done <- composeTestAgent(t).executeCompose(ctx, composeTestPayload(false), nil) }()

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
	cancel()
	select {
	case res := <-done:
		if res.Success || !strings.Contains(res.Error, "cancelled") {
			t.Fatalf("result = %+v", res)
		}
	case <-time.After(composeCancelGrace):
		t.Fatal("a compose that obeys SIGTERM must end before the grace")
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		stat, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
		if errors.Is(err, os.ErrNotExist) {
			return
		}
		if fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:])); len(fields) > 0 && fields[0] == "Z" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("compose's child %d outlived the cancel", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
