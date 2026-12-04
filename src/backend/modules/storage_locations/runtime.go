// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import (
	backupc "github.com/therealmcsparrow/mcharbor/core/contracts/backup"
)

// Runtime adapters in this file break the storage_locations →
// container_backups dependency direction. The container_backups
// module answers the contract and `main.go` injects it.

// BackupMigrator migrates completed backup runs into the local
// storage location. The handler calls this when a non-local
// storage location is deleted so users do not lose history.
type BackupMigrator = backupc.Migrator

// ErrBackupMigrationStorageNotLocal is returned when the requested
// backup migration source is not a local storage location.
var ErrBackupMigrationStorageNotLocal = backupc.ErrMigrationStorageNotLocal

// ErrBackupMigrationStorageDisabled is returned when the local
// backup destination is disabled and the migration cannot proceed.
var ErrBackupMigrationStorageDisabled = backupc.ErrMigrationStorageDisabled
