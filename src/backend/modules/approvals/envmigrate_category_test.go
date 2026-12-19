// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import "testing"

func TestEnvironmentMigrateHoldsStartAndBothCommits(t *testing.T) {
	for _, p := range []string{"/envmigrate/m1/start", "/envmigrate/m1/commit/containers", "/envmigrate/m1/commit/volumes"} {
		g, params := matchRoute("POST", p)
		if g == nil || g.Category != CategoryEnvironmentMigrate || params["id"] != "m1" {
			t.Fatalf("POST %s matched %+v; want environment.migrate on m1", p, g)
		}
	}
	for _, p := range []string{"/envmigrate/m1/pause", "/envmigrate/plan"} {
		if g, _ := matchRoute("POST", p); g != nil {
			t.Fatalf("POST %s must not be held, matched %s", p, g.Category)
		}
	}
	if !KnownCategory(CategoryEnvironmentMigrate) {
		t.Fatal("environment.migrate must be a known category")
	}
}
