// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// keptArchiveDirName is the temp-root folder that holds the server copies of runs once an operator
	// sets a Backup temp location. It is not a temp-root prefix, so the temp sweep never removes it.
	keptArchiveDirName = "mcharbor-archives"
	// keepCopyOffMarker records that existing plans were switched to "no server copy" once.
	keepCopyOffMarker = "backup_keep_copy_off"
	runArchiveName    = "mcharbor.tar"
)

var (
	keepCopyOffMu   sync.Mutex
	keepCopyOffDone bool
)

// ensurePlansSwitchedToNoServerCopy runs switchPlansToNoServerCopy until it succeeds once in this process; a
// failure is logged and retried by the next NewService rather than lost.
func ensurePlansSwitchedToNoServerCopy(db *sql.DB) {
	keepCopyOffMu.Lock()
	defer keepCopyOffMu.Unlock()
	if keepCopyOffDone || db == nil {
		return
	}
	if err := switchPlansToNoServerCopy(context.Background(), db); err != nil {
		slog.Warn("container backup: switching existing plans to no server copy failed", "error", err)
		return
	}
	keepCopyOffDone = true
}

// keptArchiveDir is where server copies live under a configured temp root.
func keptArchiveDir(tempRoot string) string {
	return filepath.Join(tempRoot, keptArchiveDirName)
}

// runDirName is the folder a run's archive sits in under any archive root.
func runDirName(runID string) string {
	return safeArchiveName.ReplaceAllString(runID, "-")
}

// archiveRootFor returns where a new server copy is written: under the configured Backup temp location, or
// the data directory's backup folder when no temp location is configured.
func archiveRootFor(ctx context.Context, db *sql.DB, dataDir string, getenv func(string) string) string {
	if db == nil {
		return LocalBackupDir(dataDir)
	}
	root, source, _ := resolveTempRoot(ctx, db, dataDir, getenvOrDefault(getenv))
	if source == tempSourceDefault {
		return LocalBackupDir(dataDir)
	}
	return keptArchiveDir(root)
}

// trustedArchiveRootsFor lists every folder a run's server copy may sit in: the data directory's backup
// folder and the archive folder of the current and every retired temp root, so a run kept before the temp
// location changed stays readable, deletable and swept.
func trustedArchiveRootsFor(ctx context.Context, db *sql.DB, dataDir string, getenv func(string) string) []string {
	roots := []string{LocalBackupDir(dataDir)}
	if db == nil {
		return roots
	}
	current, _, _ := resolveTempRoot(ctx, db, dataDir, getenvOrDefault(getenv))
	candidates := []string{current}
	qctx, cancel := context.WithTimeout(ctx, tempSettingQueryTimeout)
	defer cancel()
	retired, err := retiredTempRoots(qctx, db)
	if err != nil {
		slog.Warn("backup temp folders: reading retired roots failed", "error", err)
	}
	candidates = append(candidates, safeRetiredRoots(retired, dataDir)...)
	seen := map[string]bool{roots[0]: true}
	for _, c := range candidates {
		dir := keptArchiveDir(filepath.Clean(c))
		if !seen[dir] {
			seen[dir] = true
			roots = append(roots, dir)
		}
	}
	return roots
}

func getenvOrDefault(getenv func(string) string) func(string) string {
	if getenv == nil {
		return os.Getenv
	}
	return getenv
}

// tempDeps returns the database and env reader the temp root resolves from: the ones the workspace helpers
// were configured with, so the archive root and the fetch folder always agree on which temp root is current.
func (s *Service) tempDeps() (*sql.DB, func(string) string) {
	if cfg := tempCfg.Load(); cfg != nil && cfg.db != nil && cfg.dataDir == s.dataDir {
		return cfg.db, cfg.getenv
	}
	return s.db, s.getenv
}

// archiveRoot is archiveRootFor with this service's dependencies.
func (s *Service) archiveRoot(ctx context.Context) string {
	db, getenv := s.tempDeps()
	return archiveRootFor(ctx, db, s.dataDir, getenv)
}

// trustedArchiveRoots is trustedArchiveRootsFor with this service's dependencies.
func (s *Service) trustedArchiveRoots(ctx context.Context) []string {
	db, getenv := s.tempDeps()
	return trustedArchiveRootsFor(ctx, db, s.dataDir, getenv)
}

// storedArchiveRoot returns the trusted root that stored is the server copy of runID under, by exact layout
// <root>/<run>/mcharbor.tar, so a corrupt row can neither point elsewhere nor name the root itself.
func (s *Service) storedArchiveRoot(ctx context.Context, runID, stored string) (string, bool) {
	abs, err := filepath.Abs(strings.TrimSpace(stored))
	if err != nil || strings.TrimSpace(stored) == "" {
		return "", false
	}
	for _, root := range s.trustedArchiveRoots(ctx) {
		if abs == filepath.Join(root, runDirName(runID), runArchiveName) {
			return root, true
		}
	}
	return "", false
}

// ensureArchiveRoot creates an archive root private to this process, the shape resolveArchive requires of
// one under a temp root.
func ensureArchiveRoot(root string) error {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return fmt.Errorf("creating the backup archive folder: %w", err)
	}
	return nil
}

// archiveRootTrusted reports whether root may be read from: the data directory's backup folder always, an
// archive folder under a temp root only when this process owns it privately.
func (s *Service) archiveRootTrusted(root, resolvedRoot string) bool {
	if root == s.backupDir() {
		return true
	}
	info, err := os.Lstat(resolvedRoot)
	return err == nil && info.IsDir() && privateToProcess(info)
}

// legacyArchivePath is the data-directory path an earlier build used for every server copy and fetch.
func (s *Service) legacyArchivePath(runID string) string {
	return filepath.Join(s.backupDir(), runDirName(runID), runArchiveName)
}

// fetchFolderTrusted reports whether folder under rt is a real directory that only this process can write;
// a shared temp root lets another user plant a folder, which must never be read as a run's archive.
func fetchFolderTrusted(rt *os.Root, folder string) bool {
	info, err := rt.Lstat(folder)
	if err != nil || !info.IsDir() {
		return false
	}
	return privateToProcess(info)
}

// switchPlansToNoServerCopy turns "Keep a copy on this server" off on every existing plan once, so plans
// made while it defaulted to on stop filling the server's disk. A marker row keeps it from running again.
func switchPlansToNoServerCopy(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, tempSettingQueryTimeout)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning the keep-copy switch: %w", err)
	}
	defer func() {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			slog.Debug("rolling back the keep-copy switch", "error", rbErr)
		}
	}()
	done, err := readTempSetting(ctx, tx, keepCopyOffMarker)
	if err != nil {
		return err
	}
	if done != "" {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "UPDATE container_backup_plans SET keep_local_copy = 0, updated_at = ? WHERE keep_local_copy <> 0",
		time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("switching plans to no server copy: %w", err)
	}
	if err := writeTempSetting(ctx, tx, keepCopyOffMarker, "1"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing the keep-copy switch: %w", err)
	}
	return nil
}
