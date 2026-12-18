// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/atrest"
	_ "github.com/therealmcsparrow/mcharbor/internal/modules" // every module's migrations, so the schema is the full one
	"github.com/therealmcsparrow/mcharbor/modules/encryptionkeys"
	"github.com/therealmcsparrow/mcharbor/modules/registry"
	"github.com/therealmcsparrow/mcharbor/modules/updates"
	"github.com/therealmcsparrow/mcharbor/modules/webhooks"
)

var coverMaster = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{5}, 32))

// fullDB is a fresh database with every linked module's schema and a loaded key ring.
func fullDB(t *testing.T) (*sql.DB, *encryption.Service) {
	t.Helper()
	database, err := db.Open(db.Config{Driver: db.DriverSQLite, Path: filepath.Join(t.TempDir(), "full.db")})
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
	enc, err := encryption.New(t.TempDir(), coverMaster)
	if err != nil {
		t.Fatal(err)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := encryptionkeys.NewReloader(encryptionkeys.NewStore(database), enc, quiet).Boot(context.Background(),
		func(context.Context, bool) error { return nil }); err != nil {
		t.Fatal(err)
	}
	return database, enc
}

type allowAll struct{}

func (allowAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

// sealedColumns lists every non-plugin table.column whose cells carry a sealed value anywhere
// in them; it is the ground truth the registry is checked against.
func sealedColumns(t *testing.T, database *sql.DB) map[string]bool {
	t.Helper()
	ctx := context.Background()
	tables, err := db.ListTables(ctx, database, db.DriverSQLite)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, table := range tables {
		if strings.HasPrefix(table, "plugin_") && table != "plugin_config" {
			continue
		}
		cols, err := db.TableColumns(ctx, database, db.DriverSQLite, table)
		if err != nil {
			t.Fatal(err)
		}
		for _, col := range cols {
			q := `SELECT COUNT(*) FROM ` + db.QuoteIdent(db.DriverSQLite, table) + ` WHERE CAST(` + db.QuoteIdent(db.DriverSQLite, col) + ` AS TEXT) LIKE '%enc:v%'`
			var n int
			if err := database.QueryRowContext(ctx, q).Scan(&n); err != nil {
				t.Fatalf("%s.%s: %v", table, col, err)
			}
			if n > 0 {
				out[table+"."+col] = true
			}
		}
	}
	return out
}

// missingFrom returns the sealed columns no rule names.
func missingFrom(sealed map[string]bool, rules []encryptionkeys.Rule) []string {
	known := map[string]bool{}
	for _, r := range rules {
		known[r.Name()] = true
	}
	var missing []string
	for name := range sealed {
		if !known[name] {
			missing = append(missing, name)
		}
	}
	return missing
}

// writeThroughModules seals values through real writers: the at-rest backfill over every column
// it owns, the vault service (create and rotate), and three module services.
func writeThroughModules(t *testing.T, database *sql.DB, enc *encryption.Service) {
	t.Helper()
	ctx := context.Background()
	for _, c := range atrest.Columns {
		insertRow(t, database, c.Table, map[string]any{c.ID: xid.New().String(), c.Value: "plain-" + c.Table + "-" + c.Value})
	}
	if _, err := atrest.Backfill(ctx, database, enc, atrest.Columns); err != nil {
		t.Fatalf("at-rest backfill: %v", err)
	}
	insertRow(t, database, "users", map[string]any{"id": "u1"})
	vault := secrets.NewService(database, enc, allowAll{})
	s, _, err := vault.Create(ctx, "u1", "", secrets.CreateRequest{Name: "COVER_TOKEN", Value: "v-one"})
	if err != nil {
		t.Fatalf("vault create: %v", err)
	}
	if _, _, err := vault.Rotate(ctx, "u1", "", s.ID, secrets.RotateRequest{Value: "v-two"}); err != nil {
		t.Fatalf("vault rotate: %v", err)
	}
	if _, err := webhooks.NewService(database, enc).Create(ctx, webhooks.CreateWebhookInput{Name: "w", URL: "https://example.invalid/hook", Secret: "s3cret", Events: "*"}); err != nil {
		t.Fatalf("webhook create: %v", err)
	}
	if _, err := registry.NewService(database, enc).Create(ctx, "u1", registry.CreateRegistryInput{Name: "r", URL: "registry.example.invalid", Username: "u", Password: "pw"}); err != nil {
		t.Fatalf("registry create: %v", err)
	}
	if _, err := updates.NewWebhookService(database, enc).Create(ctx, updates.CreateWebhookInput{Name: "uw", Kind: "generic"}); err != nil {
		t.Logf("update webhook create skipped: %v", err)
	}
}

// insertRow writes one row with vals, filling every other NOT NULL column without a default
// with a unique dummy, with foreign keys off so the row needs no parents.
func insertRow(t *testing.T, database *sql.DB, table string, vals map[string]any) {
	t.Helper()
	ctx := context.Background()
	conn, err := database.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			t.Errorf("closing conn: %v", err)
		}
	}()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = ON`); err != nil {
			t.Errorf("foreign keys back on: %v", err)
		}
	}()
	cols := requiredDummies(t, conn, table)
	for k, v := range vals {
		cols[k] = v
	}
	names := make([]string, 0, len(cols))
	args := make([]any, 0, len(cols))
	marks := make([]string, 0, len(cols))
	for k, v := range cols {
		names = append(names, db.QuoteIdent(db.DriverSQLite, k))
		args = append(args, v)
		marks = append(marks, "?")
	}
	q := `INSERT INTO ` + db.QuoteIdent(db.DriverSQLite, table) + ` (` + strings.Join(names, ", ") + `) VALUES (` + strings.Join(marks, ", ") + `)`
	if _, err := conn.ExecContext(ctx, q, args...); err != nil {
		t.Fatalf("fixture row in %s: %v", table, err)
	}
}

// requiredDummies returns a unique dummy for every NOT NULL column of table without a default.
func requiredDummies(t *testing.T, conn *sql.Conn, table string) map[string]any {
	t.Helper()
	rows, err := conn.QueryContext(context.Background(), `SELECT name, type, "notnull", dflt_value FROM pragma_table_info(?)`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.CloseRows(rows) }()
	cols := map[string]any{}
	for rows.Next() {
		var name, typ string
		var notNull int
		var dflt sql.NullString
		if err := rows.Scan(&name, &typ, &notNull, &dflt); err != nil {
			t.Fatal(err)
		}
		if notNull == 1 && !dflt.Valid {
			if strings.Contains(strings.ToUpper(typ), "INT") {
				cols[name] = 0
			} else {
				cols[name] = xid.New().String()
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return cols
}

// TestRegistryCoversEveryEncryptedColumn writes sealed values through real writers into a fresh
// full-schema database and fails when any column holding one is missing from the registry; it
// also checks that every registry rule names a real column and that the base lists are covered.
func TestRegistryCoversEveryEncryptedColumn(t *testing.T) {
	database, enc := fullDB(t)
	rules := encryptionkeys.Registry()

	names := map[string]bool{}
	for _, r := range rules {
		names[r.Name()] = true
	}
	for _, c := range atrest.Columns {
		if !names[c.Table+"."+c.Value] {
			t.Errorf("at-rest column %s.%s missing from the registry", c.Table, c.Value)
		}
	}
	for _, c := range secrets.LegacyCatalog() {
		if !names[c.Table+"."+c.ValueColumn] {
			t.Errorf("adopt catalog column %s.%s missing from the registry", c.Table, c.ValueColumn)
		}
	}

	ctx := context.Background()
	for _, r := range rules {
		cols, err := db.TableColumns(ctx, database, db.DriverSQLite, r.Table)
		if err != nil {
			t.Errorf("registry rule %s: table missing: %v", r.Name(), err)
			continue
		}
		need := append(append([]string{r.Value}, r.Keys...), r.AAD)
		for _, n := range need {
			if n == "" {
				continue
			}
			found := false
			for _, c := range cols {
				if strings.EqualFold(c, n) {
					found = true
				}
			}
			if !found {
				t.Errorf("registry rule %s names column %q, which %s does not have", r.Name(), n, r.Table)
			}
		}
	}

	writeThroughModules(t, database, enc)
	sealed := sealedColumns(t, database)
	if len(sealed) < 10 {
		t.Fatalf("only %d sealed columns written; the fixture writers did not run", len(sealed))
	}
	if missing := missingFrom(sealed, rules); len(missing) > 0 {
		t.Errorf("columns holding sealed values are missing from the registry: %v", missing)
	}

	// The check must be able to fail: without the webhooks rule its sealed column is reported.
	var without []encryptionkeys.Rule
	for _, r := range rules {
		if r.Name() != "webhooks.secret" {
			without = append(without, r)
		}
	}
	if missing := missingFrom(sealed, without); len(missing) != 1 || missing[0] != "webhooks.secret" {
		t.Errorf("a registry without webhooks.secret should report exactly it, got %v", missing)
	}
}

// fixtureValue is one stored value and the plaintext(s) it must keep opening to.
type fixtureValue struct {
	rule   encryptionkeys.Rule
	keys   []any
	stored string
	plain  string
	aad    string
}

// sealFor stores plain in r's form: v1 when legacy, otherwise under the active key.
func sealFor(t *testing.T, enc *encryption.Service, r encryptionkeys.Rule, plain, aad string, legacy bool) string {
	t.Helper()
	var (
		v   string
		err error
	)
	switch {
	case legacy:
		v, err = enc.EncryptMaster(plain)
	case r.Kind == encryptionkeys.RuleVault:
		v, err = enc.EncryptWithAAD(plain, "secret:"+aad)
	default:
		v, err = enc.Encrypt(plain)
	}
	if err != nil {
		t.Fatal(err)
	}
	if r.Kind == encryptionkeys.RuleJSONMap {
		inner := v
		if legacy && r.V1Wrapped {
			inner = "enc:v1:" + v
		}
		raw, err := json.Marshal(map[string]any{"secret": inner, "host": "example.invalid", "port": 8080})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	return v
}

// TestSweepReencryptsAllRegistryColumns stores a value under the old data key and a v1 value in
// every registry column, rotates, sweeps, and checks each now opens under the new key.
func TestSweepReencryptsAllRegistryColumns(t *testing.T) {
	database, enc := fullDB(t)
	ctx := context.Background()
	oldKid := enc.ActiveKid()
	var fixtures []fixtureValue
	for i, r := range encryptionkeys.Registry() {
		for _, legacy := range []bool{false, true} {
			vals := map[string]any{}
			keys := make([]any, len(r.Keys))
			for k, name := range r.Keys {
				keys[k] = xid.New().String()
				vals[name] = keys[k]
			}
			aad := ""
			if r.AAD != "" {
				aad = xid.New().String()
				if r.AAD == r.Keys[0] {
					aad = keys[0].(string)
				}
				vals[r.AAD] = aad
			}
			plain := "plain-" + r.Name() + "-" + string(rune('a'+i%26))
			stored := sealFor(t, enc, r, plain, aad, legacy)
			vals[r.Value] = stored
			insertRow(t, database, r.Table, vals)
			fixtures = append(fixtures, fixtureValue{rule: r, keys: keys, stored: stored, plain: plain, aad: aad})
		}
	}

	w := encryptionkeys.NewRekeyer(encryptionkeys.NewStore(database), database, enc, slog.New(slog.NewTextHandler(io.Discard, nil)), nil, nil)
	newKid, err := w.RotateDataKey(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if newKid == oldKid {
		t.Fatal("rotation kept the old kid")
	}
	if err := w.Tick(ctx); err != nil {
		t.Fatal(err)
	}

	for _, f := range fixtures {
		var got string
		where := make([]string, len(f.rule.Keys))
		for i, k := range f.rule.Keys {
			where[i] = db.QuoteIdent(db.DriverSQLite, k) + " = ?"
		}
		q := `SELECT ` + db.QuoteIdent(db.DriverSQLite, f.rule.Value) + ` FROM ` + db.QuoteIdent(db.DriverSQLite, f.rule.Table) + ` WHERE ` + strings.Join(where, " AND ")
		if err := database.QueryRowContext(ctx, q, f.keys...).Scan(&got); err != nil {
			t.Fatalf("%s: %v", f.rule.Name(), err)
		}
		value := got
		if f.rule.Kind == encryptionkeys.RuleJSONMap {
			var m map[string]any
			if err := json.Unmarshal([]byte(got), &m); err != nil {
				t.Fatalf("%s: %v", f.rule.Name(), err)
			}
			if m["host"] != "example.invalid" || m["port"] != float64(8080) {
				t.Errorf("%s: plain keys changed: %v", f.rule.Name(), m)
			}
			value, _ = m["secret"].(string)
		}
		kid, format := encryption.KidOf(value)
		wantFormat := "v2"
		if f.rule.Kind == encryptionkeys.RuleVault {
			wantFormat = "v2a"
		}
		if kid != newKid || format != wantFormat {
			t.Errorf("%s: value is %s under %q, want %s under the new key", f.rule.Name(), format, kid, wantFormat)
			continue
		}
		var opened string
		if f.rule.Kind == encryptionkeys.RuleVault {
			opened, err = enc.DecryptWithAAD(value, "secret:"+f.aad)
		} else {
			opened, err = enc.Decrypt(value)
		}
		if err != nil || opened != f.plain {
			t.Errorf("%s: re-sealed value opens to %q (%v), want %q", f.rule.Name(), opened, err, f.plain)
		}
	}
}
