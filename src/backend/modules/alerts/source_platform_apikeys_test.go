// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
)

func openAPIKeyAlertDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES ('u', 'owner', 'x')`); err != nil {
		t.Fatal(err)
	}
	return database
}

func observe(t *testing.T, database *sql.DB, condition string) map[string]alerting.AlertObservation {
	t.Helper()
	obs, err := (&platformSource{db: database}).Evaluate(context.Background(), alerting.EvaluateRequest{ConditionKey: condition})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]alerting.AlertObservation{}
	for _, o := range obs {
		out[o.SubjectID] = o
	}
	return out
}
