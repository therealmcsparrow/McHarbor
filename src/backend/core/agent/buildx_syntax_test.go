// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"errors"
	"testing"
)

// TestBuildxSyntaxReadyNeedsTheFrontendFloor: an agent that runs buildx but predates the
// BUILDKIT_SYNTAX exception would refuse a Railpack build as reserved, so the host refuses it
// first; one without buildx at all keeps the buildx refusal.
func TestBuildxSyntaxReadyNeedsTheFrontendFloor(t *testing.T) {
	caps := []string{CapabilityReport, CapabilityBuildx}
	cases := []struct {
		version, build string
		want           error
	}{
		{BuildxSyntaxMinVersion, BuildxSyntaxMinBuild, nil},
		{BuildxSyntaxMinVersion, "209912312359", nil},
		{BuildxSyntaxMinVersion, "202612190114", ErrBuildxSyntaxUnsupported},
		{"2026.12.01-rc.1", BuildxMinBuild, ErrBuildxSyntaxUnsupported},
		{"2026.11.03", "209912312359", ErrBuildxUnsupported},
	}
	for _, tc := range cases {
		tr := &AgentTransport{conn: &AgentConnection{Version: tc.version, Build: tc.build, Capabilities: caps}}
		err := tr.BuildxSyntaxReady()
		if (tc.want == nil) != (err == nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s build %s: err = %v, want %v", tc.version, tc.build, err, tc.want)
		}
	}
}
