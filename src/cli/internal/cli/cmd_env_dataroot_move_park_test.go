// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func parkedReply(w http.ResponseWriter, _ string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	warnErr(json.NewEncoder(w).Encode(map[string]any{
		"success": false, "code": "err.data_root.step_up_parked", "error": "Held for approval",
		"data": map[string]any{
			"reason": "approval_required", "approvalId": "ap1", "category": "data_root.move",
			"stepUpScope": "data_root.move", "requiredApprovers": 1, "expiresAt": "2026-12-20T16:00:00Z",
		},
	}))
}

// approvalStates answers GET /api/approvals/ap1 with each status in turn, repeating the last.
func approvalStates(states ...string) func(http.ResponseWriter, string) {
	var n atomic.Int32
	return func(w http.ResponseWriter, _ string) {
		i := int(n.Add(1)) - 1
		if i >= len(states) {
			i = len(states) - 1
		}
		ok(w, map[string]any{"id": "ap1", "status": states[i]})
	}
}

func executeReply(status int, response map[string]any) func(http.ResponseWriter, string) {
	return func(w http.ResponseWriter, _ string) {
		ok(w, map[string]any{"approval": map[string]any{"id": "ap1", "status": "executed"}, "resultStatus": status, "response": response})
	}
}

func fastPolling(t *testing.T) {
	t.Helper()
	old := approvalPollInterval
	approvalPollInterval = time.Millisecond
	t.Cleanup(func() { approvalPollInterval = old })
}

func countOf(f *fakeServer, key string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.requests {
		if r.Method+" "+r.URL.Path == key {
			n++
		}
	}
	return n
}

func TestDataRootMoveStartParkedWaitsForApprovalThenRunsItOnce(t *testing.T) {
	fastPolling(t)
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/data-root/k3x9/moves":  parkedReply,
		"GET /api/approvals/ap1":          approvalStates("pending", "pending", "approved"),
		"POST /api/approvals/ap1/execute": executeReply(http.StatusAccepted, map[string]any{"success": true, "data": map[string]any{"id": "m9"}}),
	})
	code, out, errOut := run(t, f, goodKey, "env", "data-root", "move", "start", "k3x9", "/srv/b", "--yes")
	if code != ExitOK {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	if !strings.Contains(errOut, "held for approval ap1") || !strings.Contains(out, "move status k3x9 m9") {
		t.Fatalf("out %q err %q; want the approval id, then the started move", out, errOut)
	}
	if got := countOf(f, "GET /api/approvals/ap1"); got != 3 {
		t.Fatalf("polled %d times, want 3 (until approved)", got)
	}
	if got := countOf(f, "POST /api/approvals/ap1/execute"); got != 1 {
		t.Fatalf("executed %d times, want once", got)
	}
}

func TestDataRootMoveStartNoWaitPrintsTheApprovalAndStops(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){"POST /api/data-root/k3x9/moves": parkedReply})
	code, out, errOut := run(t, f, goodKey, "env", "data-root", "move", "start", "k3x9", "/srv/b", "--yes", "--no-wait")
	if code != ExitOK || !strings.Contains(out, "mcharbor approvals execute ap1") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	if countOf(f, "GET /api/approvals/ap1")+countOf(f, "POST /api/approvals/ap1/execute") != 0 {
		t.Fatal("--no-wait still polled or executed")
	}
	code, out, _ = run(t, f, goodKey, "-o", "json", "env", "data-root", "move", "start", "k3x9", "/srv/b", "--yes", "--no-wait")
	var v map[string]any
	if code != ExitOK || json.Unmarshal([]byte(out), &v) != nil || v["approvalId"] != "ap1" {
		t.Fatalf("json --no-wait: exit %d out %q", code, out)
	}
}

func TestDataRootMoveStartParkedThenDeniedRunsNothing(t *testing.T) {
	fastPolling(t)
	for _, status := range []string{"denied", "expired", "cancelled"} {
		f := groupServer(t, map[string]func(http.ResponseWriter, string){
			"POST /api/data-root/k3x9/moves": parkedReply,
			"GET /api/approvals/ap1":         approvalStates("pending", status),
		})
		code, out, errOut := run(t, f, goodKey, "env", "data-root", "move", "start", "k3x9", "/srv/b", "--yes")
		if code != ExitFailure || !strings.Contains(errOut, "was "+status+"; nothing ran") {
			t.Fatalf("%s: exit %d out %q err %q", status, code, out, errOut)
		}
		if countOf(f, "POST /api/approvals/ap1/execute") != 0 {
			t.Fatalf("%s: a decided-against request was executed", status)
		}
	}
}

func TestDataRootMoveStartReplayRefusedReportsTheRoutesAnswer(t *testing.T) {
	fastPolling(t)
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/data-root/k3x9/moves": parkedReply,
		"GET /api/approvals/ap1":         approvalStates("approved"),
		"POST /api/approvals/ap1/execute": executeReply(http.StatusForbidden, map[string]any{
			"success": false, "code": "err.rbac.permission_denied", "error": "You do not have permission to perform this action",
		}),
	})
	code, _, errOut := run(t, f, goodKey, "env", "data-root", "move", "start", "k3x9", "/srv/b", "--yes")
	if code != ExitForbidden || !strings.Contains(errOut, "do not have permission") {
		t.Fatalf("exit %d err %q; want the replayed route's refusal", code, errOut)
	}
}

func TestDataRootMoveStartGivesUpWaitingAndLeavesTheRequestOpen(t *testing.T) {
	fastPolling(t)
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/data-root/k3x9/moves": parkedReply,
		"GET /api/approvals/ap1":         approvalStates("pending"),
	})
	code, _, errOut := run(t, f, goodKey, "env", "data-root", "move", "start", "k3x9", "/srv/b", "--yes", "--wait-for", "5ms")
	if code != ExitFailure || !strings.Contains(errOut, "still pending") || !strings.Contains(errOut, "approvals execute ap1") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
}

func TestDataRootMoveDeleteNowParkedWaitsAndRuns(t *testing.T) {
	fastPolling(t)
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/data-root/k3x9/moves/m1/items/i1/delete-now": parkedReply,
		"GET /api/approvals/ap1":                                approvalStates("approved"),
		"POST /api/approvals/ap1/execute":                       executeReply(http.StatusAccepted, map[string]any{"success": true, "data": map[string]any{"id": "i1", "phase": "backing_up"}}),
	})
	code, out, errOut := run(t, f, goodKey, "env", "data-root", "move", "delete-now", "k3x9", "m1", "i1", "--confirm", "i1")
	if code != ExitOK || !strings.Contains(out, "i1: delete started") || countOf(f, "POST /api/approvals/ap1/execute") != 1 {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestApprovalsExecuteWaitPicksUpAParkedRequest(t *testing.T) {
	fastPolling(t)
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/approvals/ap1":          approvalStates("pending", "approved"),
		"POST /api/approvals/ap1/execute": executeReply(http.StatusAccepted, map[string]any{"success": true, "data": map[string]any{"id": "m9"}}),
	})
	if code, _, errOut := run(t, f, goodKey, "approvals", "execute", "ap1", "--wait"); code == ExitOK || !strings.Contains(errOut, "--yes") {
		t.Fatalf("exit %d err %q; want the prompt refused without --yes", code, errOut)
	}
	code, out, errOut := run(t, f, goodKey, "approvals", "execute", "ap1", "--wait", "--yes")
	if code != ExitOK || !strings.Contains(out, "approval ap1: ran") || countOf(f, "POST /api/approvals/ap1/execute") != 1 {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	code, out, _ = run(t, f, goodKey, "approvals", "get", "ap1")
	if code != ExitOK || !strings.Contains(out, "approved") {
		t.Fatalf("get: exit %d out %q", code, out)
	}
}

func TestApprovalsSettingsSetSendsMinutesAndRefusesOutOfRange(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"PUT /api/approvals/settings": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"stepUpParkExpiryMinutes": 240, "defaultMinutes": 60, "minMinutes": 15, "maxMinutes": 4320})
		},
		"GET /api/approvals/settings": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"stepUpParkExpiryMinutes": 60, "defaultMinutes": 60, "minMinutes": 15, "maxMinutes": 4320})
		},
	})
	for _, bad := range []string{"10m", "73h", "90s"} {
		if code, _, errOut := run(t, f, goodKey, "approvals", "settings", "set", "--parked-expiry", bad); code == ExitOK || !strings.Contains(errOut, "--parked-expiry") {
			t.Fatalf("%s: exit %d err %q", bad, code, errOut)
		}
	}
	if len(f.bodies) != 0 {
		t.Fatalf("an out-of-range value reached the server: %v", f.bodies)
	}
	if code, out, errOut := run(t, f, goodKey, "approvals", "settings", "set", "--parked-expiry", "4h"); code != ExitOK {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
	if body := f.bodies["PUT /api/approvals/settings"]; !strings.Contains(body, `"stepUpParkExpiryMinutes":240`) {
		t.Fatalf("body %q", body)
	}
	if code, out, _ := run(t, f, goodKey, "approvals", "settings", "get"); code != ExitOK || !strings.Contains(out, "60") {
		t.Fatalf("get: exit %d out %q", code, out)
	}
}

func TestDataRootMoveStartWaitsOnlyUntilTheRequestExpires(t *testing.T) {
	fastPolling(t)
	var polls atomic.Int32
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/data-root/k3x9/moves": parkedReply,
		"GET /api/approvals/ap1": func(w http.ResponseWriter, _ string) {
			polls.Add(1)
			ok(w, map[string]any{"id": "ap1", "status": "pending", "expiresAt": time.Now().Add(20 * time.Millisecond).UTC().Format(time.RFC3339Nano)})
		},
	})
	done := make(chan struct{})
	var code int
	var errOut string
	go func() {
		code, _, errOut = run(t, f, goodKey, "env", "data-root", "move", "start", "k3x9", "/srv/b", "--yes")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the wait did not end at the request's expiry")
	}
	if code != ExitFailure || !strings.Contains(errOut, "still pending") || polls.Load() < 1 {
		t.Fatalf("exit %d err %q polls %d", code, errOut, polls.Load())
	}
}
