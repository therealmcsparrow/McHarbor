// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// grantRBAC holds keys per scope: "" is a global grant, anything else one environment.
type grantRBAC struct {
	grants map[string][]string
	err    error
}

func (g grantRBAC) HasPermission(_ string, envID, perm string) (bool, error) {
	if g.err != nil {
		return false, g.err
	}
	for _, key := range g.grants[envID] {
		if key == perm {
			return true, nil
		}
	}
	return false, nil
}

// actorAudit records attributed rows; onEmit runs as each one is written.
type actorAudit struct {
	mu     sync.Mutex
	events []plugin.AuditEvent
	onEmit func(plugin.AuditEvent)
}

func (a *actorAudit) Emit(event string, fields map[string]any) error {
	return a.EmitEvent(plugin.AuditEvent{Action: event, Fields: fields})
}

func (a *actorAudit) EmitEvent(ev plugin.AuditEvent) error {
	if a.onEmit != nil {
		a.onEmit(ev)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, ev)
	return nil
}

func (a *actorAudit) find(action string) (plugin.AuditEvent, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, ev := range a.events {
		if ev.Action == action {
			return ev, true
		}
	}
	return plugin.AuditEvent{}, false
}

func dataRootEvent(env, root, moveID, reason string, delegated ...string) []byte {
	body, _ := json.Marshal(map[string]any{
		"environmentId": env, "dataRoot": root, "previousRoot": "", "moveId": moveID,
		"reason": reason, "delegated": append([]string{}, delegated...),
	})
	return body
}

// announce is the host starting move moveID to root with compute ticked.
func announce(svc *Service, env, root, moveID string) {
	svc.FollowDataRoot(context.Background(), dataRootEvent(env, root, moveID, "set", "addon-compute"), "addon-compute")
}

func moverHandler(svc *Service) *Handler {
	h := NewHandler(svc, nil, quietLogger{})
	h.perms = grantRBAC{grants: map[string][]string{"": {permDataRootMove}}}
	return h
}

func applyRequest(env, body string) *http.Request {
	return withTestUser(httptest.NewRequest(http.MethodPost, "/api/compute/data-root/apply?env="+env, strings.NewReader(body)))
}

func realMoves(rpc *rootsRPC) int {
	rpc.mu.Lock()
	defer rpc.mu.Unlock()
	n := 0
	for _, m := range rpc.migrates {
		if !m.Plan {
			n++
		}
	}
	return n
}

func appliedTo(rpc *rootsRPC, root string) bool {
	for _, r := range rpc.appliedRoots() {
		if strings.HasPrefix(r.VMRoot, root+"/") {
			return true
		}
	}
	return false
}

// --- M1: apply needs data_root.move and the root the host announced ----------------

func TestDataRootApplyRefusesACallerWithoutDataRootMove(t *testing.T) {
	for name, perms := range map[string]rbacChecker{
		"compute.manage only":       grantRBAC{grants: map[string][]string{"env1": {"compute.manage"}, "": {"compute.manage"}}},
		"data_root.move on the env": grantRBAC{grants: map[string][]string{"env1": {permDataRootMove}}},
		"no RBAC handle":            nil,
		"permission lookup failing": grantRBAC{err: errors.New("db locked")},
	} {
		t.Run(name, func(t *testing.T) {
			rpc := newRootsRPC()
			rpc.echoKeepSource = true
			svc := rootsService(t, rpc)
			announce(svc, "env1", "/srv/data", "m1")
			h := NewHandler(svc, nil, quietLogger{})
			h.perms = perms
			rec := httptest.NewRecorder()
			h.HandleDataRootApply(rec, applyRequest("env1", `{"moveId":"m1","toRoot":"/srv/data"}`))
			if rec.Code == http.StatusOK {
				t.Fatalf("apply ran without data_root.move: %s", rec.Body.String())
			}
			if perms != nil && name != "permission lookup failing" &&
				(rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), codeDataRootForbidden)) {
				t.Fatalf("answered %d %s, want 403 %s", rec.Code, rec.Body.String(), codeDataRootForbidden)
			}
			if n := realMoves(rpc); n != 0 || len(rpc.migrates) != 0 {
				t.Fatalf("the agent was asked to plan or move: %+v", rpc.migrates)
			}
		})
	}
}

func TestDataRootApplyRefusesARootTheHostDidNotAnnounce(t *testing.T) {
	cases := map[string]struct {
		setup func(*Service)
		body  string
	}{
		"nothing announced": {func(*Service) {}, `{"moveId":"m1","toRoot":"/srv/data"}`},
		"another root":      {func(s *Service) { announce(s, "env1", "/srv/data", "m1") }, `{"moveId":"m1","toRoot":"/any/path"}`},
		"another move id":   {func(s *Service) { announce(s, "env1", "/srv/data", "m1") }, `{"moveId":"m2","toRoot":"/srv/data"}`},
		"no move in progress": {func(s *Service) {
			s.FollowDataRoot(context.Background(), dataRootEvent("env1", "/srv/data", "m1", "set"), "addon-compute")
		}, `{"moveId":"m1","toRoot":"/srv/data"}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rpc := newRootsRPC()
			rpc.echoKeepSource = true
			svc := rootsService(t, rpc)
			tc.setup(svc)
			migratesBefore := len(rpc.migrates)
			rec := httptest.NewRecorder()
			moverHandler(svc).HandleDataRootApply(rec, applyRequest("env1", tc.body))
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), codeDataRootNotAnnounced) {
				t.Fatalf("answered %d %s, want 409 %s", rec.Code, rec.Body.String(), codeDataRootNotAnnounced)
			}
			if len(rpc.migrates) != migratesBefore {
				t.Fatalf("the agent was asked to move: %+v", rpc.migrates[migratesBefore:])
			}
		})
	}
}

func TestDataRootApplyRefusesGraceFromTheBody(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	svc := rootsService(t, rpc)
	announce(svc, "env1", "/srv/data", "m1")
	rec := httptest.NewRecorder()
	moverHandler(svc).HandleDataRootApply(rec, applyRequest("env1", `{"moveId":"m1","toRoot":"/srv/data","graceHours":0}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("grace outside the host contract answered %d %s", rec.Code, rec.Body.String())
	}
	if realMoves(rpc) != 0 {
		t.Fatal("a move started")
	}
}

func TestDataRootApplyRunsTheAnnouncedMoveForAMover(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	svc := rootsService(t, rpc)
	announce(svc, "env1", "/srv/data", "m1")
	rec := httptest.NewRecorder()
	moverHandler(svc).HandleDataRootApply(rec, applyRequest("env1", `{"moveId":"m1","toRoot":"/srv/data"}`))
	if rec.Code != http.StatusOK {
		t.Fatalf("announced move answered %d %s", rec.Code, rec.Body.String())
	}
	waitDataRootState(t, svc, "env1", moveSwitched)
}

// --- M2: a replay never re-points a rolled-back or copying move ---------------------

func TestReplayAfterAHealthRollbackLeavesTheOldLocations(t *testing.T) {
	rpc := newRootsRPC()
	svc, now := switchedMove(t, rpc)
	ctx := context.Background()
	// The roots left the new location: the health window fails and rolls back.
	rpc.mu.Lock()
	rpc.current = agentRoots{VMRoot: oldRoots[0], CTRoot: oldRoots[1], ImageRoot: oldRoots[2]}
	rpc.mu.Unlock()
	svc.DriveDataRootMoves(ctx, now)
	if got := svc.DataRootMoveStatus(ctx, "env1"); got.Phase != moveRolledBack {
		t.Fatalf("not rolled back: %+v", got)
	}
	pushes := len(rpc.appliedRoots())

	rpc.emptyPlan = true
	svc.FollowDataRoot(ctx, dataRootEvent("env1", "/srv/data", "", "replay"), "addon-compute")

	if got := rpc.appliedRoots()[pushes:]; appliedTo(&rootsRPC{applied: got}, "/srv/data") {
		t.Fatalf("a replay re-pointed a rolled-back move: %+v", got)
	}
	row, err := svc.dataRootRow(ctx, "env1")
	if err != nil || row == nil || row.State != dataRootRolledBack {
		t.Fatalf("replay overwrote the rolled-back row: %+v %v", row, err)
	}
}

func TestReplayAfterACopyRollbackLeavesTheOldLocations(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	rpc.migrateErr = errors.New("no space left on device")
	svc := rootsService(t, rpc)
	ctx := context.Background()
	announce(svc, "env1", "/srv/data", "m1")
	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{MoveID: "m1", ToRoot: "/srv/data"}); err != nil {
		t.Fatal(err)
	}
	waitDataRootState(t, svc, "env1", moveRolledBack)

	rpc.emptyPlan = true
	svc.FollowDataRoot(ctx, dataRootEvent("env1", "/srv/data", "", "replay"), "addon-compute")

	if appliedTo(rpc, "/srv/data") {
		t.Fatalf("a replay re-pointed a rolled-back copy: %+v", rpc.appliedRoots())
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.VMSource == sourceDataRoot {
		t.Fatalf("the rolled-back root decides again: %+v %+v", view.Effective, view.DataRoot)
	}
}

func TestReplayDuringTheCopyDoesNotRepoint(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	rpc.migrateGate = make(chan struct{})
	svc := rootsService(t, rpc)
	ctx := context.Background()
	announce(svc, "env1", "/srv/data", "m1")
	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{MoveID: "m1", ToRoot: "/srv/data"}); err != nil {
		t.Fatal(err)
	}
	waitDataRootState(t, svc, "env1", moveCopying)

	rpc.emptyPlan = true
	svc.FollowDataRoot(ctx, dataRootEvent("env1", "/srv/data", "", "replay"), "addon-compute")
	svc.FollowDataRoot(ctx, dataRootEvent("env1", "/srv/data", "", "set"), "addon-compute")
	svc.FollowDataRoot(ctx, dataRootEvent("env1", "/srv/other", "", "set"), "addon-compute")

	if appliedTo(rpc, "/srv/data") || appliedTo(rpc, "/srv/other") {
		t.Fatalf("an event re-pointed the roots mid-copy: %+v", rpc.appliedRoots())
	}
	row, err := svc.dataRootRow(ctx, "env1")
	if err != nil || row == nil || row.State != dataRootPendingMove || row.MoveID != "m1" {
		t.Fatalf("mid-copy row overwritten: %+v %v", row, err)
	}
	close(rpc.migrateGate)
	waitDataRootState(t, svc, "env1", moveSwitched)
}

func TestReplayAfterARolledBackMoveKeepsOutEvenFromAnOpenRow(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	rpc.migrateErr = errors.New("no space left on device")
	svc := rootsService(t, rpc)
	ctx := context.Background()
	announce(svc, "env1", "/srv/data", "m1")
	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{MoveID: "m1", ToRoot: "/srv/data"}); err != nil {
		t.Fatal(err)
	}
	waitDataRootState(t, svc, "env1", moveRolledBack)
	// The row no longer says held (an older build, or a hand edit): the journal still knows.
	if err := svc.setDataRootState(ctx, "env1", dataRootNotApplied, reasonGuestsRunning, ""); err != nil {
		t.Fatal(err)
	}
	rpc.emptyPlan = true
	svc.FollowDataRoot(ctx, dataRootEvent("env1", "/srv/data", "", "replay"), "addon-compute")
	if appliedTo(rpc, "/srv/data") {
		t.Fatalf("a replay re-pointed to the root a rolled-back move abandoned: %+v", rpc.appliedRoots())
	}
}

func TestReplayDoesNotUndoMoveRequired(t *testing.T) {
	rpc := newRootsRPC()
	svc := rootsService(t, rpc)
	ctx := context.Background()
	svc.FollowDataRoot(ctx, dataRootEvent("env1", "/srv/data", "m1", "set"), "addon-compute")
	rpc.emptyPlan = true
	svc.FollowDataRoot(ctx, dataRootEvent("env1", "/srv/data", "", "replay"), "addon-compute")
	if appliedTo(rpc, "/srv/data") {
		t.Fatalf("a replay applied a root compute was never moved to: %+v", rpc.appliedRoots())
	}
}

func TestANewRootAfterARollbackIsFollowed(t *testing.T) {
	rpc := newRootsRPC()
	svc, now := switchedMove(t, rpc)
	ctx := context.Background()
	rpc.mu.Lock()
	rpc.current = agentRoots{VMRoot: oldRoots[0], CTRoot: oldRoots[1], ImageRoot: oldRoots[2]}
	rpc.mu.Unlock()
	svc.DriveDataRootMoves(ctx, now)

	rpc.emptyPlan = true
	svc.FollowDataRoot(ctx, dataRootEvent("env1", "/srv/new", "m2", "set"), "addon-compute")
	if !appliedTo(rpc, "/srv/new") {
		t.Fatalf("a new root was not followed: %+v", rpc.appliedRoots())
	}
}

// --- AC6: compute not ticked re-roots only when it holds nothing there ---------------

func TestHookDoesNotRerootWhileComputeHoldsData(t *testing.T) {
	rpc := newRootsRPC() // plan answers three entries: stopped guests or images are there
	svc := rootsService(t, rpc)
	ctx := context.Background()

	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data", "addon-podman"), "addon-compute")

	if pushed := rpc.appliedRoots(); len(pushed) != 0 {
		t.Fatalf("roots re-pointed away from guests that live there: %+v", pushed)
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.DataRoot == nil || view.DataRoot.State != dataRootMoveRequired || view.DataRoot.Path != "/srv/data" {
		t.Fatalf("data root = %+v", view.DataRoot)
	}
	if view.Effective.VMSource == sourceDataRoot {
		t.Fatalf("the unmoved root decides the locations: %+v", view.Effective)
	}
	// A retry from the page re-sends the locations in force, never the root.
	if _, err := svc.ApplyLocations(ctx, "env1"); err != nil {
		t.Fatal(err)
	}
	if appliedTo(rpc, "/srv/data") {
		t.Fatalf("retry re-rooted: %+v", rpc.appliedRoots())
	}
}

func TestHookDoesNotRerootWhenItCannotTellWhatComputeHolds(t *testing.T) {
	rpc := newRootsRPC()
	rpc.planErr = errors.New("agent offline")
	svc := rootsService(t, rpc)
	ctx := context.Background()

	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data"), "addon-compute")

	if pushed := rpc.appliedRoots(); len(pushed) != 0 {
		t.Fatalf("re-rooted blind: %+v", pushed)
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.DataRoot == nil || view.DataRoot.Reason != reasonAgentRefused {
		t.Fatalf("data root = %+v", view.DataRoot)
	}
}

// --- L4: the purge is audited before and after, at warning, as the requester -------

func TestPurgeIsAuditedBeforeAndAfterAsTheRequester(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	svc := rootsService(t, rpc)
	audit := &actorAudit{}
	deletesAtPurging := -1
	audit.onEmit = func(ev plugin.AuditEvent) {
		if ev.Action == "plugin.compute.data_root.purging" {
			deletesAtPurging = 0
			for _, p := range rpc.purgeCalls() {
				if !p.Plan {
					deletesAtPurging++
				}
			}
		}
	}
	svc.audit = audit
	ctx := context.Background()
	announce(svc, "env1", "/srv/data", "m1")
	if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{
		MoveID: "m1", ToRoot: "/srv/data", GraceHours: intPtr(1), RequestedBy: "u-operator",
	}); err != nil {
		t.Fatal(err)
	}
	waitDataRootState(t, svc, "env1", moveSwitched)
	after := throughGrace(t, svc, time.Now())
	svc.DriveDataRootMoves(ctx, after)

	for _, action := range []string{"plugin.compute.data_root.purging", "plugin.compute.data_root.purged"} {
		ev, ok := audit.find(action)
		if !ok {
			t.Fatalf("no %s row", action)
		}
		if ev.Severity != "warning" || ev.UserID != "u-operator" {
			t.Errorf("%s: severity %q user %q", action, ev.Severity, ev.UserID)
		}
		paths, _ := ev.Fields["paths"].([]string)
		if ev.Fields["environment_id"] != "env1" || len(paths) != 3 || paths[0] != oldRoots[0] {
			t.Errorf("%s fields = %+v", action, ev.Fields)
		}
	}
	if deletesAtPurging != 0 {
		t.Fatalf("the purging row was written after %d deletes, want before any", deletesAtPurging)
	}
}

func TestAKeptPurgeIsAuditedAsTheRequester(t *testing.T) {
	rpc := newRootsRPC()
	rpc.purgeRefusal = map[string]string{"delete:" + oldRoots[1]: "purge_in_use"}
	svc, now := switchedMove(t, rpc)
	audit := &actorAudit{}
	svc.audit = audit
	if _, err := svc.db.Exec(context.Background(),
		`UPDATE plugin_addon_compute_data_root_moves SET requested_by = ?`, "u-operator"); err != nil {
		t.Fatal(err)
	}
	svc.DriveDataRootMoves(context.Background(), throughGrace(t, svc, now))
	ev, ok := audit.find("plugin.compute.data_root.kept")
	if !ok || ev.Severity != "warning" || ev.UserID != "u-operator" || ev.Fields["environment_id"] != "env1" {
		t.Fatalf("kept row = %+v (%v)", ev, ok)
	}
}

func TestADelegatedMoveWhileAnotherIsOpenKeepsTheSwitchedRoot(t *testing.T) {
	rpc := newRootsRPC()
	svc, _ := switchedMove(t, rpc)
	ctx := context.Background()
	announce(svc, "env1", "/srv/other", "m2")
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.VMPath != "/srv/data/compute/vm" || view.DataRoot == nil || view.DataRoot.MoveID != "m1" {
		t.Fatalf("a second move undid the open one's switch: %+v %+v", view.Effective, view.DataRoot)
	}
}

// --- a failed item in the keep-source copy is a failed copy -------------------------

func TestAKeepSourceCopyWithAFailedItemSwitchesBack(t *testing.T) {
	for name, set := range map[string]func(*rootsRPC){
		"one failed item": func(r *rootsRPC) {
			r.migrateFailures = []agentFault{{Path: oldRoots[0] + "/vm-1/disk.qcow2", Reason: "EIO"}}
		},
		"incomplete, no item": func(r *rootsRPC) { r.migrateIncomplete = true },
	} {
		t.Run(name, func(t *testing.T) {
			rpc := newRootsRPC()
			rpc.echoKeepSource = true
			set(rpc)
			svc := rootsService(t, rpc)
			ctx := context.Background()
			announce(svc, "env1", "/srv/data", "m1")
			if _, err := svc.StartDataRootMove(ctx, "env1", DataRootApplyRequest{MoveID: "m1", ToRoot: "/srv/data"}); err != nil {
				t.Fatal(err)
			}
			status := waitDataRootState(t, svc, "env1", moveRolledBack)
			if status.State != delegateFailed || status.Reason != reasonCopyFailed || status.SwitchedAt != nil {
				t.Fatalf("status = %+v", status)
			}
			rpc.mu.Lock()
			current := rpc.current
			rpc.mu.Unlock()
			if current.VMRoot != oldRoots[0] || current.CTRoot != oldRoots[1] || current.ImageRoot != oldRoots[2] {
				t.Fatalf("roots left at the partial copy: %+v", current)
			}
			svc.DriveDataRootMoves(ctx, time.Now().Add(time.Hour))
			if got := svc.DataRootMoveStatus(ctx, "env1"); got.Phase != moveRolledBack || len(rpc.purgeCalls()) != 0 {
				t.Fatalf("a failed copy reached the gates: %+v", got)
			}
			view, err := svc.LocationsFor(ctx, "env1")
			if err != nil {
				t.Fatal(err)
			}
			if view.Effective.VMSource == sourceDataRoot {
				t.Fatalf("the partial copy decides the locations: %+v", view.Effective)
			}
		})
	}
}

// --- clearing the root re-roots only when compute holds nothing under it ------------

func TestClearingTheRootKeepsItWhileComputeHoldsDataUnderIt(t *testing.T) {
	rpc := newRootsRPC()
	rpc.emptyPlan = true
	svc := rootsService(t, rpc)
	ctx := context.Background()
	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data"), "addon-compute")
	if !appliedTo(rpc, "/srv/data") {
		t.Fatalf("setup: root not applied: %+v", rpc.appliedRoots())
	}
	// The lower tier names somewhere else, so dropping the root would re-root there.
	withGlobalLocations(t, svc)

	rpc.emptyPlan = false // guests and images now live under /srv/data/compute
	svc.FollowDataRoot(ctx, changedEvent("env1", ""), "addon-compute")
	if _, err := svc.ApplyLocations(ctx, "env1"); err != nil {
		t.Fatal(err)
	}

	if appliedTo(rpc, "/mnt/global") {
		t.Fatalf("re-rooted away from the guests' disks: %+v", rpc.appliedRoots())
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.Effective.VMPath != "/srv/data/compute/vm" || view.DataRoot == nil ||
		view.DataRoot.State != dataRootNotApplied || view.DataRoot.Reason != reasonRootCleared {
		t.Fatalf("effective %+v, data root %+v", view.Effective, view.DataRoot)
	}

	// Once compute keeps nothing there, the clear goes through.
	rpc.emptyPlan = true
	svc.FollowDataRoot(ctx, changedEvent("env1", ""), "addon-compute")
	view, err = svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.DataRoot != nil || view.Effective.VMSource == sourceDataRoot || !appliedTo(rpc, "/mnt/global") {
		t.Fatalf("clear with nothing held: %+v %+v %+v", view.DataRoot, view.Effective, rpc.appliedRoots())
	}
}

func withGlobalLocations(t *testing.T, svc *Service) {
	t.Helper()
	if err := svc.upsertLocations(context.Background(), globalLocationScope, Locations{
		VMPath: "/mnt/global/vm", DiskPath: "/mnt/global/ct", ImagePath: "/mnt/global/images",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestClearingTheRootIsNotBlindWhenThePlanFails(t *testing.T) {
	rpc := newRootsRPC()
	rpc.emptyPlan = true
	svc := rootsService(t, rpc)
	ctx := context.Background()
	svc.FollowDataRoot(ctx, changedEvent("env1", "/srv/data"), "addon-compute")
	withGlobalLocations(t, svc)
	rpc.planErr = errors.New("agent offline")
	svc.FollowDataRoot(ctx, changedEvent("env1", ""), "addon-compute")
	if appliedTo(rpc, "/mnt/global") {
		t.Fatalf("re-rooted blind: %+v", rpc.appliedRoots())
	}
	view, err := svc.LocationsFor(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	if view.DataRoot == nil || view.Effective.VMPath != "/srv/data/compute/vm" {
		t.Fatalf("data root %+v, effective %+v", view.DataRoot, view.Effective)
	}
}
