// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

// addColumnIfMissingMarker, on the line above an ALTER TABLE ... ADD COLUMN, makes the
// migration runner skip that statement when the column already exists. It is for a repair
// of a table an earlier edit of a migration left without the column, where no dialect can
// say "ADD COLUMN IF NOT EXISTS" in one form (SQLite has none).
const addColumnIfMissingMarker = "-- mcharbor:add-column-if-missing"

var addColumnTargetRE = regexp.MustCompile(`(?is)ALTER\s+TABLE\s+"?([a-z_][a-z0-9_]*)"?\s+ADD\s+(?:COLUMN\s+)?"?([a-z_][a-z0-9_]*)"?`)

// columnRower is the read half of *sql.Tx and *sql.DB the column probe needs.
type columnRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// columnExistsSQL counts the named column through the catalog the driver keeps, with that
// driver's own placeholders, so no translation or failed statement is involved.
func columnExistsSQL(driver Driver) string {
	switch driver {
	case DriverPostgres:
		return "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = current_schema() AND table_name = $1 AND column_name = $2"
	case DriverMySQL:
		return "SELECT COUNT(*) FROM information_schema.columns WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?"
	case DriverMSSQL:
		return "SELECT COUNT(*) FROM information_schema.columns WHERE table_name = @p1 AND column_name = @p2"
	}
	return "SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?"
}

// dropPresentColumns removes every marked ADD COLUMN statement whose column the table already
// has and returns the rest of the file, so a repair migration applies the same on a database
// that never had the column and on one that did.
func dropPresentColumns(ctx context.Context, exec migrationExecutor, driver Driver, name, sqlText string) (string, error) {
	if !strings.Contains(sqlText, addColumnIfMissingMarker) {
		return sqlText, nil
	}
	probe, ok := exec.(columnRower)
	if !ok {
		return "", fmt.Errorf("migration %s: this executor cannot look up columns", name)
	}
	kept := make([]string, 0, 8)
	for _, stmt := range SplitStatements(sqlText) {
		if strings.Contains(stmt, addColumnIfMissingMarker) {
			m := addColumnTargetRE.FindStringSubmatch(stripComments(stmt))
			if m == nil {
				return "", fmt.Errorf("migration %s: %s must sit above an ALTER TABLE ... ADD COLUMN", name, addColumnIfMissingMarker)
			}
			var n int
			if err := probe.QueryRowContext(ctx, columnExistsSQL(driver), strings.ToLower(m[1]), strings.ToLower(m[2])).Scan(&n); err != nil {
				return "", fmt.Errorf("migration %s: looking up %s.%s: %w", name, m[1], m[2], err)
			}
			if n > 0 {
				continue
			}
		}
		if !strings.HasSuffix(stmt, ";") {
			stmt += ";"
		}
		kept = append(kept, stmt)
	}
	return strings.Join(kept, "\n"), nil
}
