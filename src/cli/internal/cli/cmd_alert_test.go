// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func TestAlertAckSendsTheEnvironmentAndSubject(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/alerts/7f3k/acknowledge": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"message": "acknowledged"}) },
	})
	code, _, stderr := run(t, f, goodKey, "alert", "ack", "7f3k", "--env", "k3x9", "--subject", "web-1")
	if code != ExitOK {
		t.Fatalf("ack: exit %d: %s", code, stderr)
	}
	body := f.bodies["POST /api/alerts/7f3k/acknowledge"]
	for _, want := range []string{`"environmentId":"k3x9"`, `"subjectId":"web-1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("request body lacks %s: %s", want, body)
		}
	}
}

func TestAlertAckRefusesMissingSubjectAndPathLikeIDs(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/alerts/7f3k/acknowledge": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"message": "acknowledged"}) },
	})
	code, _, stderr := run(t, f, goodKey, "alert", "ack", "7f3k", "--env", "k3x9")
	if code == ExitOK || !strings.Contains(stderr, "--subject") {
		t.Fatalf("an ack without --subject must be refused before any request: exit %d %q", code, stderr)
	}
	if _, sent := f.bodies["POST /api/alerts/7f3k/acknowledge"]; sent {
		t.Fatal("an ack without --subject reached the server")
	}
	if code, _, _ := run(t, f, goodKey, "alert", "ack", "../x", "--env", "k3x9", "--subject", "s"); code == ExitOK {
		t.Fatal("a path-like alert id must be refused")
	}
}

func TestMaintenanceHistoryListsPeriods(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/maintenance/history": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"items": []map[string]any{{
				"environmentName": "prod", "reason": "kernel", "source": "window", "startedBy": "ops", "endedBy": "system",
				"startedAt": "2026-12-02T10:00:00Z", "endedAt": "2026-12-02T11:00:00Z", "drained": true, "moved": 3, "failed": 1,
			}}, "total": 1})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "env", "maintenance", "history", "--from", "2026-12-01T00:00:00Z")
	if code != ExitOK {
		t.Fatalf("history: exit %d: %s", code, stderr)
	}
	for _, want := range []string{"prod", "kernel", "window"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("history output lacks %q: %s", want, stdout)
		}
	}
	if code, _, _ := run(t, f, goodKey, "env", "maintenance", "history", "--from", "yesterday"); code == ExitOK {
		t.Fatal("a non-RFC 3339 --from must be refused")
	}
}

func alertRule(enabled bool) map[string]any {
	return map[string]any{
		"id": "r1", "name": "Host disk", "severity": "critical", "sourceType": "host", "conditionKey": "disk_used",
		"condition": map[string]any{"operator": ">", "threshold": 90, "unit": "%", "forSeconds": 300},
		"enabled":   enabled, "environmentIds": []string{"k3x9"},
	}
}

func alertRulesServer(t *testing.T, enabled bool) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/alerts": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"items": []any{alertRule(enabled)}, "total": 1})
		},
		"PUT /api/alerts/r1":       func(w http.ResponseWriter, _ string) { ok(w, alertRule(enabled)) },
		"DELETE /api/alerts/r1":    func(w http.ResponseWriter, _ string) { w.WriteHeader(http.StatusNoContent) },
		"POST /api/alerts/r1/test": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"deliveries": []any{}}) },
		"GET /api/alerts/events": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"items": []map[string]any{
				{"alertName": "Host disk", "state": "firing", "severity": "critical", "createdAt": "2026-12-02T10:00:00Z"},
				{"alertName": "Old one", "state": "resolved", "severity": "info", "createdAt": "2026-11-01T10:00:00Z"},
			}, "total": 2})
		},
	})
}

func TestAlertListRendersRules(t *testing.T) {
	f := alertRulesServer(t, true)
	code, stdout, stderr := run(t, f, goodKey, "alert", "list")
	if code != ExitOK {
		t.Fatalf("list: exit %d: %s", code, stderr)
	}
	for _, want := range []string{"Host disk", "disk_used", "90", "yes", "k3x9"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("list output lacks %q: %s", want, stdout)
		}
	}
	if code, out, _ := run(t, f, goodKey, "alert", "get", "r1"); code != ExitOK || !strings.Contains(out, "Host disk") {
		t.Fatalf("get: exit %d %q", code, out)
	}
	if code, _, _ := run(t, f, goodKey, "alert", "get", "nope"); code == ExitOK {
		t.Fatal("get of an unknown id must fail")
	}
}

func TestAlertSetThresholdKeepsTheRestOfTheCondition(t *testing.T) {
	f := alertRulesServer(t, true)
	code, _, stderr := run(t, f, goodKey, "alert", "set-threshold", "r1", "85")
	if code != ExitOK {
		t.Fatalf("set-threshold: exit %d: %s", code, stderr)
	}
	body, sent := f.bodies["PUT /api/alerts/r1"]
	if !sent {
		t.Fatal("no PUT was sent")
	}
	for _, want := range []string{`"threshold":85`, `"operator":`, `"unit":"%"`, `"forSeconds":300`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s: %s", want, body)
		}
	}
	if code, _, _ := run(t, f, goodKey, "alert", "set-threshold", "r1", "high"); code == ExitOK {
		t.Fatal("a non-numeric threshold must be refused")
	}
}

func TestAlertEnableDisableFlipTheField(t *testing.T) {
	f := alertRulesServer(t, false)
	for verb, want := range map[string]string{"enable": `"enabled":true`, "disable": `"enabled":false`} {
		if code, _, stderr := run(t, f, goodKey, "alert", verb, "r1"); code != ExitOK {
			t.Fatalf("%s: exit %d: %s", verb, code, stderr)
		}
		if body := f.bodies["PUT /api/alerts/r1"]; !strings.Contains(body, want) {
			t.Errorf("%s sent %s, want %s", verb, body, want)
		}
	}
}

func TestAlertDeleteNeedsConfirmation(t *testing.T) {
	f := alertRulesServer(t, true)
	if code, _, _ := run(t, f, goodKey, "alert", "delete", "r1"); code == ExitOK {
		t.Fatal("delete without confirmation must be refused")
	}
	if code, _, _ := run(t, f, goodKey, "--yes", "alert", "delete", "r1"); code == ExitOK {
		t.Fatal("--yes alone must not delete an irreversible target")
	}
	if _, sent := f.bodies["DELETE /api/alerts/r1"]; sent {
		t.Fatal("an unconfirmed delete reached the server")
	}
	if code, _, stderr := run(t, f, goodKey, "alert", "delete", "r1", "--confirm", "r1"); code != ExitOK {
		t.Fatalf("confirmed delete: exit %d: %s", code, stderr)
	}
	if _, sent := f.bodies["DELETE /api/alerts/r1"]; !sent {
		t.Fatal("the confirmed delete was not sent")
	}
}

func TestAlertInvalidIDSendsNoRequest(t *testing.T) {
	f := alertRulesServer(t, true)
	for _, args := range [][]string{
		{"alert", "get", "../x"}, {"alert", "enable", "a/b"}, {"alert", "set-threshold", "../x", "1"},
		{"--yes", "alert", "test", "a b"}, {"alert", "delete", "../x", "--confirm", "../x"},
	} {
		if code, _, _ := run(t, f, goodKey, args...); code == ExitOK {
			t.Errorf("%v must be refused", args)
		}
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("an invalid id sent %d request(s)", n)
	}
}

func TestAlertHistoryFiltersBySince(t *testing.T) {
	f := alertRulesServer(t, true)
	code, stdout, stderr := run(t, f, goodKey, "alert", "history", "--since", "2026-12-01T00:00:00Z")
	if code != ExitOK {
		t.Fatalf("history: exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "Host disk") || strings.Contains(stdout, "Old one") {
		t.Errorf("--since kept the wrong rows: %s", stdout)
	}
	if code, _, _ := run(t, f, goodKey, "alert", "history", "--since", "yesterday"); code == ExitOK {
		t.Fatal("a non-RFC 3339 --since must be refused")
	}
}
