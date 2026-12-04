// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// localCopyRefetchGrace is how long an archive fetched back from a destination stays on disk after
// its last use, so browsing a restore and then running it downloads the archive once, not per click.
const localCopyRefetchGrace = time.Hour

// fetchedArchivePrefix names the temp-root folder holding an archive fetched back for one run.
const fetchedArchivePrefix = "mcharbor-fetch-"

// localCopyLocks serialises the drop, fetch and sweep of one run's archive, so two restores of the
// same run do not download it twice and a sweep never removes a file a fetch is still writing.
var localCopyLocks sync.Map

func localCopyLock(runID string) *sync.Mutex {
	lock, _ := localCopyLocks.LoadOrStore(runID, &sync.Mutex{})
	return lock.(*sync.Mutex)
}

// managedArchivePath is where the server keeps a new run's own archive: under the Backup temp location when
// one is set. Every path this file writes is derived here rather than read from the row, so a corrupt row
// cannot point it elsewhere.
func (s *Service) managedArchivePath(ctx context.Context, runID string) string {
	return filepath.Join(s.archiveRoot(ctx), runDirName(runID), runArchiveName)
}

// isManagedArchive reports whether a stored archive path is runID's server copy under a trusted root.
func (s *Service) isManagedArchive(ctx context.Context, runID, archivePath string) bool {
	_, ok := s.storedArchiveRoot(ctx, runID, archivePath)
	return ok
}

// storedOnEveryDestination reports whether a run's archive reached at least one destination and
// none failed: only then is the server's copy redundant.
func storedOnEveryDestination(destinations []BackupRunDestination) bool {
	if len(destinations) == 0 {
		return false
	}
	for _, dest := range destinations {
		if dest.Status != "success" || strings.TrimSpace(dest.Path) == "" {
			return false
		}
	}
	return true
}

// stagedArchivePath is where a run builds its archive: inside its own backup temp folder, so the
// operator's temp location rather than the data directory takes the write.
func stagedArchivePath(ctx context.Context) string {
	return filepath.Join(runTempDir(ctx), "mcharbor.tar")
}

// planKeepsLocalCopy reports whether a run's plan asked for a server copy. A run with no plan (an
// ad-hoc backup) or whose plan was deleted follows the default, which is not to keep one.
func (s *Service) planKeepsLocalCopy(ctx context.Context, planID string) (bool, error) {
	if strings.TrimSpace(planID) == "" {
		return false, nil
	}
	var keep bool
	err := s.db.QueryRowContext(ctx, "SELECT keep_local_copy FROM container_backup_plans WHERE id = ?", planID).Scan(&keep)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the plan's local copy setting: %w", err)
	}
	return keep, nil
}

// storedEverywhere reports whether every destination of runID already holds its archive.
func (s *Service) storedEverywhere(ctx context.Context, runID string) (bool, error) {
	run := &BackupRun{ID: runID}
	if err := s.hydrateRunDestinations(ctx, run); err != nil {
		return false, err
	}
	return storedOnEveryDestination(run.Destinations), nil
}

// settleArchive moves a run's archive out of its temp folder before releaseTemp deletes that folder.
// An incomplete or cancelled archive is discarded; one every destination holds and the plan does not
// keep is never copied to the server's disk at all. Anything else lands on the managed path, where
// download, restore and retry upload expect it.
func (s *Service) settleArchive(ctx context.Context, planID, runID string, archive archiveResult, complete bool) (archiveResult, error) {
	staged := strings.TrimSpace(archive.path)
	managed := s.managedArchivePath(ctx, runID)
	if staged == "" || staged == managed {
		return archive, nil
	}
	if !complete || ctx.Err() != nil {
		removeLogged(staged)
		return archiveResult{}, nil
	}
	// The run's own ctx may be at its deadline; the settle must still finish, and the move is bounded by
	// the archive's size.
	settleCtx := context.WithoutCancel(ctx)
	queryCtx, cancel := context.WithTimeout(settleCtx, backupRunFinalizeTimeout)
	defer cancel()
	everywhere, err := s.storedEverywhere(queryCtx, runID)
	if err != nil && s.logger != nil {
		s.logger.Warn("container backup: listing destinations before settling the archive failed", "run", runID, "error", err)
	}
	keep, err := s.planKeepsLocalCopy(queryCtx, planID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("container backup: reading the plan's local copy setting failed", "run", runID, "plan", planID, "error", err)
		}
		keep = true
	}
	if everywhere && !keep {
		removeLogged(staged)
		archive.path, archive.dropped = managed, true
		return archive, nil
	}
	lock := localCopyLock(runID)
	lock.Lock()
	defer lock.Unlock()
	err = ensureArchiveRoot(filepath.Dir(filepath.Dir(managed)))
	if err == nil {
		err = moveArchive(settleCtx, staged, managed)
	}
	if err != nil {
		if everywhere {
			// The destinations hold it, so the run stays usable: restore fetches it back.
			if s.logger != nil {
				s.logger.Warn("container backup: keeping a server copy failed, it will be fetched back on demand", "run", runID, "error", err)
			}
			archive.path, archive.dropped = managed, true
			return archive, nil
		}
		return archiveResult{}, fmt.Errorf("keeping the backup archive on this server: %w", err)
	}
	archive.path = managed
	return archive, nil
}

// moveArchive renames src to dst, and copies through a temporary file when the two sit on different
// filesystems, so dst is never a partial archive.
func moveArchive(ctx context.Context, src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return fmt.Errorf("creating the backup run directory: %w", err)
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	return copyArchiveViaTemp(ctx, src, dst)
}

// copyArchiveViaTemp copies src to dst through dst+".move" and removes src, the fallback when a rename crosses
// filesystems.
func copyArchiveViaTemp(ctx context.Context, src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("opening the staged archive: %w", err)
	}
	tmp := dst + ".move"
	// A stale partial from an interrupted move is removed (the link itself, never its target) and the new one is
	// created exclusively, so a planted link or file at this name cannot redirect the write.
	if err := os.Remove(tmp); err != nil && !errors.Is(err, os.ErrNotExist) {
		closeLogged(in, "staged backup archive")
		return fmt.Errorf("removing a stale archive copy: %w", err)
	}
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		closeLogged(in, "staged backup archive")
		return fmt.Errorf("creating the archive copy: %w", err)
	}
	_, copyErr := copyWithContext(ctx, out, in)
	// The source handle is closed before it is removed: Windows refuses to delete an open file.
	closeLogged(in, "staged backup archive")
	if copyErr == nil {
		copyErr = out.Sync()
	}
	if closeErr := out.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr == nil {
		copyErr = os.Rename(tmp, dst)
	}
	if copyErr != nil {
		removeLogged(tmp)
		return fmt.Errorf("copying the archive to the backup directory: %w", copyErr)
	}
	removeLogged(src)
	return nil
}

// dropLocalCopyAfterRun removes a successful run's server-side archive when its plan asked not to keep
// it, or when it has no plan. The flag is written before the file goes, so a failed removal leaves a
// usable archive.
func (s *Service) dropLocalCopyAfterRun(ctx context.Context, run *BackupRun) {
	s.sweepRefetchedCopies(ctx)
	if run == nil || run.Operation != "backup" || run.Status != "success" || run.LocalCopyDropped ||
		!s.isManagedArchive(ctx, run.ID, run.ArchivePath) {
		return
	}
	keep, err := s.planKeepsLocalCopy(ctx, run.PlanID)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("container backup: reading the plan's local copy setting failed", "run", run.ID, "plan", run.PlanID, "error", err)
		}
		return
	}
	if keep {
		return
	}
	if err := s.hydrateRunDestinations(ctx, run); err != nil {
		if s.logger != nil {
			s.logger.Warn("container backup: listing destinations before dropping the local copy failed", "run", run.ID, "error", err)
		}
		return
	}
	if !storedOnEveryDestination(run.Destinations) {
		return
	}
	lock := localCopyLock(run.ID)
	lock.Lock()
	defer lock.Unlock()
	if _, err := s.db.ExecContext(ctx, "UPDATE container_backup_runs SET local_copy_dropped = 1, updated_at = ? WHERE id = ?",
		time.Now().UTC().Format(time.RFC3339), run.ID); err != nil {
		if s.logger != nil {
			s.logger.Warn("container backup: marking the local copy dropped failed", "run", run.ID, "error", err)
		}
		return
	}
	run.LocalCopyDropped = true
	root, ok := s.storedArchiveRoot(ctx, run.ID, run.ArchivePath)
	if !ok {
		return
	}
	if err := os.RemoveAll(filepath.Join(root, runDirName(run.ID))); err != nil && s.logger != nil {
		s.logger.Warn("container backup: removing the local copy failed", "run", run.ID, "error", err)
	}
}

// fetchedArchiveName is the file a fetched-back run keeps inside its folder, and fetchedPartName its
// partial while the transfer runs.
const (
	fetchedArchiveName = "mcharbor.tar"
	fetchedPartName    = "mcharbor.tar.fetch"
)

// ensureDroppedArchive is ensureLocalArchive for a loaded run: one that never dropped its copy
// costs nothing. The release it returns must be deferred until the caller stops reading the archive.
func (s *Service) ensureDroppedArchive(ctx context.Context, run *BackupRun) (func(), error) {
	if run == nil || !run.LocalCopyDropped {
		return func() {}, nil
	}
	release, err := s.ensureLocalArchive(ctx, run.ID, run.ArchivePath)
	if err != nil {
		return func() {}, err
	}
	run.ArchivePath = s.servedArchivePath(ctx, run.ID, run.ArchivePath)
	return release, nil
}

// fetchedFolderName is the temp-root folder that holds one run's fetched archive.
func fetchedFolderName(runID string) string {
	return fetchedArchivePrefix + safeArchiveName.ReplaceAllString(runID, "-")
}

// fetchedArchivePath is where a dropped run's archive is staged when fetched back: a run folder in the
// backup temp location, so the server's data path never takes the copy.
func (s *Service) fetchedArchivePath(ctx context.Context, runID string) string {
	return filepath.Join(currentTempRoot(ctx), fetchedFolderName(runID), fetchedArchiveName)
}

// servedArchivePath is the path a reader opens for runID: the stored copy when it is on disk, else a
// fetched copy in the temp location whose folder this process made, else the stored path.
func (s *Service) servedArchivePath(ctx context.Context, runID, stored string) string {
	if strings.TrimSpace(stored) != "" && fileExists(stored) {
		return stored
	}
	if s.fetchedCopyTrusted(ctx, runID) {
		return s.fetchedArchivePath(ctx, runID)
	}
	return stored
}

// fetchedCopyTrusted reports whether runID's fetch folder in the current temp root is one this process
// created, so a folder another user planted in a shared root is never served.
func (s *Service) fetchedCopyTrusted(ctx context.Context, runID string) bool {
	rootDir := currentTempRoot(ctx)
	rt, err := os.OpenRoot(rootDir)
	if err != nil {
		return false
	}
	defer closeRoot(rt, rootDir)
	return fetchFolderTrusted(rt, fetchedFolderName(runID))
}

// fileExists reports whether path can be stat'ed.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// fetchedArchiveRoot returns the resolved temp root when archivePath is the fetched copy of runID itself,
// so a planted link or another run's folder never passes the trust gate; the caller opens the copy inside
// that root.
func fetchedArchiveRoot(ctx context.Context, runID, archivePath string) (string, bool) {
	root, err := filepath.EvalSymlinks(currentTempRoot(ctx))
	if err != nil {
		return "", false
	}
	if archivePath != filepath.Join(root, fetchedFolderName(runID), fetchedArchiveName) {
		return "", false
	}
	rt, err := os.OpenRoot(root)
	if err != nil {
		return "", false
	}
	defer closeRoot(rt, root)
	if !fetchFolderTrusted(rt, fetchedFolderName(runID)) {
		return "", false
	}
	return root, true
}

// fetchedArchiveAllowed reports whether archivePath is the fetched copy of runID, for callers that only
// check and do not open it.
func fetchedArchiveAllowed(ctx context.Context, runID, archivePath string) bool {
	_, ok := fetchedArchiveRoot(ctx, runID, archivePath)
	return ok
}

// ensureLocalArchive makes a run's archive present on disk before something reads it. A run whose
// local copy was dropped is fetched back from the first destination that still serves it, into the
// backup temp location; read it through servedArchivePath. The release holds the copy against the temp
// sweep and cleanup, so the caller defers it until the last read.
func (s *Service) ensureLocalArchive(ctx context.Context, runID, archivePath string) (func(), error) {
	noop := func() {}
	var dropped bool
	var size int64
	err := s.db.QueryRowContext(ctx, "SELECT local_copy_dropped, archive_size FROM container_backup_runs WHERE id = ?", runID).Scan(&dropped, &size)
	if errors.Is(err, sql.ErrNoRows) {
		return noop, nil
	}
	if err != nil {
		return noop, fmt.Errorf("reading the backup run's local copy state: %w", err)
	}
	if !dropped {
		return noop, nil
	}
	if !s.isManagedArchive(ctx, runID, archivePath) {
		return noop, ErrBackupRunNotDownloadable
	}
	release := ownTempPath(filepath.Dir(s.fetchedArchivePath(ctx, runID)))
	if err := s.stageFetchedArchive(ctx, runID, archivePath, size); err != nil {
		release()
		return noop, err
	}
	return release, nil
}

// stageFetchedArchive reuses a valid fetched copy or fetches a new one, under the run's lock.
func (s *Service) stageFetchedArchive(ctx context.Context, runID, stored string, size int64) error {
	lock := localCopyLock(runID)
	lock.Lock()
	defer lock.Unlock()
	if managed, err := filepath.Abs(stored); err == nil && fileExists(managed) {
		now := time.Now()
		if err := os.Chtimes(managed, now, now); err != nil && s.logger != nil {
			s.logger.Warn("container backup: refreshing the managed archive's grace failed", "run", runID, "error", err)
		}
		return nil
	}
	if s.reuseFetchedCopy(ctx, runID, size) {
		return nil
	}
	run := &BackupRun{ID: runID}
	if err := s.hydrateRunDestinations(ctx, run); err != nil {
		return err
	}
	var errs []error
	for _, dest := range run.Destinations {
		if dest.Status != "success" || strings.TrimSpace(dest.Path) == "" {
			continue
		}
		err := s.fetchFromDestination(ctx, dest, runID, size)
		if err == nil {
			if s.logger != nil {
				s.logger.Info("container backup: fetched the archive back from a destination", "run", runID, "destination", dest.StorageLocationName)
			}
			return nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", dest.StorageLocationName, err))
	}
	if len(errs) == 0 {
		return fmt.Errorf("%w: no destination holds this backup", ErrBackupRunNotDownloadable)
	}
	return fmt.Errorf("fetching the backup archive from its destinations: %w", errors.Join(errs...))
}

// reuseFetchedCopy accepts a copy already in the temp root only when the folder is a real directory and
// the archive a regular file of the recorded size, since the root may be shared and anyone with write
// access could have planted either; it refreshes both mtimes so the sweep ages from this use.
func (s *Service) reuseFetchedCopy(ctx context.Context, runID string, size int64) bool {
	rootDir := currentTempRoot(ctx)
	rt, err := os.OpenRoot(rootDir)
	if err != nil {
		return false
	}
	defer closeRoot(rt, rootDir)
	folder := fetchedFolderName(runID)
	if !fetchFolderTrusted(rt, folder) {
		return false
	}
	file := filepath.Join(folder, fetchedArchiveName)
	info, err := rt.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || (size > 0 && info.Size() != size) {
		return false
	}
	now := time.Now()
	for _, name := range []string{file, folder} {
		if err := rt.Chtimes(name, now, now); err != nil && s.logger != nil {
			s.logger.Warn("container backup: refreshing the fetched archive's grace failed", "run", runID, "error", err)
		}
	}
	return true
}

// fetchFromDestination copies one destination's archive into a fresh fetch folder through os.Root: the
// folder is created exclusively after any stale or planted entry is removed, and the partial file is
// O_EXCL, so a link planted in a shared temp root is never followed and a broken transfer never leaves
// a truncated archive where a restore would read it.
func (s *Service) fetchFromDestination(ctx context.Context, dest BackupRunDestination, runID string, size int64) error {
	src, err := s.openDestinationArchive(ctx, dest)
	if err != nil {
		return err
	}
	defer closeLogged(src, "backup destination archive")
	rootDir := currentTempRoot(ctx)
	if err := os.MkdirAll(rootDir, 0o750); err != nil {
		return fmt.Errorf("creating the backup temp folder: %w", err)
	}
	rt, err := os.OpenRoot(rootDir)
	if err != nil {
		return fmt.Errorf("opening the backup temp folder: %w", err)
	}
	defer closeRoot(rt, rootDir)
	folder := fetchedFolderName(runID)
	defer ownTempPath(filepath.Join(rootDir, folder))()
	if err := rt.RemoveAll(folder); err != nil {
		return fmt.Errorf("clearing the fetched archive directory: %w", err)
	}
	if err := rt.Mkdir(folder, 0o700); err != nil {
		return fmt.Errorf("creating the fetched archive directory: %w", err)
	}
	fr, err := rt.OpenRoot(folder)
	if err != nil {
		s.removeFetchFolder(rt, folder, runID)
		return fmt.Errorf("opening the fetched archive directory: %w", err)
	}
	defer closeRoot(fr, folder)
	out, err := fr.OpenFile(fetchedPartName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		s.removeFetchFolder(rt, folder, runID)
		return fmt.Errorf("creating the fetched archive: %w", err)
	}
	written, copyErr := copyWithContext(ctx, out, src)
	if closeErr := out.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr == nil && size > 0 && written != size {
		copyErr = fmt.Errorf("fetched %d bytes, the run recorded %d", written, size)
	}
	if copyErr == nil {
		copyErr = fr.Rename(fetchedPartName, fetchedArchiveName)
	}
	if copyErr != nil {
		s.removeFetchFolder(rt, folder, runID)
		return copyErr
	}
	return nil
}

// removeFetchedCopy drops a deleted run's fetched archive from the temp root now, because the hourly sweep
// would otherwise keep a deleted run's data for up to a grace period. Only a folder this process made is touched.
func (s *Service) removeFetchedCopy(ctx context.Context, runID string) {
	rootDir := currentTempRoot(ctx)
	rt, err := os.OpenRoot(rootDir)
	if err != nil {
		return
	}
	defer closeRoot(rt, rootDir)
	folder := fetchedFolderName(runID)
	if !fetchFolderTrusted(rt, folder) {
		return
	}
	s.removeFetchFolder(rt, folder, runID)
}

// removeFetchFolder drops a fetch folder this process created and failed to fill.
func (s *Service) removeFetchFolder(rt *os.Root, folder, runID string) {
	if err := rt.RemoveAll(folder); err != nil && s.logger != nil {
		s.logger.Warn("container backup: removing a failed fetch failed", "run", runID, "error", err)
	}
}

// openDestinationArchive reads a destination's archive the same way it was written: a local
// destination from its file, every other type through the storage adapter that uploaded it.
func (s *Service) openDestinationArchive(ctx context.Context, dest BackupRunDestination) (io.ReadCloser, error) {
	if dest.LocationType == "local" {
		path, err := cleanLocalBackupPath(dest.Path)
		if err != nil {
			return nil, err
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("opening the local destination archive: %w", err)
		}
		return file, nil
	}
	if strings.TrimSpace(dest.StorageLocationID) == "" {
		return nil, fmt.Errorf("the destination has no storage location")
	}
	location, err := s.backupStorageDestination(ctx, dest.StorageLocationID)
	if err != nil {
		return nil, err
	}
	adapter, _, ok := s.resolveStorageAdapter(dest.LocationType)
	if !ok {
		return nil, fmt.Errorf("no installed plugin handles %s", dest.LocationType)
	}
	reader, err := adapter.Download(ctx, s.buildLocationConfigForUpload(location), dest.Path)
	if err != nil {
		return nil, fmt.Errorf("downloading from %s: %w", dest.LocationType, err)
	}
	return reader, nil
}

// sweepRefetchedCopies removes archives fetched back for dropped runs once they have sat unused for
// localCopyRefetchGrace, so a restore does not quietly turn into a permanent local copy.
func (s *Service) sweepRefetchedCopies(ctx context.Context) {
	// No LIMIT: a sweep must see every dropped run, and the result is a list of ids.
	rows, err := s.db.QueryContext(ctx, "SELECT id FROM container_backup_runs WHERE local_copy_dropped = 1")
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("container backup: listing dropped local copies failed", "error", err)
		}
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil && s.logger != nil {
		s.logger.Warn("container backup: reading dropped local copies failed", "error", err)
	}
	closeLogged(rows, "dropped local copy rows")
	cutoff := time.Now().Add(-localCopyRefetchGrace)
	for _, id := range ids {
		s.sweepRefetchedCopy(ctx, id, cutoff)
	}
}

// sweepRefetchedCopy removes one run's fetched copy once past cutoff, from the temp location and from
// the managed path an earlier build fetched to.
func (s *Service) sweepRefetchedCopy(ctx context.Context, runID string, cutoff time.Time) {
	lock := localCopyLock(runID)
	if !lock.TryLock() {
		return
	}
	defer lock.Unlock()
	for _, target := range []string{s.fetchedArchivePath(ctx, runID), s.legacyArchivePath(runID)} {
		info, err := os.Stat(target)
		if err != nil || info.ModTime().After(cutoff) || tempPathOwned(filepath.Dir(target)) {
			continue
		}
		if err := os.RemoveAll(filepath.Dir(target)); err != nil && s.logger != nil {
			s.logger.Warn("container backup: removing a fetched archive failed", "run", runID, "error", err)
		}
	}
}
