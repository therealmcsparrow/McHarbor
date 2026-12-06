// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package backup is the contract container backups are reached through: the
// container_backups module runs them for workflow nodes and migrates runs for the
// storage-locations module, and neither consumer imports it.
//
// Layer: platform.
package backup

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// RunInput describes an ad-hoc container backup the
// workflow node needs the container-backups module to execute.
type RunInput struct {
	Name              string
	StorageLocationID string
	IncludeConfig     bool
	IncludeLogs       bool
	IncludeFilesystem bool
	IncludeImage      bool
	SelectedMounts    []string
}

// Runner executes container-backup operations on
// behalf of workflow nodes.
type Runner interface {
	RunAdhoc(ctx context.Context, envID, containerID string, input RunInput) (any, error)
	RunPlan(ctx context.Context, planID string) (any, error)
	Download(ctx context.Context, runID string) (*Download, error)
	// Restore replays a completed run into the container. Empty items
	// means everything the archive offers.
	Restore(ctx context.Context, runID string, input RestoreInput) (any, error)
	// ListPlans / ListRuns are environment scoped; containerID narrows
	// the result when non-empty.
	ListPlans(ctx context.Context, envID, containerID string) (any, error)
	ListRuns(ctx context.Context, envID, containerID string) (any, error)
	Run(ctx context.Context, runID string) (any, error)
	CancelRun(ctx context.Context, runID string) (any, error)
	DeleteRun(ctx context.Context, runID string) (bool, error)
}

// RestoreInput describes a restore the workflow node
// asks the container-backups module to perform.
type RestoreInput struct {
	SecretKey    string
	RestoreItems []string
	// SelfHostAuthorized is the running workflow's saved host_self decision.
	SelfHostAuthorized bool
}

// Download is the subset of a backup-run download
// descriptor that workflow nodes need to surface in their payload.
type Download struct {
	RunID       string
	Path        string
	FileName    string
	ContentType string
	Size        int64
	ModTime     string
}

// Migrator moves a storage location's completed backup runs to local storage.
type Migrator interface {
	MigrateCompletedRunsToLocalStorage(ctx context.Context, locationID string) (any, error)
}

// ErrMigrationStorageNotLocal is returned when the requested backup migration source
// is not a local storage location.
var ErrMigrationStorageNotLocal = errors.New("backup migration source storage is not local")

// ErrMigrationStorageDisabled is returned when the local backup destination is disabled
// and the migration cannot proceed.
var ErrMigrationStorageDisabled = errors.New("backup migration destination storage is disabled")

// Key names the workflow backup runner in a module plan; main.go builds it from the container_backups module.
var Key = module.NewKey[Runner]("backup.runner")

// MigratorKey names the run migrator in a module plan; main.go builds it from the container_backups module.
var MigratorKey = module.NewKey[Migrator]("backup.migrator")

// PlanLookup answers whether a container has a backup plan, so the data-root move can take a
// fresh backup before deleting an old copy without importing the container_backups module.
type PlanLookup interface {
	// PlanFor returns the plan covering containerID on envID; ok is false when there is none.
	PlanFor(ctx context.Context, envID, containerID string) (planID string, ok bool, err error)
}

// PlanLookupKey names the plan lookup in a module plan; the container_backups module provides it.
var PlanLookupKey = module.NewKey[PlanLookup]("backup.plan_lookup")

// PlanOf asks l for containerID's plan and treats a nil lookup as "no plan", which is what the
// move does when container_backups is not linked: no backup is owed, so none is taken.
func PlanOf(ctx context.Context, l PlanLookup, envID, containerID string) (string, bool, error) {
	if l == nil {
		return "", false, nil
	}
	return l.PlanFor(ctx, envID, containerID)
}
