// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"errors"

	backupc "github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	storagec "github.com/therealmcsparrow/mcharbor/core/contracts/storage"
)

// Runtime adapters in this file break the workflows → other-modules
// dependency direction. Their shapes are core/contracts types; the
// owning modules implement them and `main.go` injects them.

// ContainerBackupInput describes an ad-hoc container backup the
// workflow node needs the container-backups module to execute.
type ContainerBackupInput = backupc.RunInput

// ContainerBackupRunner executes container-backup operations on
// behalf of workflow nodes.
type ContainerBackupRunner = backupc.Runner

// ContainerBackupRestoreInput describes a restore the workflow node
// asks the container-backups module to perform.
type ContainerBackupRestoreInput = backupc.RestoreInput

// ContainerBackupDownload is the subset of a backup-run download
// descriptor that workflow nodes need to surface in their payload.
type ContainerBackupDownload = backupc.Download

// LinkContainerRequest describes the link/unlink stack-container
// workflow nodes pass to the stacks module.
type LinkContainerRequest = stacksc.LinkContainerRequest

// StackContainerLinker links or unlinks a container to/from a
// compose stack on behalf of a workflow node.
type StackContainerLinker = stacksc.ContainerLinker

// StorageLocationSummary is the subset of storage location fields
// the workflow storage-location nodes need.
type StorageLocationSummary = storagec.LocationSummary

// StorageLocationReader reads storage locations on behalf of
// workflow nodes.
type StorageLocationReader = storagec.LocationReader

// StorageObjectSummary is one object returned by a storage listing.
type StorageObjectSummary = storagec.ObjectSummary

// StorageTestStep mirrors one phase of a storage connection probe.
type StorageTestStep = storagec.TestStep

// StorageTestResult is the outcome of a storage connection test.
type StorageTestResult = storagec.TestResult

// StorageUsageSummary is the used / total capacity a location reports.
type StorageUsageSummary = storagec.UsageSummary

// StorageObjectOperator performs object-level operations against a
// storage location through the adapter contract (local or plugin).
type StorageObjectOperator = storagec.ObjectOperator

// ErrStorageObjectsUnavailable indicates the storage-object runtime
// adapter has not been configured on the workflow service.
var ErrStorageObjectsUnavailable = errors.New("storage object runtime adapter not configured")

// ErrStorageLocationsUnavailable indicates the storage-location
// runtime adapter has not been configured on the workflow service.
// Callers should treat it as a non-fatal configuration error so
// node execution surfaces it cleanly instead of crashing.
var ErrStorageLocationsUnavailable = errors.New("storage location runtime adapter not configured")

// ErrContainerBackupsUnavailable indicates the container-backup
// runtime adapter has not been configured.
var ErrContainerBackupsUnavailable = errors.New("container backup runtime adapter not configured")

// ErrStackLinkerUnavailable indicates the stack-container linker
// runtime adapter has not been configured.
var ErrStackLinkerUnavailable = errors.New("stack container linker runtime adapter not configured")
