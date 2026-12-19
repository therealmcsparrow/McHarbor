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

type sleepServer struct {
	*fakeServer
	mu    sync.Mutex
	puts  []map[string]any
	wakes int
	envs  []string
}

func newSleepServer(t *testing.T) *sleepServer {
	t.Helper()
	s := &sleepServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case r.URL.Path == "/api/about":
			ok(w, map[string]any{"version": "2026.09.01", "build": "202609250000"})
		case r.URL.Path == "/api/stack-sleep/stacks/shop" && r.Method == http.MethodGet:
			s.mu.Lock()
			s.envs = append(s.envs, r.URL.Query().Get("env"))
			s.mu.Unlock()
			ok(w, map[string]any{"stackName": "shop", "enabled": true, "state": "asleep", "idleMinutes": 15, "holdSeconds": 60,
				"wakeUrl": "http://mcharbor:8705", "hosts": []string{"shop.example.com"}, "lastError": ""})
		case r.URL.Path == "/api/stack-sleep/stacks/shop" && r.Method == http.MethodPut:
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
		case r.URL.Path == "/api/stack-sleep/stacks/shop/wake" && r.Method == http.MethodPost:
			s.mu.Lock()
			s.wakes++
			s.envs = append(s.envs, r.URL.Query().Get("env"))
			s.mu.Unlock()
			ok(w, nil)
		default:
			fail(w, http.StatusNotFound, "err.not_found", "no route "+r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	s.fakeServer = &fakeServer{Server: srv}
	return s
}

func TestStackSleepGetShowsThePolicyAndState(t *testing.T) {
	s := newSleepServer(t)
	code, stdout, stderr := run(t, s.fakeServer, goodKey, "stack", "sleep", "get", "shop")
	if code != ExitOK || !strings.Contains(stdout, "asleep") || !strings.Contains(stdout, "http://mcharbor:8705") || !strings.Contains(stdout, "shop.example.com") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestStackSleepSetChangesOnlyThePassedFlags(t *testing.T) {
	s := newSleepServer(t)
	code, _, stderr := run(t, s.fakeServer, goodKey, "--env", "env7", "stack", "sleep", "set", "shop", "--idle", "30m", "--hold", "20s")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.puts) != 1 {
		t.Fatalf("puts = %v", s.puts)
	}
	p := s.puts[0]
	if p["idleMinutes"] != float64(30) || p["holdSeconds"] != float64(20) || p["enabled"] != true || p["wakeUrl"] != "http://mcharbor:8705" {
		t.Fatalf("body = %v: unchanged fields must be kept and the passed flags applied", p)
	}
	for _, e := range s.envs {
		if e != "env7" {
			t.Fatalf("a call lost --env: %v", s.envs)
		}
	}
}

func TestStackSleepSetOffKeepsTheRest(t *testing.T) {
	s := newSleepServer(t)
	if code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "sleep", "set", "shop", "--off"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.puts[0]["enabled"] != false || s.puts[0]["idleMinutes"] != float64(15) {
		t.Fatalf("body = %v", s.puts[0])
	}
}

func TestStackSleepSetRefusesBadInputBeforeAnyRequest(t *testing.T) {
	s := newSleepServer(t)
	for name, args := range map[string][]string{
		"idle too short":   {"--idle", "30s"},
		"idle not minutes": {"--idle", "90s"},
		"idle too long":    {"--idle", "200h"},
		"hold too short":   {"--hold", "1s"},
		"hold too long":    {"--hold", "10m"},
		"wake not http":    {"--wake-url", "mcharbor:8705"},
		"on and off":       {"--on", "--off"},
		"nothing to apply": {},
	} {
		code, _, _ := run(t, s.fakeServer, goodKey, append([]string{"stack", "sleep", "set", "shop"}, args...)...)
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

func TestStackSleepWakePostsOnce(t *testing.T) {
	s := newSleepServer(t)
	if code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "sleep", "wake", "shop"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wakes != 1 {
		t.Fatalf("wakes = %d", s.wakes)
	}
}
