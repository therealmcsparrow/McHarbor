// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package instancebackup is the contract a module reaches an instance backup through when it must
// have one before a step it cannot undo (the key-ring switch), without importing the backup module.
//
// Layer: platform.
package instancebackup

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// LocationCopy is one storage location's outcome for a copied backup; Error is set when it failed.
type LocationCopy struct {
	LocationID string `json:"locationId"`
	Name       string `json:"name"`
	OK         bool   `json:"ok"`
	Error      string `json:"error,omitempty"`
}

// UpgradeBackup is a finished pre-upgrade backup. ScheduleID names the schedule whose storage locations
// it goes to ("" for none); Copies and KeptLocal are filled by CopyUpgradeBackup.
type UpgradeBackup struct {
	ExportID   string         `json:"exportId"`
	ScheduleID string         `json:"scheduleId,omitempty"`
	Copies     []LocationCopy `json:"copies,omitempty"`
	KeptLocal  bool           `json:"keptLocal"`
}

// PreUpgrade takes an instance backup and waits for it, so the caller acts only once it exists.
type PreUpgrade interface {
	// BackupBeforeUpgrade runs one local instance backup to completion with the existing export path; a
	// non-empty passphrase seals it, otherwise a schedule's stored key does. Any error means no usable
	// backup was written. It does not copy the backup off the host; CopyUpgradeBackup does.
	BackupBeforeUpgrade(ctx context.Context, createdBy, note, passphrase string) (UpgradeBackup, error)
	// CopyUpgradeBackup copies a finished backup to its schedule's storage locations through the scheduled
	// run's upload path and returns it with one redacted result per location; it never fails as a whole.
	CopyUpgradeBackup(ctx context.Context, b UpgradeBackup) UpgradeBackup
	// CheckUpgradeKey reports, without writing anything, whether BackupBeforeUpgrade with passphrase
	// has a key to seal with: nil, ErrNoBackupKey or ErrPassphraseInvalid.
	CheckUpgradeKey(ctx context.Context, passphrase string) error
}

// Key names the PreUpgrade provider; the instance-backup module sets it.
var Key = module.NewKey[PreUpgrade]("instancebackup.pre_upgrade")

// ErrNoBackupKey means a backup passphrase is required: none was supplied and no instance-backup
// schedule holds a stored key this node can still decrypt.
var ErrNoBackupKey = errors.New("a backup passphrase is required: no instance-backup schedule has a usable stored key")

// ErrPassphraseInvalid means the supplied backup passphrase is too short to seal an export.
var ErrPassphraseInvalid = errors.New("the backup passphrase is too short")

// ErrBackupFailed means the export ran and did not complete; the wrapped error says why.
var ErrBackupFailed = errors.New("the instance backup did not complete")
