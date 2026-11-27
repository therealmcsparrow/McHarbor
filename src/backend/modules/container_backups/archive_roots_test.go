// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// withTempLocation points the Backup temp location of svc at a fresh folder, as the env override does.
func withTempLocation(t *testing.T, svc *Service, database *sql.DB) string {
	t.Helper()
	root := t.TempDir()
	configureTempRoot(database, svc.dataDir, func(k string) string {
		if k == tempDirEnv {
			return root
		}
		return ""
	})
	t.Cleanup(func() { configureTempRoot(database, svc.dataDir, os.Getenv) })
	return root
}

func insertKeepPlan(t *testing.T, database *sql.DB, id string, keep bool) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	mustExec(t, database, `INSERT INTO container_backup_plans (id, name, environment_id, container_id, container_name, selected_mounts, keep_local_copy, created_at, updated_at)
		VALUES (?, 'p', 'envA', 'web', 'web', '[]', ?, ?, ?)`, id, keep, now, now)
}

// TestKeptCopyLivesUnderTheBackupTempLocation: once a temp location is set, a run whose plan keeps a
// server copy settles it under <temp>/mcharbor-archives, nothing lands under <DATA_DIR>/backups/containers,
// and the copy still opens for download and restore.
func TestKeptCopyLivesUnderTheBackupTempLocation(t *testing.T) {
	ctx := context.Background()
	svc, database := newStageService(t)
	tempRoot := withTempLocation(t, svc, database)
	insertKeepPlan(t, database, "plan1", true)
	content := []byte("encrypted-archive-bytes")

	runCtx, _, release, err := acquireRunTemp(ctx, "run1")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	staged := stagedArchivePath(runCtx)
	writeFile(t, staged, content)

	settled, err := svc.settleArchive(runCtx, "plan1", "run1", archiveResult{path: staged, size: int64(len(content))}, true)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(tempRoot, keptArchiveDirName, "run1", runArchiveName)
	if settled.path != want || settled.dropped {
		t.Fatalf("settled at %q (dropped %v), want the kept copy at %q", settled.path, settled.dropped, want)
	}
	readFileEqual(t, want, content)
	if left := regularFilesUnder(t, svc.backupDir()); len(left) != 0 {
		t.Fatalf("a copy was written under the server data path: %v", left)
	}
	file, err := svc.openValidatedArchive(ctx, "run1", settled.path)
	if err != nil {
		t.Fatalf("the kept copy does not open: %v", err)
	}
	if data := readAndClose(t, file); !bytes.Equal(data, content) {
		t.Fatalf("served %q, want %q", data, content)
	}
}

// TestUploadedArchiveLivesUnderTheBackupTempLocation: an operator upload follows the temp location too.
func TestUploadedArchiveLivesUnderTheBackupTempLocation(t *testing.T) {
	ctx := context.Background()
	svc, database := newStageService(t)
	tempRoot := withTempLocation(t, svc, database)
	path, size, err := svc.storeUploadedArchive(ctx, "run2", bytes.NewReader([]byte("uploaded")))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(tempRoot, keptArchiveDirName, "run2", runArchiveName); path != want || size != 8 {
		t.Fatalf("stored at %q (%d bytes), want %q", path, size, want)
	}
	if left := regularFilesUnder(t, svc.backupDir()); len(left) != 0 {
		t.Fatalf("the upload was written under the server data path: %v", left)
	}
}

// TestWithoutTempLocationTheServerCopyStaysInTheDataDirectory: an install that never set a temp location
// keeps its copies where they always were.
func TestWithoutTempLocationTheServerCopyStaysInTheDataDirectory(t *testing.T) {
	svc, _ := newStageService(t)
	want := filepath.Join(svc.backupDir(), "run3", runArchiveName)
	if got := svc.managedArchivePath(context.Background(), "run3"); got != want {
		t.Fatalf("managed path %q, want %q", got, want)
	}
}

// TestTempSweepNeverRemovesKeptCopies: the temp sweep removes McHarbor's scratch entries at any age but
// leaves the kept copies, and counts them so a retired root holding them stays listed.
func TestTempSweepNeverRemovesKeptCopies(t *testing.T) {
	ctx := context.Background()
	svc, database := newStageService(t)
	tempRoot := withTempLocation(t, svc, database)
	path, _, err := svc.storeUploadedArchive(ctx, "run4", bytes.NewReader([]byte("kept")))
	if err != nil {
		t.Fatal(err)
	}
	scratch := filepath.Join(tempRoot, runTempPrefix+"old")
	if err := os.Mkdir(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	pass, err := sweepTempRoot(ctx, tempRoot, time.Now().Add(72*time.Hour), 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the temp sweep removed a kept copy: %v", err)
	}
	if _, err := os.Stat(scratch); !os.IsNotExist(err) {
		t.Fatalf("the temp sweep left a scratch entry (%v)", err)
	}
	if pass.remaining == 0 {
		t.Fatal("a root holding kept copies reports nothing left, so a retired root would be dropped")
	}
}

// TestKeptCopyStaysReadableAfterTheTempLocationMoves: a copy kept under one temp location still opens
// after the operator picks another, because the old one is retired, not forgotten.
func TestKeptCopyStaysReadableAfterTheTempLocationMoves(t *testing.T) {
	ctx := context.Background()
	svc, database := newStageService(t)
	configureTempRoot(database, svc.dataDir, func(string) string { return "" })
	t.Cleanup(func() { configureTempRoot(database, svc.dataDir, os.Getenv) })
	svc.getenv = func(string) string { return "" }
	first := t.TempDir()
	if _, _, err := svc.SaveTempRoot(ctx, first); err != nil {
		t.Fatal(err)
	}
	path, _, err := svc.storeUploadedArchive(ctx, "run5", bytes.NewReader([]byte("kept")))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.SaveTempRoot(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	file, err := svc.openValidatedArchive(ctx, "run5", path)
	if err != nil {
		t.Fatalf("a copy kept under the previous temp location no longer opens: %v", err)
	}
	readAndClose(t, file)
}

// TestResolveArchiveTakesOnlyTheRunsOwnFolder: a stored path naming an archive root itself, or another
// run's folder, is refused, so a delete can never remove more than the run's own folder.
func TestResolveArchiveTakesOnlyTheRunsOwnFolder(t *testing.T) {
	ctx := context.Background()
	svc, _ := newStageService(t)
	atRoot := filepath.Join(svc.backupDir(), runArchiveName)
	other := filepath.Join(svc.backupDir(), "otherrun", runArchiveName)
	writeFile(t, atRoot, []byte("x"))
	writeFile(t, other, []byte("x"))
	for name, path := range map[string]string{"the root itself": atRoot, "another run": other} {
		if _, err := svc.validatedArchivePath(ctx, "run6", path); !errors.Is(err, ErrBackupRunNotDownloadable) {
			t.Errorf("%s: got %v, want ErrBackupRunNotDownloadable", name, err)
		}
	}
}

// TestExistingPlansSwitchToNoServerCopyOnce: plans made while the server copy defaulted to on are switched
// off once; a plan the operator turns on afterwards stays on.
func TestExistingPlansSwitchToNoServerCopyOnce(t *testing.T) {
	ctx := context.Background()
	_, database := newStageService(t)
	insertKeepPlan(t, database, "old", true)
	if err := switchPlansToNoServerCopy(ctx, database); err != nil {
		t.Fatal(err)
	}
	insertKeepPlan(t, database, "new", true)
	if err := switchPlansToNoServerCopy(ctx, database); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"old": false, "new": true} {
		var keep bool
		if err := database.QueryRow(`SELECT keep_local_copy FROM container_backup_plans WHERE id = ?`, id).Scan(&keep); err != nil {
			t.Fatal(err)
		}
		if keep != want {
			t.Errorf("plan %s keeps a server copy = %v, want %v", id, keep, want)
		}
	}
}
