// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db_test

import (
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/dialectaudit"
)

// TestNoSQLiteOnlyConstructsSurviveTranslation reports every SQLite-only construct left in the
// core migration corpus in one pass; module migrations are audited in internal/modules.
func TestNoSQLiteOnlyConstructsSurviveTranslation(t *testing.T) {
	names, err := db.MigrationNames()
	if err != nil {
		t.Fatalf("listing migrations: %v", err)
	}
	for _, driver := range dialectaudit.ExternalDrivers {
		t.Run(string(driver), func(t *testing.T) {
			reported := map[string]int{}
			for _, name := range names {
				if strings.Contains(name, "/") {
					continue
				}
				body, err := db.MigrationSQL(name)
				if err != nil {
					t.Fatalf("reading %s: %v", name, err)
				}
				for _, f := range dialectaudit.Survivors(driver, body) {
					if reported[f.Construct] < 3 {
						t.Errorf("%s: %s survives translation in %s:\n%s", driver, f.Construct, name, f.Statement)
					}
					reported[f.Construct]++
				}
			}
			for name, count := range reported {
				if count > 3 {
					t.Logf("%s: %s appears %d more times", driver, name, count-3)
				}
			}
		})
	}
}
