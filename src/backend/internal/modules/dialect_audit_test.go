// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package modules

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/dialectaudit"
)

// TestModuleMigrationsHaveNoSQLiteOnlyConstructs holds every registered module migration to the
// same MySQL/MSSQL/Postgres audit core/migrations gets; the core test cannot import modules.
func TestModuleMigrationsHaveNoSQLiteOnlyConstructs(t *testing.T) {
	names, err := db.ModuleMigrations.Names()
	if err != nil {
		t.Fatalf("listing module migrations: %v", err)
	}
	if len(names) == 0 {
		t.Fatal("no module migrations are registered; the blank imports in all_gen.go are not linking any")
	}
	for _, driver := range dialectaudit.ExternalDrivers {
		t.Run(string(driver), func(t *testing.T) {
			for _, name := range names {
				body, err := db.MigrationSQL(name)
				if err != nil {
					t.Fatalf("reading %s: %v", name, err)
				}
				for _, f := range dialectaudit.Survivors(driver, body) {
					t.Errorf("%s: %s survives translation in %s:\n%s", driver, f.Construct, name, f.Statement)
				}
			}
		})
	}
}
