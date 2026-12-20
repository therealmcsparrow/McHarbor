// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

var oldRoots = []string{
	"/var/lib/mcharbor/compute/vm", "/var/lib/mcharbor/compute/ct", "/var/lib/mcharbor/compute/images",
}

// switchedMove runs a move with the source kept until its roots switched, then drives it
// through the health window and grace, leaving the purge to the next drive at the returned time.
func switchedMove(t *testing.T, rpc *rootsRPC) (*Service, time.Time) {
	t.Helper()
	rpc.echoKeepSource = true
	svc := rootsService(t, rpc)
	ctx := context.Background()
	announce(svc, "env1", "/srv/data", "m1")
	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{MoveID: "m1", ToRoot: "/srv/data", GraceHours: intPtr(1)}); err != nil {
		t.Fatal(err)
	}
	waitDataRootState(t, svc, "env1", moveSwitched)
	return svc, time.Now()
}

func throughGrace(t *testing.T, svc *Service, now time.Time) time.Time {
	t.Helper()
	ctx := context.Background()
	svc.DriveDataRootMoves(ctx, now)
	svc.DriveDataRootMoves(ctx, now.Add(dataRootHealthWindow))
	if got := svc.DataRootMoveStatus(ctx, "env1"); got.Phase != moveGrace {
		t.Fatalf("not in grace after the window: %+v", got)
	}
	return now.Add(dataRootHealthWindow + 2*time.Hour)
}

func TestPurgePlansEveryOldLocationBeforeDeletingAny(t *testing.T) {
	rpc := newRootsRPC()
	svc, now := switchedMove(t, rpc)
	if n := len(rpc.purgeCalls()); n != 0 {
		t.Fatalf("purged %d times before the gates passed", n)
	}
	after := throughGrace(t, svc, now)
	if n := len(rpc.purgeCalls()); n != 0 {
		t.Fatalf("purged %d times during grace", n)
	}
	svc.DriveDataRootMoves(context.Background(), after)

	calls := rpc.purgeCalls()
	if len(calls) != 6 {
		t.Fatalf("purge calls = %+v, want 3 plans then 3 deletes", calls)
	}
	for i, c := range calls {
		wantPlan := i < 3
		if c.Plan != wantPlan || c.Path != oldRoots[i%3] {
			t.Fatalf("call %d = %+v, want path %s plan %v", i, c, oldRoots[i%3], wantPlan)
		}
	}
	got := svc.DataRootMoveStatus(context.Background(), "env1")
	if got.Phase != movePurged || got.SourceKept || got.State != delegateDone {
		t.Fatalf("after the purge: %+v", got)
	}
	// Purged is final: no further call on later drives.
	svc.DriveDataRootMoves(context.Background(), after.Add(time.Hour))
	if n := len(rpc.purgeCalls()); n != 6 {
		t.Fatalf("a purged move was purged again: %d calls", n)
	}
}

func TestPurgeRefusalsEndKeptWithTheirReason(t *testing.T) {
	for _, tc := range []struct {
		refusal, reason string
		plan            bool
	}{
		{"purge_not_kept", "purge_not_kept", true},
		{"purge_overlaps_current", "purge_overlaps_current", true},
		{"purge_referenced", "purge_referenced", true},
		{"purge_in_use", "purge_in_use", true},
		{"old_copy_changed", "old_copy_changed", true},
		{"symlink_in_path", "purge_refused", true},
		{"purge_in_use", "purge_in_use", false},
		{"old_copy_changed", "old_copy_changed", false},
	} {
		name := tc.refusal
		if !tc.plan {
			name += "_on_delete"
		}
		t.Run(name, func(t *testing.T) {
			rpc := newRootsRPC()
			key := "plan:" + oldRoots[1]
			if !tc.plan {
				key = "delete:" + oldRoots[1]
			}
			rpc.purgeRefusal = map[string]string{key: tc.refusal}
			svc, now := switchedMove(t, rpc)
			after := throughGrace(t, svc, now)
			svc.DriveDataRootMoves(context.Background(), after)

			got := svc.DataRootMoveStatus(context.Background(), "env1")
			if got.Phase != moveKept || got.Reason != tc.reason || !got.SourceKept {
				t.Fatalf("status = %+v, want kept/%s", got, tc.reason)
			}
			if got.Message != "dataRoot.move.reason."+tc.reason {
				t.Errorf("message = %q", got.Message)
			}
			if tc.reason == "purge_refused" && !strings.Contains(got.Error, tc.refusal) {
				t.Errorf("an engine code must stay visible: %+v", got)
			}
			calls := rpc.purgeCalls()
			if tc.plan {
				for _, c := range calls {
					if !c.Plan {
						t.Fatalf("a refused plan still deleted: %+v", calls)
					}
				}
			}
			// Never retried: a later drive sends nothing.
			svc.DriveDataRootMoves(context.Background(), after.Add(time.Hour))
			if n := len(rpc.purgeCalls()); n != len(calls) {
				t.Fatalf("a kept move was purged again: %d -> %d calls", len(calls), n)
			}
		})
	}
}

func TestPurgeOfAnOutdatedAgentIsKept(t *testing.T) {
	rpc := newRootsRPC()
	rpc.purgeErr = &codedErr{code: rpcAgentOutdated, text: "compute_purge_request needs agent 2026.12.01"}
	svc, now := switchedMove(t, rpc)
	svc.DriveDataRootMoves(context.Background(), throughGrace(t, svc, now))
	if got := svc.DataRootMoveStatus(context.Background(), "env1"); got.Phase != moveKept || got.Reason != reasonPurgeAgentOutdated {
		t.Fatalf("status = %+v", got)
	}
}

func TestAnUnfinishedPurgeIsKept(t *testing.T) {
	rpc := newRootsRPC()
	rpc.purgeIncomplete = true
	svc, now := switchedMove(t, rpc)
	svc.DriveDataRootMoves(context.Background(), throughGrace(t, svc, now))
	if got := svc.DataRootMoveStatus(context.Background(), "env1"); got.Phase != moveKept || got.Reason != reasonPurgeFailed {
		t.Fatalf("status = %+v", got)
	}
}

func TestPurgeWaitsForAnOfflineAgentWithoutDeleting(t *testing.T) {
	rpc := newRootsRPC()
	svc, now := switchedMove(t, rpc)
	after := throughGrace(t, svc, now)
	rpc.mu.Lock()
	rpc.purgeErr = &codedErr{code: rpcAgentOffline, text: "agent offline"}
	rpc.mu.Unlock()
	svc.DriveDataRootMoves(context.Background(), after)
	if got := svc.DataRootMoveStatus(context.Background(), "env1"); got.Phase != moveGrace {
		t.Fatalf("an unsent plan changed the move: %+v", got)
	}
	rpc.mu.Lock()
	rpc.purgeErr = nil
	rpc.mu.Unlock()
	svc.DriveDataRootMoves(context.Background(), after.Add(time.Minute))
	if got := svc.DataRootMoveStatus(context.Background(), "env1"); got.Phase != movePurged {
		t.Fatalf("after the agent came back: %+v", got)
	}
}

func TestPurgeInterruptedByARestartIsKeptNotRetried(t *testing.T) {
	rpc := newRootsRPC()
	svc, _ := switchedMove(t, rpc)
	ctx := context.Background()
	move, err := svc.latestDataRootMove(ctx, "env1")
	if err != nil || move == nil {
		t.Fatal(err)
	}
	move.State = movePurging
	if err := svc.updateDataRootMove(ctx, *move); err != nil {
		t.Fatal(err)
	}
	if err := svc.interruptCopyingMoves(ctx); err != nil {
		t.Fatal(err)
	}
	got := svc.DataRootMoveStatus(ctx, "env1")
	if got.Phase != moveKept || got.Reason != reasonPurgeInterrupted {
		t.Fatalf("status = %+v", got)
	}
	svc.DriveDataRootMoves(ctx, time.Now().Add(48*time.Hour))
	if n := len(rpc.purgeCalls()); n != 0 {
		t.Fatalf("an interrupted purge was retried: %d calls", n)
	}
}

func TestHealthFailureAfterTheSwitchRollsBackToTheKeptSource(t *testing.T) {
	rpc := newRootsRPC()
	rpc.running = []string{"vm-1"}
	svc, now := switchedMove(t, rpc)
	ctx := context.Background()

	// The operator starts the guest from the new location; it runs, then crashes.
	rpc.setRunning("vm-1")
	svc.DriveDataRootMoves(ctx, now)
	if got := svc.DataRootMoveStatus(ctx, "env1"); got.Phase != moveSwitched || got.HealthySince == nil {
		t.Fatalf("healthy sample: %+v", got)
	}
	rpc.setVM("vm-1", "crashed", "")
	svc.DriveDataRootMoves(ctx, now.Add(5*time.Minute))

	got := svc.DataRootMoveStatus(ctx, "env1")
	if got.Phase != moveRolledBack || got.Reason != reasonHealthFailed || got.State != delegateFailed {
		t.Fatalf("status = %+v", got)
	}
	applied := rpc.appliedRoots()
	last := applied[len(applied)-1]
	if last.VMRoot != oldRoots[0] || last.CTRoot != oldRoots[1] || last.ImageRoot != oldRoots[2] {
		t.Fatalf("roots after the rollback = %+v, want the old ones", last)
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.VMSource == sourceDataRoot || view.DataRoot == nil || view.DataRoot.State != dataRootRolledBack {
		t.Fatalf("after a rollback the root must not decide: %+v %+v", view.Effective, view.DataRoot)
	}
	if n := len(rpc.purgeCalls()); n != 0 {
		t.Fatalf("a rolled-back move purged: %d", n)
	}
	// A later drive leaves it alone.
	svc.DriveDataRootMoves(ctx, now.Add(48*time.Hour))
	if got := svc.DataRootMoveStatus(ctx, "env1"); got.Phase != moveRolledBack {
		t.Fatalf("rolled back moved on: %+v", got)
	}
}

func TestRootsThatLeftTheNewLocationRollBack(t *testing.T) {
	rpc := newRootsRPC()
	svc, now := switchedMove(t, rpc)
	rpc.mu.Lock()
	rpc.current = agentRoots{VMRoot: "/elsewhere/vm", CTRoot: "/elsewhere/ct", ImageRoot: "/elsewhere/images"}
	rpc.mu.Unlock()
	svc.DriveDataRootMoves(context.Background(), now)
	if got := svc.DataRootMoveStatus(context.Background(), "env1"); got.Phase != moveRolledBack {
		t.Fatalf("status = %+v", got)
	}
}

func TestAHealthCheckErrorNeitherCountsNorRollsBack(t *testing.T) {
	rpc := newRootsRPC()
	svc, now := switchedMove(t, rpc)
	rpc.mu.Lock()
	rpc.readErr = &codedErr{code: rpcAgentOffline, text: "agent offline"}
	rpc.mu.Unlock()
	svc.DriveDataRootMoves(context.Background(), now)
	svc.DriveDataRootMoves(context.Background(), now.Add(time.Hour))
	if got := svc.DataRootMoveStatus(context.Background(), "env1"); got.Phase != moveSwitched || got.HealthySince != nil {
		t.Fatalf("status = %+v", got)
	}
}

func TestGuestsNotYetStartedWaitInsteadOfRollingBack(t *testing.T) {
	rpc := newRootsRPC()
	rpc.running = []string{"vm-1"}
	svc, now := switchedMove(t, rpc)
	svc.DriveDataRootMoves(context.Background(), now.Add(2*time.Hour))
	got := svc.DataRootMoveStatus(context.Background(), "env1")
	if got.Phase != moveSwitched || len(got.GuestsToStart) != 1 || got.Message != "dataRoot.move.phase.guestsToStart" {
		t.Fatalf("status = %+v", got)
	}
}

func TestLocationsMoveIsRefusedWhileADataRootIsActive(t *testing.T) {
	rpc := newRootsRPC()
	svc := rootsService(t, rpc)
	ctx := context.Background()
	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data"), "addon-compute")

	in := Locations{VMPath: "/mnt/other/vm"}
	if _, err := svc.StartLocationsMove(ctx, "env1", in); !errors.Is(err, ErrDataRootActive) {
		t.Fatalf("err = %v, want ErrDataRootActive", err)
	}
	for _, m := range rpc.migrates {
		if !m.Plan {
			t.Fatalf("a move ran: %+v", m)
		}
	}

	h := NewHandler(svc, nil, quietLogger{})
	req := withTestUser(httptest.NewRequest(http.MethodPost, "/api/compute/locations/env1/move",
		strings.NewReader(`{"vmPath":"/mnt/other/vm"}`)))
	req = withEnvParam(req, "env1")
	rec := httptest.NewRecorder()
	h.HandleStartLocationsMove(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), codeDataRootActive) {
		t.Fatalf("handler: %d %s", rec.Code, rec.Body.String())
	}

	// Cleared root: the per-host move is the operator's again.
	svc.FollowDataRoot(ctx, changedEvent("env1", ""), "addon-compute")
	if _, err := svc.StartLocationsMove(ctx, "env1", in); errors.Is(err, ErrDataRootActive) {
		t.Fatalf("refused after the root was cleared")
	}
}

func TestADelegatedEventAfterTheSwitchKeepsTheRootDeciding(t *testing.T) {
	rpc := newRootsRPC()
	svc, _ := switchedMove(t, rpc)
	ctx := context.Background()
	body := changedEvent("env1", "/srv/data", "addon-compute")
	body = []byte(strings.Replace(string(body), `"moveId":""`, `"moveId":"m1"`, 1))
	svc.FollowDataRoot(ctx, body, "addon-compute")
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.VMSource != sourceDataRoot || view.Effective.VMPath != "/srv/data/compute/vm" {
		t.Fatalf("the move's own commit event undid its switch: %+v %+v", view.Effective, view.DataRoot)
	}
}

func TestManifestSendsThePurge(t *testing.T) {
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for _, want := range []string{
		"        - compute_migrate_request\n        - compute_purge_request\n",
		"    - \"migrations/0005_data_root_started.sql\"\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("plugin.yaml lacks:\n%s", want)
		}
	}
}

func withEnvParam(r *http.Request, envID string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("envId", envID)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}
