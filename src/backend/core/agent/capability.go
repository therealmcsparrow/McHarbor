// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import "slices"

// ReportsCapability says whether the agent reported name at handshake. known is false for
// an agent below the CapsReport gate and for a connection carrying no report (one relayed
// from another node), so a caller refuses only on known && !has and proceeds otherwise.
func (t *AgentTransport) ReportsCapability(name string) (has, known bool) {
	if t.conn == nil || !clearsBuildFloor(t.conn, CapsReportMinVersion, CapsReportMinBuild) {
		return false, false
	}
	if !slices.Contains(t.conn.Capabilities, CapabilityReport) {
		return false, false
	}
	return slices.Contains(t.conn.Capabilities, name), true
}
