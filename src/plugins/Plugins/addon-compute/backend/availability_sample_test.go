// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// flakyStatsRPC answers like recordingRPC, but a pool-stats call fails while failStats is set,
// the way an agent that is restarting does.
type flakyStatsRPC struct {
	recordingRPC
	failStats bool
	// statsErr is what a failing stats call returns; nil is a bridge "agent offline" error.
	statsErr error
	// slow makes a stats call for these pool names wait for its context to end.
	slow map[string]bool
}

func (r *flakyStatsRPC) Call(ctx context.Context, envID, msgType string, payload []byte, p func(string, []byte)) ([]byte, error) {
	if msgType == msgPoolStats {
		var ref agentPoolPayload
		_ = json.Unmarshal(payload, &ref)
		if r.slow[ref.Name] {
			<-ctx.Done()
			return nil, ctx.Err()
		}
	}
	if r.failStats && msgType == msgPoolStats {
		if r.statsErr != nil {
			return nil, r.statsErr
		}
		return nil, &codedErr{code: rpcAgentOffline, text: "agent offline"}
	}
	return r.recordingRPC.Call(ctx, envID, msgType, payload, p)
}

func poolSubjectOf(t *testing.T, svc *Service, id string) availabilitySubject {
	t.Helper()
	subs, err := svc.listAvailabilitySubjects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range subs {
		if s.ID == id && s.Type == poolSubjectType {
			return s
		}
	}
	t.Fatalf("pool %s missing from %+v", id, subs)
	return availabilitySubject{}
}

func TestAvailabilitySampleOfAnUnreachablePoolIsUnknownAndNotStored(t *testing.T) {
	rpc := &flakyStatsRPC{}
	svc := registryService(t, &rpc.recordingRPC)
	// registryService wraps the plain recorder; rebuild the bridge around the flaky wrapper.
	svc.rpc = newAgentBridge(rpc)
	pool, err := svc.CreatePool(context.Background(), PoolCreateRequest{
		EnvironmentID: "env1", Name: "fast", Backend: "dir", Target: "/srv/pools/fast",
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := poolSubjectOf(t, svc, pool.ID); got.State != StateReady {
		t.Fatalf("a reachable pool reads %q, want %q", got.State, StateReady)
	}

	rpc.failStats = true
	got := poolSubjectOf(t, svc, pool.ID)
	if status, _ := objectAvailability(got.State); status != "unknown" {
		t.Fatalf("an unreachable pool must report unknown, got %q (state %q)", status, got.State)
	}
	stored, err := svc.GetPool(context.Background(), pool.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.State == StateError || stored.LastError != "" {
		t.Fatalf("a failed availability sample must not be stored, row is %q / %q", stored.State, stored.LastError)
	}
}

func TestAvailabilitySampleOfABrokenPoolOnAReachableAgentIsDown(t *testing.T) {
	rpc := &flakyStatsRPC{}
	svc := registryService(t, &rpc.recordingRPC)
	svc.rpc = newAgentBridge(rpc)
	pool, err := svc.CreatePool(context.Background(), PoolCreateRequest{
		EnvironmentID: "env1", Name: "broken", Backend: "dir", Target: "/srv/pools/broken",
	})
	if err != nil {
		t.Fatal(err)
	}
	// The host's bridge labels every agent-side failure with the code "refused".
	rpc.failStats, rpc.statsErr = true, &codedErr{code: "refused", text: "pool target is not a directory"}
	got := poolSubjectOf(t, svc, pool.ID)
	if status, _ := objectAvailability(got.State); status != "down" {
		t.Fatalf("a broken pool on a reachable agent must report down, got %q (state %q)", status, got.State)
	}
	stored, err := svc.GetPool(context.Background(), pool.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.State == StateError || stored.LastError != "" {
		t.Fatalf("the availability sample must not write the failure to the row, row is %q / %q", stored.State, stored.LastError)
	}
}

func TestAvailabilitySlowPoolsCannotStarveTheRestOfThePass(t *testing.T) {
	old := poolSampleTimeout
	poolSampleTimeout = 60 * time.Millisecond
	t.Cleanup(func() { poolSampleTimeout = old })
	rpc := &flakyStatsRPC{slow: map[string]bool{}}
	svc := registryService(t, &rpc.recordingRPC)
	svc.rpc = newAgentBridge(rpc)
	// Names sort slow pools first, so a sequential pass would reach "zz-fast" only after every
	// slow pool has used its whole timeout.
	for i := range 16 {
		name := fmt.Sprintf("a%02d-slow", i)
		rpc.slow[name] = true
		if _, err := svc.CreatePool(context.Background(), PoolCreateRequest{
			EnvironmentID: "env1", Name: name, Backend: "dir", Target: "/srv/pools/" + name,
		}); err != nil {
			t.Fatal(err)
		}
	}
	fast, err := svc.CreatePool(context.Background(), PoolCreateRequest{
		EnvironmentID: "env1", Name: "zz-fast", Backend: "dir", Target: "/srv/pools/fast",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	subs, err := svc.listAvailabilitySubjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range subs {
		if s.ID == fast.ID && s.Type == poolSubjectType {
			if s.State != StateReady {
				t.Fatalf("the fast pool was starved by slow ones: state %q", s.State)
			}
			return
		}
	}
	t.Fatal("fast pool missing")
}
