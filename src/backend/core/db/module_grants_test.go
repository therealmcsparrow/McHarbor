// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestJSONTypeTranslatesOnEveryEngine(t *testing.T) {
	stmt := "UPDATE roles SET permissions = '[]' WHERE json_valid(permissions) AND json_type(permissions) = 'array';"
	for driver, want := range map[Driver]string{
		DriverPostgres: "json_typeof((permissions)::json)",
		DriverMySQL:    "LOWER(JSON_TYPE(permissions))",
		DriverMSSQL:    "WHEN '[' THEN 'array'",
	} {
		got := TranslateStatement(driver, stmt)
		if !strings.Contains(got, want) || regexp.MustCompile(`(?i)\bjson_type\(permissions\)`).MatchString(got) && driver != DriverMySQL {
			t.Errorf("%s left json_type untranslated:\n%s", driver, got)
		}
	}
}

// TestCorrelatedMembershipGuardIsExpressibleOnMySQL: the guard the grant migrations use is no longer a
// correlated JSON_TABLE, which MariaDB refuses and which used to skip the whole statement.
func TestCorrelatedMembershipGuardIsExpressibleOnMySQL(t *testing.T) {
	stmt := `UPDATE roles SET permissions = (
       SELECT json_group_array(value) FROM (
           SELECT value FROM json_each(roles.permissions)
           UNION
           SELECT value FROM json_each(json_array('x.use'))
       )
   )
 WHERE json_valid(permissions) AND json_type(permissions) = 'array'
   AND EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'x.manage')
   AND NOT EXISTS (SELECT 1 FROM json_each(roles.permissions) WHERE value = 'x.use');`
	if !MySQLCanExpress(stmt) {
		t.Fatalf("a correlated json_each guard still needs JSON_TABLE:\n%s", TranslateStatement(DriverMySQL, stmt))
	}
	got := TranslateStatement(DriverMySQL, stmt)
	if strings.Count(got, "JSON_CONTAINS(roles.permissions, '\"x.manage\"')") != 1 || strings.Count(got, "JSON_CONTAINS(roles.permissions, '\"x.use\"')") != 1 {
		t.Errorf("the guards did not become JSON_CONTAINS:\n%s", got)
	}
	if ClassifyStatement(DriverMySQL, stmt) != ExecuteStatement {
		t.Errorf("MySQL still skips the statement: %v", ClassifyStatement(DriverMySQL, stmt))
	}
}

var (
	grantStatementRE = regexp.MustCompile(`(?is)^UPDATE\s+(\w+)\s+SET\s+(\w+)\s*=.*?json_array\('([^']+)'\)`)
	grantGuardRE     = regexp.MustCompile(`(?i)EXISTS \(SELECT 1 FROM json_each\(\w+\.\w+\) WHERE value = '([^']+)'\)`)
)

type grantRule struct {
	table, column, want string
	has                 []string
}

// moduleGrantRules reads every module migration for a role grant guarded by a membership test:
// holders of the guard key must end up holding the granted key.
func moduleGrantRules(t *testing.T) (statements []string, rules []grantRule) {
	t.Helper()
	files, err := filepath.Glob("../../modules/*/migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatalf("module migrations not found: %v", err)
	}
	for _, file := range files {
		raw, err := os.ReadFile(file) //nolint:gosec // G304: a fixed glob over this repository's module migrations
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range SplitStatements(string(raw)) {
			body := stripComments(stmt)
			m := grantStatementRE.FindStringSubmatch(body)
			if m == nil || !strings.Contains(body, "json_each") {
				continue
			}
			statements = append(statements, stmt)
			rule := grantRule{table: m[1], column: m[2], want: m[3]}
			for _, g := range grantGuardRE.FindAllStringSubmatch(body, -1) {
				if g[1] != m[3] {
					rule.has = append(rule.has, g[1])
				}
			}
			if len(rule.has) > 0 {
				rules = append(rules, rule)
			}
		}
	}
	return statements, rules
}

// grantsAreHeld applies every module grant statement to database (twice, because a repair must
// replay) and reports which role presets hold a guard key but not the key it grants.
func grantsAreHeld(t *testing.T, database *sql.DB, driver Driver) {
	t.Helper()
	statements, rules := moduleGrantRules(t)
	if len(statements) < 10 || len(rules) < 10 {
		t.Fatalf("found %d grant statements and %d rules; the module migrations moved", len(statements), len(rules))
	}
	for pass := 0; pass < 2; pass++ {
		for _, stmt := range statements {
			tx, err := database.BeginTx(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := ApplyMigrationText(context.Background(), tx, driver, "grant-test", stmt); err != nil {
				RollbackTx(tx)
				t.Fatalf("%s: %v\n%s", driver, err, firstLine(stmt))
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, r := range rules {
		if r.table != "role_presets" {
			continue
		}
		var held, missing int
		like := func(key string) string { return fmt.Sprintf("%s LIKE '%%\"%s\"%%'", r.column, key) }
		holding := make([]string, len(r.has))
		for i, key := range r.has {
			holding[i] = like(key)
		}
		where := strings.Join(holding, " AND ")
		if err := database.QueryRow("SELECT COUNT(*) FROM role_presets WHERE " + where).Scan(&held); err != nil {
			t.Fatal(err)
		}
		if err := database.QueryRow("SELECT COUNT(*) FROM role_presets WHERE " + where + " AND NOT (" + like(r.want) + ")").Scan(&missing); err != nil {
			t.Fatal(err)
		}
		if missing > 0 {
			t.Errorf("%s: %d of %d presets holding %v still lack %s", driver, missing, held, r.has, r.want)
		}
	}
}

func TestModuleGrantsApplyOnSQLite(t *testing.T) {
	database, err := openSQLite(filepath.Join(t.TempDir(), "grants.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }() //nolint:errcheck // test teardown
	if err := Migrate(database, DriverSQLite); err != nil {
		t.Fatal(err)
	}
	grantsAreHeld(t, database, DriverSQLite)
}

// TestModuleGrantsApplyOnEveryEngine runs the grant statements of every module on the engine a DSN names:
// each must execute (json_type, json_each and a correlated membership guard used to fail or be skipped
// outside SQLite) and leave every preset holding what it should, replayed twice.
func TestModuleGrantsApplyOnEveryEngine(t *testing.T) {
	for _, c := range []struct {
		env    string
		driver Driver
		open   func(string) (*sql.DB, error)
	}{
		{"MCHARBOR_TEST_PG_DSN", DriverPostgres, openPostgres},
		{"MCHARBOR_TEST_MYSQL_DSN", DriverMySQL, openMySQL},
		{"MCHARBOR_TEST_MARIADB_DSN", DriverMySQL, openMySQL},
		{"MCHARBOR_TEST_MSSQL_DSN", DriverMSSQL, openMSSQL},
	} {
		t.Run(c.env, func(t *testing.T) {
			dsn := os.Getenv(c.env)
			if dsn == "" {
				t.Skipf("%s not set", c.env)
			}
			database, err := c.open(dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = database.Close() }() //nolint:errcheck // test teardown
			if err := Migrate(database, c.driver); err != nil {
				t.Fatal(err)
			}
			grantsAreHeld(t, database, c.driver)
		})
	}
}

// TestAddColumnIfMissingRunsOnceWhereverTheColumnIs: the marked statement adds a column only where it
// is missing, so a repair migration applies on a table that has one of its columns, has none, and on replay.
func TestAddColumnIfMissingRunsOnceWhereverTheColumnIs(t *testing.T) {
	text := "-- mcharbor:add-column-if-missing\nALTER TABLE nits5_columns ADD COLUMN extra INTEGER NOT NULL DEFAULT 0;\n" +
		"-- mcharbor:add-column-if-missing\nALTER TABLE nits5_columns ADD COLUMN label TEXT NOT NULL DEFAULT '';\n"
	apply := func(t *testing.T, database *sql.DB, driver Driver) {
		t.Helper()
		tx, err := database.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := ApplyMigrationText(context.Background(), tx, driver, "columns", text); err != nil {
			RollbackTx(tx)
			t.Fatalf("%s: %v", driver, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	run := func(t *testing.T, database *sql.DB, driver Driver) {
		t.Helper()
		_, _ = database.Exec("DROP TABLE nits5_columns") //nolint:errcheck // absent on a clean database
		if _, err := database.Exec("CREATE TABLE nits5_columns (id INTEGER PRIMARY KEY, extra INTEGER NOT NULL DEFAULT 0)"); err != nil {
			t.Fatal(err)
		}
		defer func() { _, _ = database.Exec("DROP TABLE nits5_columns") }() //nolint:errcheck // teardown
		apply(t, database, driver)
		apply(t, database, driver)
		var n int
		if err := database.QueryRow(columnsCountSQL(driver)).Scan(&n); err != nil || n != 3 {
			t.Fatalf("%s: nits5_columns has %d columns (%v), want 3", driver, n, err)
		}
	}
	t.Run("sqlite", func(t *testing.T) {
		database, err := openSQLite(filepath.Join(t.TempDir(), "cols.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = database.Close() }() //nolint:errcheck // test teardown
		run(t, database, DriverSQLite)
	})
	for _, c := range []struct {
		env    string
		driver Driver
		open   func(string) (*sql.DB, error)
	}{
		{"MCHARBOR_TEST_PG_DSN", DriverPostgres, openPostgres},
		{"MCHARBOR_TEST_MYSQL_DSN", DriverMySQL, openMySQL},
		{"MCHARBOR_TEST_MARIADB_DSN", DriverMySQL, openMySQL},
		{"MCHARBOR_TEST_MSSQL_DSN", DriverMSSQL, openMSSQL},
	} {
		t.Run(c.env, func(t *testing.T) {
			dsn := os.Getenv(c.env)
			if dsn == "" {
				t.Skipf("%s not set", c.env)
			}
			database, err := c.open(dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = database.Close() }() //nolint:errcheck // test teardown
			run(t, database, c.driver)
		})
	}
}

func columnsCountSQL(driver Driver) string {
	switch driver {
	case DriverPostgres:
		return "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = 'nits5_columns'"
	case DriverMySQL:
		return "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = 'nits5_columns'"
	case DriverMSSQL:
		return "SELECT COUNT(*) FROM information_schema.columns WHERE table_name = 'nits5_columns'"
	}
	return "SELECT COUNT(*) FROM pragma_table_info('nits5_columns')"
}

func TestMarkerMustSitAboveAnAddColumn(t *testing.T) {
	database, err := openSQLite(filepath.Join(t.TempDir(), "bad.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = database.Close() }() //nolint:errcheck // test teardown
	_, err = dropPresentColumns(context.Background(), database, DriverSQLite, "bad", "-- mcharbor:add-column-if-missing\nCREATE TABLE x (id INTEGER);")
	if err == nil {
		t.Fatal("a marker above a CREATE TABLE was accepted")
	}
}
