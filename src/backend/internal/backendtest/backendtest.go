// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package backendtest runs a test against SQLite and every database server a test run names, with the
// query rewriting production uses.
package backendtest

import (
	"database/sql"
	"database/sql/driver"
	"os"
	"path/filepath"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/sqldialect"
	"github.com/therealmcsparrow/mcharbor/core/telemetry"
)

// Each runs run on a migrated SQLite database, and on PostgreSQL, MySQL and SQL Server when
// MCHARBOR_TEST_PG_DSN, MCHARBOR_TEST_MYSQL_DSN or MCHARBOR_TEST_MSSQL_DSN is set. A server keeps its data
// between runs, so run uses fresh ids.
func Each(t *testing.T, run func(t *testing.T, database *sql.DB)) {
	t.Helper()
	for _, b := range []struct {
		driver db.Driver
		env    string
	}{{db.DriverSQLite, ""}, {db.DriverPostgres, "MCHARBOR_TEST_PG_DSN"}, {db.DriverMySQL, "MCHARBOR_TEST_MYSQL_DSN"}, {db.DriverMSSQL, "MCHARBOR_TEST_MSSQL_DSN"}} {
		t.Run(string(b.driver), func(t *testing.T) {
			cfg := db.Config{Driver: b.driver, DSN: os.Getenv(b.env), Path: filepath.Join(t.TempDir(), "t.db"), Wrap: asInProduction}
			if b.env != "" && cfg.DSN == "" {
				t.Skip(b.env + " not set")
			}
			database, err := db.Open(cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := database.Close(); err != nil {
					t.Error(err)
				}
			})
			if err := db.Migrate(database, b.driver); err != nil {
				t.Fatal(err)
			}
			if b.driver == db.DriverMySQL {
				if err := sqldialect.LoadMySQLTimeColumns(t.Context(), database); err != nil { // as the platform does at boot
					t.Fatal(err)
				}
			}
			run(t, database)
		})
	}
}

func asInProduction(c driver.Connector, backend db.Driver) driver.Connector {
	d, ok := map[db.Driver]telemetry.Dialect{
		db.DriverPostgres: {Rewrite: sqldialect.Postgres, Args: sqldialect.PostgresArgs, Value: sqldialect.PostgresValue},
		db.DriverMySQL:    {Rewrite: sqldialect.MySQL, Args: sqldialect.MySQLArgs, Retry: sqldialect.MySQLRetry},
		db.DriverMSSQL:    {Rewrite: sqldialect.MSSQL, Args: sqldialect.MSSQLArgs, Value: sqldialect.MSSQLValue},
	}[backend]
	if !ok {
		return c
	}
	return telemetry.WrapDBConnectorWithDialect(c, string(backend), d)
}
