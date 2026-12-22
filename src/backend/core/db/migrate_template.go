// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

// migrationTemplate is the per-process, fully migrated SQLite schema that test databases are
// cloned from, so each test pays for a copy instead of replaying every migration file.
type migrationTemplate struct {
	uri    string
	keep   *sql.DB
	tables []string
	ddl    []string
	post   []string
	stamps []templateStamp
}

// templateStamp is one column whose migration-written timestamps are refreshed in every clone, so a
// marker such as an upgrade time reads as "just now" the way it does after real migrations.
type templateStamp struct {
	table, column, expr string
	lo, hi              string
}

const (
	stampLayoutSpace = "2006-01-02 15:04:05"
	stampLayoutMilli = "2006-01-02T15:04:05.000Z"
	stampExprSpace   = "strftime('%Y-%m-%d %H:%M:%S', 'now')"
	stampExprMilli   = "strftime('%Y-%m-%dT%H:%M:%fZ', 'now')"
)

var (
	templateMu    sync.Mutex
	templateCache = map[string]*migrationTemplate{}
)

// cloneTemplateSchema fills a brand-new SQLite database from the migrated template and reports
// whether it did; it only acts inside a test binary and only on a database with no objects, so
// production start-up and every partially migrated fixture keep the file-by-file path.
func cloneTemplateSchema(ctx context.Context, target *sql.DB, driver Driver) (bool, error) {
	if driver != DriverSQLite || !testing.Testing() {
		return false, nil
	}
	conn, err := target.Conn(ctx)
	if err != nil {
		return false, nil
	}
	defer closeTemplate(conn)

	var objects int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master").Scan(&objects); err != nil || objects != 0 {
		return false, nil
	}
	tpl, err := templateFor(ctx)
	if err != nil {
		return false, err
	}
	return true, copyTemplate(ctx, conn, tpl)
}

// templateFor returns the template for the module migrations registered right now, building it
// on first use; a test that registers more modules gets its own template rather than a stale one.
func templateFor(ctx context.Context) (*migrationTemplate, error) {
	names, err := ModuleMigrations.Names()
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(strings.Join(names, "\n")))
	key := hex.EncodeToString(sum[:8])

	templateMu.Lock()
	defer templateMu.Unlock()
	if tpl, ok := templateCache[key]; ok {
		return tpl, nil
	}
	uri := "file:mch_tpl_" + key + "?mode=memory&cache=shared"
	keep, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, fmt.Errorf("opening migration template: %w", err)
	}
	keep.SetMaxOpenConns(1)
	keep.SetMaxIdleConns(1)
	started := time.Now().UTC().Add(-time.Second)
	if err := migrateContext(ctx, keep, DriverSQLite); err != nil {
		return nil, fmt.Errorf("migrating template: %w", errors.Join(err, keep.Close()))
	}
	tpl := &migrationTemplate{uri: uri, keep: keep}
	rows, err := keep.QueryContext(ctx, `SELECT type, name, sql FROM sqlite_master
		WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite_%' ORDER BY rowid LIMIT 100000`)
	if err != nil {
		return nil, fmt.Errorf("reading template schema: %w", errors.Join(err, keep.Close()))
	}
	defer func() { CloseRows(rows) }()
	for rows.Next() {
		var kind, name, ddl string
		if err := rows.Scan(&kind, &name, &ddl); err != nil {
			return nil, fmt.Errorf("scanning template schema: %w", errors.Join(err, keep.Close()))
		}
		if kind == "table" {
			tpl.tables = append(tpl.tables, name)
			tpl.ddl = append(tpl.ddl, ddl)
		} else {
			tpl.post = append(tpl.post, ddl)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading template schema: %w", errors.Join(err, keep.Close()))
	}
	if err := tpl.findStamps(ctx, started, time.Now().UTC().Add(time.Second)); err != nil {
		return nil, errors.Join(err, keep.Close())
	}
	templateCache[key] = tpl
	return tpl, nil
}

// closeTemplate closes what a template build or copy read from; a failure costs a test only its speed.
func closeTemplate(c io.Closer) {
	if err := c.Close(); err != nil {
		slog.Debug("closing the migration template failed", "error", err)
	}
}

// copyTemplate attaches the template to conn and replays tables, rows, then indexes and
// triggers in one transaction, so a failure leaves the target empty for the normal path.
func copyTemplate(ctx context.Context, conn *sql.Conn, tpl *migrationTemplate) (err error) {
	if _, err = conn.ExecContext(ctx, "ATTACH DATABASE '"+tpl.uri+"' AS mch_tpl"); err != nil {
		return fmt.Errorf("attaching migration template: %w", err)
	}
	defer func() {
		if _, derr := conn.ExecContext(context.WithoutCancel(ctx), "DETACH DATABASE mch_tpl"); derr != nil && err == nil {
			err = fmt.Errorf("detaching migration template: %w", derr)
		}
	}()
	if _, err = conn.ExecContext(ctx, "BEGIN"); err != nil {
		return fmt.Errorf("beginning template copy: %w", err)
	}
	defer func() {
		if err != nil {
			if _, rerr := conn.ExecContext(context.WithoutCancel(ctx), "ROLLBACK"); rerr != nil {
				err = errors.Join(err, rerr)
			}
		}
	}()
	if _, err = conn.ExecContext(ctx, "PRAGMA defer_foreign_keys = ON"); err != nil {
		return fmt.Errorf("deferring foreign keys: %w", err)
	}
	stmts := make([]string, 0, len(tpl.ddl)*2+len(tpl.post)+2)
	stmts = append(stmts, tpl.ddl...)
	for _, t := range tpl.tables {
		q := QuoteIdent(DriverSQLite, t)
		stmts = append(stmts, "INSERT INTO main."+q+" SELECT * FROM mch_tpl."+q)
	}
	for _, st := range tpl.stamps {
		stmts = append(stmts, "UPDATE main."+QuoteIdent(DriverSQLite, st.table)+" SET "+QuoteIdent(DriverSQLite, st.column)+" = "+st.expr+
			" WHERE typeof("+QuoteIdent(DriverSQLite, st.column)+") = 'text' AND "+QuoteIdent(DriverSQLite, st.column)+" BETWEEN '"+st.lo+"' AND '"+st.hi+"'")
	}
	stmts = append(stmts, tpl.post...)
	for _, s := range stmts {
		if _, err = conn.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("copying migration template: %w", err)
		}
	}
	// AUTOINCREMENT counters can sit above the highest surviving id; carry them over.
	var hasSeq int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM main.sqlite_master WHERE name = 'sqlite_sequence'").Scan(&hasSeq); err != nil {
		return fmt.Errorf("checking sqlite_sequence: %w", err)
	}
	if hasSeq > 0 {
		for _, s := range []string{
			"DELETE FROM main.sqlite_sequence",
			"INSERT INTO main.sqlite_sequence SELECT * FROM mch_tpl.sqlite_sequence",
		} {
			if _, err = conn.ExecContext(ctx, s); err != nil {
				return fmt.Errorf("copying sqlite_sequence: %w", err)
			}
		}
	}
	if _, err = conn.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("committing template copy: %w", err)
	}
	return nil
}

// findStamps lists every text column holding a value the migrations stamped with the clock while
// the template was built, in either of the two formats SQLite defaults write.
func (tpl *migrationTemplate) findStamps(ctx context.Context, from, to time.Time) error {
	formats := []struct{ layout, expr string }{{stampLayoutSpace, stampExprSpace}, {stampLayoutMilli, stampExprMilli}}
	for _, table := range tpl.tables {
		cols, err := tpl.columnNames(ctx, table)
		if err != nil {
			return err
		}
		for _, col := range cols {
			for _, f := range formats {
				lo, hi := from.Format(f.layout), to.Format(f.layout)
				var n int
				if err := tpl.keep.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+QuoteIdent(DriverSQLite, table)+ // SQL identifier: names come from sqlite_master and PRAGMA table_info
					" WHERE typeof("+QuoteIdent(DriverSQLite, col)+") = 'text' AND "+QuoteIdent(DriverSQLite, col)+" BETWEEN ? AND ?", lo, hi).Scan(&n); err != nil {
					return fmt.Errorf("scanning %s.%s for migration timestamps: %w", table, col, err)
				}
				if n > 0 {
					tpl.stamps = append(tpl.stamps, templateStamp{table: table, column: col, expr: f.expr, lo: lo, hi: hi})
				}
			}
		}
	}
	return nil
}

// columnNames returns the column names of one template table.
func (tpl *migrationTemplate) columnNames(ctx context.Context, table string) ([]string, error) {
	rows, err := tpl.keep.QueryContext(ctx, "SELECT name FROM pragma_table_info(?) LIMIT 1000", table)
	if err != nil {
		return nil, fmt.Errorf("reading columns of %s: %w", table, err)
	}
	defer func() { CloseRows(rows) }()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, fmt.Errorf("scanning columns of %s: %w", table, err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
