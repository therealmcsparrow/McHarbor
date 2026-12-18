// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ConvertReferenceText turns `${secret:NAME}` text saved in a provider's plugin
// config secret fields into vault links, once, at start-up. The secret fields
// come from the plugin's schema, so a provider whose plugin is not loaded is
// skipped and retried on the next boot. client_secret is never touched: its own
// column logic owns it. It returns how many providers it changed.
func (s *Service) ConvertReferenceText(ctx context.Context) (int, error) {
	if s == nil || s.db == nil || s.encryption == nil || s.vault == nil {
		return 0, nil
	}
	type row struct {
		id, name, providerType, updatedAt string
		config                            sql.NullString
	}
	cutoff, err := s.vault.ReferenceCutoff(ctx)
	if err != nil {
		return 0, err
	}
	rows, err := s.db.QueryContext(ctx, // No LIMIT: a boot sweep must see every provider
		"SELECT id, name, provider_type, config, COALESCE(CAST(updated_at AS TEXT), '') FROM identity_providers")
	if err != nil {
		return 0, fmt.Errorf("listing providers to convert: %w", err)
	}
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.name, &r.providerType, &r.config, &r.updatedAt); err != nil {
			db.CloseRows(rows)
			return 0, fmt.Errorf("scanning provider to convert: %w", err)
		}
		pending = append(pending, r)
	}
	err = rows.Err()
	db.CloseRows(rows)
	if err != nil {
		return 0, fmt.Errorf("iterating providers to convert: %w", err)
	}

	converted := 0
	// bounded by the provider rows read above
	for _, r := range pending {
		// Only a config saved before the cutoff can hold text nobody could have
		// refused; a later save went through the link checks or the save guard.
		if !cutoff.Covers(r.updatedAt) {
			continue
		}
		keys := s.configLinkKeys(r.providerType)
		if len(keys) == 0 {
			continue
		}
		stored := decodeConfig(r.config)
		plain, err := s.decryptConfigValues(stored)
		if err != nil {
			slog.Warn("a provider config could not be read for reference conversion",
				"table", providersTable, "row", r.id, "error", err)
			continue
		}
		owner := configOwner(r.id, r.name)
		next, changed, err := s.vault.ConvertConfigReferenceText(ctx, owner, keys, plain)
		if err == nil && changed {
			err = s.storeConverted(ctx, owner, r.providerType, stored, plain, next)
		}
		if err != nil {
			slog.Warn("a provider config could not be converted; the row is left as is",
				"table", providersTable, "row", r.id, "error", err)
			continue
		}
		if changed {
			converted++
		}
	}
	return converted, nil
}

// storeConverted writes the converted config and its link reference rows in one
// transaction. A field whose value did not change keeps its stored ciphertext
// byte for byte; only the converted fields differ.
func (s *Service) storeConverted(
	ctx context.Context, owner secrets.LinkTarget, providerType string, stored, plain, next map[string]string,
) error {
	keep := make(map[string]string, len(next))
	for k, v := range next {
		if sv, ok := stored[k]; ok && encryption.IsEncrypted(sv) && plain[k] == v {
			keep[k] = sv
			continue
		}
		keep[k] = v
	}
	encoded, err := s.encodeConfig(providerType, keep)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning conversion transaction: %w", err)
	}
	defer db.RollbackTx(tx)
	if _, err := tx.ExecContext(ctx, "UPDATE identity_providers SET config = ?, updated_at = ? WHERE id = ?",
		encoded, time.Now().UTC().Format(time.RFC3339), owner.RowID); err != nil {
		return fmt.Errorf("storing converted provider config: %w", err)
	}
	if _, err := s.vault.SyncConfigLinkReferences(ctx, tx, owner, plain, next); err != nil {
		return fmt.Errorf("recording converted links: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing conversion: %w", err)
	}
	return nil
}
