// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"bytes"
	"database/sql"
	"log/slog"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// TestMountContributesTheApprovalGateBeforeTheAudit checks Mount puts the approval gate
// just inside the audit fallback, on host and plugin routes alike, so a plugin action a
// rule names is held exactly like a host action.
func TestMountContributesTheApprovalGateBeforeTheAudit(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "gate.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	app := router.NewAppDeps(&config.Config{}, database, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	Mount(app, nil)

	gates := app.ProtectedGates()
	if len(gates) != 1 {
		t.Fatalf("gates = %d, want 1", len(gates))
	}
	g := gates[0]
	if g.Name != "approval" || g.Phase != router.PhaseBeforeAudit || g.HostRoutesOnly || g.Middleware == nil {
		t.Fatalf("gate = %s/%s hostOnly=%v, want approval/before-audit on every route", g.Name, g.Phase, g.HostRoutesOnly)
	}
}
