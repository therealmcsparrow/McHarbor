// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"os"
	"strings"
	"testing"
)

// TestRC1AgentClearsTheDecemberFloors pins the gates to the first prerelease that carries
// buildx, the capability report, Podman and the pool registry: an rc.1 agent built at the
// repo's BUILD must clear them, and a November agent must not.
func TestRC1AgentClearsTheDecemberFloors(t *testing.T) {
	raw, err := os.ReadFile("../../../../BUILD")
	if err != nil {
		t.Fatalf("read repo BUILD: %v", err)
	}
	build := strings.TrimSpace(string(raw))
	caps := []string{CapabilityReport, CapabilityBuildx, CapabilityPodmanSocket}
	cases := []struct {
		version, build string
		ok             bool
	}{
		{"2026.12.01-rc.1", build, true},
		{"2026.12.01", build, true},
		{"2026.11.03", "209912312359", false},
	}
	for _, tc := range cases {
		conn := &AgentConnection{Version: tc.version, Build: tc.build, Capabilities: caps}
		tr := &AgentTransport{conn: conn}
		if got := tr.BuildxReady() == nil; got != tc.ok {
			t.Errorf("buildx %s build %s: ok=%v, want %v", tc.version, tc.build, got, tc.ok)
		}
		if _, known := tr.ReportsCapability(CapabilityBuildx); known != tc.ok {
			t.Errorf("caps report %s build %s: known=%v, want %v", tc.version, tc.build, known, tc.ok)
		}
		if got := FloorPodman.Check(conn, MsgPodmanRequest, nil) == nil; got != tc.ok {
			t.Errorf("podman %s build %s: ok=%v, want %v", tc.version, tc.build, got, tc.ok)
		}
		if got := FloorPoolRegistry.Check(conn, MsgPoolRegisterRequest, nil) == nil; got != tc.ok {
			t.Errorf("pool registry %s build %s: ok=%v, want %v", tc.version, tc.build, got, tc.ok)
		}
	}
}

// TestThePrereleaseAgentClearsThisReleasesFloors: 2026.12.03-rc.1 sorts below 2026.12.03, so a
// floor that names the final version would switch the new features off on the agent that is
// meant to try them out.
func TestThePrereleaseAgentClearsThisReleasesFloors(t *testing.T) {
	raw, err := os.ReadFile("../../../../BUILD")
	if err != nil {
		t.Fatalf("read repo BUILD: %v", err)
	}
	build := strings.TrimSpace(string(raw))
	conn := &AgentConnection{Version: "2026.12.03-rc.2", Build: build, Capabilities: []string{CapabilityReport, CapabilityBuildx}}
	if err := (&AgentTransport{conn: conn}).BuildxSyntaxReady(); err != nil {
		t.Errorf("buildx syntax: %v", err)
	}
	if !SupportsComposeStream(conn.Version, conn.Build) {
		t.Error("compose streaming is refused")
	}
}
