// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_assistant

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
	ai_tools "github.com/therealmcsparrow/mcharbor/modules/ai_assistant/tools"
)

func denyService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "ai-deny.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('op', 'op', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r', 'r', '["containers.manage","environments.view","containers.view","images.view","volumes.view","networks.view","stacks.view"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur', 'op', 'r', NULL)`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	svc := NewService(database, nil, nil, nil)
	svc.SetRBAC(rbac.NewService(database))
	return svc, database
}

func denyPerm(t *testing.T, database *sql.DB, perm string) {
	t.Helper()
	if _, err := database.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by) VALUES (?, 'op', ?, 'deny', 'admin')`, "d-"+perm, perm); err != nil {
		t.Fatal(err)
	}
}

// TestAssistantContainerActionsHonourADenyOnContainersManage: the assistant and MCP run container
// actions after Tool.Authorize asks the authorizer for containers.manage. That authorizer used
// HasPermission, so a user denied containers.manage could still restart containers through it.
func TestAssistantContainerActionsHonourADenyOnContainersManage(t *testing.T) {
	svc, database := denyService(t)
	tool := &ai_tools.Tool{Name: "container.restart", Required: []rbac.Permission{rbac.PermContainersManage}}
	ctx := context.Background()
	authorizers := map[string]ai_tools.Authorizer{
		"action (MCP, tools layer)": svc.actionAuthorizer(),
		"chat":                      rbacAuthorizer{svc: svc.rbac},
	}

	for name, authz := range authorizers {
		if err := tool.Authorize(ctx, authz, "op", "envA"); err != nil {
			t.Fatalf("%s: before any deny: %v", name, err)
		}
	}
	denyPerm(t, database, "containers.manage")
	for name, authz := range authorizers {
		if err := tool.Authorize(ctx, authz, "op", "envA"); err == nil || err.Code != ai_tools.ErrForbidden {
			t.Fatalf("%s: with a deny on containers.manage: %v, want ErrForbidden", name, err)
		}
	}
}

// TestAssistantEnvironmentAccessHonoursADeny: a chat scoped to an environment needs the view keys
// of every resource kind there, and a deny on one of them must refuse the scope.
func TestAssistantEnvironmentAccessHonoursADeny(t *testing.T) {
	svc, database := denyService(t)
	ctx := context.Background()
	if err := svc.authorizeEnvironmentAccess(ctx, "op", "envA"); err != nil {
		t.Fatalf("before any deny: %v", err)
	}
	denyPerm(t, database, "volumes.view")
	if err := svc.authorizeEnvironmentAccess(ctx, "op", "envA"); !errors.Is(err, ErrEnvironmentAccessDenied) {
		t.Fatalf("with a deny on volumes.view: %v, want ErrEnvironmentAccessDenied", err)
	}
}
