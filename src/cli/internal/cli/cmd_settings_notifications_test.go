// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func notificationItemsServer(t *testing.T) *fakeServer {
	t.Helper()
	policy := map[string]any{"areas": []any{map[string]any{"key": "containers", "items": []any{
		map[string]any{"key": "containers.started", "action": "started", "enabled": true, "userChangeable": true},
		map[string]any{"key": "containers.deleted", "action": "deleted", "enabled": false, "userChangeable": true},
	}}}}
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/notifications/policy": func(w http.ResponseWriter, _ string) { ok(w, policy) },
		"PUT /api/notifications/policy": func(w http.ResponseWriter, _ string) { ok(w, policy) },
		"GET /api/profile/notification-preferences": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"areas": []any{map[string]any{"key": "containers", "items": []any{map[string]any{"key": "containers.started", "enabled": true, "policyEnabled": true, "changeable": true}}}}})
		},
		"PUT /api/profile/notification-preferences": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"areas": []any{}}) },
	})
}

func TestNotificationPolicyListFlattensTheAreas(t *testing.T) {
	f := notificationItemsServer(t)
	code, stdout, stderr := run(t, f, goodKey, "settings", "notifications", "policy", "list")
	if code != ExitOK || !strings.Contains(stdout, "containers.started") || !strings.Contains(stdout, "containers.deleted") {
		t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
	}
}

func TestNotificationPolicySetSendsTheFlagsGiven(t *testing.T) {
	f := notificationItemsServer(t)
	if code, _, stderr := run(t, f, goodKey, "settings", "notifications", "policy", "set", "containers.started", "--on", "--locked"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/notifications/policy"]), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 1 || body.Items[0]["enabled"] != true || body.Items[0]["userChangeable"] != false {
		t.Fatalf("body = %v", body)
	}
}

func TestNotificationPolicySetKeepsTheCurrentOnStateWhenOnlyLocking(t *testing.T) {
	f := notificationItemsServer(t)
	if code, _, stderr := run(t, f, goodKey, "settings", "notifications", "policy", "set", "containers.started", "--locked"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(f.bodies["PUT /api/notifications/policy"], `"enabled":true`) {
		t.Fatalf("body = %s", f.bodies["PUT /api/notifications/policy"])
	}
}

func TestNotificationSetRefusesBadInputBeforeAnyRequest(t *testing.T) {
	f := notificationItemsServer(t)
	for _, args := range [][]string{
		{"settings", "notifications", "policy", "set", "containers.started"},
		{"settings", "notifications", "policy", "set", "containers.started", "--on", "--off"},
		{"settings", "notifications", "policy", "set", "containers", "--on"},
		{"settings", "notifications", "prefs", "set", "containers.started"},
		{"settings", "notifications", "prefs", "set", "../x.y", "--on"},
	} {
		if code, _, _ := run(t, f, goodKey, args...); code != ExitUsage {
			t.Fatalf("%v: exit %d, want usage", args, code)
		}
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("a refused command reached the server %d times", n)
	}
}

func TestNotificationPrefsSetSendsTheChoice(t *testing.T) {
	f := notificationItemsServer(t)
	if code, _, stderr := run(t, f, goodKey, "settings", "notifications", "prefs", "set", "containers.started", "--off"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if got := f.bodies["PUT /api/profile/notification-preferences"]; !strings.Contains(got, `"enabled":false`) || !strings.Contains(got, "containers.started") {
		t.Fatalf("body = %s", got)
	}
}
