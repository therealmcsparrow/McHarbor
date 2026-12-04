// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// VaultSecrets answers whether a vault secret exists, with the resolver's scope
// precedence but without reading or decrypting a value, so a plan can warn about a
// missing reference while no secret value is ever read.
type VaultSecrets struct{ db *sql.DB }

// NewVaultSecrets returns the existence checks over the secrets table.
func NewVaultSecrets(db *sql.DB) VaultSecrets { return VaultSecrets{db: db} }

// SecretVisible reports whether name is visible to a stack on environmentID.
func (v VaultSecrets) SecretVisible(ctx context.Context, name, environmentID, stackName string) (bool, error) {
	var one int
	err := v.db.QueryRowContext(ctx, `SELECT 1 FROM secrets WHERE name = ? AND (
		(scope = 'stack' AND stack_name = ? AND (environment_id IS NULL OR environment_id = ?))
		OR (scope = 'environment' AND environment_id = ?)
		OR scope IN ('global', 'application')) LIMIT 1`,
		name, stackName, environmentID, environmentID).Scan(&one)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking secret %s: %w", name, err)
	}
	return true, nil
}

// SecretExists answers whether any vault secret has name, at any scope: a workflow node
// resolves at its run's environment, which a plan cannot know in advance.
func (v VaultSecrets) SecretExists(ctx context.Context, name string) (bool, error) {
	var one int
	err := v.db.QueryRowContext(ctx, `SELECT 1 FROM secrets WHERE name = ? LIMIT 1`, name).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking secret %s: %w", name, err)
	}
	return true, nil
}
