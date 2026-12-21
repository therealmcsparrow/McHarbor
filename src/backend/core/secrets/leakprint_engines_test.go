// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql/driver"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/sqldialect"
	"github.com/therealmcsparrow/mcharbor/core/telemetry"
)

// TestBackfillQueriesRunOnEveryEngine executes the leak-print backfill's unprinted-versions list and
// the version-history prune on the engine a DSN names. The text-only tests cannot see a statement an
// engine refuses; the CASE-over-EXISTS flag and the derived-table DELETE are exactly such statements.
func TestBackfillQueriesRunOnEveryEngine(t *testing.T) {
	for _, c := range []struct {
		env     string
		driver  coredb.Driver
		dsn     func(string) string
		dialect telemetry.Dialect
	}{
		{"MCHARBOR_TEST_PG_DSN", coredb.DriverPostgres, sqldialect.PostgresDSN,
			telemetry.Dialect{Rewrite: sqldialect.Postgres, Args: sqldialect.PostgresArgs, Value: sqldialect.PostgresValue}},
		{"MCHARBOR_TEST_MYSQL_DSN", coredb.DriverMySQL, sqldialect.MySQLDSN,
			telemetry.Dialect{Rewrite: sqldialect.MySQL, Args: sqldialect.MySQLArgs, Retry: sqldialect.MySQLRetry}},
		{"MCHARBOR_TEST_MARIADB_DSN", coredb.DriverMySQL, sqldialect.MySQLDSN,
			telemetry.Dialect{Rewrite: sqldialect.MySQL, Args: sqldialect.MySQLArgs, Retry: sqldialect.MySQLRetry}},
		{"MCHARBOR_TEST_MSSQL_DSN", coredb.DriverMSSQL, sqldialect.MSSQLDSN,
			telemetry.Dialect{Rewrite: sqldialect.MSSQL, Args: sqldialect.MSSQLArgs, Value: sqldialect.MSSQLValue}},
	} {
		t.Run(c.env, func(t *testing.T) {
			dsn := os.Getenv(c.env)
			if dsn == "" {
				t.Skipf("%s not set", c.env)
			}
			database, err := coredb.Open(coredb.Config{Driver: c.driver, DSN: c.dsn(dsn),
				Wrap: func(conn driver.Connector, backend coredb.Driver) driver.Connector {
					return telemetry.WrapDBConnectorWithDialect(conn, string(backend), c.dialect)
				}})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = database.Close() }() //nolint:errcheck // test teardown
			if err := coredb.Migrate(database, c.driver); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join("..", "..", "modules", "secrets", "migrations", "185_secret_leak_prints.sql"))
			if err != nil {
				t.Fatal(err)
			}
			for _, stmt := range coredb.SplitStatements(string(raw)) {
				if !strings.Contains(stmt, "secret_leak_prints") || strings.Contains(stmt, "secret_copy_leak_prints") {
					continue
				}
				coredb.NoteMigrationCorpus(stmt)
				tx, err := database.Begin()
				if err != nil {
					t.Fatal(err)
				}
				if err := coredb.ApplyMigrationText(context.Background(), tx, c.driver, "185_secret_leak_prints.sql", stmt); err != nil {
					coredb.RollbackTx(tx)
					t.Fatalf("applying the leak print table: %v", err)
				}
				if err := tx.Commit(); err != nil {
					t.Fatal(err)
				}
			}
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := database.Exec(query, args...); err != nil {
					t.Fatalf("%s: %v\n%s", c.driver, err, query)
				}
			}
			suffix := time.Now().Format("150405.000000")
			sec, other := "leakq-a-"+suffix, "leakq-b-"+suffix
			for _, id := range []string{sec, other} {
				exec("INSERT INTO secrets (id, name, scope_key, value, version) VALUES (?, ?, ?, 'sealed', 3)", id, id, "global:"+id)
			}
			exec("INSERT INTO secret_versions (id, secret_id, version, value) VALUES (?, ?, 2, 'old')", "ver-"+suffix, sec)
			stale := time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339)
			exec("INSERT INTO secret_leak_prints (id, secret_id, version, variant, length, anchor, digest, created_at, updated_at) VALUES (?, ?, 3, ?, 1, 1, 'd', ?, ?)",
				"print-"+suffix, other, LeakVariantUnopenable, stale, stale)

			retry := time.Now().UTC().Add(-unopenableRetryAfter).Format(time.RFC3339)
			rows, err := database.Query(unprintedVersionsSQL, LeakVariantUnopenable, retry, LeakVariantUnopenable, retry)
			if err != nil {
				t.Fatalf("%s refused the unprinted-versions query: %v", c.driver, err)
			}
			defer func() { _ = rows.Close() }() //nolint:errcheck // test teardown
			tried := map[string]int{}
			for rows.Next() {
				var id, value string
				var version, flag int
				if err := rows.Scan(&id, &version, &value, &flag); err != nil {
					t.Fatal(err)
				}
				tried[id+"/"+string(rune('0'+version))] = flag
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if got, ok := tried[sec+"/3"]; !ok || got != 0 {
				t.Errorf("%s: the never-printed version = %v (listed %v), want tried 0", c.driver, got, ok)
			}
			if got, ok := tried[other+"/3"]; !ok || got != 1 {
				t.Errorf("%s: the stale unopenable version = %v (listed %v), want tried 1", c.driver, got, ok)
			}
			if _, ok := tried[sec+"/2"]; !ok {
				t.Errorf("%s: the archived version was not listed", c.driver)
			}

			exec(pruneVersionHistorySQL, sec, sec, versionRetention)
			var n int
			if err := database.QueryRow("SELECT COUNT(*) FROM secret_versions WHERE secret_id = ?", sec).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 1 {
				t.Errorf("%s: the prune left %d archived versions, want the one inside the window", c.driver, n)
			}
		})
	}
}
