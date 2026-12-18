// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"database/sql"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/docker"
)

const rehomeMigration = "containers/001_rehome_local_health_history.sql"

func healthTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "health.db")+"?_pragma=foreign_keys(0)")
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
	return database
}

func execAll(t *testing.T, database *sql.DB, stmts ...string) {
	t.Helper()
	for _, q := range stmts {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
}

func envOf(t *testing.T, database *sql.DB, table, id string) string {
	t.Helper()
	var env sql.NullString
	if err := database.QueryRow(`SELECT environment_id FROM `+table+` WHERE id = ?`, id).Scan(&env); err != nil { // SQL identifier: table is a test constant
		t.Fatal(err)
	}
	if !env.Valid {
		return "NULL"
	}
	return env.String
}

func newTestCollector(database *sql.DB) *HealthCollector {
	logger := slog.New(slog.DiscardHandler)
	return NewHealthCollector(database, docker.NewClientPool(database, nil, logger), logger)
}

// TestCollectorSweepsTheLocalSocketOnce: "" is the pool's alias for the default
// environment, so sweeping it next to that environment sampled every container twice
// and the NULL-environment write won the env-agnostic unique index.
func TestCollectorSweepsTheLocalSocketOnce(t *testing.T) {
	database := healthTestDB(t)
	execAll(t, database,
		`INSERT INTO environments (id, name, connection_type, is_default) VALUES ('loc', 'Local', 'socket', 1)`,
		`INSERT INTO environments (id, name, connection_type, is_default) VALUES ('agt', 'Remote', 'agent', 0)`,
	)
	got := newTestCollector(database).environmentIDs(t.Context())
	slices.Sort(got)
	if !slices.Equal(got, []string{"agt", "loc"}) {
		t.Fatalf("environmentIDs = %q, want [agt loc] with no implicit \"\"", got)
	}
}

// TestCollectorKeepsTheImplicitLocalSocketWithoutEnvironments: an install that never
// created an environment still has its local socket sampled.
func TestCollectorKeepsTheImplicitLocalSocketWithoutEnvironments(t *testing.T) {
	got := newTestCollector(healthTestDB(t)).environmentIDs(t.Context())
	if !slices.Equal(got, []string{""}) {
		t.Fatalf("environmentIDs = %q, want [\"\"]", got)
	}
}

// TestHistoryEnvResolvesTheLocalAlias: a request without ?env= reads and writes the rows
// of the environment the pool answers it with, not a NULL-environment shadow series.
func TestHistoryEnvResolvesTheLocalAlias(t *testing.T) {
	database := healthTestDB(t)
	svc := NewService(docker.NewClientPool(database, nil, slog.New(slog.DiscardHandler)), database, "", nil)
	if got := svc.historyEnvID(t.Context(), ""); got != "" {
		t.Fatalf("no environments: historyEnvID = %q, want \"\"", got)
	}
	execAll(t, database, `INSERT INTO environments (id, name, connection_type, is_default) VALUES ('loc', 'Local', 'socket', 1)`)
	if got := svc.historyEnvID(t.Context(), ""); got != "loc" {
		t.Fatalf("historyEnvID(\"\") = %q, want loc", got)
	}
	if got := svc.historyEnvID(t.Context(), "other"); got != "other" {
		t.Fatalf("historyEnvID(other) = %q, want other", got)
	}
}

// reapplyRehome forgets and re-runs the re-home migration, as an upgrade would run it.
func reapplyRehome(t *testing.T, database *sql.DB) {
	t.Helper()
	execAll(t, database, `DELETE FROM schema_migrations WHERE name = '`+rehomeMigration+`'`)
	if err := db.ModuleMigrations.Apply(t.Context(), database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
}

// TestRehomeMovesNullRowsToTheirEnvironment: a NULL-environment row goes to the
// environment its container was also recorded under, else to the socket environment the
// pool resolved "" to; a second run changes nothing.
func TestRehomeMovesNullRowsToTheirEnvironment(t *testing.T) {
	database := healthTestDB(t)
	execAll(t, database,
		`INSERT INTO environments (id, name, connection_type, is_default, created_at) VALUES ('loc', 'Local', 'socket', 1, '2026-09-20 00:00:00')`,
		`INSERT INTO environments (id, name, connection_type, is_default, created_at) VALUES ('agt', 'Remote', 'agent', 0, '2026-01-01 00:00:00')`,
		`INSERT INTO container_state_samples (id, environment_id, container_id, state, running, sampled_at) VALUES ('s1', NULL, 'c1', 'running', 1, '2026-12-14T00:00:00Z')`,
		`INSERT INTO container_state_samples (id, environment_id, container_id, state, running, sampled_at) VALUES ('s2', 'loc', 'c1', 'running', 1, '2026-12-14T00:00:30Z')`,
		`INSERT INTO container_state_samples (id, environment_id, container_id, state, running, sampled_at) VALUES ('s3', NULL, 'c2', 'running', 1, '2026-12-14T00:00:00Z')`,
		`INSERT INTO container_health_probes (id, environment_id, container_id, probe_start) VALUES ('p1', 'agt', 'c2', '2026-12-14T00:00:00Z')`,
		`INSERT INTO container_health_probes (id, environment_id, container_id, probe_start) VALUES ('p2', NULL, 'c3', '2026-12-14T00:00:00Z')`,
		`INSERT INTO container_uptime_daily (id, environment_id, container_id, day) VALUES ('d1', NULL, 'c4', '2026-12-13')`,
	)
	reapplyRehome(t, database)
	for _, c := range []struct{ table, id, want string }{
		{"container_state_samples", "s1", "loc"},
		{"container_state_samples", "s2", "loc"},
		{"container_state_samples", "s3", "agt"},
		{"container_health_probes", "p2", "loc"},
		{"container_uptime_daily", "d1", "loc"},
	} {
		if got := envOf(t, database, c.table, c.id); got != c.want {
			t.Errorf("%s %s: environment = %s, want %s", c.table, c.id, got, c.want)
		}
	}
	reapplyRehome(t, database)
	if got := envOf(t, database, "container_state_samples", "s3"); got != "agt" {
		t.Fatalf("second run moved s3 to %s", got)
	}
}

// TestRehomeLeavesAmbiguousContainersNull: a container id recorded under two
// environments says nothing about where its NULL rows belong, so they stay NULL.
func TestRehomeLeavesAmbiguousContainersNull(t *testing.T) {
	database := healthTestDB(t)
	execAll(t, database,
		`INSERT INTO environments (id, name, connection_type, is_default) VALUES ('loc', 'Local', 'socket', 1)`,
		`INSERT INTO environments (id, name, connection_type, is_default) VALUES ('agt', 'Remote', 'agent', 0)`,
		`INSERT INTO container_state_samples (id, environment_id, container_id, state, running, sampled_at) VALUES ('s1', 'loc', 'c5', 'running', 1, '2026-12-14T00:00:00Z')`,
		`INSERT INTO container_health_probes (id, environment_id, container_id, probe_start) VALUES ('p1', 'agt', 'c5', '2026-12-14T00:00:00Z')`,
		`INSERT INTO container_state_samples (id, environment_id, container_id, state, running, sampled_at) VALUES ('s2', NULL, 'c5', 'running', 1, '2026-12-14T00:00:30Z')`,
	)
	reapplyRehome(t, database)
	if got := envOf(t, database, "container_state_samples", "s2"); got != "NULL" {
		t.Fatalf("an ambiguous container's row moved to %s", got)
	}
}

// TestCollectorRehomesWhenAnEnvironmentAppears: rows the "" sweep wrote while no
// environment existed move to the socket environment created later, after the one-shot
// migration has run, so the history stays visible under it.
func TestCollectorRehomesWhenAnEnvironmentAppears(t *testing.T) {
	database := healthTestDB(t)
	c := newTestCollector(database)
	if got := c.prepareSweep(t.Context()); !slices.Equal(got, []string{""}) {
		t.Fatalf("no environments: sweep = %q", got)
	}
	svc := NewService(nil, database, "", nil)
	if err := svc.recordStateSample(t.Context(), "", "c1", "web", "name:web", UptimeSample{SampledAt: "2026-12-14T00:00:00Z", State: "running", Running: true}); err != nil {
		t.Fatal(err)
	}
	execAll(t, database, `INSERT INTO environments (id, name, connection_type, is_default) VALUES ('loc', 'Local', 'socket', 1)`)
	if got := c.prepareSweep(t.Context()); !slices.Equal(got, []string{"loc"}) {
		t.Fatalf("after create: sweep = %q", got)
	}
	samples, err := svc.listUptimeSamples(t.Context(), "loc", db.NewContainerScope("name:web", "web", "c1"), 30)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 1 {
		t.Fatalf("samples under loc = %d, want 1", len(samples))
	}
}

// TestLocalAliasMatchesTheMigration: the resolver and the re-home migration pick the
// same environment, the oldest when none is default (inserted out of order, so row
// order cannot stand in for age) and the default otherwise.
func TestLocalAliasMatchesTheMigration(t *testing.T) {
	database := healthTestDB(t)
	execAll(t, database,
		`INSERT INTO environments (id, name, connection_type, is_default, created_at) VALUES ('newer', 'B', 'socket', 0, '2026-10-01 00:00:00')`,
		`INSERT INTO environments (id, name, connection_type, is_default, created_at) VALUES ('older', 'A', 'socket', 0, '2026-09-01 00:00:00')`,
		`INSERT INTO container_state_samples (id, environment_id, container_id, state, running, sampled_at) VALUES ('s1', NULL, 'c1', 'running', 1, '2026-12-14T00:00:00Z')`,
	)
	svc := NewService(nil, database, "", nil)
	if got := svc.historyEnvID(t.Context(), ""); got != "older" {
		t.Fatalf("no default: historyEnvID = %q, want older", got)
	}
	reapplyRehome(t, database)
	if got := envOf(t, database, "container_state_samples", "s1"); got != "older" {
		t.Fatalf("no default: migration re-homed to %s, want older", got)
	}
	execAll(t, database,
		`UPDATE environments SET is_default = 1 WHERE id = 'newer'`,
		`INSERT INTO container_state_samples (id, environment_id, container_id, state, running, sampled_at) VALUES ('s2', NULL, 'c2', 'running', 1, '2026-12-14T00:00:00Z')`,
	)
	if got := svc.historyEnvID(t.Context(), ""); got != "newer" {
		t.Fatalf("default: historyEnvID = %q, want newer", got)
	}
	reapplyRehome(t, database)
	if got := envOf(t, database, "container_state_samples", "s2"); got != "newer" {
		t.Fatalf("default: migration re-homed to %s, want newer", got)
	}
}

// TestRehomeLeavesRowsWithoutAnOwner: with no environment, or with only an agent
// environment and no row tying the container to it, nothing proves where a NULL row
// came from, so it stays NULL.
func TestRehomeLeavesRowsWithoutAnOwner(t *testing.T) {
	database := healthTestDB(t)
	execAll(t, database,
		`INSERT INTO container_state_samples (id, environment_id, container_id, state, running, sampled_at) VALUES ('s1', NULL, 'c1', 'running', 1, '2026-12-14T00:00:00Z')`,
	)
	reapplyRehome(t, database)
	if got := envOf(t, database, "container_state_samples", "s1"); got != "NULL" {
		t.Fatalf("no environments: s1 moved to %s", got)
	}
	execAll(t, database, `INSERT INTO environments (id, name, connection_type, is_default) VALUES ('agt', 'Remote', 'agent', 1)`)
	reapplyRehome(t, database)
	if got := envOf(t, database, "container_state_samples", "s1"); got != "NULL" {
		t.Fatalf("agent-only install: s1 moved to %s", got)
	}
}

// TestRecreateRenameIsRecognised: only the "<id prefix>_name" compose gives the dying
// container matches; a user name that merely starts with hex does not.
func TestRecreateRenameIsRecognised(t *testing.T) {
	id := "2c68ea1cd3e0aabbccddeeff00112233445566778899aabbccddeeff00112233"
	cases := []struct {
		name string
		want bool
	}{
		{"2c68ea1cd3e0_mcharbor-mcharbor-1", true},
		{"mcharbor-mcharbor-1", false},
		{"deadbeef1234_mcharbor-mcharbor-1", false},
	}
	for _, c := range cases {
		if got := isRecreateRename(c.name, id); got != c.want {
			t.Errorf("isRecreateRename(%q) = %v, want %v", c.name, got, c.want)
		}
	}
	if isRecreateRename("x_y", "short") {
		t.Error("a short id matched")
	}
}

// TestRecreateKeepsTheUptimeAndProbeHistory: a compose recreate mints a new container
// id; the Overview strips read by the stable identity, so the old container's rows stay.
func TestRecreateKeepsTheUptimeAndProbeHistory(t *testing.T) {
	database := healthTestDB(t)
	execAll(t, database, `INSERT INTO environments (id, name, connection_type, is_default) VALUES ('loc', 'Local', 'socket', 1)`)
	svc := NewService(nil, database, "", nil)
	ctx := t.Context()
	key := "compose:shop/web/1"
	for _, s := range []struct{ id, at string }{{"old", "2026-12-14T00:00:00Z"}, {"new", "2026-12-14T00:00:30Z"}} {
		if err := svc.recordStateSample(ctx, "loc", s.id, "shop-web-1", key, UptimeSample{SampledAt: s.at, State: "running", Running: true}); err != nil {
			t.Fatal(err)
		}
	}
	samples, err := svc.listUptimeSamples(ctx, "loc", db.NewContainerScope(key, "shop-web-1", "new"), 30)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("samples after recreate = %d, want 2 (old and new container)", len(samples))
	}
}
