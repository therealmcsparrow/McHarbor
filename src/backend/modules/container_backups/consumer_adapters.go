// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/therealmcsparrow/mcharbor/core/backupcrypto"
	backupc "github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// workflowRunner answers workflow container-backup nodes.
type workflowRunner struct {
	svc *Service
	// pluginAdapters resolves the loaded plugin runtime lazily. The
	// runtime is populated after the workflow module is mounted, so a
	// value captured at construction time would always be nil and
	// every workflow backup to a plugin-owned destination would fail
	// its upload.
	pluginAdapters func() any
}

// ready injects the current plugin runtime before each call.
func (r workflowRunner) ready() *Service {
	if r.pluginAdapters != nil {
		if rt := r.pluginAdapters(); rt != nil {
			r.svc.SetPluginStorageAdapter(rt)
		}
	}
	return r.svc
}

// RunAdhoc runs a one-off backup of a container.
func (r workflowRunner) RunAdhoc(ctx context.Context, envID, containerID string, input backupc.RunInput) (any, error) {
	return r.ready().RunAdhoc(ctx, envID, containerID, RunBackupInput{
		Name:              input.Name,
		StorageLocationID: input.StorageLocationID,
		IncludeConfig:     input.IncludeConfig,
		IncludeLogs:       input.IncludeLogs,
		IncludeFilesystem: input.IncludeFilesystem,
		IncludeImage:      input.IncludeImage,
		SelectedMounts:    input.SelectedMounts,
	})
}

// RunPlan runs a saved plan now.
func (r workflowRunner) RunPlan(ctx context.Context, planID string) (any, error) {
	return r.ready().RunPlan(ctx, planID)
}

// Restore replays a completed run into its container.
func (r workflowRunner) Restore(ctx context.Context, runID string, input backupc.RestoreInput) (any, error) {
	return r.ready().Restore(ctx, runID, workflowRestoreInput(input))
}

// workflowRestoreInput skips sealed volumes: a workflow has no one to type their passphrase and no
// caller to vouch for the stored key, and the next deploy rematerialises them from the vault, so
// the other layers still restore instead of the whole run failing.
func workflowRestoreInput(input backupc.RestoreInput) RestoreBackupInput {
	authorized := input.SelfHostAuthorized
	return RestoreBackupInput{
		SecretKey:              input.SecretKey,
		RestoreItems:           input.RestoreItems,
		WorkflowSelfAuthorized: &authorized,
		SkipSealed:             true,
	}
}

// ListPlans lists the plans of an environment, narrowed to containerID when set.
func (r workflowRunner) ListPlans(ctx context.Context, envID, containerID string) (any, error) {
	return r.svc.ListPlans(ctx, envID, containerID)
}

// ListRuns lists the runs of an environment, narrowed to containerID when set.
func (r workflowRunner) ListRuns(ctx context.Context, envID, containerID string) (any, error) {
	return r.svc.ListRuns(ctx, envID, containerID)
}

// Run returns one run.
func (r workflowRunner) Run(ctx context.Context, runID string) (any, error) {
	run, err := r.svc.Run(ctx, runID)
	if err != nil || run == nil {
		return nil, err
	}
	return run, nil
}

// CancelRun cancels a running backup.
func (r workflowRunner) CancelRun(ctx context.Context, runID string) (any, error) {
	return r.svc.CancelRun(ctx, runID)
}

// DeleteRun deletes a run and its archive.
func (r workflowRunner) DeleteRun(ctx context.Context, runID string) (bool, error) {
	return r.ready().DeleteRun(ctx, runID)
}

// Download returns a run's archive metadata; the file itself is not streamed.
func (r workflowRunner) Download(ctx context.Context, runID string) (*backupc.Download, error) {
	download, err := r.ready().Download(ctx, runID)
	if err != nil || download == nil {
		return nil, err
	}
	// The workflow node reports metadata only, so the validated handle is not streamed and must not leak.
	path := download.File.Name()
	if closeErr := download.File.Close(); closeErr != nil {
		slog.Warn("workflows: closing container backup archive failed", "error", closeErr, "run", runID)
	}
	return &backupc.Download{
		RunID:       download.RunID,
		Path:        path,
		FileName:    download.FileName,
		ContentType: download.ContentType,
		Size:        download.Size,
		ModTime:     download.ModTime,
	}, nil
}

// NewWorkflowRunner builds the workflow nodes' view of container backups. pluginAdapters
// is resolved per call, because the plugin runtime lands after the workflow module mounts.
func NewWorkflowRunner(db *sql.DB, dockerPool *docker.ClientPool, dataDir string, backupCrypto *backupcrypto.Service, enc *encryption.Service, logger *slog.Logger, pluginAdapters func() any) backupc.Runner {
	return workflowRunner{
		svc:            NewService(db, dockerPool, dataDir, backupCrypto, enc, logger),
		pluginAdapters: pluginAdapters,
	}
}

// runMigrator answers the storage-locations migration endpoint and translates this
// module's sentinel errors into the backup contract's, so that handler can use
// errors.Is without importing this module.
type runMigrator struct {
	svc *Service
}

// MigrateCompletedRunsToLocalStorage moves locationID's completed runs to local storage.
func (m runMigrator) MigrateCompletedRunsToLocalStorage(ctx context.Context, locationID string) (any, error) {
	result, err := m.svc.MigrateCompletedRunsToLocalStorage(ctx, locationID)
	if err != nil {
		switch {
		case errors.Is(err, ErrBackupMigrationStorageNotLocal):
			return nil, backupc.ErrMigrationStorageNotLocal
		case errors.Is(err, ErrBackupMigrationStorageDisabled):
			return nil, backupc.ErrMigrationStorageDisabled
		}
		return nil, err
	}
	return result, nil
}

// NewRunMigrator builds the storage-locations module's run migrator.
func NewRunMigrator(db *sql.DB, dockerPool *docker.ClientPool, dataDir string, backupCrypto *backupcrypto.Service, enc *encryption.Service, logger *slog.Logger) backupc.Migrator {
	return runMigrator{
		svc: NewService(db, dockerPool, dataDir, backupCrypto, enc, logger),
	}
}
