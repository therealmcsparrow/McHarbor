// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TestBuildRedeployerNamesAGoneCreator: a deleted or deactivated creator is a
// distinct answer, not a silent "not permitted", and a live one is checked by id.
func TestBuildRedeployerNamesAGoneCreator(t *testing.T) {
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "redeploy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Logf("closing database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('u-live', 'live', 'x')`,
		`INSERT INTO users (id, username, password_hash, is_active) VALUES ('u-off', 'off', 'x', 0)`,
		`INSERT INTO environments (id, name) VALUES ('env-a', 'a')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	r := NewBuildRedeployer(database, nil, rbac.NewService(database))
	ref := stacksc.Ref{EnvironmentID: "env-a", Name: "web"}
	ctx := context.Background()
	for _, id := range []string{"u-deleted", "u-off", "live"} {
		if ok, err := r.CanRedeploy(ctx, id, ref); ok || !errors.Is(err, stacksc.ErrCreatorUnavailable) {
			t.Fatalf("%s: ok %v err %v, want ErrCreatorUnavailable", id, ok, err)
		}
	}
	if ok, err := r.CanRedeploy(ctx, "u-live", ref); ok || err != nil {
		t.Fatalf("a live creator without stacks.manage: ok %v err %v, want false and no error", ok, err)
	}
}
