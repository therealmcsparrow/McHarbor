// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/db"
)

// TestSealedNodeHoldsOnlyJobsThatNeedSecrets guards background work on a lone SQLite node, which is
// otherwise always leader: a held job is nobody's turn while sealed and comes back after the unseal.
func TestSealedNodeHoldsOnlyJobsThatNeedSecrets(t *testing.T) {
	database, err := db.Open(db.Config{Driver: db.DriverSQLite, Path: filepath.Join(t.TempDir(), "jobs.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Error(err)
		}
	})
	coord, err := coordinator.New(database, "node-1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := coord.Close(); err != nil {
			t.Error(err)
		}
	})
	HoldWhileSealed("test-needs-secrets")
	ctl := &Controller{state: StateSealed, changed: make(chan struct{})}
	coord.AddEligibility(JobGate(ctl))
	if coord.LeaderOf(t.Context(), "test-needs-secrets") {
		t.Fatal("a sealed node ran a job that needs secrets")
	}
	if !coord.LeaderOf(t.Context(), "test-metrics") {
		t.Fatal("a sealed node stopped a job that needs no secret")
	}
	ctl.setState(StateUnsealed, "passphrase")
	if !coord.LeaderOf(t.Context(), "test-needs-secrets") {
		t.Fatal("the held job did not come back after the unseal")
	}
}
