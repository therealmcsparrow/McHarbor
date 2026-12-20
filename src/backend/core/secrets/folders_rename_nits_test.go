// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// renameFixtureWith gives admin the role permissions (secrets.manage_global only when global is
// set) and the role r-ops, and grants r-ops view, use and manage (never reveal) on folder.
func renameFixtureWith(t *testing.T, folder string, global bool) (*Service, func(string) string) {
	t.Helper()
	all := append(slices.Clone(manageKeys), rbac.PermSecretsReveal)
	if global {
		all = append(all, rbac.PermSecretsManageGlobal)
	}
	authz := envAuthz{
		perms: map[string]map[string][]rbac.Permission{"admin": {"": all, "envAAA": all}},
		roles: map[string][]string{"admin": {"r-ops"}},
	}
	svc, database := envFixture(t, authz)
	if _, err := database.Exec("INSERT INTO roles (id, name) VALUES ('r-ops', 'r-ops')"); err != nil {
		t.Fatal(err)
	}
	grants := []FolderGrant{
		{PrincipalType: "role", PrincipalID: "r-ops", Action: "view"},
		{PrincipalType: "role", PrincipalID: "r-ops", Action: "use"},
		{PrincipalType: "role", PrincipalID: "r-ops", Action: "manage"},
	}
	if _, _, err := svc.SetFolderGrants(context.Background(), "admin", folder, grants); err != nil {
		t.Fatal(err)
	}
	return svc, func(id string) string { return groupIn(t, database, id) }
}

// TestRenameCarryingItsRestrictionNeedsOnlyManage: renaming a restricted folder takes its grants
// along, so manage on it is enough; the secret inside stays exactly as restricted as it was.
func TestRenameCarryingItsRestrictionNeedsOnlyManage(t *testing.T) {
	svc, group := renameFixtureWith(t, "vault", false)
	ctx := context.Background()
	if err := svc.CreateFolder(ctx, "admin", "envAAA", "vault/db"); err != nil {
		t.Fatal(err)
	}
	placeSecretIn(t, svc, "s1", "ROOT_TOKEN", "vault/db")
	if _, err := svc.RenameFolder(ctx, "admin", "envAAA", "vault", "open"); err != nil {
		t.Fatalf("renaming a folder the mover manages, carrying its grants: %v", err)
	}
	if group("s1") != "open/db" {
		t.Fatalf("secret is in %q, want open/db", group("s1"))
	}
	sec, err := svc.ByID(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Authorize(ctx, AccessRequest{UserID: "admin", Secret: sec, Action: ActionReveal}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("after the rename the folder's restriction was lost: reveal = %v", err)
	}
}

// TestRenameOutOfARestrictedParentStillCannotWiden: a subfolder leaving a restricted parent whose
// grants do not travel would gain everyone (the mover included) access, so without
// secrets.manage_global it is refused and nothing moves.
func TestRenameOutOfARestrictedParentStillCannotWiden(t *testing.T) {
	svc, group := renameFixtureWith(t, "team", false)
	ctx := context.Background()
	placeSecretIn(t, svc, "s1", "ROOT_TOKEN", "team/db")
	if _, err := svc.RenameFolder(ctx, "admin", "envAAA", "team/db", "db"); !errors.Is(err, ErrMoveWidensAccess) {
		t.Fatalf("renaming out of the restricted parent = %v, want ErrMoveWidensAccess", err)
	}
	if group("s1") != "team/db" {
		t.Fatalf("secret moved to %q on a refused rename", group("s1"))
	}
	if _, err := svc.RenameFolder(ctx, "admin", "envAAA", "team/db", "team/data"); err != nil {
		t.Fatalf("renaming inside the same restriction: %v", err)
	}
}

// TestRenameThatWidensSomeoneElsesAccessNeedsManageGlobal is the review's probe: vault grants r-ops
// view/use/manage; team grants r-ops manage and r-rev view and reveal. Moving vault/db under team
// changes nothing for the mover (r-ops) but would let bob (r-rev) reveal the secret. Without
// secrets.manage_global the rename is refused with ErrMoveWidensAccess and nothing moves; with it
// the rename goes through and reports who gained what, for the warning audit.
func TestRenameThatWidensSomeoneElsesAccessNeedsManageGlobal(t *testing.T) {
	manage := append(slices.Clone(manageKeys), rbac.PermSecretsReveal)
	all := append(slices.Clone(manage), rbac.PermSecretsManageGlobal)
	reveal := []rbac.Permission{rbac.PermSecretsView, rbac.PermSecretsReveal}
	authz := envAuthz{
		perms: map[string]map[string][]rbac.Permission{
			"admin": {"": manage, "envAAA": manage},
			"root":  {"": all, "envAAA": all},
			"bob":   {"": reveal, "envAAA": reveal},
		},
		roles: map[string][]string{"admin": {"r-ops"}, "root": {"r-ops"}, "bob": {"r-rev"}},
	}
	svc, database := envFixture(t, authz)
	if _, err := database.Exec("INSERT INTO roles (id, name) VALUES ('r-ops', 'r-ops'), ('r-rev', 'r-rev')"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	grant := func(folder string, grants ...FolderGrant) {
		t.Helper()
		if err := svc.CreateFolder(ctx, "root", "envAAA", folder); err != nil && !errors.Is(err, ErrFolderExists) {
			t.Fatal(err)
		}
		if _, _, err := svc.SetFolderGrants(ctx, "root", folder, grants); err != nil {
			t.Fatal(err)
		}
	}
	grant("vault",
		FolderGrant{PrincipalType: "role", PrincipalID: "r-ops", Action: "view"},
		FolderGrant{PrincipalType: "role", PrincipalID: "r-ops", Action: "use"},
		FolderGrant{PrincipalType: "role", PrincipalID: "r-ops", Action: "manage"})
	grant("team",
		FolderGrant{PrincipalType: "role", PrincipalID: "r-ops", Action: "manage"},
		FolderGrant{PrincipalType: "role", PrincipalID: "r-rev", Action: "view"},
		FolderGrant{PrincipalType: "role", PrincipalID: "r-rev", Action: "reveal"})
	placeSecret(t, database, "s1", "PROD_DB", "envAAA", "vault/db")
	bobReveals := func() bool {
		t.Helper()
		sec, err := svc.ByID(ctx, "s1")
		if err != nil {
			t.Fatal(err)
		}
		return svc.Authorize(ctx, AccessRequest{UserID: "bob", Secret: sec, Action: ActionReveal}) == nil
	}
	if bobReveals() {
		t.Fatal("bob reveals before the rename")
	}

	if _, err := svc.RenameFolder(ctx, "admin", "envAAA", "vault/db", "team/db"); !errors.Is(err, ErrMoveWidensAccess) {
		t.Fatalf("a manage-only rename that lets bob reveal = %v, want ErrMoveWidensAccess", err)
	}
	if groupIn(t, database, "s1") != "vault/db" || bobReveals() {
		t.Fatal("the refused rename moved the secret or gave bob reveal")
	}

	res, err := svc.RenameFolder(ctx, "root", "envAAA", "vault/db", "team/db")
	if err != nil {
		t.Fatalf("the same rename by a secrets.manage_global holder: %v", err)
	}
	if !slices.Contains(res.Widened, "role:r-rev view,reveal") {
		t.Fatalf("widened = %v, want role:r-rev view,reveal listed for the audit", res.Widened)
	}
}

// TestRenameMatchedAtTheDestinationNeedsNoManageGlobal: when the folders above the new path grant
// no more than the ones left behind, the rename changes nobody's access and manage is enough.
func TestRenameMatchedAtTheDestinationNeedsNoManageGlobal(t *testing.T) {
	svc, group := renameFixtureWith(t, "vault", false)
	ctx := context.Background()
	if _, _, err := svc.SetFolderGrants(ctx, "admin", "safe", []FolderGrant{{PrincipalType: "role", PrincipalID: "r-ops", Action: "manage"}}); err != nil {
		t.Fatal(err)
	}
	placeSecretIn(t, svc, "s1", "ROOT_TOKEN", "vault/db")
	res, err := svc.RenameFolder(ctx, "admin", "envAAA", "vault/db", "safe/db")
	if err != nil || len(res.Widened) != 0 || group("s1") != "safe/db" {
		t.Fatalf("rename under a narrower parent = %+v %v (secret in %q), want a plain move", res, err, group("s1"))
	}
}

// placeSecretIn files a fresh environment secret in folder.
func placeSecretIn(t *testing.T, svc *Service, id, name, folder string) {
	t.Helper()
	placeSecret(t, svc.db, id, name, "envAAA", folder)
}
