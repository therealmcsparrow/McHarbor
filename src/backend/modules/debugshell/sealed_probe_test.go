// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package debugshell

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// TestShellProbeOnSealedRunsAsNobody: the /bin/sh probe before a debug-shell install runs as
// 65534:65534 on a container that mounts a sealed volume and as the image's user elsewhere. The
// removal keeps root: it runs only McHarbor's own fixed rm of the directory it installed as 0:0.
func TestShellProbeOnSealedRunsAsNobody(t *testing.T) {
	for _, sealed := range []bool{true, false} {
		h := newHarness(t)
		h.docker.sealed = sealed
		sess := h.install(t)
		if err := h.svc.End(t.Context(), sess.ID, TriggerSessionEnd); err != nil {
			t.Fatal(err)
		}
		want := ""
		if sealed {
			want = docker.UnprivilegedExecUser
		}
		var probes, removals int
		for _, e := range h.docker.execs {
			switch {
			case len(e.cmd) > 0 && e.cmd[0] == "/bin/sh":
				probes++
				if e.user != want {
					t.Errorf("sealed=%v: probe ran as %q, want %q", sealed, e.user, want)
				}
			case len(e.cmd) > 1 && e.cmd[1] == "rm":
				removals++
				if e.user != "0" {
					t.Errorf("sealed=%v: removal ran as %q, want 0", sealed, e.user)
				}
			}
		}
		if probes != 1 || removals != 1 {
			t.Fatalf("sealed=%v: %d probes, %d removals", sealed, probes, removals)
		}
	}
}
