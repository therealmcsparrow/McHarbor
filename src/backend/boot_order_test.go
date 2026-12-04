// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSeedRunsAfterTheMySQLTimeColumnsAreKnown guards the boot order: the alert
// seed writes RFC3339 timestamps, which MySQL refuses until its DATETIME columns are loaded.
func TestSeedRunsAfterTheMySQLTimeColumnsAreKnown(t *testing.T) {
	raw, err := os.ReadFile("platform.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	load := strings.Index(src, "sqldialect.LoadMySQLTimeColumns(")
	for _, call := range []string{"alertsService.SeedDefaultRules(", "alerts.WireHostFSThresholds("} {
		at := strings.Index(src, call)
		if load < 0 || at < 0 {
			t.Fatalf("expected both %q and LoadMySQLTimeColumns in platform.go", call)
		}
		if at < load {
			t.Errorf("%s runs before sqldialect.LoadMySQLTimeColumns", call)
		}
	}
}

// TestMainWiresMergeInvalidation fails when the platform stops subscribing the environment
// invalidation, which would leave alert state and host-fs readings stale after a merge.
func TestMainWiresMergeInvalidation(t *testing.T) {
	raw, err := os.ReadFile("platform.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "metrics.SubscribeEnvironmentInvalidation(p.bus, alerts.DropAllStates)") {
		t.Fatal("platform.go must call metrics.SubscribeEnvironmentInvalidation(p.bus, alerts.DropAllStates)")
	}
}

// TestMainWiresDeleteInvalidation fails when the environments module stops publishing on the
// production bus, which would leave a deleted environment's host-fs tracker entry behind.
func TestMainWiresDeleteInvalidation(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("modules", "environments", "module.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Mount(app, r.Hooks())") {
		t.Fatal("the environments module must mount with the host's production bus")
	}
}
