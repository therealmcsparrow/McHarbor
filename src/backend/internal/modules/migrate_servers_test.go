// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package modules

import (
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// scratchDSN returns a DSN for a new, empty database on the server dsn points at, so a run
// never meets the ledger an earlier core-only run left behind, plus the statements that
// create and drop that database.
func scratchDSN(t *testing.T, driver db.Driver, dsn string) (name, scratch, create, drop string) {
	t.Helper()
	name = fmt.Sprintf("mch_mod_%d", time.Now().UnixNano())
	switch driver {
	case db.DriverMySQL:
		cfg, err := mysqldriver.ParseDSN(dsn)
		if err != nil {
			t.Fatalf("parsing mysql dsn: %v", err)
		}
		cfg.DBName = name
		return name, cfg.FormatDSN(), "CREATE DATABASE " + name + " CHARACTER SET utf8mb4", "DROP DATABASE " + name
	case db.DriverPostgres:
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatalf("parsing postgres dsn: %v", err)
		}
		u.Path = "/" + name
		return name, u.String(), "CREATE DATABASE " + name, "DROP DATABASE " + name + " WITH (FORCE)"
	case db.DriverMSSQL:
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatalf("parsing mssql dsn: %v", err)
		}
		q := u.Query()
		q.Set("database", name)
		u.RawQuery = q.Encode()
		return name, u.String(), "CREATE DATABASE " + name,
			"ALTER DATABASE " + name + " SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE " + name
	}
	t.Fatalf("unsupported driver %q", driver)
	return "", "", "", ""
}

// migrateModulesOnServer applies the core set plus every linked module's migrations to an
// empty scratch database, then again to prove the ledger makes the second pass a no-op.
func migrateModulesOnServer(t *testing.T, envVar string, driver db.Driver) {
	t.Helper()
	dsn := os.Getenv(envVar)
	if dsn == "" {
		t.Skipf("%s not set; skipping the %s module migration run", envVar, driver)
	}
	admin, err := db.Open(db.Config{Driver: driver, DSN: dsn})
	if err != nil {
		t.Fatalf("opening %s admin connection: %v", driver, err)
	}
	t.Cleanup(func() { _ = admin.Close() }) //nolint:errcheck // test teardown

	name, scratch, create, drop := scratchDSN(t, driver, dsn)
	if _, err := admin.Exec(create); err != nil {
		t.Fatalf("creating the scratch database: %v", err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(drop); err != nil {
			t.Logf("dropping the scratch database: %v", err)
		}
	})
	if driver == db.DriverMSSQL {
		if _, err := admin.Exec("ALTER DATABASE " + name + " SET READ_COMMITTED_SNAPSHOT ON WITH ROLLBACK IMMEDIATE"); err != nil {
			t.Fatalf("enabling read committed snapshot: %v", err)
		}
	}

	database, err := db.Open(db.Config{Driver: driver, DSN: scratch})
	if err != nil {
		t.Fatalf("opening the scratch database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() }) //nolint:errcheck // test teardown

	if err := db.Migrate(database, driver); err != nil {
		t.Fatalf("Migrate(%s): %v", driver, err)
	}
	names, err := db.ModuleMigrations.Names()
	if err != nil {
		t.Fatalf("listing module migrations: %v", err)
	}
	var applied int
	if err := database.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE name LIKE '%/%'`).Scan(&applied); err != nil {
		t.Fatalf("counting module ledger rows: %v", err)
	}
	if applied != len(names) {
		t.Fatalf("%s ledger holds %d module rows, the registry has %d", driver, applied, len(names))
	}
	if err := db.Migrate(database, driver); err != nil {
		t.Fatalf("Migrate(%s) second pass: %v", driver, err)
	}
}

func TestMigrateModulesPostgres(t *testing.T) {
	migrateModulesOnServer(t, "MCHARBOR_TEST_PG_DSN", db.DriverPostgres)
}

func TestMigrateModulesMySQL(t *testing.T) {
	migrateModulesOnServer(t, "MCHARBOR_TEST_MYSQL_DSN", db.DriverMySQL)
}

func TestMigrateModulesMariaDB(t *testing.T) {
	migrateModulesOnServer(t, "MCHARBOR_TEST_MARIADB_DSN", db.DriverMySQL)
}

func TestMigrateModulesMSSQL(t *testing.T) {
	migrateModulesOnServer(t, "MCHARBOR_TEST_MSSQL_DSN", db.DriverMSSQL)
}
