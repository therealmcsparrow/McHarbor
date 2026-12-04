// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const remoteSHA = "2222222222222222222222222222222222222222"

// writebackServer answers the GitOps stack routes: a push without onTopOf is a
// conflict, one with it succeeds.
type writebackServer struct {
	*fakeServer
	mu     sync.Mutex
	pushes []map[string]string
	puts   []map[string]string
	merges int
}

func newWritebackServer(t *testing.T) *writebackServer {
	t.Helper()
	s := &writebackServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case r.URL.Path == "/api/about":
			ok(w, map[string]any{"version": "2026.09.01", "build": "202609250000"})
		case r.URL.Path == "/api/gitops/stacks/web/source" && r.Method == http.MethodGet:
			ok(w, map[string]string{"stackName": "web", "repoId": "r1", "branch": "main", "writeback": "branch"})
		case r.URL.Path == "/api/gitops/stacks/web/source" && r.Method == http.MethodPut:
			var body map[string]string
			if err := json.Unmarshal(valueOr(io.ReadAll(r.Body)), &body); err != nil {
				fail(w, http.StatusBadRequest, "err.invalid_body", "bad body")
				return
			}
			s.mu.Lock()
			s.puts = append(s.puts, body)
			s.mu.Unlock()
			ok(w, body)
		case r.URL.Path == "/api/gitops/stacks/web/writeback" && r.Method == http.MethodPost:
			var body map[string]string
			if err := json.Unmarshal(valueOr(io.ReadAll(r.Body)), &body); err != nil {
				fail(w, http.StatusBadRequest, "err.invalid_body", "bad body")
				return
			}
			s.mu.Lock()
			s.pushes = append(s.pushes, body)
			s.mu.Unlock()
			if body["onTopOf"] == "" {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusConflict)
				if err := json.NewEncoder(w).Encode(map[string]any{
					"success": false, "code": "err.gitops.writeback.conflict", "error": "The branch moved on the remote",
					"data": map[string]string{"branch": "main", "path": "compose.yml", "remoteCommit": remoteSHA,
						"diff": "-image: nginx:3\n+image: nginx:2\n"},
				}); err != nil {
					t.Error(err)
				}
				return
			}
			ok(w, map[string]any{"mode": "branch", "branch": "main", "commit": "3333", "withheld": []string{}})
		case r.URL.Path == "/api/gitops/stacks/web/pull-request/merge" && r.Method == http.MethodPost:
			s.mu.Lock()
			s.merges++
			s.mu.Unlock()
			ok(w, map[string]string{"provider": "github", "number": "7"})
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	s.fakeServer = &fakeServer{Server: srv}
	return s
}

func TestStackPushConflictExitsSixWithTheDiffAndNeverRetries(t *testing.T) {
	s := newWritebackServer(t)
	code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "push", "web", "-m", "Bump nginx")
	if code != ExitConflict {
		t.Fatalf("exit %d, want %d; stderr %s", code, ExitConflict, stderr)
	}
	if !strings.Contains(stderr, "-image: nginx:3") || !strings.Contains(stderr, "--on-top-of "+remoteSHA) {
		t.Fatalf("stderr lacks the diff or the hint: %s", stderr)
	}
	s.mu.Lock()
	if len(s.pushes) != 1 || s.pushes[0]["message"] != "Bump nginx" {
		t.Fatalf("pushes = %v, want exactly one", s.pushes)
	}
	s.mu.Unlock()

	if code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "push", "web", "--on-top-of", remoteSHA); code != ExitOK {
		t.Fatalf("on top: exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pushes) != 2 || s.pushes[1]["onTopOf"] != remoteSHA {
		t.Fatalf("pushes = %v", s.pushes)
	}
}

func TestStackWritebackSetRefusesBadInputWithoutARequest(t *testing.T) {
	s := newWritebackServer(t)
	for _, args := range [][]string{
		{"stack", "writeback", "set", "web", "--mode", "branch"},
		{"stack", "writeback", "set", "web", "--repo", "r1", "--mode", "force"},
		{"stack", "push", "web", "--on-top-of", "+main"},
	} {
		if code, _, _ := run(t, s.fakeServer, goodKey, args...); code != ExitUsage {
			t.Fatalf("%v: exit %d, want usage", args, code)
		}
	}
	if code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "writeback", "set", "web", "--repo", "r1", "--mode", "pull_request"); code != ExitOK {
		t.Fatalf("set: exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.puts) != 1 || s.puts[0]["writeback"] != "pull_request" || s.puts[0]["repoId"] != "r1" || s.puts[0]["branch"] != "main" {
		t.Fatalf("puts = %v", s.puts)
	}
	if len(s.pushes) != 0 {
		t.Fatalf("a refused push reached the server: %v", s.pushes)
	}
}

func TestStackWritebackShow(t *testing.T) {
	s := newWritebackServer(t)
	code, stdout, stderr := run(t, s.fakeServer, goodKey, "stack", "writeback", "show", "web")
	if code != ExitOK || !strings.Contains(stdout, "branch") {
		t.Fatalf("exit %d, out %q, stderr %q", code, stdout, stderr)
	}
}

func TestStackPRMergeNeedsConfirmationThenSendsOneRequest(t *testing.T) {
	s := newWritebackServer(t)
	if code, _, _ := run(t, s.fakeServer, goodKey, "stack", "pr", "merge", "web"); code != ExitUsage {
		t.Fatalf("merge without --yes: exit %d, want usage", code)
	}
	s.mu.Lock()
	if s.merges != 0 {
		t.Fatalf("an unconfirmed merge reached the server %d times", s.merges)
	}
	s.mu.Unlock()
	if code, _, stderr := run(t, s.fakeServer, goodKey, "--yes", "stack", "pr", "merge", "web"); code != ExitOK {
		t.Fatalf("merge --yes: exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.merges != 1 {
		t.Fatalf("merges = %d, want 1", s.merges)
	}
}
