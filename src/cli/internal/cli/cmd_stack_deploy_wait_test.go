// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// deployServer answers POST /stacks/{name}/up the way a stack with a before-deploy hook does: 202
// and a deploy id, then a history that shows the hook running for a few polls before the outcome.
type deployServer struct {
	*fakeServer
	mu       sync.Mutex
	polls    int
	ending   string
	detail   string
	async    bool
	upCalled int
}

func newDeployServer(t *testing.T, async bool, ending, detail string) *deployServer {
	t.Helper()
	s := &deployServer{ending: ending, detail: detail, async: async}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case r.URL.Path == "/api/about":
			ok(w, map[string]any{"version": "2026.09.01", "build": "202609250000"})
		case r.URL.Path == "/api/stacks/web/up" && r.Method == http.MethodPost:
			s.mu.Lock()
			s.upCalled++
			s.mu.Unlock()
			if s.async {
				w.WriteHeader(http.StatusAccepted)
				if _, err := w.Write([]byte(`{"success":true,"data":{"async":true,"deployId":"d1"}}`)); err != nil {
					t.Errorf("writing the 202: %v", err)
				}
				return
			}
			ok(w, map[string]any{"success": true})
		case r.URL.Path == "/api/stacks/web/deploys":
			s.mu.Lock()
			s.polls++
			status := "before_hook"
			if s.polls >= 3 {
				status = s.ending
			}
			s.mu.Unlock()
			ok(w, []map[string]any{{
				"id": "d1", "status": status, "errorCode": "err.stack.deploy_refused_by_hook", "errorDetail": s.detail,
				"beforeWorkflowName": "Back up", "beforeRunId": "run-5",
			}})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	s.fakeServer = &fakeServer{Server: srv}
	return s
}

func fastPoll(t *testing.T) {
	t.Helper()
	restore := pollInterval
	pollInterval = 5 * time.Millisecond
	t.Cleanup(func() { pollInterval = restore })
}

func TestStackUpFollowsABackgroundDeployUntilItSucceeds(t *testing.T) {
	fastPoll(t)
	s := newDeployServer(t, true, "succeeded", "")
	if code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "up", "web"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if s.polls < 3 {
		t.Fatalf("the command returned after %d polls, before the deploy ended", s.polls)
	}
}

func TestStackUpExitsWithTheReasonWhenAHookRefusesTheDeploy(t *testing.T) {
	fastPoll(t)
	s := newDeployServer(t, true, "refused", "the before-deploy hook workflow failed")
	code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "up", "web")
	if code != ExitConflict || !strings.Contains(stderr, "Back up") || !strings.Contains(stderr, "run-5") {
		t.Fatalf("exit %d, stderr %q: want a conflict naming the workflow and the run", code, stderr)
	}
}

func TestStackUpExitsNonZeroWhenTheBackgroundDeployFails(t *testing.T) {
	fastPoll(t)
	s := newDeployServer(t, true, "failed", "pull access denied")
	if code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "up", "web"); code != ExitRemote || !strings.Contains(stderr, "pull access denied") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
}

func TestStackUpNoWaitReturnsAtOnceWithTheDeployId(t *testing.T) {
	fastPoll(t)
	s := newDeployServer(t, true, "succeeded", "")
	code, out, stderr := run(t, s.fakeServer, goodKey, "stack", "up", "web", "--no-wait")
	if code != ExitOK || !strings.Contains(out, "d1") {
		t.Fatalf("exit %d, out %q, stderr %q", code, out, stderr)
	}
	if s.polls != 0 {
		t.Fatalf("--no-wait polled the history %d times", s.polls)
	}
}

// TestStackRmIsTheRemoveCommand: the upgrade note for moving a stack between environments tells
// people to run `mcharbor stack rm`, so it must be the remove command.
func TestStackRmIsTheRemoveCommand(t *testing.T) {
	s := newDeployServer(t, false, "succeeded", "")
	code, out, stderr := run(t, s.fakeServer, goodKey, "stack", "rm", "--help")
	if code != ExitOK || !strings.Contains(out, "Delete a stack from McHarbor") {
		t.Fatalf("exit %d, out %q, stderr %q", code, out, stderr)
	}
}

func TestStackUpWithoutAHookIsNotFollowed(t *testing.T) {
	fastPoll(t)
	s := newDeployServer(t, false, "succeeded", "")
	if code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "up", "web"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if s.polls != 0 {
		t.Fatalf("a deploy answered in the request must not be polled, polls = %d", s.polls)
	}
}
