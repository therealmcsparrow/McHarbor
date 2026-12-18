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

// PreUpgrade takes an instance backup and waits for it, so the caller acts only once it exists.
type PreUpgrade interface {
	// BackupBeforeUpgrade runs one instance backup to completion with the existing export path and
	// returns its export id; a non-empty passphrase seals it, otherwise a schedule's stored key does.
	// Any error means no usable backup was written.
	BackupBeforeUpgrade(ctx context.Context, createdBy, note, passphrase string) (exportID string, err error)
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
