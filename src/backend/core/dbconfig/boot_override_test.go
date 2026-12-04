// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dbconfig

import (
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/db"
)

// TestResolveHonoursTheBootOverrideFirst pins the precedence the demo marker relies on: an
// override that pins a database beats MCHARBOR_DB_DRIVER, a refusal is returned, and nil is
// the ordinary boot.
func TestResolveHonoursTheBootOverrideFirst(t *testing.T) {
	t.Setenv("MCHARBOR_DB_DRIVER", "postgres")
	cfg := &config.Config{DataDir: t.TempDir()}
	pinned := db.Config{Driver: db.DriverSQLite, Path: "pinned.db"}
	var sawDir string
	got, source, err := Resolve(cfg, nil, func(dataDir string) (db.Config, bool, error) {
		sawDir = dataDir
		return pinned, true, nil
	})
	if err != nil || got.Path != pinned.Path || got.Driver != pinned.Driver || source != SourceDemo || sawDir != cfg.DataDir {
		t.Fatalf("pinning override: got (%+v, %q, %v) from dir %q", got, source, err, sawDir)
	}

	boom := errors.New("marker unreadable")
	if _, _, err := Resolve(cfg, nil, func(string) (db.Config, bool, error) { return db.Config{}, false, boom }); !errors.Is(err, boom) {
		t.Fatalf("override error = %v, want %v", err, boom)
	}

	for name, override := range map[string]BootOverride{
		"nil":      nil,
		"declines": func(string) (db.Config, bool, error) { return db.Config{}, false, nil },
	} {
		got, source, err := Resolve(cfg, nil, override)
		if err == nil && (source == SourceDemo || got.Driver != db.DriverPostgres) {
			t.Fatalf("%s override: got (%q, %q), want the environment's postgres", name, got.Driver, source)
		}
		if source == SourceDemo {
			t.Fatalf("%s override reported SourceDemo", name)
		}
	}
}
