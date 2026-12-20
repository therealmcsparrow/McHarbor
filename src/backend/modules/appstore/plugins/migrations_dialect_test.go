// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/sqldialect"
	"github.com/therealmcsparrow/mcharbor/core/telemetry"
)

// pluginMigrationBackend is one database every shipped plugin's migrations are applied to.
type pluginMigrationBackend struct {
	name, envVar string
	driver       coredb.Driver
	dialect      telemetry.Dialect
	normalise    func(string) string
}

var pluginMigrationBackends = []pluginMigrationBackend{
	{name: "sqlite", driver: coredb.DriverSQLite},
	{name: "postgres", envVar: "MCHARBOR_TEST_PG_DSN", driver: coredb.DriverPostgres, normalise: sqldialect.PostgresDSN,
		dialect: telemetry.Dialect{Rewrite: sqldialect.Postgres, Args: sqldialect.PostgresArgs, Value: sqldialect.PostgresValue}},
	{name: "mysql", envVar: "MCHARBOR_TEST_MYSQL_DSN", driver: coredb.DriverMySQL, normalise: sqldialect.MySQLDSN,
		dialect: telemetry.Dialect{Rewrite: sqldialect.MySQL, Args: sqldialect.MySQLArgs, Retry: sqldialect.MySQLRetry}},
	{name: "mariadb", envVar: "MCHARBOR_TEST_MARIADB_DSN", driver: coredb.DriverMySQL, normalise: sqldialect.MySQLDSN,
		dialect: telemetry.Dialect{Rewrite: sqldialect.MySQL, Args: sqldialect.MySQLArgs, Retry: sqldialect.MySQLRetry}},
	{name: "mssql", envVar: "MCHARBOR_TEST_MSSQL_DSN", driver: coredb.DriverMSSQL, normalise: sqldialect.MSSQLDSN,
		dialect: telemetry.Dialect{Rewrite: sqldialect.MSSQL, Args: sqldialect.MSSQLArgs, Value: sqldialect.MSSQLValue}},
}

// pluginMigrationDatabase is the scratch database each external backend runs in. It is
// dropped and recreated per run, so every plugin applies onto an empty plugin schema.
const pluginMigrationDatabase = "mcharbor_plugin_migrations_test"

// shippedPluginsDir is the plugin source tree, relative to this package.
const shippedPluginsDir = "../../../../plugins/Plugins"

// TestPluginMigrationsOnEveryBackend applies every shipped plugin's migration set through
// the installer, on top of the core schema, on each backend whose DSN is set; a second
// pass must apply nothing because the ledger row is written with each file.
func TestPluginMigrationsOnEveryBackend(t *testing.T) {
	plugins := shippedPluginsWithMigrations(t)
	for _, backend := range pluginMigrationBackends {
		t.Run(backend.name, func(t *testing.T) {
			database := openPluginMigrationDB(t, backend)
			if err := coredb.Migrate(database, backend.driver); err != nil {
				t.Fatalf("core migrations: %v", err)
			}
			d := &DefaultInstaller{db: database}
			ctx := context.Background()
			for _, slug := range plugins {
				t.Run(slug, func(t *testing.T) {
					dir := filepath.Join(shippedPluginsDir, slug)
					if err := d.runMigrations(ctx, dir, slug); err != nil {
						t.Fatalf("applying %s migrations on %s: %v", slug, backend.name, err)
					}
					files, err := filepath.Glob(filepath.Join(dir, "migrations", "*.sql"))
					if err != nil {
						t.Fatal(err)
					}
					applied, err := d.appliedMigrations(ctx, slug)
					if err != nil {
						t.Fatal(err)
					}
					if len(applied) != len(files) {
						t.Fatalf("ledger holds %d of %d files for %s", len(applied), len(files), slug)
					}
					if err := d.runMigrations(ctx, dir, slug); err != nil {
						t.Fatalf("second pass for %s on %s: %v", slug, backend.name, err)
					}
				})
			}
		})
	}
}

// TestPluginMigrationRollsBackWithItsLedgerRow proves a failing statement leaves neither
// the file's earlier statements nor its ledger row behind, so a retry runs the whole file.
func TestPluginMigrationRollsBackWithItsLedgerRow(t *testing.T) {
	database := openPluginMigrationDB(t, pluginMigrationBackends[0])
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "migrations"), 0o750); err != nil {
		t.Fatal(err)
	}
	body := "CREATE TABLE plugin_rb_a (id TEXT PRIMARY KEY);\nINSERT INTO plugin_rb_missing (id) VALUES ('x');\n"
	if err := os.WriteFile(filepath.Join(dir, "migrations", "0001_init.sql"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	d := &DefaultInstaller{db: database}
	ctx := context.Background()
	if err := d.runMigrations(ctx, dir, "rb"); err == nil {
		t.Fatal("a file with a failing statement applied")
	}
	applied, err := d.appliedMigrations(ctx, "rb")
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 0 {
		t.Fatalf("the failed file was ledgered: %v", applied)
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'plugin_rb_a'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatal("the failed file's first statement survived the rollback")
	}
}

// shippedPluginsWithMigrations lists the plugin folders that carry a migrations/ directory.
func shippedPluginsWithMigrations(t *testing.T) []string {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(shippedPluginsDir, "*", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) == 0 {
		t.Skip("no plugin source tree next to the backend")
	}
	out := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		out = append(out, filepath.Base(filepath.Dir(dir)))
	}
	return out
}

// openPluginMigrationDB opens a fresh database through the dialect wrapper the host installs.
func openPluginMigrationDB(t *testing.T, backend pluginMigrationBackend) *sql.DB {
	t.Helper()
	var cfg coredb.Config
	if backend.driver == coredb.DriverSQLite {
		cfg = coredb.Config{Driver: coredb.DriverSQLite, Path: filepath.Join(t.TempDir(), "plugins.db")}
	} else {
		dsn := os.Getenv(backend.envVar)
		if dsn == "" {
			t.Skip(backend.envVar + " not set")
		}
		cfg = coredb.Config{Driver: backend.driver, DSN: backend.normalise(freshPluginMigrationDSN(t, backend.driver, dsn)),
			Wrap: func(c driver.Connector, name coredb.Driver) driver.Connector {
				return telemetry.WrapDBConnectorWithDialect(c, string(name), backend.dialect)
			}}
	}
	database, err := coredb.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := coredb.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	return database
}

// freshPluginMigrationDSN recreates the scratch database on the server dsn names and
// returns a DSN pointing at it.
func freshPluginMigrationDSN(t *testing.T, name coredb.Driver, dsn string) string {
	t.Helper()
	var sqlDriver, scratch string
	var stmts []string
	switch name {
	case coredb.DriverPostgres:
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		sqlDriver = "pgx"
		stmts = []string{
			"DROP DATABASE IF EXISTS " + pluginMigrationDatabase + " WITH (FORCE)",
			"CREATE DATABASE " + pluginMigrationDatabase,
		}
		u.Path = "/" + pluginMigrationDatabase
		scratch = u.String()
	case coredb.DriverMySQL:
		slash, query := strings.Index(dsn, ")/"), strings.Index(dsn, "?")
		if slash < 0 {
			t.Fatalf("mysql DSN has no database part")
		}
		if query < 0 {
			query = len(dsn)
		}
		sqlDriver = "mysql"
		stmts = []string{
			"DROP DATABASE IF EXISTS " + pluginMigrationDatabase,
			"CREATE DATABASE " + pluginMigrationDatabase,
		}
		scratch = dsn[:slash+2] + pluginMigrationDatabase + dsn[query:]
	case coredb.DriverMSSQL:
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		sqlDriver = "sqlserver"
		stmts = []string{
			"IF DB_ID('" + pluginMigrationDatabase + "') IS NOT NULL ALTER DATABASE " + pluginMigrationDatabase + " SET SINGLE_USER WITH ROLLBACK IMMEDIATE",
			"IF DB_ID('" + pluginMigrationDatabase + "') IS NOT NULL DROP DATABASE " + pluginMigrationDatabase,
			"CREATE DATABASE " + pluginMigrationDatabase,
			"ALTER DATABASE " + pluginMigrationDatabase + " SET READ_COMMITTED_SNAPSHOT ON WITH ROLLBACK IMMEDIATE",
		}
		q := u.Query()
		q.Set("database", pluginMigrationDatabase)
		u.RawQuery = q.Encode()
		scratch = u.String()
	default:
		t.Fatalf("unsupported driver %q", name)
	}
	admin, err := sql.Open(sqlDriver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := admin.Close(); err != nil {
			t.Errorf("closing admin connection: %v", err)
		}
	}()
	for _, stmt := range stmts {
		if _, err := admin.Exec(stmt); err != nil {
			t.Fatalf("preparing the scratch database (%s): %v", stmt, err)
		}
	}
	return scratch
}
