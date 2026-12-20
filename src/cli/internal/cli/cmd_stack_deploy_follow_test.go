// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// followServer is a stack without a hook: POST /up is answered only once compose finished, while
// the history shows the deploy running and its output arrives in three chunks.
type followServer struct {
	*fakeServer
	mu        sync.Mutex
	started   bool
	finished  bool
	status    string
	offsets   []string
	cancelled []string
}

var followChunks = map[string]map[string]any{
	"0":  {"offset": 0, "next": 25, "data": "[mcharbor] docker compose\n", "done": false},
	"25": {"offset": 25, "next": 37, "data": "Pulling web\n", "done": false},
	"37": {"offset": 37, "next": 51, "data": "Started web-1\n", "done": true},
}

func newFollowServer(t *testing.T, status string) *followServer {
	t.Helper()
	s := &followServer{status: status}
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case r.URL.Path == "/api/about":
			ok(w, map[string]any{"version": "2026.12.03", "build": "202612201530"})
		case r.URL.Path == "/api/stacks/web/up" && r.Method == http.MethodPost:
			s.mu.Lock()
			s.started = true
			s.mu.Unlock()
			<-release
			ok(w, map[string]any{"success": true})
		case r.URL.Path == "/api/stacks/web/deploys":
			s.mu.Lock()
			rows := []map[string]any{{"id": "d0", "status": "succeeded"}}
			if s.started {
				st := "deploying"
				if s.finished {
					st = s.status
				}
				rows = append([]map[string]any{{"id": "d1", "status": st, "errorCode": "err.stack.deploy_cancelled", "errorDetail": "cancelled by ada"}}, rows...)
			}
			s.mu.Unlock()
			ok(w, rows)
		case r.URL.Path == "/api/stacks/web/deploys/d1/output":
			off := r.URL.Query().Get("offset")
			s.mu.Lock()
			s.offsets = append(s.offsets, off)
			chunk := followChunks[off]
			if chunk["done"] == true && !s.finished {
				s.finished = true
				close(release)
			}
			s.mu.Unlock()
			ok(w, chunk)
		case strings.HasSuffix(r.URL.Path, "/cancel") && r.Method == http.MethodPost:
			s.mu.Lock()
			s.cancelled = append(s.cancelled, r.URL.Path)
			s.mu.Unlock()
			ok(w, map[string]any{"deployId": "d1", "status": "deploying", "cancelled": true, "cancelledBy": "ada"})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	// Runs before srv.Close, so a test that fails early never leaves the up request open.
	t.Cleanup(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.finished {
			s.finished = true
			close(release)
		}
	})
	s.fakeServer = &fakeServer{Server: srv}
	return s
}

// TestStackUpFollowPrintsComposeOutputInOrder: --follow prints the deploy's output as it arrives,
// resuming each read at the offset the previous one ended, while the deploy request is still open.
func TestStackUpFollowPrintsComposeOutputInOrder(t *testing.T) {
	fastPoll(t)
	s := newFollowServer(t, "succeeded")
	code, out, stderr := run(t, s.fakeServer, goodKey, "stack", "up", "web", "--follow")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	want := "[mcharbor] docker compose\nPulling web\nStarted web-1\n"
	if !strings.Contains(out, want) {
		t.Fatalf("output %q does not carry %q in order", out, want)
	}
	if got := strings.Join(s.offsets, ","); got != "0,25,37" {
		t.Fatalf("offsets read = %s, want 0,25,37", got)
	}
}

// TestStackUpFollowExitsNonZeroWhenTheDeployWasCancelled: a followed deploy someone cancelled
// ends the command with a conflict that says so.
func TestStackUpFollowExitsNonZeroWhenTheDeployWasCancelled(t *testing.T) {
	fastPoll(t)
	s := newFollowServer(t, "cancelled")
	code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "up", "web", "--follow")
	if code != ExitConflict || !strings.Contains(stderr, "cancelled by ada") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

// TestStackCancelDeployCancelsTheNewestRunningDeploy: without an id the running deploy is found in
// the history and cancelled; the command needs --yes without a terminal, as any disruptive one.
func TestStackCancelDeployCancelsTheNewestRunningDeploy(t *testing.T) {
	s := newFollowServer(t, "succeeded")
	s.started = true
	if code, _, _ := run(t, s.fakeServer, goodKey, "stack", "cancel-deploy", "web"); code == ExitOK {
		t.Fatal("a disruptive cancel ran without --yes")
	}
	code, out, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "cancel-deploy", "web")
	if code != ExitOK || !strings.Contains(out, "cancel requested") {
		t.Fatalf("exit %d, out %q, stderr %q", code, out, stderr)
	}
	if len(s.cancelled) != 1 || s.cancelled[0] != "/api/stacks/web/deploys/d1/cancel" {
		t.Fatalf("cancel calls = %v", s.cancelled)
	}
	s.started = false
	if code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "cancel-deploy", "web"); code != ExitConflict || !strings.Contains(stderr, "no deploy of web is running") {
		t.Fatalf("with nothing running: exit %d, stderr %q", code, stderr)
	}
}
