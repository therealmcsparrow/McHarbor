// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import "testing"

// TestReportsCapabilityKnowsOnlyWhatAReportingAgentSaid: an agent below the gate, or a
// connection that carries no report (a relayed one), is "unknown" and never "absent".
func TestReportsCapabilityKnowsOnlyWhatAReportingAgentSaid(t *testing.T) {
	cases := []struct {
		name       string
		conn       *AgentConnection
		has, known bool
	}{
		{"older version", &AgentConnection{Version: "2026.11.03", Build: "209912312359", Capabilities: []string{CapabilityReport, CapabilityBuildx}}, false, false},
		{"older build", &AgentConnection{Version: CapsReportMinVersion, Build: "202612010000", Capabilities: []string{CapabilityReport}}, false, false},
		{"dev build", &AgentConnection{Version: CapsReportMinVersion, Build: "dev", Capabilities: []string{CapabilityReport}}, false, false},
		{"relayed, no report", &AgentConnection{Version: CapsReportMinVersion, Build: CapsReportMinBuild}, false, false},
		{"reported, absent", &AgentConnection{Version: CapsReportMinVersion, Build: CapsReportMinBuild, Capabilities: []string{CapabilityReport, CapabilityComposeCLI}}, false, true},
		{"reported, present", &AgentConnection{Version: CapsReportMinVersion, Build: CapsReportMinBuild, Capabilities: []string{CapabilityReport, CapabilityBuildx}}, true, true},
		{"newer version, any build", &AgentConnection{Version: "2027.01.01", Capabilities: []string{CapabilityReport, CapabilityBuildx}}, true, true},
	}
	for _, tc := range cases {
		tr := NewAgentTransport(tc.conn, nil, quietLogger())
		has, known := tr.ReportsCapability(CapabilityBuildx)
		if has != tc.has || known != tc.known {
			t.Errorf("%s: ReportsCapability = (%v, %v), want (%v, %v)", tc.name, has, known, tc.has, tc.known)
		}
	}
}
