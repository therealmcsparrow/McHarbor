// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func migrateServer(t *testing.T, blocking bool) *fakeServer {
	t.Helper()
	severity := "warning"
	if blocking {
		severity = "blocking"
	}
	migration := map[string]any{"id": "m1", "status": "planned", "mode": "per_stack",
		"plan": map[string]any{"sourceName": "Old host", "targetName": "New host",
			"stacks":   []any{map[string]any{"name": "web", "group": "web", "services": 2, "bytes": 2048, "downtimeSeconds": 90}},
			"findings": []any{map[string]any{"code": "port_clash", "severity": severity, "subject": "web", "detail": "8080/tcp"}}},
		"items": []any{map[string]any{"id": "i1", "kind": "stack", "ref": "web", "status": "done", "bytesDone": 2048, "dstFiles": 3}},
	}
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/envmigrate/plan":                 func(w http.ResponseWriter, _ string) { ok(w, migration) },
		"GET /api/envmigrate/m1":                    func(w http.ResponseWriter, _ string) { ok(w, migration) },
		"POST /api/envmigrate/m1/start":             func(w http.ResponseWriter, _ string) { ok(w, migration) },
		"POST /api/envmigrate/m1/commit/volumes":    func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"removed": 1}) },
		"POST /api/envmigrate/m1/commit/containers": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"removed": 2}) },
		"GET /api/envmigrate/m1/events": func(w http.ResponseWriter, _ string) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, err := fmt.Fprint(w, "data: {\"itemId\":\"i1\",\"phase\":\"copying\",\"status\":\"progress\",\"bytesTransferred\":2048}\n\n"+
				"data: {\"phase\":\"run\",\"status\":\"done\"}\n\n")
			warnErr(err)
		},
	})
}

func TestEnvMigratePlanSendsTheRequestAndShowsFindings(t *testing.T) {
	f := migrateServer(t, false)
	code, out, errOut := run(t, f, goodKey, "env", "migrate", "plan", "k3x9", "--to", "p7q2", "--folder", "/opt/app", "--mode", "window", "--no-auto-rollback")
	if code != ExitOK {
		t.Fatalf("exit %d %s", code, errOut)
	}
	for _, want := range []string{"web", "1m30s", "port_clash", "8080/tcp"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	body := f.bodies["POST /api/envmigrate/plan"]
	for _, want := range []string{`"sourceEnv":"k3x9"`, `"targetEnv":"p7q2"`, `"folders":["/opt/app"]`, `"mode":"window"`, `"autoRollback":false`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s: %s", want, body)
		}
	}
}

func TestEnvMigratePlanExitsOneOnABlockingFinding(t *testing.T) {
	f := migrateServer(t, true)
	code, _, _ := run(t, f, goodKey, "env", "migrate", "plan", "k3x9", "--to", "p7q2")
	if code != ExitFailure {
		t.Fatalf("exit %d; want %d on a blocking finding", code, ExitFailure)
	}
	if code, _, _ := run(t, f, goodKey, "env", "migrate", "plan", "k3x9", "--to", "p7q2", "--mode", "fast"); code != ExitUsage {
		t.Fatalf("a bad --mode exits %d; want usage", code)
	}
}

func TestEnvMigrateStartWaitFollowsTheStream(t *testing.T) {
	f := migrateServer(t, false)
	code, out, errOut := run(t, f, goodKey, "env", "migrate", "start", "m1", "--yes", "--wait")
	if code != ExitOK {
		t.Fatalf("exit %d %s", code, errOut)
	}
	if !strings.Contains(errOut, "i1: copying 2.0 KiB") || !strings.Contains(errOut, "run: done") || !strings.Contains(out, "web") {
		t.Fatalf("progress not followed: out=%q err=%q", out, errOut)
	}
}

func TestEnvMigrateCommitVolumesNeedsTheTypedSourceName(t *testing.T) {
	f := migrateServer(t, false)
	if code, _, _ := run(t, f, goodKey, "env", "migrate", "commit", "m1", "volumes", "--yes"); code == ExitOK {
		t.Fatal("--yes alone must not remove volumes")
	}
	if _, sent := f.bodies["POST /api/envmigrate/m1/commit/volumes"]; sent {
		t.Fatal("volumes were removed without the typed name")
	}
	code, _, errOut := run(t, f, goodKey, "env", "migrate", "commit", "m1", "volumes", "--confirm", "Old host")
	if code != ExitOK {
		t.Fatalf("exit %d %s", code, errOut)
	}
	if body := f.bodies["POST /api/envmigrate/m1/commit/volumes"]; !strings.Contains(body, `"confirmName":"Old host"`) {
		t.Fatalf("body = %s", body)
	}
	if code, _, _ := run(t, f, goodKey, "env", "migrate", "commit", "m1", "containers", "--confirm", "m1"); code != ExitOK {
		t.Fatalf("commit containers with --confirm exits %d", code)
	}
}
