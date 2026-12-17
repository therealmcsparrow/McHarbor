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

type stackHooksServer struct {
	*fakeServer
	mu   sync.Mutex
	puts []map[string]any
	envs []string
}

func newStackHooksServer(t *testing.T) *stackHooksServer {
	t.Helper()
	s := &stackHooksServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case r.URL.Path == "/api/about":
			ok(w, map[string]any{"version": "2026.09.01", "build": "202609250000"})
		case r.URL.Path == "/api/stacks/web/hooks" && r.Method == http.MethodGet:
			s.mu.Lock()
			s.envs = append(s.envs, r.URL.Query().Get("env"))
			s.mu.Unlock()
			ok(w, map[string]any{
				"beforeWorkflowId": "wf1", "beforeWorkflowName": "Back up", "beforeTimeoutSeconds": 300, "beforeOnFailure": "refuse",
				"afterWorkflowId": "", "afterWhen": "success", "available": true,
			})
		case r.URL.Path == "/api/stacks/web/hooks" && r.Method == http.MethodPut:
			var body map[string]any
			if err := json.Unmarshal(valueOr(io.ReadAll(r.Body)), &body); err != nil {
				fail(w, http.StatusBadRequest, "err.invalid_body", "bad body")
				return
			}
			s.mu.Lock()
			s.puts = append(s.puts, body)
			s.envs = append(s.envs, r.URL.Query().Get("env"))
			s.mu.Unlock()
			ok(w, body)
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	s.fakeServer = &fakeServer{Server: srv}
	return s
}

func TestStackHooksGetShowsTheHooks(t *testing.T) {
	s := newStackHooksServer(t)
	code, stdout, stderr := run(t, s.fakeServer, goodKey, "stack", "hooks", "get", "web")
	if code != ExitOK || !strings.Contains(stdout, "Back up") || !strings.Contains(stdout, "refuse") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestStackHooksSetChangesOnlyThePassedFlags(t *testing.T) {
	s := newStackHooksServer(t)
	code, _, stderr := run(t, s.fakeServer, goodKey, "--env", "env7", "stack", "hooks", "set", "web", "--after", "wf2", "--after-when", "failure", "--before-timeout", "10m")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.puts) != 1 {
		t.Fatalf("puts = %v", s.puts)
	}
	put := s.puts[0]
	if put["beforeWorkflowId"] != "wf1" || put["afterWorkflowId"] != "wf2" || put["afterWhen"] != "failure" ||
		put["beforeTimeoutSeconds"] != float64(600) || put["beforeOnFailure"] != "refuse" {
		t.Fatalf("body = %v: the unchanged before-hook must be kept and the passed flags applied", put)
	}
	for _, e := range s.envs {
		if e != "env7" {
			t.Fatalf("a call lost --env: %v", s.envs)
		}
	}
}

func TestStackHooksSetClearsAHook(t *testing.T) {
	s := newStackHooksServer(t)
	if code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "hooks", "set", "web", "--clear-before"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.puts[0]["beforeWorkflowId"] != "" {
		t.Fatalf("body = %v", s.puts[0])
	}
}

func TestStackHooksSetRefusesBadInputBeforeAnyRequest(t *testing.T) {
	s := newStackHooksServer(t)
	for name, args := range map[string][]string{
		"bad mode":        {"--on-failure", "ignore"},
		"bad when":        {"--after-when", "sometimes"},
		"timeout too big": {"--before-timeout", "2h"},
		"timeout zero":    {"--before-timeout", "0s"},
		"nothing":         {},
		"clear and set":   {"--clear-before", "--before", "wf9"},
	} {
		code, _, _ := run(t, s.fakeServer, goodKey, append([]string{"stack", "hooks", "set", "web"}, args...)...)
		if code != ExitUsage {
			t.Errorf("%s: exit %d, want a usage error", name, code)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.puts) != 0 || len(s.envs) != 0 {
		t.Fatalf("a refused command reached the server: puts=%v envs=%v", s.puts, s.envs)
	}
}
