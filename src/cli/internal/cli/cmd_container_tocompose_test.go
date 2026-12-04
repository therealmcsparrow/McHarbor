// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func toComposeServer(t *testing.T) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/compose-convert/preview": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{
				"yaml":  "services:\n  web:\n    image: nginx\n",
				"notes": []any{map[string]any{"code": "anonymous_volume", "severity": "warning", "service": "web", "detail": "/data"}},
			})
		},
		"POST /api/compose-convert/adopt": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"stackName": "shop", "services": []any{"web"}, "notes": []any{}, "leftovers": []any{}})
		},
	})
}

func TestToComposePrintsYAMLOnStdoutAndNotesOnStderr(t *testing.T) {
	f := toComposeServer(t)
	code, stdout, stderr := run(t, f, goodKey, "container", "to-compose", "web", "db")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.HasPrefix(stdout, "services:") || strings.Contains(stdout, "anonymous_volume") {
		t.Fatalf("stdout must be only the file: %q", stdout)
	}
	if !strings.Contains(stderr, "warning: anonymous_volume [web]: /data") {
		t.Fatalf("stderr = %q", stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["POST /api/compose-convert/preview"]), &body); err != nil {
		t.Fatal(err)
	}
	if ids, _ := body["containerIds"].([]any); len(ids) != 2 {
		t.Fatalf("body = %v", body)
	}
}

func TestToComposeRefusesBadFlagCombinationsBeforeAnyRequest(t *testing.T) {
	f := toComposeServer(t)
	for _, args := range [][]string{
		{"container", "to-compose", "web", "--dry-run"},
		{"container", "to-compose", "web", "--adopt"},
		{"container", "to-compose", "web", "--stack-name", "x"},
	} {
		if code, _, _ := run(t, f, goodKey, args...); code == ExitOK {
			t.Errorf("%v must fail", args)
		}
	}
	if len(f.bodies) != 0 {
		t.Fatalf("no request may be sent: %v", f.bodies)
	}
}

func TestToComposeAdoptNeedsTheStackNameTypedBack(t *testing.T) {
	f := toComposeServer(t)
	if code, _, _ := run(t, f, goodKey, "container", "to-compose", "web", "--adopt", "--stack-name", "shop", "--yes"); code == ExitOK {
		t.Fatal("--yes alone must not authorise replacing containers")
	}
	if _, sent := f.bodies["POST /api/compose-convert/adopt"]; sent {
		t.Fatal("nothing may be sent without --confirm")
	}
	if code, _, stderr := run(t, f, goodKey, "container", "to-compose", "web", "--adopt", "--stack-name", "shop", "--confirm", "shop"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["POST /api/compose-convert/adopt"]), &body); err != nil {
		t.Fatal(err)
	}
	if body["stackName"] != "shop" || body["dryRun"] != false {
		t.Fatalf("body = %v", body)
	}
}

func TestToComposeDryRunNeedsNoConfirmation(t *testing.T) {
	f := toComposeServer(t)
	if code, _, stderr := run(t, f, goodKey, "container", "to-compose", "web", "--adopt", "--stack-name", "shop", "--dry-run"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(f.bodies["POST /api/compose-convert/adopt"], `"dryRun":true`) {
		t.Fatalf("body = %s", f.bodies["POST /api/compose-convert/adopt"])
	}
}
