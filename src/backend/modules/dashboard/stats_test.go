// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dashboard

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func newStatsTestService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()

	database, err := coredb.OpenSQLite(filepath.Join(dir, "dashboard_test.db"))
	if err != nil {
		t.Fatalf("opening test database: %v", err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrating: %v", err)
	}
	for _, id := range []string{"envAAA", "envBBB"} {
		if _, err := database.Exec(
			"INSERT INTO environments (id, name) VALUES (?, ?)", id, id,
		); err != nil {
			t.Fatalf("seeding environment %s: %v", id, err)
		}
	}

	// No Docker pool: the stack figures read the database and nothing else.
	return NewService(database, nil)
}

func seedStack(t *testing.T, svc *Service, id, name string, envID any) {
	t.Helper()
	if _, err := svc.db.Exec(`
		INSERT INTO stacks (id, name, environment_id, project_path, compose_file,
			status, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'docker-compose.yml', 'unknown',
			'2026-09-14T00:00:00Z', '2026-09-14T00:00:00Z')
	`, id, name, envID, "/data/"+name); err != nil {
		t.Fatalf("seeding stack %s: %v", name, err)
	}
}

// stackViewer returns a handler over svc's database and a function that gives user stacks.view in
// env: for the whole environment, or for one stack when stack is set.
func stackViewer(t *testing.T, svc *Service) (*Handler, func(user, env, stack string)) {
	t.Helper()
	exec := func(q string, args ...any) {
		if _, err := svc.db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO roles (id, name, permissions) VALUES ('r-stacks', 'r-stacks', '["stacks.view"]')`)
	h := &Handler{service: svc, app: &router.AppDeps{DB: svc.db, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), RBACService: rbac.NewService(svc.db)}}
	n := 0
	return h, func(user, env, stack string) {
		n++
		exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x') ON CONFLICT(id) DO NOTHING`, user, user)
		var st any
		if stack != "" {
			st = stack
		}
		exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id, stack_name) VALUES (?, ?, 'r-stacks', ?, ?)`, fmt.Sprintf("ur%d", n), user, env, st)
		h.app.RBACService.InvalidateCache(user)
	}
}

// TestStackCountMatchesWhatTheUserMaySee: the figure follows the environment, a stack no
// environment claims counts once, and a stack-scoped grant or a deny narrows it.
func TestStackCountMatchesWhatTheUserMaySee(t *testing.T) {
	svc := newStatsTestService(t)
	h, grant := stackViewer(t, svc)
	seedStack(t, svc, "stk1", "wordpress", "envAAA")
	seedStack(t, svc, "stk2", "homeassistant", "envAAA")
	seedStack(t, svc, "stk3", "eufy", "envBBB")
	seedStack(t, svc, "stk4", "orphan", nil)
	grant("all", "envAAA", "")
	grant("all", "envBBB", "")
	grant("one", "envAAA", "wordpress")
	grant("denied", "envAAA", "")
	if err := rbac.UpsertCatalog(svc.db); err != nil { // an override references the permission catalog
		t.Fatal(err)
	}
	if _, err := svc.db.Exec(`INSERT INTO user_permissions (id, user_id, permission_key, effect, resource_type, resource_id, environment_id, granted_by)
		VALUES ('o1', 'denied', 'stacks.view', 'deny', 'stack', 'wordpress', 'envAAA', 'all')`); err != nil {
		t.Fatal(err)
	}
	h.app.RBACService.InvalidateCache("denied")

	both := []string{"envAAA", "envBBB"}
	for _, c := range []struct {
		name, user string
		envs       []string
		want       int
		may        bool
	}{
		{"whole environment", "all", both[:1], 3, true},
		{"every environment, unclaimed once", "all", both, 4, true},
		{"one stack granted", "one", both, 1, true},
		{"one stack denied", "denied", both[:1], 2, true},
		{"no stack permission", "nobody", both, 0, false},
		{"system user", "system", both, 4, true},
	} {
		got, may := h.visibleStacks(context.Background(), c.user, c.envs)
		if got != c.want || may != c.may {
			t.Errorf("%s: %d stacks, may=%v; want %d, %v", c.name, got, may, c.want, c.may)
		}
	}
}
