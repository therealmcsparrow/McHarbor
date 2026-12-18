// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
)

// addAPIKeysModuleColumns adds the columns the api_keys module's own migration adds in
// production; this package's tests do not link that module, so its migration is not registered.
func addAPIKeysModuleColumns(t *testing.T, database *sql.DB) {
	t.Helper()
	for _, stmt := range []string{
		`ALTER TABLE api_keys ADD COLUMN allowed_cidrs TEXT NOT NULL DEFAULT '[]'`,
		`ALTER TABLE api_keys ADD COLUMN parent_id TEXT`,
		`ALTER TABLE api_keys ADD COLUMN ephemeral INTEGER NOT NULL DEFAULT 0`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("adding api_keys module column: %v", err)
		}
	}
}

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
	addAPIKeysModuleColumns(t, database)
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

// TestAPIKeyAlertsIgnoreShortLivedKeys: an exchanged CI key expires within the hour by design;
// counting it would make the expiry alert fire on every pipeline run.
func TestAPIKeyAlertsIgnoreShortLivedKeys(t *testing.T) {
	database := openAPIKeyAlertDB(t)
	now := time.Now().UTC()
	if _, err := database.Exec(`INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix, scopes, expires_at, is_active, ephemeral, parent_id, created_at, updated_at)
		VALUES ('child', 'u', 'ci (exchanged)', 'h', 'p', '[]', ?, 1, 1, 'parent', ?, ?)`,
		now.Add(10*time.Minute).Format(time.RFC3339), now.Add(-200*24*time.Hour).Format(time.RFC3339), now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	for _, condition := range []string{conditionAPIKeyExpiring, conditionAPIKeyRotationDue} {
		if got := observe(t, database, condition); len(got) != 0 {
			t.Errorf("%s observed a short-lived key: %+v", condition, got)
		}
	}
}

// TestAPIKeyExpiryAlertSeesTheSoonestBeyondTheLimit: the 1000-row cap must keep the keys
// that expire soonest, not whichever rows the table returns first.
func TestAPIKeyExpiryAlertSeesTheSoonestBeyondTheLimit(t *testing.T) {
	database := openAPIKeyAlertDB(t)
	now := time.Now().UTC()
	tx, err := database.Begin()
	if err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO api_keys (id, user_id, name, key_hash, key_prefix, scopes, expires_at, is_active, created_at, updated_at)
		VALUES (?, 'u', ?, ?, 'p', '[]', ?, 1, ?, ?)`
	created := now.Add(-time.Hour).Format(time.RFC3339)
	for i := 0; i < 1001; i++ {
		id := fmt.Sprintf("far-%04d", i)
		if _, err := tx.Exec(insert, id, id, "h-"+id, now.Add(300*24*time.Hour).Format(time.RFC3339), created, created); err != nil {
			t.Fatal(err)
		}
	}
	// Already expired but still active: must not take a slot from a live key either.
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("gone-%d", i)
		if _, err := tx.Exec(insert, id, id, "h-"+id, now.Add(-time.Duration(i+1)*time.Hour).Format(time.RFC3339), created, created); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(insert, "soon", "soon", "h-soon", now.Add(2*24*time.Hour+time.Hour).Format(time.RFC3339), created, created); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	got := observe(t, database, conditionAPIKeyExpiring)
	if o, ok := got["soon"]; !ok || o.Value != 2 {
		t.Fatalf("the soonest-expiring key beyond 1000 others was not observed (got %d observations, soon=%+v)", len(got), o)
	}
}
