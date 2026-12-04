// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package compliance

import (
	"context"
	"testing"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
)

type fakeHA struct{}

func (fakeHA) Mode() string { return "active-active" }

type fakeMembership struct{}

func (fakeMembership) NodeID() string { return "node-a" }
func (fakeMembership) Role() string   { return "active" }
func (fakeMembership) State() string  { return "running" }
func (fakeMembership) List(context.Context) ([]clusterc.Instance, error) {
	return nil, nil
}

type fakeCluster struct{}

func (fakeCluster) Info() clusterc.Readiness { return fakeCluster{} }
func (fakeCluster) Ready(context.Context) (bool, []clusterc.ReadyCheck) {
	return true, nil
}
func (fakeCluster) Membership() clusterc.Membership { return fakeMembership{} }

// TestHAStateWithoutContractsIsUnknown guards the optional contracts: a build
// that wires neither the cluster service nor the HA controller reports an
// unknown cluster instead of panicking in the posture report.
func TestHAStateWithoutContractsIsUnknown(t *testing.T) {
	st := haState(context.Background(), nil, nil)
	if st.Known || st.Mode != "" || st.NodeID != "" {
		t.Fatalf("haState(nil, nil) = %+v, want an unknown state", st)
	}
}

// TestHAStateReadsTheWiredContracts shows the posture report reads the
// cluster and HA contracts it was given at mount.
func TestHAStateReadsTheWiredContracts(t *testing.T) {
	st := haState(context.Background(), fakeCluster{}, fakeHA{})
	if !st.Known || !st.Ready || st.Mode != "active-active" || st.NodeID != "node-a" || st.Role != "active" {
		t.Fatalf("haState = %+v, want the fake cluster's state", st)
	}
}
