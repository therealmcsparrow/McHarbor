// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestRunUploadsItsOwnStagedArchive: a run uploads before settleArchive moves its archive, so the copy to a
// Local storage destination must open the archive in the run's own workspace; refusing it failed every backup.
func TestRunUploadsItsOwnStagedArchive(t *testing.T) {
	ctx := context.Background()
	svc, database := newStageService(t)
	withTempLocation(t, svc, database)
	body := []byte("encrypted-archive-bytes")

	runCtx, _, release, err := acquireRunTemp(ctx, "run1")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	staged := stagedArchivePath(runCtx)
	writeFile(t, staged, body)

	location := backupStorageDestination{Name: "Local storage", LocationType: "local", Enabled: true}
	target := filepath.Join(t.TempDir(), "dest", "mcharbor.tar")
	if _, err := svc.uploadBackupToLocalWithDestination(runCtx, "run1", "", location, staged, target, int64(len(body))); err != nil {
		t.Fatalf("the run's staged archive did not upload: %v", err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, body) {
		t.Fatalf("uploaded %q (%v), want %q", got, err, body)
	}

	if _, err := svc.openValidatedArchive(runCtx, "run2", staged); !errors.Is(err, ErrBackupRunNotDownloadable) {
		t.Fatalf("another run opened this run's workspace archive: %v", err)
	}
	if _, err := svc.openValidatedArchive(ctx, "run1", staged); !errors.Is(err, ErrBackupRunNotDownloadable) {
		t.Fatalf("the workspace archive opened without the run's own context: %v", err)
	}
}
