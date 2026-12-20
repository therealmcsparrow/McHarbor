// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package sqldialect

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// shippedPluginsDir is the plugin source tree, relative to this package.
const shippedPluginsDir = "../../../plugins/Plugins"

// tsqlReserved is the T-SQL reserved-keyword list (Microsoft, "Reserved Keywords
// (Transact-SQL)"), the set SQL Server refuses as an unbracketed name.
var tsqlReserved = words(`add all alter and any as asc authorization backup begin between break browse bulk by
cascade case check checkpoint close clustered coalesce collate column commit compute constraint contains
containstable continue convert create cross current current_date current_time current_timestamp current_user
cursor database dbcc deallocate declare default delete deny desc disk distinct distributed double drop dump
else end errlvl escape except exec execute exists exit external fetch file fillfactor for foreign freetext
freetexttable from full function goto grant group having holdlock identity identity_insert identitycol if in
index inner insert intersect into is join key kill left like lineno load merge national nocheck nonclustered
not null nullif of off offsets on open opendatasource openquery openrowset openxml option or order outer over
percent pivot plan precision primary print proc procedure public raiserror read readtext reconfigure
references replication restore restrict return revert revoke right rollback rowcount rowguidcol rule save
schema securityaudit select session_user set setuser shutdown some statistics system_user table tablesample
textsize then to top tran transaction trigger truncate try_convert tsequal union unique unpivot update
updatetext use user values varying view waitfor when where while with within writetext`)

// mysqlKeywords is the MySQL 8.4 reserved-word list; MariaDB 11 reserves a subset of it
// plus a few of its own that the schema does not use.
var mysqlKeywords = words(`accessible add all alter analyze and as asc asensitive before between bigint binary
blob both by call cascade case change char character check collate column condition constraint continue
convert create cross cube cume_dist current_date current_time current_timestamp current_user cursor database
databases day_hour day_microsecond day_minute day_second dec decimal declare default delayed delete
dense_rank desc describe deterministic distinct distinctrow div double drop dual each else elseif empty
enclosed escaped except exists exit explain false fetch first_value float float4 float8 for force foreign
from fulltext function generated get grant group grouping groups having high_priority hour_microsecond
hour_minute hour_second if ignore in index infile inner inout insensitive insert int int1 int2 int3 int4 int8
integer intersect interval into io_after_gtids io_before_gtids is iterate join json_table key keys kill lag
last_value lateral lead leading leave left like limit linear lines load localtime localtimestamp lock long
longblob longtext loop low_priority master_bind master_ssl_verify_server_cert match maxvalue mediumblob
mediumint mediumtext middleint minute_microsecond minute_second mod modifies natural not no_write_to_binlog
nth_value ntile null numeric of on optimize optimizer_costs option optionally or order out outer outfile over
partition percent_rank precision primary procedure purge range rank read reads read_write real recursive
references regexp release rename repeat replace require resignal restrict return revoke right rlike row rows
row_number schema schemas second_microsecond select sensitive separator set show signal smallint spatial
specific sql sqlexception sqlstate sqlwarning sql_big_result sql_calc_found_rows sql_small_result ssl
starting stored straight_join system table terminated then tinyblob tinyint tinytext to trailing trigger true
undo union unique unlock unsigned update usage use using utc_date utc_time utc_timestamp values varbinary
varchar varcharacter varying virtual when where while window with write xor year_month zerofill`)

// postgresReserved is the PostgreSQL "reserved" and "reserved (can be function or type)"
// key-word set; the runtime Postgres translator quotes nothing, so a plugin must use none.
var postgresReserved = words(`all analyse analyze and any array as asc asymmetric authorization binary both case
cast check collate collation column concurrently constraint create cross current_catalog current_date
current_role current_schema current_time current_timestamp current_user default deferrable desc distinct do
else end except false fetch for foreign freeze from full grant group having ilike in initially inner
intersect into is isnull join lateral leading left like limit localtime localtimestamp natural not notnull
null offset on only or order outer overlaps placing primary references returning right select session_user
similar some symmetric table tablesample then to trailing true union unique user using variadic verbose when
where window with`)

func words(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

var (
	pluginCreateTableRE = regexp.MustCompile(`(?is)create\s+table\s+(?:if\s+not\s+exists\s+)?["` + "`" + `\[]?([a-z_][a-z0-9_]*)["` + "`" + `\]]?\s*\((.*?)\n\)`)
	pluginColumnRE      = regexp.MustCompile(`(?i)^["` + "`" + `\[]?([a-z_][a-z0-9_]*)["` + "`" + `\]]?\s+(?:integer|int|text|real|blob|numeric|bigint|varchar|boolean|datetime|float|timestamp|json)\b`)
	pluginAddColumnRE   = regexp.MustCompile(`(?i)add\s+column\s+["` + "`" + `\[]?([a-z_][a-z0-9_]*)`)
	sqlLineCommentRE    = regexp.MustCompile(`--[^\n]*`)
)

// pluginIdentifiers returns every table and column name the shipped plugins' migrations
// declare, keyed by the plugin that declares it.
func pluginIdentifiers(t *testing.T) map[string][]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(shippedPluginsDir, "*", "migrations", "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Skip("no plugin source tree next to the backend")
	}
	out := map[string][]string{}
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		plugin := filepath.Base(filepath.Dir(filepath.Dir(f)))
		text := sqlLineCommentRE.ReplaceAllString(string(body), "")
		for _, m := range pluginCreateTableRE.FindAllStringSubmatch(text, -1) {
			out[strings.ToLower(m[1])] = append(out[strings.ToLower(m[1])], plugin)
			for _, line := range strings.Split(m[2], "\n") {
				if c := pluginColumnRE.FindStringSubmatch(strings.TrimSpace(line)); c != nil {
					out[strings.ToLower(c[1])] = append(out[strings.ToLower(c[1])], plugin)
				}
			}
		}
		for _, m := range pluginAddColumnRE.FindAllStringSubmatch(text, -1) {
			out[strings.ToLower(m[1])] = append(out[strings.ToLower(m[1])], plugin)
		}
	}
	return out
}

// TestPluginIdentifiersAreQuotedPerDialect derives, from the shipped plugins' own
// migrations, every name a backend reserves and requires the runtime quoter of that
// backend to bracket it, so a plugin column such as addon-reporting's `plan` fails here
// instead of on a live SQL Server. Postgres quotes nothing at runtime, so none may appear.
func TestPluginIdentifiersAreQuotedPerDialect(t *testing.T) {
	for name, plugins := range pluginIdentifiers(t) {
		if tsqlReserved[name] && !mssqlRuntimeReserved[name] {
			t.Errorf("%q (%v) is reserved on SQL Server but not in mssqlRuntimeReserved", name, plugins)
		}
		if mysqlKeywords[name] && !mysqlReserved[name] {
			t.Errorf("%q (%v) is reserved on MySQL/MariaDB but not in mysqlReserved", name, plugins)
		}
		if postgresReserved[name] {
			t.Errorf("%q (%v) is reserved on PostgreSQL, whose runtime translator does not quote", name, plugins)
		}
	}
}

// TestRuntimeQuotersAgreeOnPluginColumns pins what each backend sends for the statement
// shapes addon-reporting and addon-kvm use on their reserved columns.
func TestRuntimeQuotersAgreeOnPluginColumns(t *testing.T) {
	cases := []struct {
		name string
		got  string
		want string
	}{
		{"mssql select", MSSQL("SELECT id, document, plan FROM plugin_reporting_reports WHERE id = ?"),
			"SELECT id, document, [plan] FROM plugin_reporting_reports WHERE id = @p1"},
		{"mssql insert", MSSQL("INSERT INTO plugin_reporting_reports (id, prompt, plan, ai_connection_id) VALUES (?, ?, ?, ?)"),
			"INSERT INTO plugin_reporting_reports (id, prompt, [plan], ai_connection_id) VALUES (@p1, @p2, @p3, @p4)"},
		{"mssql update", MSSQL("UPDATE plugin_reporting_reports SET plan = ? WHERE id = ?"),
			"UPDATE plugin_reporting_reports SET [plan] = @p1 WHERE id = @p2"},
		{"mssql qualified", MSSQL("SELECT r.plan FROM plugin_reporting_reports r"),
			"SELECT r.[plan] FROM plugin_reporting_reports r"},
		{"mssql literal untouched", MSSQL("SELECT id FROM t WHERE kind = 'plan'"),
			"SELECT id FROM t WHERE kind = 'plan'"},
		{"mysql release", MySQL("SELECT id, release FROM plugin_compute_images WHERE id = ?"),
			"SELECT id, `release` FROM plugin_compute_images WHERE id = ?"},
		{"postgres untouched", Postgres("SELECT id, plan FROM plugin_reporting_reports WHERE id = ?"),
			"SELECT id, plan FROM plugin_reporting_reports WHERE id = $1"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.name, c.got, c.want)
		}
	}
}
