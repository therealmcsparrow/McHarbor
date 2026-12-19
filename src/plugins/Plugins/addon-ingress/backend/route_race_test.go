// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/plugin/services"
)

// gatedDB holds the first route listing until a second one arrives (or a short grace passes), so two
// creates that are not serialized both read before either inserts.
type gatedDB struct {
	sqlDB
	mu       sync.Mutex
	waiting  chan struct{}
	released bool
}

func (g *gatedDB) Query(ctx context.Context, q string, args ...any) (services.Rows, error) {
	if strings.Contains(q, "WHERE environment_id = ? ORDER BY host") {
		g.mu.Lock()
		if g.waiting == nil {
			g.waiting = make(chan struct{})
			ch := g.waiting
			g.mu.Unlock()
			select {
			case <-ch:
			case <-time.After(300 * time.Millisecond):
			}
		} else if !g.released {
			g.released = true
			close(g.waiting)
			g.mu.Unlock()
		} else {
			g.mu.Unlock()
		}
	}
	return g.sqlDB.Query(ctx, q, args...)
}

func TestTwoNodesCreatingCaseVariantPrefixesAdmitOnlyOne(t *testing.T) {
	g := newRig(t)
	svc := g.h.svc
	svc.st.db = &gatedDB{sqlDB: svc.st.db.(sqlDB)}
	// Two nodes of an active-active pair: separate services (so no shared lock) over one database.
	nodes := []*Service{svc, {st: svc.st, eng: svc.eng}}
	prefixes := []string{"/api", "/API"}
	errs := make([]error, len(prefixes))
	var wg sync.WaitGroup
	for i, p := range prefixes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = nodes[i].CreateRoute(context.Background(), "e1", RouteInput{
				Host: "app.example.com", PathPrefix: p, Target: "api", Port: 9000,
			})
		}()
	}
	wg.Wait()
	created, refused := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			created++
		case errors.Is(err, ErrRoutePrefixTaken):
			refused++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if created != 1 || refused != 1 {
		t.Fatalf("created %d, refused %d; want exactly one of each", created, refused)
	}
	routes, err := svc.st.routes(context.Background(), "e1")
	if err != nil || len(routes) != 1 {
		t.Fatalf("stored %d routes (%v), want 1", len(routes), err)
	}
}

// legacyRouteSchema applies the migrations that predate the prefix key.
func legacyRouteSchema(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, f := range []string{"0001_init", "0002_route_managed_by", "0003_route_sleep", "0004_waf"} {
		ddl, err := os.ReadFile("../migrations/" + f + ".sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(ddl)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestPrefixKeyMigrationFlagsExistingTiesAndKeepsBothRows(t *testing.T) {
	db := legacyRouteSchema(t)
	rows := []struct{ id, host, prefix, created string }{
		{"a", "app.example.com", "/api", "2026-01-01T00:00:00Z"},
		{"b", "app.example.com", "/API", "2026-01-02T00:00:00Z"},
		{"c", "app.example.com", "/Api/", "2026-01-03T00:00:00Z"},
		{"d", "other.example.com", "/API", "2026-01-04T00:00:00Z"},
		{"e", "app.example.com", "", "2026-01-05T00:00:00Z"},
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO plugin_addon_ingress_routes (id, environment_id, host, path_prefix, target, port, created_at, updated_at)
VALUES (?, 'e1', ?, ?, 'web', 80, ?, ?)`, r.id, r.host, r.prefix, r.created, r.created); err != nil {
			t.Fatal(err)
		}
	}
	ddl, err := os.ReadFile("../migrations/0005_route_prefix_key.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatalf("the migration must not fail on existing ties: %v", err)
	}
	got := map[string]string{}
	res, err := db.Query(`SELECT id, prefix_key, prefix_conflict FROM plugin_addon_ingress_routes ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Close() }()
	for res.Next() {
		var id, key string
		var conflict int
		if err := res.Scan(&id, &key, &conflict); err != nil {
			t.Fatal(err)
		}
		got[id] = fmt.Sprintf("%s|%d", key, conflict)
	}
	want := map[string]string{"a": "/api|0", "b": "b|1", "c": "c|1", "d": "/api|0", "e": "|0"}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("route %s = %q, want %q (all rows: %v)", id, got[id], w, got)
		}
	}
	if len(got) != len(rows) {
		t.Fatalf("rows lost: %v", got)
	}
}

// TestPrefixKeyMigrationTranslatesForEveryDialect checks the host's driver layer still rewrites the
// statements that are not portable as written (string concatenation on SQL Server and MySQL).
func TestPrefixKeyMigrationTranslatesForEveryDialect(t *testing.T) {
	ddl, err := os.ReadFile("../migrations/0005_route_prefix_key.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []coredb.Driver{coredb.DriverPostgres, coredb.DriverMySQL, coredb.DriverMSSQL} {
		for _, stmt := range coredb.SplitStatements(string(ddl)) {
			out := coredb.TranslateStatement(d, stmt)
			if strings.Contains(out, "||") && d != coredb.DriverPostgres {
				t.Errorf("%v keeps || (a MySQL OR) in %q", d, out)
			}
		}
	}
}
