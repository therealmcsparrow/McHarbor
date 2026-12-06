// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "testing"

// TestDataRootCLIMkdirWithABindOriginNeedsTheRootVerified is the helper's mkdir contract: with a
// host view at --bind-origin the root it creates in must be one --verify-bind proves, and it is
// created at its own path (host-root /), never through the host view.
func TestDataRootCLIMkdirWithABindOriginNeedsTheRootVerified(t *testing.T) {
	cases := [][]string{
		{"mkdir", "--root", "/srv/data", "--bind-origin", "/host"},
		{"mkdir", "--root", "/srv/data", "--bind-origin", "/host", "--verify-bind", "/srv/other"},
		{"mkdir", "--root", "/srv/data", "--host-root", "/host", "--bind-origin", "/host", "--verify-bind", "/srv/data"},
	}
	for _, args := range cases {
		fsys := newFakeDataRootFS()
		fsys.dir("/srv/data", 0, 0o755)
		fsys.dir("/srv/other", 0, 0o755)
		code, p, _ := runCLIFake(t, fsys, `{"root":"/srv/data","rel":"web"}`, args...)
		if code == 0 || p.ErrorCode == "" && code != 2 {
			t.Errorf("%v = exit %d %+v, want a refusal", args, code, p)
		}
		if info, err := fsys.lstat("/srv/data/web"); err != nil || info.Exists {
			t.Errorf("%v created the folder", args)
		}
	}
}
