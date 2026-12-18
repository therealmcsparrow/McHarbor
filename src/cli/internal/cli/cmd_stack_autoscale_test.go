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

type autoscaleServer struct {
	*fakeServer
	mu   sync.Mutex
	puts []map[string]any
	envs []string
}

func newAutoscaleServer(t *testing.T) *autoscaleServer {
	t.Helper()
	s := &autoscaleServer{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/health":
			ok(w, map[string]string{"status": "ok"})
		case r.URL.Path == "/api/about":
			ok(w, map[string]any{"version": "2026.09.01", "build": "202609250000"})
		case r.URL.Path == "/api/autoscaler/stacks/shop" && r.Method == http.MethodGet:
			s.mu.Lock()
			s.envs = append(s.envs, r.URL.Query().Get("env"))
			s.mu.Unlock()
			ok(w, map[string]any{"stack": "shop", "environmentId": "env7", "services": []any{
				map[string]any{"name": "web", "refusal": "", "lastDecision": "hold: within the targets", "policy": map[string]any{
					"enabled": true, "minReplicas": 2, "maxReplicas": 8, "cpuTarget": 70, "memoryTarget": 0, "rpsTarget": 0,
					"scaleUpCooldownSeconds": 60, "scaleDownCooldownSeconds": 300}},
				map[string]any{"name": "api", "refusal": "container_name", "policy": map[string]any{
					"enabled": false, "minReplicas": 1, "maxReplicas": 1, "cpuTarget": 0, "memoryTarget": 0, "rpsTarget": 0,
					"scaleUpCooldownSeconds": 60, "scaleDownCooldownSeconds": 300}},
			}})
		case r.URL.Path == "/api/autoscaler/stacks/shop/services/web" && r.Method == http.MethodPut:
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

func TestStackAutoscaleGetListsServicesWithPolicyAndRefusal(t *testing.T) {
	s := newAutoscaleServer(t)
	code, stdout, stderr := run(t, s.fakeServer, goodKey, "stack", "autoscale", "get", "shop")
	if code != ExitOK || !strings.Contains(stdout, "web") || !strings.Contains(stdout, "container_name") || !strings.Contains(stdout, "within the targets") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestStackAutoscaleSetChangesOnlyThePassedFlags(t *testing.T) {
	s := newAutoscaleServer(t)
	code, _, stderr := run(t, s.fakeServer, goodKey, "--env", "env7", "stack", "autoscale", "set", "shop", "web", "--max", "12", "--rps", "150", "--down-cooldown", "10m")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.puts) != 1 {
		t.Fatalf("puts = %v", s.puts)
	}
	p := s.puts[0]
	if p["maxReplicas"] != float64(12) || p["rpsTarget"] != float64(150) || p["scaleDownCooldownSeconds"] != float64(600) ||
		p["minReplicas"] != float64(2) || p["cpuTarget"] != float64(70) || p["enabled"] != true || p["scaleUpCooldownSeconds"] != float64(60) {
		t.Fatalf("body = %v: unchanged fields must be kept and the passed flags applied", p)
	}
	for _, e := range s.envs {
		if e != "env7" {
			t.Fatalf("a call lost --env: %v", s.envs)
		}
	}
}

func TestStackAutoscaleSetOffDisablesWithoutTouchingTheRest(t *testing.T) {
	s := newAutoscaleServer(t)
	if code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "autoscale", "set", "shop", "web", "--off"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.puts[0]["enabled"] != false || s.puts[0]["maxReplicas"] != float64(8) {
		t.Fatalf("body = %v", s.puts[0])
	}
}

func TestStackAutoscaleSetRefusesBadInputBeforeAnyRequest(t *testing.T) {
	s := newAutoscaleServer(t)
	for name, args := range map[string][]string{
		"min above max":    {"--min", "5", "--max", "3"},
		"min zero":         {"--min", "0"},
		"memory over 100":  {"--memory", "150"},
		"negative cpu":     {"--cpu", "-1"},
		"cooldown tiny":    {"--up-cooldown", "1s"},
		"cooldown huge":    {"--down-cooldown", "48h"},
		"on and off":       {"--on", "--off"},
		"nothing to apply": {},
	} {
		code, _, _ := run(t, s.fakeServer, goodKey, append([]string{"stack", "autoscale", "set", "shop", "web"}, args...)...)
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

func TestStackAutoscaleSetNamesAnUnknownService(t *testing.T) {
	s := newAutoscaleServer(t)
	code, _, stderr := run(t, s.fakeServer, goodKey, "stack", "autoscale", "set", "shop", "ghost", "--on", "--cpu", "70")
	if code != ExitUsage || !strings.Contains(stderr, "ghost") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.puts) != 0 {
		t.Fatalf("an unknown service was written: %v", s.puts)
	}
}
