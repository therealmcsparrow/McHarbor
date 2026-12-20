// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSystemContainersAreStoppedAndHealthCheckedLikeVMs(t *testing.T) {
	rpc := newRootsRPC()
	rpc.running = []string{"vm-1"}
	rpc.setCT("ct-1", "running")
	svc, now := switchedMove(t, rpc)
	ctx := context.Background()

	status := svc.DataRootMoveStatus(ctx, "env1")
	if !slices.Equal(status.StoppedGuests, []string{"ct-1", "vm-1"}) || !slices.Equal(status.GuestsToStart, []string{"ct-1", "vm-1"}) {
		t.Fatalf("the move left a guest running or unlisted: %+v", status)
	}
	if len(rpc.ctShutdown) != 1 || rpc.ctShutdown[0] != "ct-1" {
		t.Fatalf("ct_shutdown calls = %v", rpc.ctShutdown)
	}

	// Only the VM is back: the window keeps waiting for the container instead of passing.
	rpc.setVM("vm-1", "running", "")
	svc.DriveDataRootMoves(ctx, now)
	svc.DriveDataRootMoves(ctx, now.Add(dataRootHealthWindow+time.Minute))
	status = svc.DataRootMoveStatus(ctx, "env1")
	if status.Phase != moveSwitched || !slices.Equal(status.GuestsToStart, []string{"ct-1"}) {
		t.Fatalf("a container never restarted still passed the window: %+v", status)
	}

	rpc.setCT("ct-1", "running")
	svc.DriveDataRootMoves(ctx, now.Add(2*time.Hour))
	svc.DriveDataRootMoves(ctx, now.Add(2*time.Hour+dataRootHealthWindow))
	if got := svc.DataRootMoveStatus(ctx, "env1"); got.Phase != moveGrace {
		t.Fatalf("both guests restarted and stayed up, yet: %+v", got)
	}
}

func TestAnOperatorStopInTheHealthWindowDoesNotRollTheMoveBack(t *testing.T) {
	for _, guest := range []struct {
		name string
		stop func(rpc *rootsRPC)
	}{
		{"vm stopped", func(rpc *rootsRPC) { rpc.setVM("vm-1", "stopped", "") }},
		{"vm deleted", func(rpc *rootsRPC) { rpc.dropVM("vm-1") }},
		{"container stopped", func(rpc *rootsRPC) { rpc.setCT("ct-1", "stopped") }},
		{"container deleted", func(rpc *rootsRPC) { rpc.setCT("ct-1", "") }},
	} {
		t.Run(guest.name, func(t *testing.T) {
			rpc := newRootsRPC()
			rpc.running = []string{"vm-1"}
			rpc.setCT("ct-1", "running")
			svc, now := switchedMove(t, rpc)
			ctx := context.Background()

			rpc.setVM("vm-1", "running", "")
			rpc.setCT("ct-1", "running")
			svc.DriveDataRootMoves(ctx, now)
			if got := svc.DataRootMoveStatus(ctx, "env1"); got.HealthySince == nil {
				t.Fatalf("both guests up, window not started: %+v", got)
			}
			guest.stop(rpc)
			svc.DriveDataRootMoves(ctx, now.Add(5*time.Minute))
			svc.DriveDataRootMoves(ctx, now.Add(dataRootHealthWindow))
			got := svc.DataRootMoveStatus(ctx, "env1")
			if got.Phase != moveGrace {
				t.Fatalf("an operator stop failed or stalled the whole compute move: %+v", got)
			}
			for _, applied := range rpc.appliedRoots() {
				if applied.VMRoot == oldRoots[0] {
					t.Fatalf("the roots went back to the old location: %+v", applied)
				}
			}
		})
	}
}

func TestAGuestThatDiesOnItsOwnRollsTheMoveBack(t *testing.T) {
	for _, guest := range []struct {
		name string
		die  func(rpc *rootsRPC)
	}{
		{"vm crashed", func(rpc *rootsRPC) { rpc.setVM("vm-1", "crashed", "") }},
		{"vm disk error", func(rpc *rootsRPC) { rpc.setVM("vm-1", "paused", "io-error") }},
		{"container crashed", func(rpc *rootsRPC) { rpc.setCT("ct-1", "crashed") }},
	} {
		t.Run(guest.name, func(t *testing.T) {
			rpc := newRootsRPC()
			rpc.running = []string{"vm-1"}
			rpc.setCT("ct-1", "running")
			svc, now := switchedMove(t, rpc)
			ctx := context.Background()
			rpc.setVM("vm-1", "running", "")
			rpc.setCT("ct-1", "running")
			svc.DriveDataRootMoves(ctx, now)
			guest.die(rpc)
			svc.DriveDataRootMoves(ctx, now.Add(time.Minute))
			got := svc.DataRootMoveStatus(ctx, "env1")
			if got.Phase != moveRolledBack || got.Reason != reasonHealthFailed {
				t.Fatalf("status = %+v", got)
			}
		})
	}
}

func TestAnUnreadableContainerListRefusesTheMoveBeforeCopying(t *testing.T) {
	rpc := newRootsRPC()
	rpc.echoKeepSource = true
	rpc.ctQueryErr = &codedErr{code: rpcAgentOffline, text: "agent offline"}
	svc := rootsService(t, rpc)
	announce(svc, "env1", "/srv/data", "m1")
	if _, err := svc.StartDataRootMove(context.Background(), "env1", DataRootApplyRequest{MoveID: "m1", ToRoot: "/srv/data"}); err != nil {
		t.Fatal(err)
	}
	waitDataRootState(t, svc, "env1", moveRolledBack)
	for _, m := range rpc.migrates {
		if !m.Plan {
			t.Fatalf("data was copied while the containers could not be listed: %+v", m)
		}
	}
}

func TestAnAgentWithoutContainersStillMoves(t *testing.T) {
	rpc := newRootsRPC()
	rpc.ctQueryErr = &codedErr{code: rpcAgentOutdated, text: "agent outdated"}
	svc, _ := switchedMove(t, rpc)
	if got := svc.DataRootMoveStatus(context.Background(), "env1"); got.Phase != moveSwitched {
		t.Fatalf("status = %+v", got)
	}
}

func TestJudgeGuests(t *testing.T) {
	move := dataRootMove{StoppedGuests: []string{"a", "b"}}
	up := func(id, kind string) guestObservation { return guestObservation{ID: id, Kind: kind, State: "running"} }
	cases := []struct {
		name    string
		started []string
		guests  map[string]guestObservation
		want    healthSample
		seen    []string
	}{
		{"none seen yet", nil, map[string]guestObservation{"a": {ID: "a", State: "stopped"}, "b": {ID: "b", State: "stopped"}}, healthWaiting, []string{}},
		{"one seen", nil, map[string]guestObservation{"a": up("a", guestKindVM), "b": {ID: "b", State: "stopped"}}, healthWaiting, []string{"a"}},
		{"both up", nil, map[string]guestObservation{"a": up("a", guestKindVM), "b": up("b", guestKindCT)}, healthOK, []string{"a", "b"}},
		{"seen then stopped", []string{"a"}, map[string]guestObservation{"a": {ID: "a", State: "stopped"}, "b": up("b", guestKindCT)}, healthOK, []string{"a", "b"}},
		{"seen then stopping", []string{"a", "b"}, map[string]guestObservation{"a": {ID: "a", State: "stopping"}, "b": up("b", guestKindCT)}, healthOK, []string{"a", "b"}},
		{"seen then gone", []string{"a", "b"}, map[string]guestObservation{"b": up("b", guestKindCT)}, healthOK, []string{"a", "b"}},
		{"seen then crashed", []string{"a"}, map[string]guestObservation{"a": {ID: "a", State: "crashed"}, "b": up("b", guestKindCT)}, healthFailed, []string{"a", "b"}},
		{"crashed before it was ever seen", nil, map[string]guestObservation{"a": {ID: "a", State: "crashed"}, "b": up("b", guestKindCT)}, healthWaiting, []string{"b"}},
		{"frozen container is alive", []string{"b"}, map[string]guestObservation{"a": up("a", guestKindVM), "b": {ID: "b", Kind: guestKindCT, State: "frozen"}}, healthOK, []string{"b", "a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := move
			m.StartedGuests = tc.started
			got, seen := judgeGuests(m, tc.guests)
			if got != tc.want || !slices.Equal(seen, tc.seen) {
				t.Fatalf("judgeGuests = %v %v, want %v %v", got, seen, tc.want, tc.seen)
			}
		})
	}
}

func TestManifestDeclaresTheContainerMessages(t *testing.T) {
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.Contains(body, "        - vm_shutdown\n        - ct_query\n        - ct_shutdown\n") {
		t.Error("plugin.yaml does not declare ct_query and ct_shutdown, so a move could not stop or watch a container")
	}
}
