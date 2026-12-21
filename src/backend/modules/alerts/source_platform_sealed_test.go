// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"testing"
)

const sealedStorageTable = `CREATE TABLE sealed_storage_envs (env_id VARCHAR(64) PRIMARY KEY, mode VARCHAR(16) NOT NULL DEFAULT 'plain',
	root TEXT NOT NULL DEFAULT '', verified_state VARCHAR(32) NOT NULL DEFAULT '', verified_at TEXT NOT NULL DEFAULT '',
	updated_by VARCHAR(64) NOT NULL DEFAULT '', updated_at TEXT NOT NULL DEFAULT '')`

// TestSealedStorageConditionFiresOncePerOutageAndResolves: the condition reports one subject per
// TPM environment whose sealed root the monitor found unavailable, the same subject on every
// evaluation (so the engine raises one alert), and none once the monitor records the root as back.
func TestSealedStorageConditionFiresOncePerOutageAndResolves(t *testing.T) {
	database := openAPIKeyAlertDB(t)
	for _, stmt := range []string{
		sealedStorageTable,
		`INSERT INTO sealed_storage_envs (env_id, mode, root, verified_state) VALUES ('envA', 'tpm', '/sealed', 'unavailable')`,
		`INSERT INTO sealed_storage_envs (env_id, mode, root, verified_state) VALUES ('envB', 'tpm', '/sealed', 'ok')`,
		`INSERT INTO sealed_storage_envs (env_id, mode, root, verified_state) VALUES ('envC', 'plain', '', 'unavailable')`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		got := observe(t, database, conditionSealedStorageUnavailable)
		o, ok := got["envA"]
		if !ok || len(got) != 1 || !o.Active {
			t.Fatalf("evaluation %d: want exactly envA active, got %v", i, got)
		}
		if o.Context["environment"] != "envA" {
			t.Fatalf("context %v", o.Context)
		}
	}
	if _, err := database.Exec(`UPDATE sealed_storage_envs SET verified_state = 'ok' WHERE env_id = 'envA'`); err != nil {
		t.Fatal(err)
	}
	if got := observe(t, database, conditionSealedStorageUnavailable); len(got) != 0 {
		t.Fatalf("a restored root must resolve the alert: %v", got)
	}
}

func TestSealedStorageRuleSeededOnceAndNotRecreated(t *testing.T) {
	db := openSeedDB(t)
	svc := NewService(db)
	for i := 0; i < 3; i++ {
		if err := svc.SeedSealedStorageRule(context.Background()); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
	q := `SELECT COUNT(*) FROM alerts WHERE source_type = 'platform' AND condition_key = 'sealed_storage_unavailable' AND enabled = 1 AND send_in_app = 1 AND notify_on_recovery = 1`
	if n := countRows(t, db, q); n != 1 {
		t.Fatalf("want one enabled in-app rule, got %d", n)
	}
	if _, err := db.Exec(`DELETE FROM alerts`); err != nil {
		t.Fatal(err)
	}
	if err := svc.SeedSealedStorageRule(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, db, `SELECT COUNT(*) FROM alerts`); n != 0 {
		t.Fatalf("a deleted rule must stay deleted, got %d", n)
	}
}
