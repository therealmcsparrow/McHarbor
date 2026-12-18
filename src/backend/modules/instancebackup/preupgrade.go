// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/db"
	core "github.com/therealmcsparrow/mcharbor/core/instancebackup"
)

// preUpgrade is the ibc.PreUpgrade the module provides: the Service plus the uploader scheduled runs
// use, so the pre-switch backup leaves the host the same way a scheduled one does.
type preUpgrade struct {
	s        *Service
	uploader Uploader
}

// NewPreUpgrade returns the pre-upgrade provider over s; uploader may be nil, which keeps every
// pre-upgrade backup local.
func NewPreUpgrade(s *Service, uploader Uploader) ibc.PreUpgrade {
	return preUpgrade{s: s, uploader: uploader}
}

func (p preUpgrade) BackupBeforeUpgrade(ctx context.Context, createdBy, note, passphrase string) (ibc.UpgradeBackup, error) {
	return p.s.BackupBeforeUpgrade(ctx, createdBy, note, passphrase)
}

func (p preUpgrade) CopyUpgradeBackup(ctx context.Context, b ibc.UpgradeBackup) ibc.UpgradeBackup {
	return p.s.CopyUpgradeBackup(ctx, b, p.uploader)
}

func (p preUpgrade) CheckUpgradeKey(ctx context.Context, passphrase string) error {
	return p.s.CheckUpgradeKey(ctx, passphrase)
}

// BackupBeforeUpgrade runs one local export to completion in the normal export directory, sealed with
// the operator's passphrase when one is given, else with the first schedule key that still decrypts, and
// names the schedule whose locations CopyUpgradeBackup uses (the first enabled one, for a passphrase).
// It has no schedule id, so no retention deletes it. No key is ibc.ErrNoBackupKey, a too-short
// passphrase ibc.ErrPassphraseInvalid, a failed export ibc.ErrBackupFailed.
func (s *Service) BackupBeforeUpgrade(ctx context.Context, createdBy, note, passphrase string) (ibc.UpgradeBackup, error) {
	secret, scheduleID, err := s.upgradeSecret(ctx, passphrase)
	if err != nil {
		return ibc.UpgradeBackup{}, err
	}
	e, err := s.runExport(ctx, createdBy, "manual", nil, CreateExportInput{
		Passphrase: secret.Passphrase, KeyFile: secret.KeyFile, Note: note,
	})
	if err != nil {
		return ibc.UpgradeBackup{}, fmt.Errorf("%w: %w", ibc.ErrBackupFailed, err)
	}
	if e.Status != StatusCompleted {
		return ibc.UpgradeBackup{}, fmt.Errorf("%w: export %s: %s", ibc.ErrBackupFailed, e.ID, e.Error)
	}
	if scheduleID == "" {
		if scheduleID, err = s.firstEnabledScheduleID(ctx); err != nil {
			s.logger.Warn("instance backup: choosing where to copy the pre-upgrade backup; it stays local", "export", e.ID, "error", err)
			scheduleID = ""
		}
	}
	return ibc.UpgradeBackup{ExportID: e.ID, ScheduleID: scheduleID}, nil
}

// CopyUpgradeBackup copies a finished pre-upgrade backup to its schedule's storage locations with the
// scheduled run's own copyToLocations, and reports one result per location; with no schedule, no
// location or no uploader the backup is marked KeptLocal. It never fails as a whole.
func (s *Service) CopyUpgradeBackup(ctx context.Context, b ibc.UpgradeBackup, uploader Uploader) ibc.UpgradeBackup {
	b.Copies, b.KeptLocal = nil, true
	if b.ExportID == "" || b.ScheduleID == "" || uploader == nil {
		return b
	}
	ids, err := s.scheduleLocationIDs(ctx, b.ScheduleID)
	if err != nil {
		s.logger.Warn("instance backup: reading where to copy the pre-upgrade backup; it stays local", "export", b.ExportID, "error", err)
		return b
	}
	if len(ids) == 0 {
		return b
	}
	e, err := s.Get(ctx, b.ExportID)
	if err != nil {
		s.logger.Warn("instance backup: reading the pre-upgrade backup to copy it; it stays local", "export", b.ExportID, "error", err)
		return b
	}
	b.KeptLocal = false
	s.copyToLocations(ctx, e, filepath.Join(s.dataDir, ExportDir, e.FileName), ids, uploader)
	b.Copies = s.copyResults(ctx, e.ID, ids)
	return b
}

// copyResults reads back the destination rows copyToLocations wrote, one result per location asked
// for, so the caller reports exactly what the export list shows.
func (s *Service) copyResults(ctx context.Context, exportID string, ids []string) []ibc.LocationCopy {
	byLocation := map[string]ExportDestination{}
	if e, err := s.Get(ctx, exportID); err == nil {
		for _, d := range e.Destinations {
			if d.LocationID != nil {
				byLocation[*d.LocationID] = d
			}
		}
	} else {
		s.logger.Warn("instance backup: reading the pre-upgrade backup's copies", "export", exportID, "error", err)
	}
	out := make([]ibc.LocationCopy, 0, len(ids))
	for _, id := range ids {
		d, ok := byLocation[id]
		c := ibc.LocationCopy{LocationID: id, Name: d.LocationName, OK: ok && d.Status == DestSuccess, Error: d.Error}
		if c.Name == "" {
			c.Name = id
		}
		if !ok {
			c.Error = "no copy was recorded for this location"
		}
		out = append(out, c)
	}
	return out
}

// CheckUpgradeKey reports whether BackupBeforeUpgrade with passphrase would find a key, so the
// switch can ask the operator for a passphrase before it starts a job.
func (s *Service) CheckUpgradeKey(ctx context.Context, passphrase string) error {
	_, _, err := s.upgradeSecret(ctx, passphrase)
	return err
}

// upgradeSecret is the operator's passphrase (no schedule), or else the stored key of the schedule an
// operator most likely keeps (enabled ones first, then the oldest) with that schedule's id, trying
// each in turn: a key that no longer decrypts is skipped. None usable means a passphrase is required.
func (s *Service) upgradeSecret(ctx context.Context, passphrase string) (core.Secret, string, error) {
	if passphrase != "" {
		secret := core.Secret{Passphrase: passphrase}
		if reason := secret.Check(); reason != "" {
			return core.Secret{}, "", fmt.Errorf("%w: %s", ibc.ErrPassphraseInvalid, reason)
		}
		return secret, "", nil
	}
	ids, err := s.scheduleIDsByPreference(ctx)
	if err != nil {
		return core.Secret{}, "", err
	}
	var problems []error
	// bounded by the instance-backup schedules, a handful per install
	for _, id := range ids {
		secret, err := s.scheduleSecret(ctx, id)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		return secret, id, nil
	}
	if len(problems) > 0 {
		return core.Secret{}, "", fmt.Errorf("%w: %w", ibc.ErrNoBackupKey, errors.Join(problems...))
	}
	return core.Secret{}, "", ibc.ErrNoBackupKey
}

// firstEnabledScheduleID is the oldest enabled schedule, or "" when none is enabled.
func (s *Service) firstEnabledScheduleID(ctx context.Context) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM instance_backup_schedules WHERE enabled = 1 ORDER BY created_at, id LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the instance-backup schedules: %w", err)
	}
	return id, nil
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
