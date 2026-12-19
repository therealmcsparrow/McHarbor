// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/envredact"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// envVaultMaxRows bounds one move-to-vault request; a stack with more secret rows than this moves
// them in batches.
const envVaultMaxRows = 200

// ErrEnvVaultNoHash means the dismissal cannot be keyed because encryption is not configured.
var ErrEnvVaultNoHash = errors.New("stacks: dismissing a nudge needs the encryption service")

// EnvVaultRow asks that one stored variable move into the vault. An empty Name takes the default
// from EnvVaultName; Link points the row at an existing secret of that name instead, and is
// refused when that secret holds a different value unless AcceptDifferent is set.
type EnvVaultRow struct {
	Key             string `json:"key"`
	Name            string `json:"name"`
	Link            bool   `json:"link"`
	AcceptDifferent bool   `json:"acceptDifferent,omitempty"`
}

// EnvVaultRequest is the body of POST /stacks/{name}/env-vars/vault.
type EnvVaultRequest struct {
	Rows  []EnvVaultRow `json:"rows"`
	Scope string        `json:"scope"`
}

// EnvVaultResult names what moved: keys and secret names, never a value.
type EnvVaultResult struct {
	Keys       []string `json:"keys"`
	Vaulted    []string `json:"vaulted"`
	Linked     []string `json:"linked"`
	VaultScope string   `json:"vaultScope"`
}

// VaultEnvRows moves stored stack variables into the vault. The values are read here, on the
// server, and go through the .env import's own vault path, so the browser never sees them and a
// failed save removes every secret this call created.
func (s *Service) VaultEnvRows(ctx context.Context, userID, name string, req EnvVaultRequest, authz EnvImportAuth) (*EnvVaultResult, error) {
	if len(req.Rows) == 0 || len(req.Rows) > envVaultMaxRows {
		return nil, fmt.Errorf("%w: between 1 and %d rows", ErrEnvImportVaultInvalid, envVaultMaxRows)
	}
	st, err := s.ByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, ErrEnvImportStackNotFound
	}
	stored, err := s.loadEnvVars(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	entries := make([]EnvEntry, 0, len(req.Rows))
	rows := make([]EnvImportVaultRow, 0, len(req.Rows))
	keys := make([]string, 0, len(req.Rows))
	for _, row := range req.Rows {
		value, ok := stored[row.Key]
		if !ok {
			return nil, fmt.Errorf("%w: key %s is not stored on the stack", ErrEnvImportVaultInvalid, row.Key)
		}
		secretName := strings.TrimSpace(row.Name)
		if secretName == "" {
			secretName = EnvVaultName(name, row.Key)
		}
		entries = append(entries, EnvEntry{Key: row.Key, Value: value})
		rows = append(rows, EnvImportVaultRow{Key: row.Key, Name: secretName, Link: row.Link, AcceptDifferent: row.AcceptDifferent})
		keys = append(keys, row.Key)
	}
	res, err := s.importEntries(ctx, userID, name, EnvImportModeMerge, req.Scope, rows, entries, authz)
	if err != nil {
		return nil, err
	}
	sort.Strings(keys)
	return &EnvVaultResult{Keys: keys, Vaulted: res.Vaulted, Linked: res.Linked, VaultScope: res.VaultScope}, nil
}

// VaultNudges lists the stored keys the env tab should offer to move: secret-looking by the
// shared detector, or masked by the server's own policy (the mask is its verdict, so a masked
// row is flagged without its value), and not dismissed for the value it holds now.
func (s *Service) VaultNudges(ctx context.Context, name string, pinned []string) ([]string, error) {
	st, err := s.ByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if st == nil {
		return nil, ErrEnvImportStackNotFound
	}
	rows, err := s.loadEnvVarRows(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	masked, _ := envredact.Policy{Pinned: pinned}.EnvMap(maskEnvVars(rows))
	masked = withholdRootOfTrust(masked, pinned)
	dismissed, err := s.nudgeDismissals(ctx, st.ID)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, row := range rows {
		if row.Value == "" || secrets.ContainsReference(row.Value) || strings.Contains(row.Value, "${") {
			continue
		}
		if masked[row.Key] != EnvMaskSentinel && !SecretLike(row.Key, row.Value) {
			continue
		}
		if hash, ok := dismissed[row.Key]; ok && s.enc != nil && hash == s.enc.StableHash(row.Value) {
			continue
		}
		out = append(out, row.Key)
	}
	sort.Strings(out)
	return out, nil
}

// DismissVaultNudge records "not a secret" for one key at the value it holds now; a new value
// brings the nudge back.
func (s *Service) DismissVaultNudge(ctx context.Context, userID, name, key string) error {
	if s.enc == nil {
		return ErrEnvVaultNoHash
	}
	st, err := s.ByName(ctx, name)
	if err != nil {
		return err
	}
	if st == nil {
		return ErrEnvImportStackNotFound
	}
	stored, err := s.loadEnvVars(ctx, st.ID)
	if err != nil {
		return err
	}
	value, ok := stored[key]
	if !ok {
		return fmt.Errorf("%w: key %s is not stored on the stack", ErrEnvImportVaultInvalid, key)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO stack_vault_nudge_dismissals (stack_id, env_key, value_hash, dismissed_by, created_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (stack_id, env_key) DO UPDATE SET
			value_hash = excluded.value_hash, dismissed_by = excluded.dismissed_by, created_at = excluded.created_at
	`, st.ID, key, s.enc.StableHash(value), userID, now); err != nil {
		return fmt.Errorf("saving the nudge dismissal: %w", err)
	}
	return nil
}

func (s *Service) nudgeDismissals(ctx context.Context, stackID string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT env_key, value_hash FROM stack_vault_nudge_dismissals WHERE stack_id = ? LIMIT 1000", stackID)
	if err != nil {
		return nil, fmt.Errorf("listing nudge dismissals: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := map[string]string{}
	for rows.Next() {
		var key, hash string
		if err := rows.Scan(&key, &hash); err != nil {
			return nil, fmt.Errorf("scanning a nudge dismissal: %w", err)
		}
		out[key] = hash
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating nudge dismissals: %w", err)
	}
	return out, nil
}
