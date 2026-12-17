// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sarifDoc = `{"version":"2.1.0","runs":[]}`

var storedDigest = map[string]any{
	"id": "d4kq2", "name": "weekly", "enabled": true, "environments": []string{"env1"}, "channels": []string{"c1"},
	"severityFloor": "high", "includeNew": true, "fixableOnly": false, "includeTotals": true, "includeTopImages": true,
	"topN": 10, "sendWhenEmpty": false, "cron": "0 8 * * 1", "nextRunAt": "2026-12-21T07:00:00Z", "lastRunAt": "", "lastResult": nil,
	"createdAt": "x", "updatedAt": "x",
}

func scanServer(t *testing.T) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/scans": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"items": []any{map[string]any{
				"id": "s1", "imageRef": "nginx:1.27", "scanner": "trivy", "status": "completed",
				"criticalCount": 1, "highCount": 2, "mediumCount": 0, "lowCount": 3, "completedAt": "2026-12-01T10:00:00Z",
			}}, "total": 1, "page": 1, "per_page": 25, "total_pages": 1})
		},
		"GET /api/scans/d4kq2/sarif": func(w http.ResponseWriter, _ string) {
			w.Header().Set("Content-Type", "application/sarif+json")
			if _, err := w.Write([]byte(sarifDoc)); err != nil {
				t.Error(err)
			}
		},
		"GET /api/scans/digests":          func(w http.ResponseWriter, _ string) { ok(w, []any{storedDigest}) },
		"POST /api/scans/digests":         func(w http.ResponseWriter, _ string) { ok(w, storedDigest) },
		"PUT /api/scans/digests/d4kq2":    func(w http.ResponseWriter, _ string) { ok(w, storedDigest) },
		"DELETE /api/scans/digests/d4kq2": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{}) },
	})
}

func lastQuery(t *testing.T, f *fakeServer, method, path string) map[string]string {
	t.Helper()
	var got map[string]string
	for _, r := range f.seen() {
		if r.Method == method && r.URL.Path == path {
			got = map[string]string{}
			for k, v := range r.URL.Query() {
				got[k] = v[0]
			}
		}
	}
	if got == nil {
		t.Fatalf("%s %s was never requested", method, path)
	}
	return got
}

func TestScanFixableFlagReachesTheServerOnlyWhenGiven(t *testing.T) {
	cases := []struct {
		args []string
		want string
		set  bool
	}{
		{[]string{"scan"}, "", false},
		{[]string{"scan", "--fixable"}, "true", true},
		{[]string{"scan", "--fixable=false"}, "false", true},
	}
	for _, c := range cases {
		f := scanServer(t)
		code, stdout, stderr := run(t, f, goodKey, c.args...)
		if code != ExitOK {
			t.Fatalf("%v: exit %d: %s", c.args, code, stderr)
		}
		got, present := lastQuery(t, f, http.MethodGet, "/api/scans")["fixable"]
		if present != c.set || got != c.want {
			t.Errorf("%v: fixable = %q (sent %v), want %q (sent %v)", c.args, got, present, c.want, c.set)
		}
		if !strings.Contains(stdout, "nginx:1.27") {
			t.Errorf("%v: the scan is missing from the table:\n%s", c.args, stdout)
		}
	}
}

func TestScanSARIFWritesTheDocumentToStdoutOrAFile(t *testing.T) {
	f := scanServer(t)
	code, stdout, stderr := run(t, f, goodKey, "scan", "sarif", "d4kq2")
	if code != ExitOK || strings.TrimSpace(stdout) != sarifDoc {
		t.Fatalf("exit %d, stdout %q, stderr %s", code, stdout, stderr)
	}
	file := filepath.Join(t.TempDir(), "scan.sarif")
	if code, _, stderr := run(t, f, goodKey, "scan", "sarif", "d4kq2", "--out", file); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	raw, err := os.ReadFile(file)
	if err != nil || string(raw) != sarifDoc {
		t.Fatalf("file = %q, %v", raw, err)
	}
}

func TestScanSARIFRefusesABadIDBeforeAnyRequestAndNamesAMissingPermission(t *testing.T) {
	f := scanServer(t)
	if code, _, _ := run(t, f, goodKey, "scan", "sarif", "../etc"); code != ExitUsage {
		t.Fatalf("exit %d, want usage", code)
	}
	if n := len(f.seen()); n != 0 {
		t.Fatalf("a refused command reached the server %d times", n)
	}
	code, _, stderr := run(t, f, goodKey, "scan", "sarif", "zzz9")
	if code != ExitForbidden || !strings.Contains(stderr, "scans.view") {
		t.Fatalf("exit %d, stderr %q, want a refusal naming scans.view", code, stderr)
	}
}

func TestScanDigestListShowsTheScheduleAndLastResult(t *testing.T) {
	f := scanServer(t)
	code, stdout, stderr := run(t, f, goodKey, "scan", "digest", "list")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"weekly", "0 8 * * 1", "not run yet"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func decodeBody(t *testing.T, f *fakeServer, key string) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies[key]), &body); err != nil {
		t.Fatalf("%s body %q: %v", key, f.bodies[key], err)
	}
	return body
}

func TestScanDigestSetCreatesWithDefaultsAndTheFlagsGiven(t *testing.T) {
	f := scanServer(t)
	code, _, stderr := run(t, f, goodKey, "scan", "digest", "set", "nightly", "--cron", "0 2 * * *",
		"--channel", "c1,c2", "--severity", "critical", "--fixable-only", "--yes")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	body := decodeBody(t, f, "POST /api/scans/digests")
	if body["name"] != "nightly" || body["cron"] != "0 2 * * *" || body["severityFloor"] != "critical" || body["fixableOnly"] != true {
		t.Fatalf("body = %v", body)
	}
	if ch, _ := body["channels"].([]any); len(ch) != 2 {
		t.Fatalf("channels = %v, want c1 and c2", body["channels"])
	}
	if body["includeNew"] != true || body["includeTotals"] != true || body["topN"] != float64(10) || body["enabled"] != true {
		t.Fatalf("a new digest must start from the defaults: %v", body)
	}
}

func TestScanDigestSetRefusesToCreateWithoutAScheduleAndChannel(t *testing.T) {
	f := scanServer(t)
	if code, _, _ := run(t, f, goodKey, "scan", "digest", "set", "nightly", "--cron", "0 2 * * *", "--yes"); code != ExitUsage {
		t.Fatalf("exit %d, want usage", code)
	}
	for _, r := range f.seen() {
		if r.Method == http.MethodPost {
			t.Fatal("a digest without a channel was posted")
		}
	}
}

func TestScanDigestSetChangesOnlyTheFlagsNamed(t *testing.T) {
	f := scanServer(t)
	code, _, stderr := run(t, f, goodKey, "scan", "digest", "set", "weekly", "--top-n", "25", "--yes")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	body := decodeBody(t, f, "PUT /api/scans/digests/d4kq2")
	if body["topN"] != float64(25) {
		t.Fatalf("topN = %v, want 25", body["topN"])
	}
	if body["cron"] != "0 8 * * 1" || body["severityFloor"] != "high" || body["name"] != "weekly" {
		t.Fatalf("a flag that was not passed was overwritten: %v", body)
	}
	if envs, _ := body["environments"].([]any); len(envs) != 1 || envs[0] != "env1" {
		t.Fatalf("environments were not kept: %v", body["environments"])
	}
	if _, leaked := body["lastResult"]; leaked {
		t.Fatalf("read-only fields went back to the server: %v", body)
	}
}

func TestScanDigestDeleteNeedsTheIDNamedAndNamesAMissingPermission(t *testing.T) {
	f := scanServer(t)
	if code, _, _ := run(t, f, goodKey, "scan", "digest", "delete", "d4kq2", "--yes"); code == ExitOK {
		t.Fatal("--yes alone must not delete an irreversible target")
	}
	for _, r := range f.seen() {
		if r.Method == http.MethodDelete {
			t.Fatal("a delete without --confirm reached the server")
		}
	}
	if code, _, stderr := run(t, f, goodKey, "scan", "digest", "delete", "d4kq2", "--confirm", "d4kq2"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	code, _, stderr := run(t, f, goodKey, "scan", "digest", "delete", "zzz9", "--confirm", "zzz9")
	if code != ExitForbidden || !strings.Contains(stderr, "scans.digests.manage") {
		t.Fatalf("exit %d, stderr %q, want a refusal naming scans.digests.manage", code, stderr)
	}
}
