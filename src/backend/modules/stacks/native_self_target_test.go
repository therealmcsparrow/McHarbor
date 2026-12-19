// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"testing"
)

// On a native install McHarbor runs on the host, so /proc/self/mountinfo lists every running
// container's mounts. Reading container ids out of it made every stack look like McHarbor's
// own, and a stack update then went to the self-update helper, which fails natively.
func TestNativeInstallClaimsNoContainerAsItsOwn(t *testing.T) {
	prev := runningInContainer
	runningInContainer = func() bool { return false }
	t.Cleanup(func() { runningInContainer = prev })

	if got := currentContainerIDCandidates(); len(got) != 0 {
		t.Fatalf("currentContainerIDCandidates() = %v, want none outside a container", got)
	}
	if got := currentContainerInspectCandidates(); len(got) != 0 {
		t.Fatalf("currentContainerInspectCandidates() = %v, want none outside a container", got)
	}

	// No Docker pool: a native install must answer without asking the daemon.
	s := &Service{}
	self, err := s.stackTargetsSelf(context.Background(), "local", &Stack{Name: "piper", ProjectPath: "/opt/stacks/piper"})
	if err != nil || self {
		t.Fatalf("stackTargetsSelf() = %v, %v; want false, nil outside a container", self, err)
	}
}
