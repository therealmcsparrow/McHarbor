// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
)

// addSecretsModuleColumns adds the two lifecycle columns the secrets module's migration 183 adds
// in production; this package's tests do not link that module, so its migration is not registered.
func addSecretsModuleColumns(t *testing.T, database *sql.DB) {
	t.Helper()
	for _, stmt := range []string{
		`ALTER TABLE secrets ADD COLUMN expires_at VARCHAR(40)`,
		`ALTER TABLE secrets ADD COLUMN rotate_every_days INTEGER`,
		`CREATE TABLE secret_folders (id TEXT PRIMARY KEY, path TEXT NOT NULL UNIQUE, path_key VARCHAR(64) NOT NULL UNIQUE, created_by TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE secret_folder_grants (id TEXT PRIMARY KEY, folder_id TEXT NOT NULL, principal_type TEXT NOT NULL, principal_id TEXT NOT NULL, action TEXT NOT NULL, created_by TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("adding secrets module column: %v", err)
		}
	}
}

func insertVaultRow(t *testing.T, database *sql.DB, id string, system int, created string, expires any, every any) {
	t.Helper()
	if _, err := database.Exec(`INSERT INTO secrets (id, name, kind, scope, scope_key, value, version, generated, system, auto_apply, created_at, updated_at, expires_at, rotate_every_days)
		VALUES (?, ?, 'env', 'global', ?, 'x', 1, 0, ?, 0, ?, ?, ?, ?)`, id, "N_"+id, "k-"+id, system, created, created, expires, every); err != nil {
		t.Fatal(err)
	}
}

// TestSecretLifecycleConditions: each condition fires for its own secrets, a rotation resolves the
// due one, and a system secret never fires.
func TestSecretLifecycleConditions(t *testing.T) {
	database := openAPIKeyAlertDB(t)
	addSecretsModuleColumns(t, database)
	now := time.Now().UTC()
	old := now.AddDate(0, 0, -100).Format(time.RFC3339)
	insertVaultRow(t, database, "due", 0, old, nil, 30)
	insertVaultRow(t, database, "fresh", 0, now.Format(time.RFC3339), nil, 30)
	insertVaultRow(t, database, "soon", 0, old, now.AddDate(0, 0, 3).Format(time.RFC3339), nil)
	insertVaultRow(t, database, "gone", 0, old, now.AddDate(0, 0, -1).Format(time.RFC3339), nil)
	insertVaultRow(t, database, "sys", 1, old, now.AddDate(0, 0, -1).Format(time.RFC3339), 1)

	due := observe(t, database, conditionSecretRotationDue)
	if _, ok := due["due"]; !ok || len(due) != 1 {
		t.Fatalf("rotation due = %v", due)
	}
	expiring := observe(t, database, conditionSecretExpiring)
	if o, ok := expiring["soon"]; !ok || len(expiring) != 1 || o.Value < 2 || o.Value > 3 {
		t.Fatalf("expiring = %v", expiring)
	}
	expired := observe(t, database, conditionSecretExpired)
	if _, ok := expired["gone"]; !ok || len(expired) != 1 {
		t.Fatalf("expired = %v", expired)
	}

	// A rotation archives the old value now, which is the new rotated_at.
	if _, err := database.Exec(`INSERT INTO secret_versions (id, secret_id, version, value, created_at) VALUES ('v1', 'due', 1, 'x', ?)`, now.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	if got := observe(t, database, conditionSecretRotationDue); len(got) != 0 {
		t.Fatalf("rotation did not resolve: %v", got)
	}
}

// TestSecretAlertsNeverNameRestrictedSecrets: a secret in a folder with grants is folded into one
// "N secrets in restricted folders" subject; neither its name nor its folder reaches the channel.
func TestSecretAlertsNeverNameRestrictedSecrets(t *testing.T) {
	database := openAPIKeyAlertDB(t)
	addSecretsModuleColumns(t, database)
	now := time.Now().UTC()
	old := now.AddDate(0, 0, -100).Format(time.RFC3339)
	insertVaultRow(t, database, "open", 0, old, nil, 30)
	insertVaultRow(t, database, "hid1", 0, old, nil, 30)
	insertVaultRow(t, database, "hid2", 0, old, now.AddDate(0, 0, 2).Format(time.RFC3339), 30)
	for _, stmt := range []string{
		`UPDATE secrets SET group_name = 'Payments/core' WHERE id IN ('hid1', 'hid2')`,
		`UPDATE secrets SET group_name = 'public' WHERE id = 'open'`,
		`INSERT INTO secret_folders (id, path, path_key, created_at, updated_at) VALUES ('f1', 'payments', 'payments', 'x', 'x')`,
		`INSERT INTO secret_folder_grants (id, folder_id, principal_type, principal_id, action, created_at, updated_at) VALUES ('g1', 'f1', 'role', 'r', 'view', 'x', 'x')`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	due := observe(t, database, conditionSecretRotationDue)
	if _, ok := due["open"]; !ok || len(due) != 2 {
		t.Fatalf("rotation due = %v", due)
	}
	sum, ok := due[restrictedSubjectID]
	if !ok || sum.SubjectName != "2 secrets in restricted folders" {
		t.Fatalf("summary = %+v", sum)
	}
	for _, obs := range []map[string]alertingObs{toObs(due), toObs(observe(t, database, conditionSecretExpiring))} {
		for id, o := range obs {
			text := id + o.name + o.label + o.context
			for _, leak := range []string{"hid1", "hid2", "N_hid", "Payments", "payments"} {
				if strings.Contains(text, leak) {
					t.Errorf("observation %s leaks %q: %s", id, leak, text)
				}
			}
		}
	}
}

type alertingObs struct{ name, label, context string }

func toObs(in map[string]alerting.AlertObservation) map[string]alertingObs {
	out := map[string]alertingObs{}
	for id, o := range in {
		out[id] = alertingObs{name: o.SubjectName, label: o.ValueLabel, context: fmt.Sprint(o.Context)}
	}
	return out
}
