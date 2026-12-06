// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

var movePlanBody = map[string]any{
	"environmentId": "k3x9", "fromRoot": "/srv/a", "toRoot": "/srv/b", "spaceOk": true,
	"items": []any{
		map[string]any{"kind": "stack", "ref": "web", "name": "web", "bytes": 2048, "downtimeSeconds": 90, "movable": true,
			"warnings": []any{map[string]any{"code": "err.data_root.sparse", "detail": "sparse files"}}},
		map[string]any{"kind": "container", "ref": "c1", "name": "db", "bytes": 10, "movable": false, "notMovable": "host_self"},
		map[string]any{"kind": "plugin:addon-compute", "ref": "addon-compute", "name": "addon-compute", "movable": true, "delegate": true, "labelNs": "compute", "labelKey": "dataRoot.label"},
	},
	"unavailable": []any{
		map[string]any{"kind": "plugin:addon-podman", "reason": "participant_forbidden", "labelNs": "podman", "labelKey": "dataRoot.label"},
	},
}

func moveServer(t *testing.T, planStatus int) *fakeServer {
	t.Helper()
	soon := time.Now().Add(90 * time.Minute).UTC().Format(time.RFC3339)
	move := map[string]any{"id": "m1", "state": "running", "fromRoot": "/srv/a", "toRoot": "/srv/b", "items": []any{
		map[string]any{"id": "i1", "name": "web", "phase": "grace", "deleteAfter": soon},
		map[string]any{"id": "i2", "name": "db", "phase": "failed", "errorCode": "err.data_root.copy_failed", "errorMessage": "Copy failed"},
		map[string]any{"id": "i3", "name": "addon-compute", "kind": "plugin:addon-compute", "phase": "failed", "errorCode": "delegate_failed", "delegate": map[string]any{"state": "failed", "message": "guest vm1 is running", "progress": 40}},
		map[string]any{"id": "i3", "name": "addon-compute", "kind": "plugin:addon-compute", "phase": "failed", "errorCode": "delegate_failed", "delegate": map[string]any{"state": "failed", "message": "guest vm1 is running", "progress": 40}},
	}}
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/data-root/k3x9/move-plan": func(w http.ResponseWriter, _ string) {
			if planStatus == http.StatusConflict {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(planStatus)
				warnErr(json.NewEncoder(w).Encode(map[string]any{"success": false, "error": "not enough space", "code": "err.data_root.no_space", "data": movePlanBody}))
				return
			}
			ok(w, movePlanBody)
		},
		"GET /api/data-root/k3x9/moves": func(w http.ResponseWriter, _ string) {
			w.Header().Set("X-Total-Count", "7")
			ok(w, []any{move})
		},
		"GET /api/data-root/k3x9/moves/m1": func(w http.ResponseWriter, _ string) { ok(w, move) },
		"POST /api/data-root/k3x9/moves/m1/items/i1/keep": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"id": "i1", "phase": "kept"})
		},
	})
}

func TestDataRootMovePlanShowsWorkloadsAndSendsItems(t *testing.T) {
	f := moveServer(t, 200)
	code, out, errOut := run(t, f, goodKey, "env", "data-root", "move", "plan", "k3x9", "/srv/b", "--item", "stack:web", "--item", "container:c1")
	if code != ExitOK {
		t.Fatalf("exit %d %s", code, errOut)
	}
	for _, want := range []string{"web", "stack", "1m30s", "host_self", "sparse files"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
	body := f.bodies["POST /api/data-root/k3x9/move-plan"]
	for _, want := range []string{`"toRoot":"/srv/b"`, `"kind":"stack"`, `"ref":"web"`, `"ref":"c1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s: %s", want, body)
		}
	}
}

func TestDataRootMovePlanShowsDelegatesAndUnavailableParticipants(t *testing.T) {
	f := moveServer(t, 200)
	code, out, errOut := run(t, f, goodKey, "env", "data-root", "move", "plan", "k3x9", "/srv/b")
	if code != ExitOK {
		t.Fatalf("exit %d %s", code, errOut)
	}
	for _, want := range []string{"plugin:addon-compute", "delegate", "compute:dataRoot.label", "plugin:addon-podman", "participant_forbidden", "unavailable"} {
		if !strings.Contains(out, want) {
			t.Errorf("table lacks %q:\n%s", want, out)
		}
	}
}

func TestDataRootMovePlanExitsOneOnNoSpaceAndStillShowsThePlan(t *testing.T) {
	f := moveServer(t, http.StatusConflict)
	code, out, errOut := run(t, f, goodKey, "env", "data-root", "move", "plan", "k3x9", "/srv/b")
	if code != ExitFailure || !strings.Contains(out, "web") || !strings.Contains(errOut, "not enough space") {
		t.Fatalf("exit %d out=%q err=%q", code, out, errOut)
	}
}

func TestDataRootMovePlanRejectsABadItem(t *testing.T) {
	f := moveServer(t, 200)
	code, _, _ := run(t, f, goodKey, "env", "data-root", "move", "plan", "k3x9", "/srv/b", "--item", "nocolon")
	if code != ExitUsage {
		t.Fatalf("exit %d", code)
	}
	if _, sent := f.bodies["POST /api/data-root/k3x9/move-plan"]; sent {
		t.Fatal("no request on a bad --item")
	}
}

func TestDataRootMoveStatusListsAndShowsOne(t *testing.T) {
	f := moveServer(t, 200)
	code, out, errOut := run(t, f, goodKey, "env", "data-root", "move", "status", "k3x9")
	if code != ExitOK || !strings.Contains(out, "m1") || !strings.Contains(errOut, "7") {
		t.Fatalf("list: exit %d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = run(t, f, goodKey, "env", "data-root", "move", "status", "k3x9", "m1")
	if code != ExitOK {
		t.Fatalf("one: exit %d %s", code, errOut)
	}
	for _, want := range []string{"grace", "1h", "err.data_root.copy_failed", "Copy failed", "i2", "delegate_failed", "failed 40%: guest vm1 is running"} {
		if !strings.Contains(out, want) {
			t.Errorf("detail lacks %q:\n%s", want, out)
		}
	}
}

func TestDataRootMoveKeepPostsWithoutPrompting(t *testing.T) {
	f := moveServer(t, 200)
	code, _, errOut := run(t, f, goodKey, "env", "data-root", "move", "keep", "k3x9", "m1", "i1")
	if code != ExitOK {
		t.Fatalf("exit %d %s", code, errOut)
	}
	if _, sent := f.bodies["POST /api/data-root/k3x9/moves/m1/items/i1/keep"]; !sent {
		t.Fatal("keep not sent")
	}
}
