// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"context"
	"errors"
	"fmt"

	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/db"
	core "github.com/therealmcsparrow/mcharbor/core/instancebackup"
)

// BackupBeforeUpgrade runs one export to completion in the normal export directory, sealed with the
// operator's passphrase when one is given, else with the first schedule key that still decrypts; it
// has no schedule id, so no schedule's retention ever deletes it. No key is ibc.ErrNoBackupKey, a
// too-short passphrase ibc.ErrPassphraseInvalid, and a failed export ibc.ErrBackupFailed.
func (s *Service) BackupBeforeUpgrade(ctx context.Context, createdBy, note, passphrase string) (string, error) {
	secret, err := s.upgradeSecret(ctx, passphrase)
	if err != nil {
		return "", err
	}
	e, err := s.runExport(ctx, createdBy, "manual", nil, CreateExportInput{
		Passphrase: secret.Passphrase, KeyFile: secret.KeyFile, Note: note,
	})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ibc.ErrBackupFailed, err)
	}
	if e.Status != StatusCompleted {
		return "", fmt.Errorf("%w: export %s: %s", ibc.ErrBackupFailed, e.ID, e.Error)
	}
	return e.ID, nil
}

// CheckUpgradeKey reports whether BackupBeforeUpgrade with passphrase would find a key, so the
// switch can ask the operator for a passphrase before it starts a job.
func (s *Service) CheckUpgradeKey(ctx context.Context, passphrase string) error {
	_, err := s.upgradeSecret(ctx, passphrase)
	return err
}

// upgradeSecret is the operator's passphrase, or else the stored key of the schedule an operator
// most likely keeps (enabled ones first, then the oldest), trying each in turn: a key that no
// longer decrypts is skipped. None usable means a passphrase is required.
func (s *Service) upgradeSecret(ctx context.Context, passphrase string) (core.Secret, error) {
	if passphrase != "" {
		secret := core.Secret{Passphrase: passphrase}
		if reason := secret.Check(); reason != "" {
			return core.Secret{}, fmt.Errorf("%w: %s", ibc.ErrPassphraseInvalid, reason)
		}
		return secret, nil
	}
	ids, err := s.scheduleIDsByPreference(ctx)
	if err != nil {
		return core.Secret{}, err
	}
	var problems []error
	// bounded by the instance-backup schedules, a handful per install
	for _, id := range ids {
		secret, err := s.scheduleSecret(ctx, id)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		return secret, nil
	}
	if len(problems) > 0 {
		return core.Secret{}, fmt.Errorf("%w: %w", ibc.ErrNoBackupKey, errors.Join(problems...))
	}
	return core.Secret{}, ibc.ErrNoBackupKey
}

// scheduleIDsByPreference lists every schedule, enabled ones first, then the oldest.
func (s *Service) scheduleIDsByPreference(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM instance_backup_schedules ORDER BY enabled DESC, created_at, id LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("reading the instance-backup schedules: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reading the instance-backup schedules: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading the instance-backup schedules: %w", err)
	}
	return ids, nil
}
