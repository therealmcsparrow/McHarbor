// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func hostRebootServer(t *testing.T) *fakeServer {
	t.Helper()
	state := func(w http.ResponseWriter, _ string) {
		ok(w, map[string]any{"reboot": map[string]any{"id": "r1", "status": "scheduled", "scheduledAt": "2026-12-06T03:00:00Z", "drainedExternally": true}})
	}
	inventory := func(w http.ResponseWriter, _ string) {
		ok(w, map[string]any{"mcharborHost": false, "containersKnown": true, "containers": 4, "containersReturning": 3, "guestsKnown": false, "swarm": "worker", "swarmTasks": 2, "kubernetesKnown": true, "kubernetes": []string{"node k1"}})
	}
	schedule := func(w http.ResponseWriter, _ string) {
		ok(w, map[string]any{"id": "r1", "status": "scheduled", "scheduledAt": "2026-12-06T03:00:00Z"})
	}
	cancel := func(w http.ResponseWriter, _ string) { ok(w, nil) }
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/system/os-reboot":                state,
		"GET /api/system/os-reboot/inventory":      inventory,
		"POST /api/system/os-reboot":               schedule,
		"DELETE /api/system/os-reboot":             cancel,
		"GET /api/system/self/os-reboot":           state,
		"GET /api/system/self/os-reboot/inventory": inventory,
		"POST /api/system/self/os-reboot":          schedule,
		"DELETE /api/system/self/os-reboot":        cancel,
	})
}

func TestHostRebootStatusAndInventoryReadTheEnvironmentRoutes(t *testing.T) {
	f := hostRebootServer(t)
	code, stdout, stderr := run(t, f, goodKey, "host", "reboot", "status", "--env", "e1")
	if code != ExitOK || !strings.Contains(stdout, "scheduled") || !strings.Contains(stdout, "2026-12-06T03:00:00Z") {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	if r := lastRequest(t, f); r.URL.Path != "/api/system/os-reboot" || r.URL.Query().Get("env") != "e1" {
		t.Fatalf("request = %s", r.URL.String())
	}
	code, stdout, _ = run(t, f, goodKey, "host", "reboot", "inventory", "--env", "e1")
	if code != ExitOK || !strings.Contains(stdout, "worker") || !strings.Contains(stdout, "unknown") || !strings.Contains(stdout, "node k1") {
		t.Fatalf("exit %d: %s", code, stdout)
	}
}

func TestHostRebootScheduleSendsConfirmNowAndDrained(t *testing.T) {
	f := hostRebootServer(t)
	if code, _, stderr := run(t, f, goodKey, "host", "reboot", "schedule", "--env", "e1", "--drained", "--yes"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["POST /api/system/os-reboot"]), &body); err != nil {
		t.Fatal(err)
	}
	if body["confirm"] != true || body["now"] != true || body["drainedExternally"] != true {
		t.Fatalf("body = %v", body)
	}
	if _, has := body["scheduledAt"]; has {
		t.Fatalf("an immediate reboot carries no time: %v", body)
	}
}

func TestHostRebootScheduleAtSendsTheTimeInUTC(t *testing.T) {
	f := hostRebootServer(t)
	if code, _, stderr := run(t, f, goodKey, "host", "reboot", "schedule", "--env", "e1", "--at", "2026-12-06T04:00:00+01:00", "--yes"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["POST /api/system/os-reboot"]), &body); err != nil {
		t.Fatal(err)
	}
	if body["now"] != false || body["scheduledAt"] != "2026-12-06T03:00:00Z" || body["drainedExternally"] != false {
		t.Fatalf("body = %v", body)
	}
}

func TestHostRebootScheduleRefusesWithoutConfirmationOrWithABadTime(t *testing.T) {
	f := hostRebootServer(t)
	if code, _, stderr := run(t, f, goodKey, "host", "reboot", "schedule", "--env", "e1"); code == ExitOK || !strings.Contains(stderr, "--yes") {
		t.Fatalf("an unconfirmed reboot must be refused: exit %d, %q", code, stderr)
	}
	if code, _, _ := run(t, f, goodKey, "host", "reboot", "schedule", "--env", "e1", "--at", "tomorrow", "--yes"); code != ExitUsage {
		t.Fatalf("a bad --at must be a usage error, got %d", code)
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("a refused reboot reached the server (%d requests)", n)
	}
}

func TestHostRebootSelfUsesTheSelfRoutesAndConflictsWithEnv(t *testing.T) {
	f := hostRebootServer(t)
	for _, args := range [][]string{
		{"host", "reboot", "status", "--self"},
		{"host", "reboot", "schedule", "--self", "--yes"},
		{"host", "reboot", "cancel", "--self"},
	} {
		if code, _, stderr := run(t, f, goodKey, args...); code != ExitOK {
			t.Fatalf("%v: exit %d: %s", args, code, stderr)
		}
		if r := lastRequest(t, f); r.URL.Path != "/api/system/self/os-reboot" || r.URL.RawQuery != "" {
			t.Fatalf("%v sent %s", args, r.URL.String())
		}
	}
	before := len(f.seen())
	if code, _, _ := run(t, f, goodKey, "host", "reboot", "cancel", "--self", "--env", "e1"); code != ExitUsage {
		t.Fatalf("--self with --env must be a usage error, got %d", code)
	}
	if code, _, _ := run(t, f, goodKey, "host", "reboot", "status"); code == ExitOK {
		t.Fatal("a reboot command with no host must be refused")
	}
	if len(f.seen()) != before {
		t.Fatal("a refused command reached the server")
	}
}

func TestHostRebootCancelDeletesTheEnvironmentRow(t *testing.T) {
	f := hostRebootServer(t)
	if code, _, stderr := run(t, f, goodKey, "host", "reboot", "cancel", "--env", "e1"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if r := lastRequest(t, f); r.Method != http.MethodDelete || r.URL.Path != "/api/system/os-reboot" || r.URL.Query().Get("env") != "e1" {
		t.Fatalf("request = %s %s", r.Method, r.URL.String())
	}
}

func TestHostRebootHelpCarriesTheKnownLimits(t *testing.T) {
	f := hostRebootServer(t)
	_, stdout, _ := run(t, f, goodKey, "host", "reboot", "--help")
	for _, want := range []string{"Kubernetes is detection only", "Swarm worker", "autostart"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}
