// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/atrest"
)

// RuleKind says how a registry rule finds and re-seals the values in its column.
type RuleKind string

const (
	// RuleColumn is a column whose whole value is one sealed value (or plaintext, left alone).
	RuleColumn RuleKind = "column"
	// RuleJSONMap is a JSON object column whose string values are sealed one by one, so the
	// non-secret keys stay readable without a decrypt.
	RuleJSONMap RuleKind = "json_map"
	// RuleVault is a vault column: values are sealed as v2a bound to `secret:<secret id>`.
	RuleVault RuleKind = "vault"
	// RulePlugin is a plugin table cell found by discovery, re-sealed only when the whole
	// trimmed cell is one sealed value.
	RulePlugin RuleKind = "plugin"
	// RulePluginJSON is a plugin column the plugin declared (encrypted-columns) as JSON with
	// sealed strings at known paths; those are re-sealed in place, the rest of the cell is kept.
	RulePluginJSON RuleKind = "plugin_json"
)

// Rule names one column that holds sealed values. Table, Keys, Value and AAD are SQL
// identifiers taken only from the static registry or a schema listing, never from a request.
type Rule struct {
	Table string
	// Keys is the primary key, in order; batches walk the rows by it.
	Keys  []string
	Value string
	Kind  RuleKind
	// AAD is the column whose value names the secret a vault value is bound to.
	AAD string
	// V1Wrapped marks identity provider config, whose v1 values carry an extra `enc:v1:`
	// wrapper in front of the sealed value; ring values are stored bare.
	V1Wrapped bool
	// IntKeys marks, per key column, an integer key the saved cursor is parsed back into.
	IntKeys []bool
	// JSONPaths are a RulePluginJSON column's declared paths, already split into segments.
	JSONPaths [][]string
}

// Name is "table.column", the label progress rows and logs use.
func (r Rule) Name() string { return r.Table + "." + r.Value }

// extraColumns are whole-value columns sealed by a module that the at-rest backfill list
// leaves to the module's own backfill, or that were added after it.
var extraColumns = []Rule{
	{Table: "git_repos", Keys: []string{"id"}, Value: "api_token"},
	{Table: "git_repos", Keys: []string{"id"}, Value: "ssh_passphrase"},
	{Table: "desired_states", Keys: []string{"id"}, Value: "config"},
	{Table: "desired_states", Keys: []string{"id"}, Value: "spec"},
	{Table: "update_webhooks", Keys: []string{"id"}, Value: "secret"},
	{Table: "identity_providers", Keys: []string{"id"}, Value: "sp_certificate"},
	{Table: "build_definitions", Keys: []string{"id"}, Value: "webhook_secret"},
	{Table: "stack_environment_variables", Keys: []string{"id"}, Value: "value"},
	// External secret copies, sealed whole by the secrets module and readable only by its fetcher.
	{Table: "secret_source_copies", Keys: []string{"source_id", "ref"}, Value: "value"},
	// Host-owned plugin config: is_secret rows hold a sealed value, the rest plaintext.
	{Table: "plugin_config", Keys: []string{"origin", "key"}, Value: "value_enc"},
	// API-key signing secrets, sealed whole by the api_keys module; a key without signing
	// stores '', which the sweep's sealed-prefix filter leaves alone.
	{Table: "api_keys", Keys: []string{"id"}, Value: "signing_secret"},
	// A rotated agent token waiting for the agent to confirm it.
	{Table: "agent_token_rotations", Keys: []string{"id"}, Value: "token_enc"},
	// Sealed-backup passphrases, earlier ones included: a backup made under one restores only while it opens.
	{Table: "secret_backup_keys", Keys: []string{"id"}, Value: "passphrase_enc"},
	// Staged imports live 24 hours, long enough for a key change to fall inside.
	{Table: "import_items", Keys: []string{"id"}, Value: "compose_enc"},
	{Table: "import_items", Keys: []string{"id"}, Value: "env_enc"},
	{Table: "import_items", Keys: []string{"id"}, Value: "overrides_enc"},
	{Table: "import_items", Keys: []string{"id"}, Value: "secret_enc"},
}

// jsonMapColumns hold a JSON object whose secret fields are sealed per key.
var jsonMapColumns = []Rule{
	{Table: "identity_providers", Keys: []string{"id"}, Value: "config", Kind: RuleJSONMap, V1Wrapped: true},
	{Table: "audit_log_forwarders", Keys: []string{"id"}, Value: "config", Kind: RuleJSONMap},
	{Table: "scanner_configs", Keys: []string{"id"}, Value: "config", Kind: RuleJSONMap},
	{Table: "container_backup_snapshot_configs", Keys: []string{"id"}, Value: "config", Kind: RuleJSONMap},
}

// vaultColumns are the vault's own values; a version is bound to the secret it belongs to,
// so rollback can move ciphertext between versions of one secret.
var vaultColumns = []Rule{
	{Table: "secrets", Keys: []string{"id"}, Value: "value", Kind: RuleVault, AAD: "id"},
	{Table: "secret_versions", Keys: []string{"id"}, Value: "value", Kind: RuleVault, AAD: "secret_id"},
}

// Registry returns every host column that holds sealed values, in sweep order: the at-rest
// list, the vault adoption catalog, the extra columns, the JSON maps, then the vault.
// Plugin tables are not listed; DiscoverPluginRules finds them in the live schema.
func Registry() []Rule {
	out := make([]Rule, 0, len(atrest.Columns)+len(extraColumns)+len(jsonMapColumns)+len(vaultColumns)+8)
	seen := map[string]bool{}
	add := func(r Rule) {
		if r.Kind == "" {
			r.Kind = RuleColumn
		}
		if seen[r.Name()] {
			return
		}
		seen[r.Name()] = true
		out = append(out, r)
	}
	for _, r := range vaultColumns {
		// Claimed first, so the at-rest entries for the same columns do not become plain rules.
		seen[r.Name()] = true
	}
	for _, c := range atrest.Columns {
		add(Rule{Table: c.Table, Keys: []string{c.ID}, Value: c.Value})
	}
	for _, c := range secrets.LegacyCatalog() {
		add(Rule{Table: c.Table, Keys: []string{c.IDColumn}, Value: c.ValueColumn})
	}
	for _, r := range extraColumns {
		add(r)
	}
	for _, r := range jsonMapColumns {
		add(r)
	}
	out = append(out, vaultColumns...)
	return out
}

// pluginTablePrefix is the host rule for plugin-owned tables (`plugin_<slug>_*`); host tables
// that share the prefix are swept too, which is harmless because only sealed cells change.
const pluginTablePrefix = "plugin_"

// Discovery is what DiscoverPluginRules found: the rules to sweep and the plugin tables it
// could not sweep because they have no primary key (outside SQLite, which has rowid).
type Discovery struct {
	Rules []Rule
	// Undeclared lists "table.column" names a plugin declared as encrypted that the live table
	// does not have as a text column; the run logs them, since the declaration is then wrong.
	Undeclared []string
	// Skipped lists plugin tables that cannot be walked by key, so their cells are only counted.
	Skipped []SkippedTable
	// Unreadable lists plugin tables whose catalog read failed; they are reported and passed over so
	// one table cannot stall every sweep. One whose columns were read is in Skipped too.
	Unreadable []UnreadableTable
}

// UnreadableTable is a plugin table discovery could not describe, with the error for the log.
type UnreadableTable struct {
	Table string
	Err   error
}

// SkippedTable is a plugin table the sweep cannot walk by key; its text columns still count
// towards the retire check, so a key is never retired while one of its cells may hold a value.
type SkippedTable struct {
	Table   string
	Columns []string
}

// DiscoverPluginRules lists every `plugin_*` table's text columns from the live schema,
// leaving out tables the static registry already covers. decls are the plugins' encrypted-columns
// declarations: a declared JSON column is swept by its paths, and declared keys walk a table that
// has no primary key of its own.
func DiscoverPluginRules(ctx context.Context, database *sql.DB, driver db.Driver, registry []Rule, decls []plugincaps.Capability) (Discovery, error) {
	tables, err := db.ListTables(ctx, database, driver)
	if err != nil {
		return Discovery{}, err
	}
	covered := map[string]bool{}
	for _, r := range registry {
		covered[strings.ToLower(r.Table)] = true
	}
	declared := declarationsByTable(decls)
	var out Discovery
	// bounded by the tables in the schema
	for _, table := range tables {
		if !strings.HasPrefix(strings.ToLower(table), pluginTablePrefix) || covered[strings.ToLower(table)] {
			continue
		}
		cols, err := columnTypesOf(ctx, database, driver, table)
		if err != nil {
			if ctx.Err() != nil {
				return Discovery{}, ctx.Err()
			}
			out.Unreadable = append(out.Unreadable, UnreadableTable{Table: table, Err: err})
			continue
		}
		var text []string
		for _, c := range cols {
			if isTextType(c.typ) {
				text = append(text, c.name)
			}
		}
		decl, isDeclared := declared[strings.ToLower(table)]
		if isDeclared {
			out.Undeclared = append(out.Undeclared, missingDeclared(table, decl, text)...)
		}
		if len(text) == 0 {
			continue
		}
		keys, intKeys, err := walkKey(ctx, database, driver, table, cols)
		if err == nil && len(keys) == 0 && isDeclared {
			keys, intKeys = declaredKeys(decl.Keys, cols)
		}
		if err != nil {
			if ctx.Err() != nil {
				return Discovery{}, ctx.Err()
			}
			// Its columns are known, so its cells still count toward the retire and previous-master checks.
			out.Unreadable = append(out.Unreadable, UnreadableTable{Table: table, Err: err})
			out.Skipped = append(out.Skipped, SkippedTable{Table: table, Columns: text})
			continue
		}
		if len(keys) == 0 {
			out.Skipped = append(out.Skipped, SkippedTable{Table: table, Columns: text})
			continue
		}
		for _, col := range text {
			if slices.ContainsFunc(keys, func(k string) bool { return strings.EqualFold(k, col) }) {
				continue
			}
			r := Rule{Table: table, Keys: keys, Value: col, Kind: RulePlugin, IntKeys: intKeys}
			if paths := declaredPaths(decl, col); len(paths) > 0 {
				r.Kind, r.JSONPaths = RulePluginJSON, paths
			}
			out.Rules = append(out.Rules, r)
		}
	}
	return out, nil
}

// declarationsByTable indexes the declarations by lower-cased table name. Two plugins naming one
// table (possible only where one slug's prefix contains another's) resolve to the first in the
// registry's slug order, so the answer never depends on load order.
func declarationsByTable(decls []plugincaps.Capability) map[string]plugincaps.Capability {
	out := make(map[string]plugincaps.Capability, len(decls))
	for _, d := range decls {
		if d.Kind != plugincaps.KindEncryptedColumns || !strings.HasPrefix(d.Table, pluginTablePrefix) {
			continue
		}
		if _, dup := out[strings.ToLower(d.Table)]; !dup {
			out[strings.ToLower(d.Table)] = d
		}
	}
	return out
}

// missingDeclared names the declared columns the live table does not have as text columns.
func missingDeclared(table string, decl plugincaps.Capability, text []string) []string {
	var out []string
	for _, c := range decl.Columns {
		if !slices.ContainsFunc(text, func(t string) bool { return strings.EqualFold(t, c.Name) }) {
			out = append(out, table+"."+c.Name)
		}
	}
	return out
}

// declaredKeys returns the declared walk key when every column of it exists, with which are
// integers; none otherwise, so the table stays skipped and counted rather than walked wrongly.
func declaredKeys(keys []string, cols []columnType) ([]string, []bool) {
	if len(keys) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(keys))
	ints := make([]bool, 0, len(keys))
	for _, k := range keys {
		i := slices.IndexFunc(cols, func(c columnType) bool { return strings.EqualFold(c.name, k) })
		if i < 0 {
			return nil, nil
		}
		out = append(out, cols[i].name)
		ints = append(ints, isIntType(cols[i].typ))
	}
	return out, ints
}

// declaredPaths returns the parsed JSON paths a declaration gives col; none for an undeclared
// column or one declared as a whole value. Paths were validated at load, so a parse error only
// drops that one path.
func declaredPaths(decl plugincaps.Capability, col string) [][]string {
	for _, c := range decl.Columns {
		if !strings.EqualFold(c.Name, col) {
			continue
		}
		var out [][]string
		for _, p := range c.JSONPaths {
			if segs, err := plugincaps.ParseJSONPath(p); err == nil {
				out = append(out, segs)
			}
		}
		return out
	}
	return nil
}

// sqliteRowid is the implicit key of a SQLite table declared without a primary key.
const sqliteRowid = "rowid"

// walkKey returns the columns a table is walked by, in key order, with which of them are integers:
// its primary key, or rowid for a keyless SQLite table; none when it cannot be walked.
func walkKey(ctx context.Context, database *sql.DB, driver db.Driver, table string, cols []columnType) ([]string, []bool, error) {
	keys, err := primaryKeyOf(ctx, database, driver, table)
	if err != nil {
		return nil, nil, err
	}
	if len(keys) == 0 {
		if driver != db.DriverSQLite || slices.ContainsFunc(cols, func(c columnType) bool { return strings.EqualFold(c.name, sqliteRowid) }) {
			return nil, nil, nil
		}
		return []string{sqliteRowid}, []bool{true}, nil
	}
	ints := make([]bool, len(keys))
	for i, k := range keys {
		for _, c := range cols {
			if strings.EqualFold(c.name, k) {
				ints[i] = isIntType(c.typ)
			}
		}
	}
	return keys, ints, nil
}

// primaryKeyOf and columnTypesOf are the catalog reads discovery uses; seams so a test can fail one table.
var (
	primaryKeyOf  = primaryKey
	columnTypesOf = columnTypes
)

// primaryKeyQuery is the driver's catalog query for a table's primary key columns in key order.
func primaryKeyQuery(driver db.Driver) string {
	switch driver {
	case db.DriverPostgres:
		return `SELECT a.attname
			  FROM pg_index x
			  JOIN pg_class c ON c.oid = x.indrelid
			  JOIN pg_namespace n ON n.oid = c.relnamespace
			  JOIN LATERAL unnest(x.indkey) WITH ORDINALITY AS k(attnum, ord) ON TRUE
			  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum = k.attnum
			 WHERE x.indisprimary AND n.nspname = current_schema() AND c.relname = ? AND k.ord <= x.indnkeyatts
			 ORDER BY k.ord`
	case db.DriverMySQL:
		return `SELECT column_name
			  FROM information_schema.key_column_usage
			 WHERE table_schema = DATABASE() AND table_name = ? AND constraint_name = 'PRIMARY'
			 ORDER BY ordinal_position`
	case db.DriverMSSQL:
		return `SELECT c.name
			  FROM sys.indexes i
			  JOIN sys.index_columns ic ON ic.object_id = i.object_id AND ic.index_id = i.index_id
			  JOIN sys.columns c ON c.object_id = ic.object_id AND c.column_id = ic.column_id
			 WHERE i.object_id = OBJECT_ID(?) AND i.is_primary_key = 1
			 ORDER BY ic.key_ordinal`
	default:
		return `SELECT name FROM pragma_table_info(?) WHERE pk > 0 ORDER BY pk`
	}
}

// primaryKey reads a table's primary key columns in key order from the catalog. It lives here
// rather than in core/db, which plugins link, so the plugin ABI does not change.
func primaryKey(ctx context.Context, database *sql.DB, driver db.Driver, table string) ([]string, error) {
	rows, err := database.QueryContext(ctx, primaryKeyQuery(driver), table)
	if err != nil {
		return nil, fmt.Errorf("reading the primary key of %s: %w", table, err)
	}
	defer func() { db.CloseRows(rows) }()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, fmt.Errorf("reading the primary key of %s: %w", table, err)
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the primary key of %s: %w", table, err)
	}
	return keys, nil
}

type columnType struct{ name, typ string }

// columnTypes reads a table's declared column types from an empty result, which every driver
// reports the same way without a per-driver catalog query.
func columnTypes(ctx context.Context, database *sql.DB, driver db.Driver, table string) ([]columnType, error) {
	rows, err := database.QueryContext(ctx, "SELECT * FROM "+db.QuoteIdent(driver, table)+" WHERE 1 = 0")
	if err != nil {
		return nil, fmt.Errorf("reading columns of %s: %w", table, err)
	}
	defer func() { db.CloseRows(rows) }()
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, fmt.Errorf("reading column types of %s: %w", table, err)
	}
	out := make([]columnType, 0, len(types))
	for _, t := range types {
		out = append(out, columnType{name: t.Name(), typ: strings.ToUpper(t.DatabaseTypeName())})
	}
	return out, rows.Err()
}

// isTextType reports whether a declared type can hold a sealed string. An empty type is an
// untyped SQLite column, which can hold text too.
func isTextType(t string) bool {
	if t == "" {
		return true
	}
	for _, s := range []string{"TEXT", "CHAR", "CLOB", "STRING"} {
		if strings.Contains(t, s) {
			return true
		}
	}
	return false
}

// isIntType reports whether a key column is an integer, so a saved cursor is compared as one.
func isIntType(t string) bool {
	return strings.Contains(t, "INT") || t == "SERIAL" || t == "BIGSERIAL"
}

// existingRules drops rules whose table or column is not in the schema (a module that is not
// linked, or a column a later migration dropped), so one gap never stops the sweep.
func existingRules(ctx context.Context, database *sql.DB, driver db.Driver, rules []Rule) ([]Rule, error) {
	tables, err := tableSet(ctx, database, driver)
	if err != nil {
		return nil, err
	}
	cache := map[string][]string{}
	out := make([]Rule, 0, len(rules))
	// bounded by the registry
	for _, r := range rules {
		cols, ok := cache[r.Table]
		if !ok {
			if tables[strings.ToLower(r.Table)] {
				got, err := db.TableColumns(ctx, database, driver, r.Table)
				if err != nil {
					return nil, err
				}
				cols = got
			}
			cache[r.Table] = cols
		}
		need := append(append([]string{r.Value}, r.Keys...), r.AAD)
		if hasAll(cols, need) {
			out = append(out, r)
		}
	}
	return out, nil
}

func tableSet(ctx context.Context, database *sql.DB, driver db.Driver) (map[string]bool, error) {
	tables, err := db.ListTables(ctx, database, driver)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(tables))
	for _, t := range tables {
		set[strings.ToLower(t)] = true
	}
	return set, nil
}

func hasAll(cols, need []string) bool {
	for _, n := range need {
		if n == "" {
			continue
		}
		if !slices.ContainsFunc(cols, func(c string) bool { return strings.EqualFold(c, n) }) {
			return false
		}
	}
	return true
}

// LiveRegistry is Registry without the columns this database does not have yet or any more.
func LiveRegistry(ctx context.Context, database *sql.DB, driver db.Driver) ([]Rule, error) {
	return existingRules(ctx, database, driver, Registry())
}
