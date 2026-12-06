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

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

func TestDataRootGatesAdvanceOnlyAfterAContinuousHealthWindow(t *testing.T) {
	start := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	m := dataRootMove{State: moveSwitched, GraceHours: 24}

	m, _ = advanceDataRootMove(m, true, start)
	if m.State != moveSwitched || m.HealthySince == nil {
		t.Fatalf("first healthy sample: %+v", m)
	}
	// An unhealthy sample restarts the window: the gate is 30 minutes in a row.
	m, _ = advanceDataRootMove(m, false, start.Add(20*time.Minute))
	if m.State != moveSwitched || m.HealthySince != nil {
		t.Fatalf("unhealthy sample kept the window: %+v", m)
	}
	m, _ = advanceDataRootMove(m, true, start.Add(21*time.Minute))
	m, _ = advanceDataRootMove(m, true, start.Add(50*time.Minute))
	if m.State != moveSwitched {
		t.Fatalf("left the window after 29 healthy minutes: %+v", m)
	}
	m, changed := advanceDataRootMove(m, true, start.Add(51*time.Minute))
	if !changed || m.State != moveGrace || m.DeleteAfter == nil ||
		!m.DeleteAfter.Equal(start.Add(51*time.Minute).Add(24*time.Hour)) {
		t.Fatalf("after the window: %+v", m)
	}
	// Grace holds the old copy until it has elapsed.
	m, _ = advanceDataRootMove(m, false, start.Add(51*time.Minute).Add(23*time.Hour))
	if m.State != moveGrace {
		t.Fatalf("grace ended early: %+v", m)
	}
	if purgeDue(m, start.Add(51*time.Minute).Add(24*time.Hour-time.Second)) {
		t.Fatalf("purge due before grace ended: %+v", m)
	}
	if !purgeDue(m, start.Add(51*time.Minute).Add(24*time.Hour)) {
		t.Fatalf("purge not due after grace: %+v", m)
	}
}

func TestDataRootGraceZeroEndsRightAfterTheWindow(t *testing.T) {
	start := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	m := dataRootMove{State: moveSwitched, GraceHours: 0}
	m, _ = advanceDataRootMove(m, true, start)
	m, _ = advanceDataRootMove(m, true, start.Add(dataRootHealthWindow))
	if m.State != moveGrace || !purgeDue(m, start.Add(dataRootHealthWindow)) {
		t.Fatalf("grace 0: %+v", m)
	}
}

func TestDataRootApplyRefusesAnAgentThatWouldDeleteTheSource(t *testing.T) {
	rpc := newRootsRPC()
	svc := rootsService(t, rpc)
	announce(svc, "env1", "/srv/data", "")

	status, err := svc.StartDataRootMove(context.Background(), "env1", DataRootApplyRequest{ToRoot: "/srv/data"})
	if !errors.Is(err, ErrKeepSourceUnsupported) {
		t.Fatalf("err = %v, want ErrKeepSourceUnsupported", err)
	}
	if status.Phase != moveRefused || status.Reason != reasonKeepSourceUnsupported || status.State != delegateFailed {
		t.Errorf("status = %+v", status)
	}
	for _, m := range rpc.migrates {
		if !m.Plan {
			t.Fatalf("an agent that does not keep the source was asked to move: %+v", m)
		}
	}
	if got := svc.DataRootMoveStatus(context.Background(), "env1"); got.Phase != moveRefused {
		t.Errorf("journal = %+v", got)
	}
}

func TestDataRootApplyKeepsTheSourceAndSwitches(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	rpc.running = []string{"vm-1"}
	svc := rootsService(t, rpc)
	ctx := context.Background()
	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data", "addon-compute"), "addon-compute")

	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{ToRoot: "/srv/data", GraceHours: intPtr(2)}); err != nil {
		t.Fatal(err)
	}
	status := waitDataRootState(t, svc, "env1", moveSwitched)

	var moves []agentMigrate
	for _, m := range rpc.migrates {
		if !m.Plan {
			moves = append(moves, m)
		}
	}
	if len(moves) != 1 || !moves[0].KeepSource || moves[0].Roots == nil ||
		moves[0].Roots.VMRoot != "/srv/data/compute/vm" || moves[0].VMFrom != "/var/lib/mcharbor/compute/vm" {
		t.Fatalf("relocation sent = %+v", moves)
	}
	if len(status.StoppedGuests) != 1 || status.StoppedGuests[0] != "vm-1" || status.GraceHours != 2 {
		t.Errorf("status = %+v", status)
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.VMSource != sourceDataRoot || view.Effective.VMPath != "/srv/data/compute/vm" {
		t.Errorf("after the switch the root decides: %+v", view.Effective)
	}

	// The stopped guest is not running again, so the window cannot pass.
	svc.DriveDataRootMoves(ctx, time.Now().Add(time.Hour))
	if got := svc.DataRootMoveStatus(ctx, "env1"); got.Phase != moveSwitched || got.HealthySince != nil ||
		len(got.GuestsToStart) != 1 {
		t.Fatalf("unhealthy host advanced: %+v", got)
	}

	rpc.mu.Lock()
	rpc.running = []string{"vm-1"}
	rpc.mu.Unlock()
	now := time.Now()
	svc.DriveDataRootMoves(ctx, now)
	svc.DriveDataRootMoves(ctx, now.Add(dataRootHealthWindow))
	if got := svc.DataRootMoveStatus(ctx, "env1"); got.Phase != moveGrace {
		t.Fatalf("healthy host after the window: %+v", got)
	}
	svc.DriveDataRootMoves(ctx, now.Add(dataRootHealthWindow+2*time.Hour))
	if got := svc.DataRootMoveStatus(ctx, "env1"); got.Phase != movePurged || got.SourceKept {
		t.Fatalf("after grace the old copy is purged: %+v", got)
	}
}

func TestDataRootApplyRefusesASecondOpenMove(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	svc := rootsService(t, rpc)
	ctx := context.Background()
	announce(svc, "env1", "/srv/data", "")
	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{ToRoot: "/srv/data"}); err != nil {
		t.Fatal(err)
	}
	waitDataRootState(t, svc, "env1", moveSwitched)
	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{ToRoot: "/srv/other"}); !errors.Is(err, ErrDataRootMoveOpen) {
		t.Fatalf("err = %v, want ErrDataRootMoveOpen", err)
	}
}

func TestDataRootApplyRollsBackAFailedCopy(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	rpc.migrateErr = errors.New("no space left on device")
	svc := rootsService(t, rpc)
	ctx := context.Background()
	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data", "addon-compute"), "addon-compute")

	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{ToRoot: "/srv/data"}); err != nil {
		t.Fatal(err)
	}
	status := waitDataRootState(t, svc, "env1", moveRolledBack)
	if !strings.Contains(status.Error, "space left on device") || status.State != delegateFailed {
		t.Errorf("status = %+v", status)
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.VMSource == sourceDataRoot {
		t.Errorf("a rolled-back move left the root deciding: %+v", view.Effective)
	}
}

func TestDataRootApplyValidatesItsInput(t *testing.T) {
	svc := rootsService(t, newRootsRPC())
	ctx := context.Background()
	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{ToRoot: "relative"}); !errors.Is(err, ErrInvalidLocation) {
		t.Errorf("relative root: %v", err)
	}
	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{}); !errors.Is(err, ErrInvalidLocation) {
		t.Errorf("no root: %v", err)
	}
	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{ToRoot: "/srv/data", GraceHours: intPtr(-1)}); !errors.Is(err, ErrInvalidGrace) {
		t.Errorf("negative grace: %v", err)
	}
	if _, err := svc.StartDataRootMove(ctx, "", DataRootApplyRequest{ToRoot: "/srv/data"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("no env: %v", err)
	}
}

func TestDataRootHandlersReadTheEnvironmentFromTheQuery(t *testing.T) {
	svc := rootsService(t, newRootsRPC())
	announce(svc, "env1", "/srv/data", "")
	h := moverHandler(svc)
	req := httptest.NewRequest(http.MethodGet, "/api/compute/data-root/status", nil)
	req = withTestUser(req)
	rec := httptest.NewRecorder()
	h.HandleDataRootStatus(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status without ?env= answered %d", rec.Code)
	}

	req = withTestUser(httptest.NewRequest(http.MethodPost, "/api/compute/data-root/apply?env=env1",
		strings.NewReader(`{"toRoot":"/srv/data"}`)))
	rec = httptest.NewRecorder()
	h.HandleDataRootApply(rec, req)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), codeKeepSourceUnsupported) {
		t.Errorf("apply against a deleting agent: %d %s", rec.Code, rec.Body.String())
	}
}

func TestManifestDeclaresTheDataRootParticipant(t *testing.T) {
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.ReplaceAll(string(raw), "\r\n", "\n")
	for _, want := range []string{
		"    - kind: hook-subscriber\n      events:\n        - environment.data_root_changed\n",
		"    - kind: data-root-participant\n      mode: delegate\n",
		"        apply: \"/api/compute/data-root/apply\"\n        status: \"/api/compute/data-root/status\"\n",
		"consumes_permissions:\n  - \"data_root.move\"\n",
		"      path: \"/api/compute/data-root/apply\"\n      requires_permission: \"compute.manage\"\n      audit_required: true\n      audit_action: \"plugin.compute.data_root.applied\"\n      audit_entity_type: \"compute_locations\"\n      audit_severity: \"warning\"\n",
		"      path: \"/api/compute/data-root/status\"\n      requires_permission: \"compute.view\"\n",
		"    - \"migrations/0004_data_root.sql\"\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("plugin.yaml lacks:\n%s", want)
		}
	}
}

func intPtr(v int) *int { return &v }

func waitDataRootState(t *testing.T, svc *Service, envID, state string) DataRootMoveStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		status := svc.DataRootMoveStatus(context.Background(), envID)
		if status.Phase == state {
			return status
		}
		if time.Now().After(deadline) {
			t.Fatalf("state %q never reached; last %+v", state, status)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func withTestUser(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: "u1"}))
}
