// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// applySecretsModuleSchema runs the secrets module's own migration 183, which this package's tests
// cannot register (the module imports this package). Reading the file keeps the test on the real DDL.
func applySecretsModuleSchema(t *testing.T, database *sql.DB) {
	t.Helper()
	for _, file := range []string{"183_secret_lifecycle_folders.sql", "186_secret_move_reviews.sql", "187_secret_access_lock.sql"} {
		applyMigrationFile(t, database, file)
	}
}

// applyMigrationFile runs one of the secrets module's migrations, statement by statement.
func applyMigrationFile(t *testing.T, database *sql.DB, file string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "modules", "secrets", "migrations", file))
	if err != nil {
		t.Fatalf("reading migration %s: %v", file, err)
	}
	for _, stmt := range strings.Split(string(raw), ";") {
		lines := []string{}
		for _, line := range strings.Split(stmt, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "--") {
				lines = append(lines, line)
			}
		}
		if body := strings.TrimSpace(strings.Join(lines, "\n")); body != "" {
			if _, err := database.Exec(body); err != nil {
				t.Fatalf("applying migration %s: %v\n%s", file, err, body)
			}
		}
	}
}

// roleAuthz grants permissions per user (in every environment) and names each user's roles.
type roleAuthz struct {
	perms map[string][]rbac.Permission
	roles map[string][]string
}

func (a roleAuthz) HasPermission(_ context.Context, userID, _ string, perm rbac.Permission) (bool, error) {
	return slices.Contains(a.perms[userID], perm), nil
}

func (a roleAuthz) RoleIDs(_ context.Context, userID, _ string) ([]string, error) {
	return a.roles[userID], nil
}

// everything is the full secrets key set a test user can hold.
var everything = []rbac.Permission{rbac.PermSecretsView, permSecretsUse, rbac.PermSecretsManage, rbac.PermSecretsReveal, rbac.PermSecretsManageGlobal}

// folderFixture is a vault with folders: "ops" restricted to role r-ops (view, use, manage),
// "ops/db" further restricted to user1 for every action, "open" with no grants.
func folderFixture(t *testing.T, authz roleAuthz) (*Service, *sql.DB) {
	t.Helper()
	svc, database := newTestService(t, authz)
	applySecretsModuleSchema(t, database)
	for _, id := range []string{"r-ops", "r-dev"} {
		if _, err := database.Exec("INSERT INTO roles (id, name) VALUES (?, ?)", id, id); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	if _, _, err := svc.SetFolderGrants(ctx, "admin", "ops", []FolderGrant{
		{PrincipalType: "role", PrincipalID: "r-ops", Action: "view"},
		{PrincipalType: "role", PrincipalID: "r-ops", Action: "use"},
		{PrincipalType: "role", PrincipalID: "r-ops", Action: "manage"},
	}); err != nil {
		t.Fatal(err)
	}
	var all []FolderGrant
	for _, a := range Actions() {
		all = append(all, FolderGrant{PrincipalType: "user", PrincipalID: "user1", Action: string(a)})
	}
	if _, _, err := svc.SetFolderGrants(ctx, "admin", "ops/db", all); err != nil {
		t.Fatal(err)
	}
	return svc, database
}

// insertSecret files a global secret straight into folder, bypassing the create-time folder check.
func insertSecret(t *testing.T, svc *Service, database *sql.DB, name, folder string) *Secret {
	t.Helper()
	sec, _, err := svc.Create(context.Background(), "admin", "", CreateRequest{Name: name, Scope: ScopeGlobal, Value: "value-" + name})
	if err != nil {
		t.Fatal(err)
	}
	if folder != "" {
		if _, err := database.Exec("UPDATE secrets SET group_name = ? WHERE id = ?", folder, sec.ID); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.ByID(context.Background(), sec.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestValidateFolderPath(t *testing.T) {
	ok := []string{"", "prod", "prod/db", "a/b/c/d", "Team A/db-1.main", strings.Repeat("x", 32)}
	bad := []string{"a/b/c/d/e", "/x", "x//y", "-x", "x/%", "x/_y", "a b/" + strings.Repeat("y", 33), strings.Repeat("a/", 31) + "a"}
	for _, p := range ok {
		if err := ValidateFolderPath(p); err != nil {
			t.Errorf("%q refused: %v", p, err)
		}
	}
	for _, p := range bad {
		if err := ValidateFolderPath(p); !errors.Is(err, ErrFolderInvalid) {
			t.Errorf("%q accepted", p)
		}
	}
	if got := NormalizeFolderPath(" /prod / db/ "); got != "prod/db" {
		t.Errorf("normalize = %q", got)
	}
	if got := FolderAncestors("a/b/c"); !slices.Equal(got, []string{"a", "a/b", "a/b/c"}) {
		t.Errorf("ancestors = %v", got)
	}
}

// TestAuthorizeFolderGrants pins the access rule: role grant AND every restricted folder on the
// path; a folder grant never widens what the role grant allows; no grants means plain RBAC.
func TestAuthorizeFolderGrants(t *testing.T) {
	authz := roleAuthz{
		perms: map[string][]rbac.Permission{
			"user1": everything,
			"user2": everything,
			"admin": everything,
			// user3 holds r-ops but no secrets keys: a folder grant must not lift that.
			"user3": nil,
		},
		roles: map[string][]string{"user1": {"r-ops"}, "user2": {"r-ops"}, "user3": {"r-ops"}, "admin": {"r-dev"}},
	}
	svc, database := folderFixture(t, authz)
	ctx := context.Background()
	open := insertSecret(t, svc, database, "OPEN_ONE", "open")
	root := insertSecret(t, svc, database, "ROOT_ONE", "")
	ops := insertSecret(t, svc, database, "OPS_ONE", "ops")
	opsDB := insertSecret(t, svc, database, "OPS_DB", "ops/db")
	opsDeep := insertSecret(t, svc, database, "OPS_DEEP", "ops/other/deep")

	cases := []struct {
		user   string
		sec    *Secret
		action Action
		want   bool
	}{
		{"admin", open, ActionReveal, true},
		{"admin", root, ActionManage, true},
		{"admin", ops, ActionView, false}, // r-dev is not granted on ops
		{"user2", ops, ActionUse, true},
		{"user2", ops, ActionReveal, false}, // ops grants no reveal
		{"user2", opsDeep, ActionManage, true},
		{"user2", opsDB, ActionView, false},   // ops/db narrows to user1
		{"user1", opsDB, ActionReveal, false}, // ops (an ancestor) grants no reveal
		{"user1", opsDB, ActionUse, true},
		{"user3", ops, ActionView, false}, // folder grant, no role grant
		{"user3", open, ActionView, false},
		{"", ops, ActionView, false},
	}
	for _, c := range cases {
		err := svc.Authorize(ctx, AccessRequest{UserID: c.user, Secret: c.sec, Action: c.action})
		if got := err == nil; got != c.want {
			t.Errorf("%s %s on %s: allowed=%v want %v (%v)", c.user, c.action, c.sec.Name, got, c.want, err)
		}
		if err != nil && !errors.Is(err, ErrAccessDenied) {
			t.Errorf("%s %s on %s: unexpected error %v", c.user, c.action, c.sec.Name, err)
		}
	}
}

// TestNoPathReachesAHiddenFolder is the property the CEO decision demands: for every user and
// every secret, a path that lists, reads, links, approves, resolves for a person or bulk-edits a
// secret answers exactly as Authorize does, so nothing reaches a secret in a folder whose grant
// the caller lacks.
func TestNoPathReachesAHiddenFolder(t *testing.T) {
	authz := roleAuthz{
		perms: map[string][]rbac.Permission{"user1": everything, "user2": everything, "admin": everything},
		roles: map[string][]string{"user1": {"r-ops"}, "user2": {"r-dev"}, "admin": {"r-ops"}},
	}
	svc, database := folderFixture(t, authz)
	ctx := context.Background()
	var secs []*Secret
	for _, f := range []struct{ name, folder string }{
		{"P_ROOT", ""}, {"P_OPEN", "open"}, {"P_OPEN_SUB", "open/sub"}, {"P_OPS", "ops"},
		{"P_OPS_DB", "ops/db"}, {"P_OPS_DB_X", "ops/db/x"}, {"P_OPSX", "opsx"}, {"P_OPS_US", "ops_us"},
	} {
		secs = append(secs, insertSecret(t, svc, database, f.name, f.folder))
	}
	linkCatalog = func() []LegacyColumn { return testLinkCatalog }
	t.Cleanup(func() { linkCatalog = LegacyCatalog })
	if _, err := database.Exec(`CREATE TABLE link_rows (id TEXT PRIMARY KEY, password TEXT NOT NULL DEFAULT '', password_secret_id TEXT)`); err != nil {
		t.Fatal(err)
	}

	for _, user := range []string{"user1", "user2", "admin"} {
		listed, _, err := svc.List(ctx, ListFilter{ViewerID: user}, 1, 1000)
		if err != nil {
			t.Fatal(err)
		}
		folders, err := svc.ListFolders(ctx, user, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, sec := range secs {
			canView := svc.Authorize(ctx, AccessRequest{UserID: user, Secret: sec, Action: ActionView}) == nil
			canUse := svc.Authorize(ctx, AccessRequest{UserID: user, Secret: sec, Action: ActionUse}) == nil
			canManage := svc.Authorize(ctx, AccessRequest{UserID: user, Secret: sec, Action: ActionManage}) == nil

			inList := slices.ContainsFunc(listed, func(s Secret) bool { return s.ID == sec.ID })
			if inList != canView {
				t.Errorf("%s list %s: listed=%v view=%v", user, sec.Name, inList, canView)
			}
			if f := groupOf(sec); f != "" {
				inTree := slices.ContainsFunc(folders, func(fo Folder) bool { return fo.Path == f })
				if inTree != canView {
					t.Errorf("%s folder tree %s: shown=%v view=%v", user, f, inTree, canView)
				}
			}
			usage, err := svc.VisibleUsage(ctx, user, []Usage{{SecretID: sec.ID, Name: sec.Name}})
			if err != nil {
				t.Fatal(err)
			}
			if (len(usage) == 1) != canView {
				t.Errorf("%s usage %s: shown=%v view=%v", user, sec.Name, len(usage) == 1, canView)
			}

			// Save-time approval, as the signed-in user.
			uctx := context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: user})
			res := ReferenceTarget{Type: "stack", ID: "stack-" + user + sec.Name, Name: "s"}
			err = svc.ApproveReferences(uctx, res, map[string]string{"F": "${secret:" + sec.Name + "}"}, nil)
			var denied *ReferenceDeniedError
			if approved := err == nil; approved != canUse || (err != nil && !errors.As(err, &denied)) {
				t.Errorf("%s approve %s: err=%v use=%v", user, sec.Name, err, canUse)
			}

			// A credential link.
			row := "row-" + user + "-" + sec.Name
			if _, err := database.Exec("INSERT INTO link_rows (id) VALUES (?)", row); err != nil {
				t.Fatal(err)
			}
			err = svc.CheckLink(ctx, user, LinkTarget{Table: "link_rows", RowID: row, Field: "password"}, sec.ID)
			if linked := err == nil; linked != canUse || (err != nil && !errors.Is(err, ErrLinkScopeDenied)) {
				t.Errorf("%s link %s: err=%v use=%v", user, sec.Name, err, canUse)
			}

			// A resolve on a person's behalf (the plugin path).
			_, err = svc.ResolveValue(ctx, "${secret:"+sec.Name+"}", ResolveScope{ActingUserID: user}, "F")
			if resolved := err == nil; resolved != canUse || (err != nil && !errors.Is(err, ErrNotFound)) {
				t.Errorf("%s resolve %s: err=%v use=%v", user, sec.Name, err, canUse)
			}

			// A bulk tag: managed rows change, hidden rows read as not found.
			out, err := svc.Bulk(ctx, user, BulkRequest{IDs: []string{sec.ID}, AddTags: []string{"t-" + user}})
			if err != nil {
				t.Fatal(err)
			}
			if (len(out.Updated) == 1) != canManage {
				t.Errorf("%s bulk %s: updated=%v manage=%v", user, sec.Name, out.Updated, canManage)
			}
			if !canView && (len(out.Skipped) != 1 || out.Skipped[0].Reason != SkipNotFound) {
				t.Errorf("%s bulk %s: a hidden row must read as not found, got %+v", user, sec.Name, out.Skipped)
			}

			// A metadata patch through the service.
			desc := "d-" + user
			_, err = svc.Patch(ctx, user, "", sec.ID, PatchRequest{Description: &desc})
			if patched := err == nil; patched != canManage {
				t.Errorf("%s patch %s: err=%v manage=%v", user, sec.Name, err, canManage)
			}
		}
	}
}

// testLinkCatalog is one linkable column on a throwaway table, for the link half of the property.
var testLinkCatalog = []LegacyColumn{{Table: "link_rows", IDColumn: "id", ValueColumn: "password", SecretIDColumn: "password_secret_id", Linkable: true}}

func TestMoveBetweenFoldersNeedsManageOnBoth(t *testing.T) {
	authz := roleAuthz{
		perms: map[string][]rbac.Permission{"user2": everything, "admin": everything},
		roles: map[string][]string{"user2": {"r-ops"}},
	}
	svc, database := folderFixture(t, authz)
	ctx := context.Background()
	open := insertSecret(t, svc, database, "MOVE_ME", "open")
	ops := insertSecret(t, svc, database, "IN_OPS", "ops")

	into := "ops/db" // user2 lacks manage there
	if _, err := svc.Patch(ctx, "user2", "", open.ID, PatchRequest{Group: &into}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("move into a folder without manage: %v", err)
	}
	ok := "ops/new"
	if _, err := svc.Patch(ctx, "user2", "", open.ID, PatchRequest{Group: &ok}); err != nil {
		t.Fatalf("move with manage on both: %v", err)
	}
	if _, err := svc.Patch(ctx, "user2", "", ops.ID, PatchRequest{Group: &into}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("move out of ops into ops/db: %v", err)
	}
	// A folder rename needs manage on the folder and its new parent only: ops/db's grants travel
	// with it, so user2 can still not manage what lands in elsewhere/db.
	if _, err := svc.RenameFolder(ctx, "user2", "", "ops", "elsewhere"); err != nil {
		t.Fatalf("renaming ops with manage on it: %v", err)
	}
	moved, err := svc.ByID(ctx, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	if groupOf(moved) != "elsewhere/new" {
		t.Fatalf("the secret in ops/new is in %q after the rename", groupOf(moved))
	}
	if err := svc.CreateFolder(ctx, "user2", "", "elsewhere/db/x"); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("ops/db's restriction did not travel to elsewhere/db: %v", err)
	}
}

func TestFolderDeleteOnlyWhenEmpty(t *testing.T) {
	authz := roleAuthz{perms: map[string][]rbac.Permission{"user1": everything, "admin": everything}, roles: map[string][]string{"user1": {"r-ops"}}}
	svc, database := folderFixture(t, authz)
	ctx := context.Background()
	if err := svc.DeleteFolder(ctx, "user1", "", "ops"); !errors.Is(err, ErrFolderNotEmpty) {
		t.Fatalf("ops holds ops/db: %v", err)
	}
	sec := insertSecret(t, svc, database, "IN_DB", "ops/db")
	if err := svc.DeleteFolder(ctx, "user1", "", "ops/db"); !errors.Is(err, ErrFolderNotEmpty) {
		t.Fatalf("ops/db holds a secret: %v", err)
	}
	if _, err := database.Exec("DELETE FROM secrets WHERE id = ?", sec.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteFolder(ctx, "user1", "", "ops/db"); err != nil {
		t.Fatalf("empty ops/db: %v", err)
	}
	var grants int
	if err := database.QueryRow("SELECT COUNT(*) FROM secret_folder_grants g JOIN secret_folders f ON f.id = g.folder_id WHERE f.path = 'ops/db'").Scan(&grants); err != nil || grants != 0 {
		t.Fatalf("grants left behind: %d %v", grants, err)
	}
}

func TestFolderGrantsValidated(t *testing.T) {
	svc, _ := folderFixture(t, roleAuthz{})
	ctx := context.Background()
	for _, g := range []FolderGrant{
		{PrincipalType: "group", PrincipalID: "r-ops", Action: "view"},
		{PrincipalType: "role", PrincipalID: "no-such-role", Action: "view"},
		{PrincipalType: "user", PrincipalID: "user1", Action: "delete"},
	} {
		if _, _, err := svc.SetFolderGrants(ctx, "admin", "x", []FolderGrant{g}); !errors.Is(err, ErrGrantInvalid) {
			t.Errorf("%+v accepted: %v", g, err)
		}
	}
	before, after, err := svc.SetFolderGrants(ctx, "admin", "ops", nil)
	if err != nil || len(before) != 3 || len(after) != 0 {
		t.Fatalf("clearing ops: before=%v after=%v err=%v", before, after, err)
	}
}
