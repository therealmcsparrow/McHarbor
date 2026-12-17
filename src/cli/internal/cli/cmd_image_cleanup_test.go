// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func cleanupServer(t *testing.T) *fakeServer {
	t.Helper()
	schedule := map[string]any{
		"id": "s1", "environmentId": "env-1", "enabled": true, "cron": "0 3 * * 0", "olderThanDays": 30,
		"keepLabels": []string{"keep"}, "danglingOnly": false, "nextRunAt": "2026-12-20T03:00:00Z",
		"lastRunAt": "2026-12-13T03:00:00Z", "lastResult": map[string]any{"removed": 2, "bytesFreed": 2048},
	}
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/images/prune": func(w http.ResponseWriter, body string) {
			var in struct {
				DryRun bool `json:"dryRun"`
			}
			if err := json.Unmarshal([]byte(body), &in); err != nil {
				fail(w, http.StatusBadRequest, "err.invalid_body", err.Error())
				return
			}
			ok(w, map[string]any{
				"dryRun": in.DryRun, "SpaceReclaimed": 1048576,
				"candidates": []map[string]any{{"id": "sha256:aaaaaaaaaaaaaaaa", "name": "old/app:1", "size": 1048576, "ageDays": 40, "reason": "older_than"}},
			})
		},
		"GET /api/images/cleanup-schedule": func(w http.ResponseWriter, _ string) { ok(w, schedule) },
		"PUT /api/images/cleanup-schedule": func(w http.ResponseWriter, _ string) { ok(w, schedule) },
		"DELETE /api/images/cleanup-schedule": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"code": "msg.image.cleanup_schedule_deleted"})
		},
	})
}

func TestImagePruneDryRunListsCandidatesAndChangesNothing(t *testing.T) {
	f := cleanupServer(t)
	code, stdout, stderr := run(t, f, goodKey, "image", "prune", "--dry-run", "--older-than", "30", "--keep-label", "keep", "--keep-label", "tier=gold", "--dangling")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"old/app:1", "40", "older_than"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("preview lacks %q:\n%s", want, stdout)
		}
	}
	var sent struct {
		OlderThanDays int      `json:"olderThanDays"`
		KeepLabels    []string `json:"keepLabels"`
		DanglingOnly  bool     `json:"danglingOnly"`
		DryRun        bool     `json:"dryRun"`
	}
	if err := json.Unmarshal([]byte(f.bodies["POST /api/images/prune"]), &sent); err != nil {
		t.Fatal(err)
	}
	if !sent.DryRun || sent.OlderThanDays != 30 || !sent.DanglingOnly || len(sent.KeepLabels) != 2 || sent.KeepLabels[1] != "tier=gold" {
		t.Fatalf("body = %+v", sent)
	}
}

func TestImagePruneWithoutDryRunNeedsConfirmation(t *testing.T) {
	f := cleanupServer(t)
	code, _, stderr := run(t, f, goodKey, "image", "prune")
	if code != ExitUsage {
		t.Fatalf("an unconfirmed prune exited %d, want %d: %s", code, ExitUsage, stderr)
	}
	for _, r := range f.seen() {
		if r.Method == http.MethodPost && r.URL.Path == "/api/images/prune" {
			t.Fatal("a refused prune still reached the server")
		}
	}
	if code, _, stderr := run(t, f, goodKey, "image", "prune", "--confirm", "unused-images"); code != ExitOK {
		t.Fatalf("confirmed prune: exit %d: %s", code, stderr)
	}
	if !strings.Contains(f.bodies["POST /api/images/prune"], `"dryRun":false`) || !strings.Contains(f.bodies["POST /api/images/prune"], `"olderThanDays":0`) {
		t.Fatalf("body = %s, want any age (the old behaviour) and no dry run", f.bodies["POST /api/images/prune"])
	}
}

func TestImageCleanupScheduleGetSetDelete(t *testing.T) {
	f := cleanupServer(t)

	code, stdout, stderr := run(t, f, goodKey, "image", "cleanup-schedule", "get")
	if code != ExitOK || !strings.Contains(stdout, "0 3 * * 0") {
		t.Fatalf("get: exit %d: %s\n%s", code, stderr, stdout)
	}

	if code, _, stderr := run(t, f, goodKey, "image", "cleanup-schedule", "set"); code != ExitUsage {
		t.Fatalf("set without --cron exited %d, want usage: %s", code, stderr)
	}
	code, _, stderr = run(t, f, goodKey, "image", "cleanup-schedule", "set", "--cron", "15 4 * * *", "--older-than", "7", "--keep-label", "keep", "--dangling", "--disable")
	if code != ExitOK {
		t.Fatalf("set: exit %d: %s", code, stderr)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/images/cleanup-schedule"]), &sent); err != nil {
		t.Fatal(err)
	}
	if sent["cron"] != "15 4 * * *" || sent["olderThanDays"] != float64(7) || sent["danglingOnly"] != true || sent["enabled"] != false {
		t.Fatalf("set body = %v", sent)
	}

	if code, _, _ := run(t, f, goodKey, "image", "cleanup-schedule", "delete"); code != ExitUsage {
		t.Fatalf("delete without --yes exited %d, want usage", code)
	}
	if code, _, stderr := run(t, f, goodKey, "--yes", "image", "cleanup-schedule", "delete"); code != ExitOK {
		t.Fatalf("delete --yes: exit %d: %s", code, stderr)
	}
}

func TestImageCleanupScheduleNamesTheMissingPermission(t *testing.T) {
	f := groupServer(t, nil)
	code, _, stderr := run(t, f, goodKey, "image", "cleanup-schedule", "get")
	if code != ExitForbidden || !strings.Contains(stderr, "images.view") {
		t.Fatalf("exit %d, stderr %q; want forbidden naming images.view", code, stderr)
	}
}
