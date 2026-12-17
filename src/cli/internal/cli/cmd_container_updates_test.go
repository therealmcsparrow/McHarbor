// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func containerUpdatesServer(t *testing.T) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/updates/runner": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"enabled": false, "attached": true})
		},
		"PUT /api/updates/runner": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"enabled": true, "attached": true})
		},
		"PUT /api/updates/p1":      func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"id": "p1"}) },
		"POST /api/updates/p1/run": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"started": true}) },
		"POST /api/updates/p1/history/h1/apply": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"id": "h2", "status": "success"})
		},
		"GET /api/updates/p1/history": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"items": []any{map[string]any{
				"id": "h1", "container": "web", "status": "skipped", "newImage": "nginx@sha256:new",
				"detail": map[string]any{"envName": "prod", "reason": "scan_gate"},
			}}, "total": 1, "page": 1, "perPage": 100})
		},
	})
}

func TestContainerUpdatesSetSendsOnlyTheFlagsGiven(t *testing.T) {
	f := containerUpdatesServer(t)
	if code, _, stderr := run(t, f, goodKey, "container", "updates", "set", "p1", "--scan-gate", "no_new_high"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/updates/p1"]), &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 1 || body["scanGate"] != "no_new_high" {
		t.Fatalf("body = %v", body)
	}
}

func TestContainerUpdatesSetSendsTheRollbackSettings(t *testing.T) {
	f := containerUpdatesServer(t)
	if code, _, stderr := run(t, f, goodKey, "container", "updates", "set", "p1",
		"--rollback", "off", "--health-timeout", "300", "--settle", "45"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/updates/p1"]), &body); err != nil {
		t.Fatal(err)
	}
	if len(body) != 3 || body["rollbackOnUnhealthy"] != false || body["healthTimeoutSeconds"] != float64(300) || body["settleSeconds"] != float64(45) {
		t.Fatalf("body = %v", body)
	}
}

func TestContainerUpdatesSetRefusesBadInputBeforeAnyRequest(t *testing.T) {
	f := containerUpdatesServer(t)
	for _, args := range [][]string{
		{"container", "updates", "set", "p1"},
		{"container", "updates", "set", "p1", "--scan-gate", "maybe"},
		{"container", "updates", "set", "p1", "--min-age", "721"},
		{"container", "updates", "set", "p1", "--rollback", "maybe"},
		{"container", "updates", "set", "p1", "--health-timeout", "5"},
		{"container", "updates", "set", "p1", "--settle", "601"},
		{"container", "updates", "set", "p1", "--strategy", "newest"},
		{"container", "updates", "set", "../x", "--min-age", "1"},
	} {
		if code, _, _ := run(t, f, goodKey, args...); code != ExitUsage {
			t.Fatalf("%v: exit %d, want usage", args, code)
		}
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("a refused command reached the server %d times", n)
	}
}

func TestContainerUpdatesRunAndApplyAreDisruptive(t *testing.T) {
	f := containerUpdatesServer(t)
	for _, args := range [][]string{
		{"container", "updates", "run", "p1"},
		{"container", "updates", "apply", "p1", "h1"},
		{"container", "updates", "runner", "on"},
	} {
		if code, _, _ := run(t, f, goodKey, args...); code == ExitOK {
			t.Fatalf("%v ran without --yes", args)
		}
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("an unconfirmed disruptive command reached the server %d times", n)
	}
	for _, args := range [][]string{
		{"container", "updates", "run", "p1", "--yes"},
		{"container", "updates", "apply", "p1", "h1", "--yes"},
		{"container", "updates", "runner", "on", "--yes"},
	} {
		if code, _, stderr := run(t, f, goodKey, args...); code != ExitOK {
			t.Fatalf("%v: exit %d: %s", args, code, stderr)
		}
	}
	if !strings.Contains(f.bodies["PUT /api/updates/runner"], `"enabled":true`) {
		t.Fatalf("runner body = %s", f.bodies["PUT /api/updates/runner"])
	}
}

func TestContainerUpdatesHistoryShowsTheReason(t *testing.T) {
	f := containerUpdatesServer(t)
	code, stdout, stderr := run(t, f, goodKey, "container", "updates", "history", "p1")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"prod", "web", "skipped", "scan_gate"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
}

func webhookServer(t *testing.T) *fakeServer {
	t.Helper()
	secret := map[string]any{"id": "w1", "name": "registry", "kind": "github", "path": "/api/webhooks/updates/w1", "secret": "uwh_once"}
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/updates/webhooks": func(w http.ResponseWriter, _ string) {
			ok(w, []any{map[string]any{"id": "w1", "name": "registry", "kind": "github", "path": "/api/webhooks/updates/w1"}})
		},
		"POST /api/updates/webhooks":           func(w http.ResponseWriter, _ string) { ok(w, secret) },
		"POST /api/updates/webhooks/w1/rotate": func(w http.ResponseWriter, _ string) { ok(w, secret) },
		"PUT /api/updates/webhooks/w1/scope": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"id": "w1", "name": "registry", "policyIds": []string{"p1"}, "environmentIds": []string{"e1"}})
		},
		"DELETE /api/updates/webhooks/w1": func(w http.ResponseWriter, _ string) { w.WriteHeader(http.StatusNoContent) },
	})
}

func TestUpdateWebhookCreatePrintsTheSecretAndRefusesABadKind(t *testing.T) {
	f := webhookServer(t)
	code, stdout, stderr := run(t, f, goodKey, "container", "updates", "webhook", "create", "registry", "--kind", "github")
	if code != ExitOK || !strings.Contains(stdout, "uwh_once") {
		t.Fatalf("exit %d, the secret must be printed once: %q %s", code, stdout, stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["POST /api/updates/webhooks"]), &body); err != nil || body["kind"] != "github" || body["name"] != "registry" {
		t.Fatalf("body = %v %v", body, err)
	}
	before := len(f.seen())
	if code, _, _ := run(t, f, goodKey, "container", "updates", "webhook", "create", "x", "--kind", "quay"); code != ExitUsage {
		t.Fatalf("a bad kind exit %d, want usage", code)
	}
	if len(f.seen()) != before {
		t.Fatal("a refused kind reached the server")
	}
}

func TestUpdateWebhookRotateAndDeleteAskFirst(t *testing.T) {
	f := webhookServer(t)
	for _, args := range [][]string{
		{"container", "updates", "webhook", "rotate", "w1"},
		{"container", "updates", "webhook", "delete", "w1"},
	} {
		if code, _, _ := run(t, f, goodKey, args...); code == ExitOK {
			t.Fatalf("%v ran without --yes", args)
		}
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("an unconfirmed command reached the server %d times", n)
	}
	if code, stdout, _ := run(t, f, goodKey, "container", "updates", "webhook", "rotate", "w1", "--yes"); code != ExitOK || !strings.Contains(stdout, "uwh_once") {
		t.Fatalf("rotate: exit %d %q", code, stdout)
	}
	if code, _, _ := run(t, f, goodKey, "container", "updates", "webhook", "delete", "w1", "--confirm", "w1"); code != ExitOK {
		t.Fatalf("delete exit %d", code)
	}
	if code, stdout, _ := run(t, f, goodKey, "container", "updates", "webhook", "list"); code != ExitOK || !strings.Contains(stdout, "registry") {
		t.Fatalf("list: exit %d %q", code, stdout)
	}
}

func TestUpdateWebhookScopeSendsTheChosenPoliciesAndEnvironments(t *testing.T) {
	f := webhookServer(t)
	code, stdout, stderr := run(t, f, goodKey, "container", "updates", "webhook", "scope", "w1", "--policy", "p1", "--env-scope", "e1")
	if code != ExitOK || !strings.Contains(stdout, "registry") {
		t.Fatalf("exit %d: %q %s", code, stdout, stderr)
	}
	var body map[string][]string
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/updates/webhooks/w1/scope"]), &body); err != nil ||
		len(body["policyIds"]) != 1 || body["policyIds"][0] != "p1" || len(body["environmentIds"]) != 1 || body["environmentIds"][0] != "e1" {
		t.Fatalf("body = %v %v", body, err)
	}
}
