// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func maintenanceServer(t *testing.T) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"PUT /api/maintenance/k3x9": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"environmentName": "prod", "reason": "kernel", "drain": true})
		},
		"DELETE /api/maintenance/k3x9": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"message": "ended"}) },
		"GET /api/maintenance/k3x9":    func(w http.ResponseWriter, _ string) { ok(w, nil) },
		"GET /api/maintenance/k3x9/drain-plan": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"subjects": []map[string]any{{"subjectType": "vm", "items": []any{}}}})
		},
	})
}

func TestParseUntil(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	if got, err := parseUntil("90m", now); err != nil || got != "2026-12-02T11:30:00Z" {
		t.Fatalf("duration: %q %v", got, err)
	}
	if got, err := parseUntil("2026-12-03T02:00:00Z", now); err != nil || got != "2026-12-03T02:00:00Z" {
		t.Fatalf("rfc3339: %q %v", got, err)
	}
	for _, bad := range []string{"yesterday", "-5m", "2026-12-01T00:00:00Z"} {
		if _, err := parseUntil(bad, now); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}

func TestMaintenanceOnSendsTheFlagsAndOffClearsIt(t *testing.T) {
	f := maintenanceServer(t)
	code, _, stderr := run(t, f, goodKey, "env", "maintenance", "on", "k3x9", "--reason", "kernel", "--until", "2h", "--drain", "--yes")
	if code != ExitOK {
		t.Fatalf("on: exit %d: %s", code, stderr)
	}
	body := f.bodies["PUT /api/maintenance/k3x9"]
	for _, want := range []string{`"reason":"kernel"`, `"drain":true`, `"until":"20`} {
		if !strings.Contains(body, want) {
			t.Errorf("request body lacks %s: %s", want, body)
		}
	}
	if code, _, stderr := run(t, f, goodKey, "env", "maintenance", "off", "k3x9"); code != ExitOK {
		t.Fatalf("off: exit %d: %s", code, stderr)
	}
	code, stdout, _ := run(t, f, goodKey, "env", "maintenance", "show", "k3x9")
	if code != ExitOK || !strings.Contains(stdout, "not in maintenance") {
		t.Fatalf("show: exit %d %q", code, stdout)
	}
	if code, _, _ := run(t, f, goodKey, "env", "maintenance", "plan", "k3x9"); code != ExitOK {
		t.Fatalf("plan: exit %d", code)
	}
	if code, _, _ := run(t, f, goodKey, "env", "maintenance", "on", "../x"); code == ExitOK {
		t.Fatal("a path-like environment must be refused")
	}
}
