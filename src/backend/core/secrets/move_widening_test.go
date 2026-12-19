// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// widenFixture: admin (r-ops) holds the role permissions but not secrets.manage_global, root holds
// them all, bob (r-rev) may view and reveal by role. r-ops gets every action on every folder named
// in full; partial folders grant r-ops view, use and manage only.
func widenFixture(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	manage := append(slices.Clone(manageKeys), rbac.PermSecretsReveal)
	all := append(slices.Clone(manage), rbac.PermSecretsManageGlobal)
	reveal := []rbac.Permission{rbac.PermSecretsView, rbac.PermSecretsReveal}
	svc, database := envFixture(t, envAuthz{
		perms: map[string]map[string][]rbac.Permission{
			"admin": {"": manage, "envAAA": manage},
			"root":  {"": all, "envAAA": all},
			"bob":   {"": reveal, "envAAA": reveal},
		},
		roles: map[string][]string{"admin": {"r-ops"}, "root": {"r-ops"}, "bob": {"r-rev"}},
	})
	if _, err := database.Exec("INSERT INTO roles (id, name) VALUES ('r-ops', 'r-ops'), ('r-rev', 'r-rev')"); err != nil {
		t.Fatal(err)
	}
	return svc, database
}

func roleGrants(role string, actions ...string) []FolderGrant {
	out := make([]FolderGrant, 0, len(actions))
	for _, a := range actions {
		out = append(out, FolderGrant{PrincipalType: "role", PrincipalID: role, Action: a})
	}
	return out
}

func setGrants(t *testing.T, svc *Service, folder string, grants ...[]FolderGrant) {
	t.Helper()
	var all []FolderGrant
	for _, g := range grants {
		all = append(all, g...)
	}
	if _, _, err := svc.SetFolderGrants(context.Background(), "root", folder, all); err != nil {
		t.Fatal(err)
	}
}

func revealedBy(t *testing.T, svc *Service, userID, id string) bool {
	t.Helper()
	sec, err := svc.ByID(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return svc.Authorize(context.Background(), AccessRequest{UserID: userID, Secret: sec, Action: ActionReveal}) == nil
}

// TestSecretMoveThatWidensSomeoneElsesAccessNeedsManageGlobal: admin holds every action on both
// folders, so the mover rule passes, but team also lets r-rev reveal. Edit and bulk refuse the move
// for admin (403 reason / skipped "widens"); root, holding secrets.manage_global, makes it and the
// gains are reported for the audit.
func TestSecretMoveThatWidensSomeoneElsesAccessNeedsManageGlobal(t *testing.T) {
	svc, database := widenFixture(t)
	ctx := context.Background()
	full := roleGrants("r-ops", "view", "use", "manage", "reveal")
	setGrants(t, svc, "vault", full)
	setGrants(t, svc, "team", full, roleGrants("r-rev", "view", "reveal"))
	placeSecret(t, database, "s1", "PROD_DB", "envAAA", "vault")
	placeSecret(t, database, "s2", "PROD_API", "envAAA", "vault")
	team := "team"

	if _, err := svc.Patch(ctx, "admin", "envAAA", "s1", PatchRequest{Group: &team}); !errors.Is(err, ErrMoveWidensAccess) {
		t.Fatalf("edit move that lets bob reveal = %v, want ErrMoveWidensAccess", err)
	}
	out, err := svc.Bulk(ctx, "admin", BulkRequest{IDs: []string{"s2"}, Folder: &team})
	if err != nil || len(out.Updated) != 0 || len(out.Skipped) != 1 || out.Skipped[0].Reason != SkipWidens {
		t.Fatalf("bulk move = %+v %v, want s2 skipped as %q", out, err, SkipWidens)
	}
	if groupIn(t, database, "s1") != "vault" || groupIn(t, database, "s2") != "vault" || revealedBy(t, svc, "bob", "s1") {
		t.Fatal("a refused move moved a secret or gave bob reveal")
	}

	moved, err := svc.Patch(ctx, "root", "envAAA", "s1", PatchRequest{Group: &team})
	if err != nil || !slices.Contains(moved.MoveWidened, "role:r-rev view,reveal") {
		t.Fatalf("root's edit move = %+v %v, want it made with role:r-rev view,reveal reported", moved, err)
	}
	out, err = svc.Bulk(ctx, "root", BulkRequest{IDs: []string{"s2"}, Folder: &team})
	if err != nil || len(out.Updated) != 1 || !slices.Contains(out.Widened["s2"], "role:r-rev view,reveal") {
		t.Fatalf("root's bulk move = %+v %v, want s2 moved with its gains reported", out, err)
	}
}

// TestSecretMoveWithinTheSameAccessNeedsNoManageGlobal: a destination granting no more than the
// source changes nobody's access, so admin moves without secrets.manage_global and nothing is
// reported.
func TestSecretMoveWithinTheSameAccessNeedsNoManageGlobal(t *testing.T) {
	svc, database := widenFixture(t)
	full := roleGrants("r-ops", "view", "use", "manage", "reveal")
	setGrants(t, svc, "vault", full)
	setGrants(t, svc, "vault2", full)
	placeSecret(t, database, "s1", "PROD_DB", "envAAA", "vault")
	dst := "vault2"
	moved, err := svc.Patch(context.Background(), "admin", "envAAA", "s1", PatchRequest{Group: &dst})
	if err != nil || len(moved.MoveWidened) != 0 {
		t.Fatalf("move between equal folders = %+v %v", moved, err)
	}
}

// TestSecretMoveRechecksGrantsInsideItsTransaction (M-10): a grant change landing after the early
// check is seen by the check on the move's own transaction, so the move is refused.
func TestSecretMoveRechecksGrantsInsideItsTransaction(t *testing.T) {
	svc, database := widenFixture(t)
	full := roleGrants("r-ops", "view", "use", "manage", "reveal")
	setGrants(t, svc, "vault", full)
	setGrants(t, svc, "team", full)
	placeSecret(t, database, "s1", "PROD_DB", "envAAA", "vault")
	// Patch reads the grants for its manage check, then for the early move check, then on its
	// transaction; the grant change lands right after the read on the transaction. Read on the
	// transaction, the stale snapshot fails the write and the retry re-checks; read outside it, the
	// write would commit on the copy read before the change.
	reads := 0
	t.Cleanup(func() { afterGateRead = nil })
	afterGateRead = func() {
		reads++
		if reads == 3 {
			setGrants(t, svc, "team", full, roleGrants("r-rev", "view", "reveal"))
		}
	}
	team := "team"
	if _, err := svc.Patch(context.Background(), "admin", "envAAA", "s1", PatchRequest{Group: &team}); !errors.Is(err, ErrMoveWidensAccess) {
		t.Fatalf("move after a concurrent widening grant = %v, want ErrMoveWidensAccess", err)
	}
	if groupIn(t, database, "s1") != "vault" {
		t.Fatal("the move went through on the stale grants")
	}
}

// TestMovesAndGrantChangesTakeTheAccessLock: on a server database every grant change, edit move,
// bulk move and folder rename writes the one access-lock row first, so they serialize on its row
// lock and a grant change cannot land between a move's check and its write. Forced on here, since
// the suite runs on SQLite.
func TestMovesAndGrantChangesTakeTheAccessLock(t *testing.T) {
	svc, database := widenFixture(t)
	orig := accessLockNeeded
	t.Cleanup(func() { accessLockNeeded = orig })
	accessLockNeeded = func() bool { return true }
	version := func() int {
		t.Helper()
		var v int
		if err := database.QueryRow("SELECT version FROM secret_access_lock WHERE id = 'folders'").Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	ctx := context.Background()
	full := roleGrants("r-ops", "view", "use", "manage", "reveal")
	steps := []struct {
		name string
		run  func() error
	}{
		{"grant change", func() error { _, _, err := svc.SetFolderGrants(ctx, "root", "vault", full); return err }},
		{"second grant change", func() error { _, _, err := svc.SetFolderGrants(ctx, "root", "vault2", full); return err }},
		{"edit move", func() error {
			placeSecret(t, database, "s1", "PROD_DB", "envAAA", "vault")
			dst := "vault2"
			_, err := svc.Patch(ctx, "admin", "envAAA", "s1", PatchRequest{Group: &dst})
			return err
		}},
		{"bulk move", func() error {
			dst := "vault"
			_, err := svc.Bulk(ctx, "admin", BulkRequest{IDs: []string{"s1"}, Folder: &dst})
			return err
		}},
		{"folder rename", func() error { _, err := svc.RenameFolder(ctx, "admin", "envAAA", "vault", "vault3"); return err }},
		{"folder delete", func() error {
			if err := svc.CreateFolder(ctx, "root", "envAAA", "empty"); err != nil {
				return err
			}
			return svc.DeleteFolder(ctx, "root", "envAAA", "empty")
		}},
	}
	for _, step := range steps {
		before := version()
		if err := step.run(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if version() <= before {
			t.Fatalf("%s did not take the folder access lock", step.name)
		}
	}
}

// TestMissingAccessLockRowFailsClosed: with the lock row gone, a grant change and a move refuse
// with ErrAccessLockMissing and change nothing, instead of running unserialized.
func TestMissingAccessLockRowFailsClosed(t *testing.T) {
	svc, database := widenFixture(t)
	full := roleGrants("r-ops", "view", "use", "manage", "reveal")
	setGrants(t, svc, "vault", full)
	setGrants(t, svc, "vault2", full)
	placeSecret(t, database, "s1", "PROD_DB", "envAAA", "vault")
	orig := accessLockNeeded
	t.Cleanup(func() { accessLockNeeded = orig })
	accessLockNeeded = func() bool { return true }
	if _, err := database.Exec("DELETE FROM secret_access_lock"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, _, err := svc.SetFolderGrants(ctx, "root", "vault", roleGrants("r-ops", "view")); !errors.Is(err, ErrAccessLockMissing) {
		t.Fatalf("grant change without the lock row = %v, want ErrAccessLockMissing", err)
	}
	dst := "vault2"
	if _, err := svc.Patch(ctx, "admin", "envAAA", "s1", PatchRequest{Group: &dst}); !errors.Is(err, ErrAccessLockMissing) {
		t.Fatalf("move without the lock row = %v, want ErrAccessLockMissing", err)
	}
	grants, err := svc.FolderGrants(ctx, "vault")
	if err != nil {
		t.Fatal(err)
	}
	if len(grants) != len(full) || groupIn(t, database, "s1") != "vault" {
		t.Fatalf("a refused write changed something: grants %v, secret in %q", grants, groupIn(t, database, "s1"))
	}
}

// TestRenameReadsGrantsInsideItsTransaction (M-10): the rename's in-transaction pass reads the
// grants on its own transaction. A widening grant committed right after that read is caught by the
// retry the stale snapshot forces, instead of the rename acting on a copy read outside it.
func TestRenameReadsGrantsInsideItsTransaction(t *testing.T) {
	svc, database := widenFixture(t)
	partial := roleGrants("r-ops", "view", "use", "manage")
	setGrants(t, svc, "vault", partial)
	setGrants(t, svc, "team", partial)
	placeSecret(t, database, "s1", "PROD_DB", "envAAA", "vault/db")
	reads := 0
	t.Cleanup(func() { afterGateRead = nil })
	afterGateRead = func() {
		reads++
		if reads == 2 { // the first read inside the rename's transaction
			setGrants(t, svc, "team", partial, roleGrants("r-rev", "view", "reveal"))
		}
	}
	if _, err := svc.RenameFolder(context.Background(), "admin", "envAAA", "vault/db", "team/db"); !errors.Is(err, ErrMoveWidensAccess) {
		t.Fatalf("rename after a concurrent widening grant = %v, want ErrMoveWidensAccess", err)
	}
	if groupIn(t, database, "s1") != "vault/db" || revealedBy(t, svc, "bob", "s1") {
		t.Fatal("the rename went through on stale grants")
	}
}
