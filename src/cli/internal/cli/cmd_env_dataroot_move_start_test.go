// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func sudoRefusal(w http.ResponseWriter, _ string) {
	fail(w, http.StatusForbidden, sudoRequiredCode, "Step-up required")
}

func TestDataRootMoveStartSendsTheSelectionAndPointsAtStatus(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/data-root/k3x9/moves": func(w http.ResponseWriter, _ string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			warnErr(json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"id": "m9"}}))
		},
	})
	code, out, errOut := run(t, f, goodKey, "env", "data-root", "move", "start", "k3x9", "/srv/b", "--item", "stack:web", "--grace-hours", "48", "--yes")
	if code != ExitOK {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	var body struct {
		ToRoot     string              `json:"toRoot"`
		Items      []map[string]string `json:"items"`
		GraceHours *int                `json:"graceHours"`
	}
	if err := json.Unmarshal([]byte(f.bodies["POST /api/data-root/k3x9/moves"]), &body); err != nil {
		t.Fatal(err)
	}
	if body.ToRoot != "/srv/b" || len(body.Items) != 1 || body.Items[0]["ref"] != "web" || body.GraceHours == nil || *body.GraceHours != 48 {
		t.Fatalf("body %+v", body)
	}
	if !strings.Contains(out+errOut, "move status k3x9 m9") {
		t.Fatalf("output %q %q does not point at move status", out, errOut)
	}
}

func TestDataRootMoveStartAsksFirstAndRejectsBadGrace(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){"POST /api/data-root/k3x9/moves": sudoRefusal})
	if code, _, errOut := run(t, f, goodKey, "env", "data-root", "move", "start", "k3x9", "/srv/b"); code == ExitOK || !strings.Contains(errOut, "--yes") {
		t.Fatalf("exit %d err %q; want a refusal naming --yes", code, errOut)
	}
	if code, _, errOut := run(t, f, goodKey, "env", "data-root", "move", "start", "k3x9", "/srv/b", "--grace-hours", "900", "--yes"); code == ExitOK || !strings.Contains(errOut, "--grace-hours") {
		t.Fatalf("exit %d err %q; want --grace-hours refused", code, errOut)
	}
	if len(f.bodies) != 0 {
		t.Fatalf("a refused start reached the server: %v", f.bodies)
	}
}

func TestDataRootMoveStartExplainsTheStepUpRefusal(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){"POST /api/data-root/k3x9/moves": sudoRefusal})
	code, _, errOut := run(t, f, goodKey, "env", "data-root", "move", "start", "k3x9", "/srv/b", "--yes")
	if code != ExitForbidden || !strings.Contains(errOut, "step-up window") || !strings.Contains(errOut, "web interface") {
		t.Fatalf("exit %d err %q; want forbidden with the step-up explanation", code, errOut)
	}
}

func TestDataRootMoveDeleteNowNeedsConfirmAndExplainsStepUp(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/data-root/k3x9/moves/m1/items/i1/delete-now": sudoRefusal,
	})
	if code, _, errOut := run(t, f, goodKey, "env", "data-root", "move", "delete-now", "k3x9", "m1", "i1", "--yes"); code == ExitOK || !strings.Contains(errOut, "--confirm i1") {
		t.Fatalf("exit %d err %q; want --yes refused, --confirm i1 named", code, errOut)
	}
	if len(f.bodies) != 0 {
		t.Fatalf("an unconfirmed delete reached the server: %v", f.bodies)
	}
	code, _, errOut := run(t, f, goodKey, "env", "data-root", "move", "delete-now", "k3x9", "m1", "i1", "--confirm", "i1")
	if code != ExitForbidden || !strings.Contains(errOut, "step-up window") {
		t.Fatalf("exit %d err %q; want forbidden with the step-up explanation", code, errOut)
	}
}

func TestDataRootMoveDeleteNowAcceptedPrintsTheItem(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/data-root/k3x9/moves/m1/items/i1/delete-now": func(w http.ResponseWriter, _ string) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusAccepted)
			warnErr(json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"id": "i1", "phase": "backing_up"}}))
		},
	})
	code, out, errOut := run(t, f, goodKey, "env", "data-root", "move", "delete-now", "k3x9", "m1", "i1", "--confirm", "i1")
	if code != ExitOK || !strings.Contains(out+errOut, "i1") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}
