// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ConvertReferenceText turns `${secret:NAME}` text saved in a channel's secret
// fields into vault links, once, at start-up. The secret fields come from the
// channel plugin's schema, so a channel whose plugin is not loaded is skipped and
// retried on the next boot. It returns how many channels it changed.
func (s *Service) ConvertReferenceText(ctx context.Context) (int, error) {
	if s == nil || s.db == nil || s.enc == nil || s.vault == nil {
		return 0, nil
	}
	type row struct {
		id, name, channelType, updatedAt string
		configEnc, secretID              sql.NullString
	}
	cutoff, err := s.vault.ReferenceCutoff(ctx)
	if err != nil {
		return 0, err
	}
	rows, err := s.db.QueryContext(ctx, // No LIMIT: a boot sweep must see every channel
		"SELECT id, name, channel_type, config_enc, config_secret_id, COALESCE(CAST(updated_at AS TEXT), '') FROM communication_channels")
	if err != nil {
		return 0, fmt.Errorf("listing channels to convert: %w", err)
	}
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.name, &r.channelType, &r.configEnc, &r.secretID, &r.updatedAt); err != nil {
			db.CloseRows(rows)
			return 0, fmt.Errorf("scanning channel to convert: %w", err)
		}
		pending = append(pending, r)
	}
	err = rows.Err()
	db.CloseRows(rows)
	if err != nil {
		return 0, fmt.Errorf("iterating channels to convert: %w", err)
	}

	converted := 0
	// bounded by the channel rows read above
	for _, r := range pending {
		// Only a config saved before the cutoff can hold text nobody could have
		// refused; a later save went through the link checks or the save guard.
		if !cutoff.Covers(r.updatedAt) {
			continue
		}
		keys := s.secretFieldKeys(r.channelType)
		if len(keys) == 0 {
			continue
		}
		cfg, err := s.decryptConfigThrough(ctx, r.secretID, r.configEnc)
		if err != nil {
			slog.Warn("a channel config could not be read for reference conversion",
				"table", channelsTable, "row", r.id, "error", err)
			continue
		}
		owner := channelOwner(r.id, r.name)
		next, changed, err := s.vault.ConvertConfigReferenceText(ctx, owner, keys, cfg)
		if err == nil && changed {
			err = s.storeConverted(ctx, owner, cfg, next)
		}
		if err != nil {
			slog.Warn("a channel config could not be converted; the row is left as is",
				"table", channelsTable, "row", r.id, "error", err)
			continue
		}
		if changed {
			converted++
		}
	}
	return converted, nil
}

// storeConverted writes the converted config and its link reference rows in one
// transaction. It clears config_secret_id like every own-value write, so an
// adopted copy of the old text cannot shadow the new config.
func (s *Service) storeConverted(ctx context.Context, owner secrets.LinkTarget, before, after map[string]string) error {
	configEnc, err := s.encryptConfig(after)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning conversion transaction: %w", err)
	}
	defer db.RollbackTx(tx)
	if _, err := tx.ExecContext(ctx,
		"UPDATE communication_channels SET config_enc = ?, config_secret_id = NULL, updated_at = ? WHERE id = ?",
		configEnc, time.Now().UTC().Format(time.RFC3339), owner.RowID); err != nil {
		return fmt.Errorf("storing converted channel config: %w", err)
	}
	if _, err := s.vault.SyncConfigLinkReferences(ctx, tx, owner, before, after); err != nil {
		return fmt.Errorf("recording converted links: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing conversion: %w", err)
	}
	return nil
}
