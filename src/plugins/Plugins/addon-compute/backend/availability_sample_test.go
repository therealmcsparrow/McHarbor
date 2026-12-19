// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"testing"
)

// flakyStatsRPC answers like recordingRPC, but a pool-stats call fails while failStats is set,
// the way an agent that is restarting does.
type flakyStatsRPC struct {
	recordingRPC
	failStats bool
}

func (r *flakyStatsRPC) Call(ctx context.Context, envID, msgType string, payload []byte, p func(string, []byte)) ([]byte, error) {
	if r.failStats && msgType == msgPoolStats {
		return nil, errors.New("agent offline")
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
