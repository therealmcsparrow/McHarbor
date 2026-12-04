// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// TestSBOMErrorsAreRedactedBeforeTheyAreStored: an SBOM or SPDX failure is shown to anyone
// who can read the run, so a token, a socket path or a PEM block the daemon echoed is cut
// before it reaches the run row, and the error stays bounded.
func TestSBOMErrorsAreRedactedBeforeTheyAreStored(t *testing.T) {
	svc, _ := newTestService(t)
	leak := "pull failed: Authorization: Bearer abcdefghijklmnop1234 via unix:///var/run/docker.sock " + strings.Repeat("x", 5000)
	svc.usePostBuild(PostBuild{SBOM: fakeSBOM{err: errors.New(leak)}, SPDX: &fakeSPDX{err: errors.New(leak)}})
	d := &storedDefinition{Definition: Definition{ID: "d1", BuilderEnvironmentID: "env-builder"}}
	run := &Run{ImageRefs: []string{"reg/app:1"}}
	svc.afterPush(context.Background(), d, run, &runLog{})
	for name, got := range map[string]string{"cyclonedx": run.SBOMError, "spdx": run.SPDXSBOMError} {
		if strings.Contains(got, "abcdefghijklmnop1234") || strings.Contains(got, "docker.sock") {
			t.Fatalf("%s error kept a secret: %q", name, got)
		}
		if !strings.Contains(got, "pull failed") || len(got) > 4100 {
			t.Fatalf("%s error lost its cause or is unbounded (%d bytes)", name, len(got))
		}
	}
}
