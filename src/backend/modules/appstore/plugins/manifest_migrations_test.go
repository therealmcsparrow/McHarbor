// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"sort"
	"strings"
	"testing"
)

// TestMigrationsRunFromTheFolderNotTheManifestList pins that the installer applies every
// migrations/*.sql the tarball carries, whether or not plugin.yaml lists it under
// contributes.migrations, and that an update then runs only the file the ledger has not seen.
func TestMigrationsRunFromTheFolderNotTheManifestList(t *testing.T) {
	f := newUpgradeFixture(t)
	listsOnlyTheFirst := "contributes:\n  migrations:\n    - \"migrations/0001_a.sql\"\n"
	carried := map[string]string{
		"migrations/0001_a.sql": "CREATE TABLE plugin_comm_up_a (id TEXT);",
		"migrations/0002_b.sql": "ALTER TABLE plugin_comm_up_a ADD COLUMN b TEXT NOT NULL DEFAULT '';",
		"migrations/0003_c.sql": "CREATE TABLE plugin_comm_up_c (id TEXT);",
	}
	if _, err := f.inst.Uninstall(f.ctx, upgradeSlug, UninstallOptions{PurgeData: true}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.inst.Install(f.ctx, Source{Tarball: tarballWith(t, "2026.10.02", listsOnlyTheFirst, carried), AllowUnsigned: true}, nil); err != nil {
		t.Fatalf("install: %v", err)
	}
	if got := ledger(t, f); got != "0001_a.sql,0002_b.sql,0003_c.sql" {
		t.Fatalf("ledger after install = %q, want every carried file", got)
	}
	if _, err := f.inst.db.ExecContext(f.ctx, `INSERT INTO plugin_comm_up_a (id, b) VALUES ('x', 'y')`); err != nil {
		t.Fatalf("0002 (unlisted) did not run: %v", err)
	}
	if _, err := f.inst.db.ExecContext(f.ctx, `INSERT INTO plugin_comm_up_c (id) VALUES ('x')`); err != nil {
		t.Fatalf("0003 (unlisted) did not run: %v", err)
	}

	carried["migrations/0004_d.sql"] = "CREATE TABLE plugin_comm_up_d (id TEXT);"
	if _, err := f.h.upgrade(f.ctx, upgradeSlug, Source{Tarball: tarballWith(t, "2026.10.03", listsOnlyTheFirst, carried), AllowUnsigned: true}, nil); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got := ledger(t, f); got != "0001_a.sql,0002_b.sql,0003_c.sql,0004_d.sql" {
		t.Fatalf("ledger after update = %q", got)
	}
	var kept string
	if err := f.inst.db.QueryRowContext(f.ctx, `SELECT b FROM plugin_comm_up_a WHERE id = 'x'`).Scan(&kept); err != nil || kept != "y" {
		t.Fatalf("update re-ran an applied migration or lost its row: %q %v", kept, err)
	}
}

func ledger(t *testing.T, f *upgradeFixture) string {
	t.Helper()
	applied, err := f.inst.appliedMigrations(f.ctx, upgradeSlug)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(applied))
	for n := range applied {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, ",")
}
