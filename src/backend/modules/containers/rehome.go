// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

// rehomeFile is the module migration whose statements the collector re-runs: one source
// for the upgrade and for the moment a socket environment appears on a running install.
const rehomeFile = "migrations/001_rehome_local_health_history.sql"

// localAliasSQL picks the environment the local alias stands for: the default (the schema
// allows one), else the oldest. The re-home migration orders the same way.
const localAliasSQL = `SELECT id FROM environments ORDER BY is_default DESC, created_at ASC LIMIT 1`

// nullHistorySQL is the cheap check that anything is left to re-home; each branch is
// served by the tables' (environment_id, ...) lookup index.
const nullHistorySQL = `SELECT 1 FROM container_state_samples WHERE environment_id IS NULL
	UNION ALL SELECT 1 FROM container_health_probes WHERE environment_id IS NULL
	UNION ALL SELECT 1 FROM container_uptime_daily WHERE environment_id IS NULL
	LIMIT 1`

// localAliasEnv returns the environment the local alias stands for, "" when none exists.
func localAliasEnv(ctx context.Context, database *sql.DB) (string, error) {
	var id string
	err := database.QueryRowContext(ctx, localAliasSQL).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("resolving the local environment: %w", err)
	}
	return id, nil
}

// rehomeLocalHistory runs the re-home migration's statements again, in one transaction,
// when any NULL-environment row is left. It is idempotent: rows it cannot place stay NULL
// and a re-run finds nothing new, so it is safe at every collector start.
func rehomeLocalHistory(ctx context.Context, database *sql.DB) error {
	if database == nil {
		return nil
	}
	var one int
	err := database.QueryRowContext(ctx, nullHistorySQL).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("checking for unplaced health history: %w", err)
	}
	raw, err := migrationFiles.ReadFile(rehomeFile)
	if err != nil {
		return fmt.Errorf("reading %s: %w", rehomeFile, err)
	}
	stmts := sqlStatements(string(raw))
	return db.TxContext(ctx, database, func(tx *sql.Tx) error {
		// bounded by the statements of one embedded migration file
		for _, stmt := range stmts {
			if _, err := tx.ExecContext(ctx, stmt); err != nil {
				return fmt.Errorf("re-homing health history: %w", err)
			}
		}
		return nil
	})
}

// sqlStatements splits a migration file on ";" and drops the chunks that hold only
// comments. The re-home file has no ";" inside a literal, which this relies on.
func sqlStatements(text string) []string {
	var out []string
	for _, chunk := range strings.Split(text, ";") {
		code := false
		for _, line := range strings.Split(chunk, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" && !strings.HasPrefix(trimmed, "--") {
				code = true
				break
			}
		}
		if code {
			out = append(out, strings.TrimSpace(chunk))
		}
	}
	return out
}
