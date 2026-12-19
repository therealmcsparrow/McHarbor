// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/xid"
)

// RehomeStack moves a stack's stack-scoped secrets and its secret references from one environment to
// another inside the caller's transaction, so the stack record and its secrets move together or not
// at all. A stack secret of the same name already at the target fails with ErrDuplicate.
func RehomeStack(ctx context.Context, tx *sql.Tx, stackID, stackName, from, to string) error {
	if stackID == "" || stackName == "" || from == "" || to == "" || from == to {
		return ErrScopeInvalid
	}
	type row struct{ id, name string }
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM secrets
		WHERE scope = ? AND environment_id = ? AND stack_name = ? LIMIT 1000`, ScopeStack, from, stackName)
	if err != nil {
		return fmt.Errorf("listing the stack's secrets: %w", err)
	}
	var found []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.name); err != nil {
			closeRows(rows)
			return fmt.Errorf("reading a stack secret: %w", err)
		}
		found = append(found, r)
	}
	if err := rows.Err(); err != nil {
		closeRows(rows)
		return fmt.Errorf("listing the stack's secrets: %w", err)
	}
	closeRows(rows)
	now := time.Now().UTC().Format(time.RFC3339)
	// bounded by the secrets of one stack
	for _, r := range found {
		key := scopeKey(r.name, &to, &stackName)
		if _, err := tx.ExecContext(ctx, `UPDATE secrets SET environment_id = ?, scope_key = ?, updated_at = ? WHERE id = ?`,
			to, key, now, r.id); err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("stack secret %s: %w", r.name, ErrDuplicate)
			}
			return fmt.Errorf("rehoming stack secret %s: %w", r.name, err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE secret_references SET environment_id = ?
		WHERE resource_type = 'stack' AND resource_id = ?`, to, stackID); err != nil {
		return fmt.Errorf("rehoming the stack's secret references: %w", err)
	}
	return nil
}

// StackSecretUse is one secret a stack's recorded references name: its id, name and scope, never its value.
type StackSecretUse struct {
	SecretID      string
	Name          string
	Scope         string
	EnvironmentID string
	StackID       string
}

// ReferencedByStacks lists the secrets the given stacks' recorded references name.
func (s *Service) ReferencedByStacks(ctx context.Context, stackIDs []string) ([]StackSecretUse, error) {
	if len(stackIDs) == 0 {
		return nil, nil
	}
	args := make([]any, len(stackIDs))
	for i, id := range stackIDs {
		args[i] = id
	}
	//nolint:gosec // G202: only "?" placeholders are appended; every stack id is bound
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT s.id, s.name, s.scope, COALESCE(s.environment_id, ''), r.resource_id
		FROM secret_references r JOIN secrets s ON s.id = r.secret_id
		WHERE r.resource_type = 'stack' AND r.resource_id IN (?`+strings.Repeat(",?", len(stackIDs)-1)+`)
		ORDER BY s.name LIMIT 1000`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing the stacks' secrets: %w", err)
	}
	defer closeRows(rows)
	var out []StackSecretUse
	for rows.Next() {
		var u StackSecretUse
		if err := rows.Scan(&u.SecretID, &u.Name, &u.Scope, &u.EnvironmentID, &u.StackID); err != nil {
			return nil, fmt.Errorf("reading a stack secret: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// EnvironmentSecretExists reports whether envID already holds an environment-scoped secret called name.
func (s *Service) EnvironmentSecretExists(ctx context.Context, name, envID string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM secrets WHERE scope_key = ?`,
		scopeKey(name, &envID, nil)).Scan(&n); err != nil {
		return false, fmt.Errorf("checking for a secret at the target: %w", err)
	}
	return n > 0, nil
}

// CopyToEnvironment copies an environment-scoped secret to another environment under the same name,
// vault to vault: the value is opened and sealed again for the new id here and never leaves this
// function, so a migration plan names secrets and never carries one. The caller checks secrets.manage
// and secrets.use at the target first.
func (s *Service) CopyToEnvironment(ctx context.Context, userID, secretID, targetEnv string) (*Secret, error) {
	var (
		name, kind, scope, ciphertext string
		description, group            sql.NullString
		system, autoApply             int
	)
	err := s.db.QueryRowContext(ctx, `SELECT name, description, kind, group_name, scope, value, system, auto_apply
		FROM secrets WHERE id = ?`, secretID).Scan(&name, &description, &kind, &group, &scope, &ciphertext, &system, &autoApply)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("loading the secret to copy: %w", err)
	}
	if scope != ScopeEnvironment || targetEnv == "" {
		return nil, ErrScopeInvalid
	}
	if system == 1 {
		return nil, ErrSystemImmutable
	}
	plaintext, err := s.decryptValue(ciphertext, secretID)
	if err != nil {
		return nil, err
	}
	id := xid.New().String()
	sealed, err := SealVaultValue(s.enc, plaintext, id)
	if err != nil {
		return nil, fmt.Errorf("encrypting the copied secret: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO secrets (id, name, description, kind, group_name, scope,
			environment_id, stack_name, scope_key, value, version, generated,
			system, auto_apply, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, 1, 0, 0, ?, ?, ?, ?)`,
		id, name, description, kind, group, ScopeEnvironment, targetEnv,
		scopeKey(name, &targetEnv, nil), sealed, autoApply, nullIfEmpty(userID), now, now)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicate
		}
		return nil, fmt.Errorf("inserting the copied secret: %w", err)
	}
	return s.ByID(ctx, id)
}
