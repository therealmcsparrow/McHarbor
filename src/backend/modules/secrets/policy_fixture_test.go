// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"database/sql"
	"testing"
)

// seedApprover adds user2, an active person the two-person lock-out check can count.
func seedApprover(t *testing.T, database *sql.DB) {
	t.Helper()
	if _, err := database.Exec("INSERT INTO users (id, username, password_hash) VALUES ('user2', 'user2', 'x')"); err != nil {
		t.Fatal(err)
	}
}

// setRevealMode changes a stored policy's reveal mode directly, standing in for another admin's
// change that lands mid-request.
func setRevealMode(t *testing.T, database *sql.DB, secretID, mode string) {
	t.Helper()
	if _, err := database.Exec(`UPDATE secret_policies SET reveal_mode = ?, version = version + 1 WHERE secret_id = ?`, mode, secretID); err != nil {
		t.Fatal(err)
	}
}

// seedTwoPerson stores a two-person policy directly, as one set before the approvals module went away.
func seedTwoPerson(t *testing.T, database *sql.DB, secretID string) {
	t.Helper()
	if _, err := database.Exec(`INSERT INTO secret_policies (secret_id, reveal_mode, reveal_approvers, on_expiry, updated_at)
		VALUES (?, 'two_person', 1, 'warn', '2026-01-01T00:00:00Z')`, secretID); err != nil {
		t.Fatal(err)
	}
}
