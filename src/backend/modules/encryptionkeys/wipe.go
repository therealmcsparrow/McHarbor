// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// sealedToken finds each sealed value inside a cell that also holds readable text, such as JSON.
var sealedToken = regexp.MustCompile(`(?:enc:v1:)?enc:v(?:1|2|2a):[A-Za-z0-9+/=_:-]*`)

const (
	wholeSealed = "enc:v%"
	partSealed  = "%enc:v%"
)

// emptyCanvas is what a workflow whose definition is lost becomes, so it still opens in the editor.
const emptyCanvas = `{"nodes":[],"edges":[]}`

// WipeSealedValues clears, inside tx, every value sealed under a key ring that is lost for good, and
// deletes the ring. It returns the cleared cells per column. Vault secrets keep their unreadable value on
// purpose: a deploy that needs one then fails by name instead of running with an empty password. rules
// and skipped come from Registry and DiscoverPluginRules.
func WipeSealedValues(ctx context.Context, tx *sql.Tx, driver db.Driver, rules []Rule, skipped []SkippedTable) (map[string]int64, error) {
	cleared := map[string]int64{}
	// The definitions go first: an empty one would not open in the editor.
	res, err := tx.ExecContext(ctx, `UPDATE workflows SET canvas_data = ?, status = 'inactive' WHERE canvas_data LIKE ?`, emptyCanvas, wholeSealed)
	if err != nil {
		return nil, fmt.Errorf("clearing workflow definitions: %w", err)
	}
	cleared["workflows.canvas_data"] = db.RowsAffected(res)
	// A second factor nobody can check would lock its owner out, and an install id is made again when missing.
	for name, q := range map[string]string{
		"user_mfa":         `DELETE FROM user_mfa WHERE secret_encrypted LIKE ?`,
		"license_installs": `DELETE FROM license_installs WHERE install_key LIKE ?`,
	} {
		res, err := tx.ExecContext(ctx, q, wholeSealed)
		if err != nil {
			return nil, fmt.Errorf("deleting unreadable %s rows: %w", name, err)
		}
		cleared[name] = db.RowsAffected(res)
	}
	clearAll := func(table, column, pattern string) error {
		q := `UPDATE ` + db.QuoteIdent(driver, table) + ` SET ` + db.QuoteIdent(driver, column) + ` = '' WHERE ` + db.QuoteIdent(driver, column) + ` LIKE ?`
		res, err := tx.ExecContext(ctx, q, pattern)
		if err != nil {
			return fmt.Errorf("clearing %s.%s: %w", table, column, err)
		}
		if n := db.RowsAffected(res); n > 0 {
			cleared[table+"."+column] += n
		}
		return nil
	}
	// bounded by the registry and the discovered plugin columns
	for _, r := range rules {
		switch r.Kind {
		case RuleVault:
			continue
		case RuleJSONMap, RulePluginJSON:
			n, err := clearInside(ctx, tx, driver, r)
			if err != nil {
				return nil, err
			}
			if n > 0 {
				cleared[r.Name()] += n
			}
		default:
			if err := clearAll(r.Table, r.Value, wholeSealed); err != nil {
				return nil, err
			}
		}
	}
	for _, s := range skipped {
		for _, c := range s.Columns {
			if err := clearAll(s.Table, c, partSealed); err != nil {
				return nil, err
			}
		}
	}
	for _, q := range []string{`DELETE FROM encryption_rekey_progress`, `DELETE FROM encryption_rekey_runs`,
		`DELETE FROM encryption_switch_jobs`, `DELETE FROM encryption_keys`} {
		if _, err := tx.ExecContext(ctx, q); err != nil {
			return nil, fmt.Errorf("deleting the lost key ring: %w", err)
		}
	}
	return cleared, nil
}

// clearInside blanks the sealed strings of a JSON cell and keeps the rest. Cells are read as distinct
// values and replaced by value, so no key walk is needed.
func clearInside(ctx context.Context, tx *sql.Tx, driver db.Driver, r Rule) (int64, error) {
	column, table := db.QuoteIdent(driver, r.Value), db.QuoteIdent(driver, r.Table)
	rows, err := tx.QueryContext(ctx, `SELECT `+column+` FROM `+table+` WHERE `+column+` LIKE ?`, partSealed) //nolint:gosec // G202: identifiers from the registry or the live schema, quoted. No LIMIT: every cell must be cleared.
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", r.Name(), err)
	}
	cells := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			db.CloseRows(rows)
			return 0, fmt.Errorf("scanning %s: %w", r.Name(), err)
		}
		cells[v] = true
	}
	err = rows.Err()
	db.CloseRows(rows)
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", r.Name(), err)
	}
	var n int64
	for v := range cells {
		res, err := tx.ExecContext(ctx, `UPDATE `+table+` SET `+column+` = ? WHERE `+column+` = ?`, sealedToken.ReplaceAllString(v, ""), v) //nolint:gosec // G202: identifiers from the registry or the live schema, quoted
		if err != nil {
			return 0, fmt.Errorf("clearing %s: %w", r.Name(), err)
		}
		n += db.RowsAffected(res)
	}
	return n, nil
}
