// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func runDetail(status, lastErr string) map[string]any {
	return map[string]any{
		"run": map[string]any{"id": "run-1", "framework": "cis-docker-benchmark", "status": status,
			"lastError": lastErr, "summary": map[string]any{"fail": 1, "warn": 0, "unknown": 0}},
		"results": []map[string]any{
			{"id": "2.13", "status": "fail", "reasons": []string{"daemonNotLiveRestore: live-restore is disabled and the daemon was started with a very long explanation"},
				"facts": []map[string]any{{"key": "liveRestore", "value": "false", "sensitive": false}, {"key": "token", "value": "SECRET", "sensitive": true}}},
		},
	}
}

func TestComplianceResultsPrintsControlReasonsWhole(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/compliance/packs/runs/run-1": func(w http.ResponseWriter, _ string) { ok(w, runDetail("completed", "")) },
	})
	code, out, stderr := run(t, f, goodKey, "compliance", "results", "run-1")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	for _, want := range []string{"2.13", "fail", "started with a very long explanation", "liveRestore=false"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "SECRET") {
		t.Fatalf("a sensitive fact was printed:\n%s", out)
	}
}

func TestComplianceRunWaitPollsUntilFinished(t *testing.T) {
	compliancePollInterval = time.Millisecond
	var polls atomic.Int32
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/compliance/packs/cis-docker-benchmark/run": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"runId": "run-1"})
		},
		"GET /api/compliance/packs/runs/run-1": func(w http.ResponseWriter, _ string) {
			if polls.Add(1) < 3 {
				ok(w, runDetail("running", ""))
				return
			}
			ok(w, runDetail("completed", ""))
		},
	})
	code, out, stderr := run(t, f, goodKey, "compliance", "run", "cis-docker-benchmark", "--wait")
	if code != ExitOK || !strings.Contains(out, "2.13") || polls.Load() != 3 {
		t.Fatalf("exit %d, polls %d, stdout %q, stderr %q", code, polls.Load(), out, stderr)
	}
}

func TestComplianceRunWaitFailsWhenTheRunFailed(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/compliance/packs/cis-docker-benchmark/run": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"runId": "run-1"})
		},
		"GET /api/compliance/packs/runs/run-1": func(w http.ResponseWriter, _ string) {
			ok(w, runDetail("failed", "docker daemon unreachable"))
		},
	})
	code, _, stderr := run(t, f, goodKey, "compliance", "run", "cis-docker-benchmark", "--wait")
	if code == ExitOK || !strings.Contains(stderr, "docker daemon unreachable") {
		t.Fatalf("exit %d, stderr %q; want a failure carrying the run's lastError", code, stderr)
	}
}
