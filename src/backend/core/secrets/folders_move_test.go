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

// envAuthz grants permissions per user and environment ("" is the global grant) and names roles.
type envAuthz struct {
	perms map[string]map[string][]rbac.Permission
	roles map[string][]string
}

func (a envAuthz) HasPermission(_ context.Context, userID, envID string, perm rbac.Permission) (bool, error) {
	return slices.Contains(a.perms[userID][envID], perm), nil
}

func (a envAuthz) RoleIDs(_ context.Context, userID, _ string) ([]string, error) {
	return a.roles[userID], nil
}

func envFixture(t *testing.T, authz envAuthz) (*Service, *sql.DB) {
	t.Helper()
	svc, database := newTestService(t, authz)
	applySecretsModuleSchema(t, database)
	if _, err := database.Exec("INSERT INTO environments (id, name) VALUES ('envBBB', 'Other Env')"); err != nil {
		t.Fatal(err)
	}
	return svc, database
}

// placeSecret writes a secret straight into the table, in env (or global) and folder.
func placeSecret(t *testing.T, database *sql.DB, id, name, env, folder string) {
	t.Helper()
	scope := ScopeEnvironment
	var envArg any = env
	if env == "" {
		scope, envArg = ScopeGlobal, nil
	}
	var group any = folder
	if folder == "" {
		group = nil
	}
	if _, err := database.Exec(`INSERT INTO secrets (id, name, kind, group_name, scope, environment_id, scope_key, value, version, generated, system, auto_apply, created_at, updated_at)
		VALUES (?, ?, 'env', ?, ?, ?, ?, 'sealed', 1, 0, 0, 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		id, name, group, scope, envArg, "k-"+id); err != nil {
		t.Fatal(err)
	}
}

func groupIn(t *testing.T, database *sql.DB, id string) string {
	t.Helper()
	var g sql.NullString
	if err := database.QueryRow("SELECT group_name FROM secrets WHERE id = ?", id).Scan(&g); err != nil {
		t.Fatal(err)
	}
	return g.String
}

var manageKeys = []rbac.Permission{rbac.PermSecretsView, permSecretsUse, rbac.PermSecretsManage}

// TestRenameFolderChecksEachSecretAtItsOwnScope: secrets.manage at the request's environment is
// not enough; each moved secret needs it where it lives, and one refusal moves nothing.
func TestRenameFolderChecksEachSecretAtItsOwnScope(t *testing.T) {
	authz := envAuthz{perms: map[string]map[string][]rbac.Permission{"user1": {"envAAA": manageKeys}}}
	svc, database := envFixture(t, authz)
	placeSecret(t, database, "sa", "S_A", "envAAA", "team/a")
	placeSecret(t, database, "sb", "S_B", "envBBB", "team/b")
	ctx := context.Background()

	if _, err := svc.RenameFolder(ctx, "user1", "envAAA", "team", "crew"); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("rename with manage in envAAA only: %v", err)
	}
	if groupIn(t, database, "sa") != "team/a" || groupIn(t, database, "sb") != "team/b" {
		t.Fatal("a refused rename moved something")
	}
	authz.perms["user1"]["envBBB"] = manageKeys
	moved, err := svc.RenameFolder(ctx, "user1", "envAAA", "team", "crew")
	if err != nil || moved.Secrets != 2 {
		t.Fatalf("rename with manage in both: %+v %v", moved, err)
	}
	if groupIn(t, database, "sa") != "crew/a" || groupIn(t, database, "sb") != "crew/b" {
		t.Fatalf("paths after rename: %q %q", groupIn(t, database, "sa"), groupIn(t, database, "sb"))
	}
	// A global secret inside needs secrets.manage_global as well: with the global secrets.manage
	// grant and without manage_global, the refusal is the manage_global requirement.
	placeSecret(t, database, "sg", "S_G", "", "crew/g")
	authz.perms["user1"][""] = manageKeys
	if _, err := svc.RenameFolder(ctx, "user1", "envAAA", "crew", "team"); !errors.Is(err, ErrGlobalDenied) {
		t.Fatalf("rename over a global secret without manage_global: %v", err)
	}
	if groupIn(t, database, "sg") != "crew/g" || groupIn(t, database, "sa") != "crew/a" {
		t.Fatal("a refused rename moved something")
	}
}

// TestRenameFolderRefusesSystemSecrets: edit and bulk refuse a host-managed secret, so a rename
// that would carry one along is refused as a whole.
func TestRenameFolderRefusesSystemSecrets(t *testing.T) {
	authz := envAuthz{perms: map[string]map[string][]rbac.Permission{"user1": {"envAAA": manageKeys}}}
	svc, database := envFixture(t, authz)
	placeSecret(t, database, "sa", "S_A", "envAAA", "team")
	placeSecret(t, database, "sys", "S_SYS", "envAAA", "team/x")
	if _, err := database.Exec("UPDATE secrets SET system = 1 WHERE id = 'sys'"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RenameFolder(context.Background(), "user1", "envAAA", "team", "crew"); !errors.Is(err, ErrSystemImmutable) {
		t.Fatalf("rename over a system secret: %v", err)
	}
	if groupIn(t, database, "sa") != "team" {
		t.Fatal("a refused rename moved something")
	}
}

// TestRenameFolderRechecksRowsFiledDuringIt: a secret filed in the folder after the first checks
// and before the commit is moved too when the caller may manage it, and refuses the whole rename
// when they may not.
func TestRenameFolderRechecksRowsFiledDuringIt(t *testing.T) {
	authz := envAuthz{perms: map[string]map[string][]rbac.Permission{"user1": {"envAAA": manageKeys}}}
	svc, database := envFixture(t, authz)
	placeSecret(t, database, "sa", "S_A", "envAAA", "team")
	ctx := context.Background()
	t.Cleanup(func() { afterRenameChecks = nil })

	afterRenameChecks = func() { placeSecret(t, database, "late", "S_LATE", "envAAA", "team/new") }
	if _, err := svc.RenameFolder(ctx, "user1", "envAAA", "team", "crew"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if groupIn(t, database, "late") != "crew/new" {
		t.Fatalf("a secret filed during the rename stayed behind in %q", groupIn(t, database, "late"))
	}

	afterRenameChecks = func() { placeSecret(t, database, "other", "S_OTHER", "envBBB", "crew/b") }
	if _, err := svc.RenameFolder(ctx, "user1", "envAAA", "crew", "squad"); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("rename over a secret filed meanwhile in an environment the caller may not manage: %v", err)
	}
	if groupIn(t, database, "sa") != "crew" || groupIn(t, database, "other") != "crew/b" {
		t.Fatal("a refused rename moved something")
	}
}

// TestParallelFolderCreatesInTwoCasingsKeepOne: the database itself refuses a second folder whose
// case-folded path is taken, even when two creates race.
func TestParallelFolderCreatesInTwoCasingsKeepOne(t *testing.T) {
	all := append(slices.Clone(manageKeys), rbac.PermSecretsManageGlobal)
	authz := envAuthz{perms: map[string]map[string][]rbac.Permission{"admin": {"": all}}}
	svc, database := envFixture(t, authz)
	ctx := context.Background()
	errs := make(chan error, 2)
	start := make(chan struct{})
	for _, path := range []string{"OPS", "ops"} {
		go func(p string) {
			<-start
			errs <- svc.CreateFolder(ctx, "admin", "", p)
		}(path)
	}
	close(start)
	first, second := <-errs, <-errs
	oks, exists := 0, 0
	for _, err := range []error{first, second} {
		switch {
		case err == nil:
			oks++
		case errors.Is(err, ErrFolderExists):
			exists++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if oks != 1 || exists != 1 {
		t.Fatalf("created %d, refused %d; want exactly one of each", oks, exists)
	}
	var n int
	if err := database.QueryRow("SELECT COUNT(*) FROM secret_folders WHERE path_key = 'ops'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("folder rows for ops = %d (%v)", n, err)
	}
	if _, err := database.Exec("INSERT INTO secret_folders (id, path, path_key, created_at, updated_at) VALUES ('dup', 'Ops', 'ops', 'x', 'x')"); err == nil {
		t.Fatal("the database accepted a second folder with the same case-folded path")
	}
}

// TestMoveOutOfARestrictedFolderCannotWidenAccess: a user who may manage but not reveal in a
// folder cannot move a secret out of it (to the root or anywhere less restricted) and then reveal
// it; that holds for secrets.manage_global too, and by patch, bulk and rename alike.
func TestMoveOutOfARestrictedFolderCannotWidenAccess(t *testing.T) {
	all := append(slices.Clone(manageKeys), rbac.PermSecretsReveal, rbac.PermSecretsManageGlobal)
	authz := envAuthz{
		perms: map[string]map[string][]rbac.Permission{"admin": {"": all, "envAAA": all}},
		roles: map[string][]string{"admin": {"r-ops"}},
	}
	svc, database := envFixture(t, authz)
	if _, err := database.Exec("INSERT INTO roles (id, name) VALUES ('r-ops', 'r-ops')"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	grants := []FolderGrant{
		{PrincipalType: "role", PrincipalID: "r-ops", Action: "view"},
		{PrincipalType: "role", PrincipalID: "r-ops", Action: "use"},
		{PrincipalType: "role", PrincipalID: "r-ops", Action: "manage"},
	}
	if _, _, err := svc.SetFolderGrants(ctx, "admin", "vault", grants); err != nil {
		t.Fatal(err)
	}
	placeSecret(t, database, "s1", "ROOT_TOKEN", "envAAA", "vault")
	sec, err := svc.ByID(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Authorize(ctx, AccessRequest{UserID: "admin", Secret: sec, Action: ActionReveal}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("manage_global without the folder's reveal grant revealed: %v", err)
	}

	root := ""
	if _, err := svc.Patch(ctx, "admin", "envAAA", "s1", PatchRequest{Group: &root}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("patch to the root: %v", err)
	}
	out, err := svc.Bulk(ctx, "admin", BulkRequest{IDs: []string{"s1"}, Folder: &root})
	if err != nil || len(out.Updated) != 0 {
		t.Fatalf("bulk to the root: %+v %v", out, err)
	}
	if _, err := svc.RenameFolder(ctx, "admin", "envAAA", "vault", "open"); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("rename out of the restriction: %v", err)
	}
	if groupIn(t, database, "s1") != "vault" {
		t.Fatal("the secret left its folder")
	}

	// Holding every action on the folder, the move narrows nothing for this mover and is allowed.
	if _, _, err := svc.SetFolderGrants(ctx, "admin", "vault", append(grants, FolderGrant{PrincipalType: "role", PrincipalID: "r-ops", Action: "reveal"})); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Patch(ctx, "admin", "envAAA", "s1", PatchRequest{Group: &root}); err != nil {
		t.Fatalf("patch with every grant: %v", err)
	}
}

// TestFolderPathsMatchCaseInsensitivelyAndLiterally: "OPS" is the folder "ops" for access, a
// second casing never becomes a second folder, and LIKE wildcards in a path are literal.
func TestFolderPathsMatchCaseInsensitivelyAndLiterally(t *testing.T) {
	all := append(slices.Clone(manageKeys), rbac.PermSecretsReveal, rbac.PermSecretsManageGlobal)
	authz := envAuthz{perms: map[string]map[string][]rbac.Permission{"user1": {"": all}, "admin": {"": all}}}
	svc, database := envFixture(t, authz)
	ctx := context.Background()
	if _, _, err := svc.SetFolderGrants(ctx, "admin", "ops", []FolderGrant{
		{PrincipalType: "user", PrincipalID: "admin", Action: "view"},
		{PrincipalType: "user", PrincipalID: "admin", Action: "manage"},
	}); err != nil {
		t.Fatal(err)
	}
	placeSecret(t, database, "up", "UPPER_CASE", "", "OPS/db")
	placeSecret(t, database, "lit", "LITERAL", "", "a_b")
	placeSecret(t, database, "sib", "SIBLING", "", "axb")
	placeSecret(t, database, "pct", "PERCENT", "", "abc")

	listed, _, err := svc.List(ctx, ListFilter{ViewerID: "user1"}, 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(listed, func(s Secret) bool { return s.ID == "up" }) {
		t.Fatal("a different casing of a restricted folder slipped past its grants")
	}
	sec, err := svc.ByID(ctx, "up")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Authorize(ctx, AccessRequest{UserID: "user1", Secret: sec, Action: ActionView}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("Authorize on OPS/db: %v", err)
	}
	ids := func(folder string) []string {
		got, _, err := svc.List(ctx, ListFilter{ViewerID: "admin", Folder: folder}, 1, 100)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range got {
			out = append(out, s.ID)
		}
		slices.Sort(out)
		return out
	}
	for folder, want := range map[string][]string{"a_b": {"lit"}, "a%": nil, "a_c": nil, "ops": {"up"}, "OPS/DB": {"up"}} {
		if got := ids(folder); !slices.Equal(got, want) {
			t.Errorf("folder %q = %v, want %v", folder, got, want)
		}
	}
	if err := svc.CreateFolder(ctx, "admin", "", "OPS"); !errors.Is(err, ErrFolderExists) {
		t.Fatalf("creating OPS beside ops: %v", err)
	}
	var n int
	if err := database.QueryRow("SELECT COUNT(*) FROM secret_folders WHERE path_key = 'ops'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("folder objects for ops/OPS = %d (%v)", n, err)
	}
	byGroup, _, err := svc.List(ctx, ListFilter{ViewerID: "admin", Group: "ops/DB"}, 1, 100)
	if err != nil || len(byGroup) != 1 || byGroup[0].ID != "up" {
		t.Fatalf("?group= in another casing = %+v (%v)", byGroup, err)
	}
}
