// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"errors"
	"testing"
)

// TestPoolRegistryFloorRefusesAgentsWithoutTheRegistry: a dev agent already reports
// 2026.12.01 without the registry, so the build stamp decides, and a refused send fails
// fast with ErrComputeUnsupported instead of waiting out the budget for a dropped frame.
func TestPoolRegistryFloorRefusesAgentsWithoutTheRegistry(t *testing.T) {
	cases := []struct {
		version, build string
		ok             bool
	}{
		{PoolRegistryMinVersion, PoolRegistryMinBuild, true},
		{PoolRegistryMinVersion, "209912312359", true},
		{PoolRegistryMinVersion, "202612010000", false},
		{PoolRegistryMinVersion, "dev", false},
		{"2026.11.03", "209912312359", false},
		{"2027.01.01", "", true},
	}
	for _, tc := range cases {
		conn := &AgentConnection{Version: tc.version, Build: tc.build}
		err := FloorPoolRegistry.Check(conn, MsgPoolRegisterRequest, nil)
		if (err == nil) != tc.ok {
			t.Errorf("%s build %s: err = %v, want ok=%v", tc.version, tc.build, err, tc.ok)
		}
		if err != nil && !errors.Is(err, ErrComputeUnsupported) {
			t.Errorf("%s build %s: refusal %v is not ErrComputeUnsupported", tc.version, tc.build, err)
		}
	}
	if route, ok := PluginRouteFor(MsgPoolRegisterRequest); !ok || route.Floor != FloorPoolRegistry || route.Slot != SlotPool {
		t.Fatalf("pool_register_request ceiling entry = %+v, %v", route, ok)
	}
	if _, ok := PluginObservedFor(MsgAgentConnected); !ok {
		t.Fatal("agent_connected is not observable")
	}
}
