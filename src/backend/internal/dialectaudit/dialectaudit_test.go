// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dialectaudit

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

func TestSurvivorsFlagsSQLiteOnlySQL(t *testing.T) {
	body := "UPDATE x SET token = randomblob(8);\n"
	for _, driver := range ExternalDrivers {
		found := false
		for _, f := range Survivors(driver, body) {
			if f.Construct == "randomblob" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: randomblob was not reported", driver)
		}
	}
}

func TestSurvivorsAcceptsPortableSQL(t *testing.T) {
	body := "CREATE TABLE IF NOT EXISTS y (id TEXT PRIMARY KEY, created_at TEXT NOT NULL);\nCREATE INDEX IF NOT EXISTS idx_y_c ON y (created_at);\n"
	for _, driver := range []db.Driver{db.DriverPostgres, db.DriverMySQL, db.DriverMSSQL} {
		if got := Survivors(driver, body); len(got) != 0 {
			t.Errorf("%s: portable SQL reported: %v", driver, got)
		}
	}
}
