// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updatechannel

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

func newDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	return database
}

func on(v bool) *bool { return &v }

func TestDefaultsAreAllOff(t *testing.T) {
	s, err := Load(context.Background(), newDB(t))
	if err != nil {
		t.Fatal(err)
	}
	if s != (Settings{}) {
		t.Fatalf("fresh install must read all off, got %+v", s)
	}
	for _, p := range []Path{PathMcHarbor, PathAgents, PathPlugins} {
		if s.Allows(p, "2026.11.02-rc1") {
			t.Errorf("%s offered a prerelease by default", p)
		}
	}
}

// TestChannelMatrix: a path's switch alone decides whether its prereleases are offered, and no
// combination of switches lets a prerelease install itself.
func TestChannelMatrix(t *testing.T) {
	const pre, stable = "2026.11.02-rc1", "2026.11.02"
	for bits := range 8 {
		s := Settings{McHarborPrereleases: bits&1 != 0, AgentPrereleases: bits&2 != 0, PluginPrereleases: bits&4 != 0}
		for path, want := range map[Path]bool{PathMcHarbor: s.McHarborPrereleases, PathAgents: s.AgentPrereleases, PathPlugins: s.PluginPrereleases} {
			if got := s.Allows(path, pre); got != want {
				t.Errorf("%s %+v: Allows prerelease=%v want %v", path, s, got, want)
			}
			if !s.Allows(path, stable) {
				t.Errorf("%s: stable must always be allowed", path)
			}
		}
	}
	for _, auto := range []bool{false, true} {
		for _, v := range []string{pre, "v" + pre, "1.0.0-alpha.1"} {
			if AutoInstalls(auto, v) {
				t.Errorf("auto=%v: prerelease %s would install itself", auto, v)
			}
		}
		if got := AutoInstalls(auto, "v"+stable); got != auto {
			t.Errorf("stable auto=%v, want %v", got, auto)
		}
	}
}

func TestApplyOnlyChangesSentFields(t *testing.T) {
	ctx := context.Background()
	database := newDB(t)
	if _, _, err := Apply(ctx, database, Patch{McHarborPrereleases: on(true), AgentPrereleases: on(true)}); err != nil {
		t.Fatal(err)
	}
	before, after, err := Apply(ctx, database, Patch{PluginPrereleases: on(true)})
	if err != nil {
		t.Fatal(err)
	}
	if !before.McHarborPrereleases || !after.McHarborPrereleases || !after.AgentPrereleases || !after.PluginPrereleases || before.PluginPrereleases {
		t.Fatalf("absent fields must stay as stored: before=%+v after=%+v", before, after)
	}
	ch := Diff(before, after)
	if len(ch) != 1 || ch[0].Key != "pluginPrereleases" || ch[0].Old || !ch[0].New {
		t.Fatalf("diff lists only what changed: %+v", ch)
	}
}

// TestStaleClientKeepsNewerSwitches saves one switch from a client that read
// the state before other switches changed and asserts those switches survive.
func TestStaleClientKeepsNewerSwitches(t *testing.T) {
	ctx := context.Background()
	database := newDB(t)
	if _, _, err := Apply(ctx, database, Patch{AgentPrereleases: on(true), PluginPrereleases: on(true)}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Apply(ctx, database, Patch{McHarborPrereleases: on(true)}); err != nil {
		t.Fatal(err)
	}
	got, err := Load(ctx, database)
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{McHarborPrereleases: true, AgentPrereleases: true, PluginPrereleases: true}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}
