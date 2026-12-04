// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestLocalUploadReopensTheFetchedCopyWithoutFollowingLinks: cleanBackupArchiveSource accepts the
// run's fetched copy in a temp root, so the upload that reopens it must not follow a link planted
// at that name after the check, or another file is copied to the destination.
func TestLocalUploadReopensTheFetchedCopyWithoutFollowingLinks(t *testing.T) {
	f := newLocalCopyFixture(t, false, "success")
	root := f.useTempRoot(t)
	own := filepath.Join(root, fetchedArchivePrefix+f.runID, "mcharbor.tar")
	if err := os.Mkdir(filepath.Dir(own), 0o700); err != nil {
		t.Fatal(err)
	}
	body := []byte("the-run-archive")
	writeFile(t, own, body)
	ctx := context.Background()
	location := backupStorageDestination{Name: "Local", LocationType: "local", Enabled: true}

	checked, err := f.svc.cleanBackupArchiveSource(ctx, f.runID, own)
	if err != nil {
		t.Fatalf("the run's own fetched copy was refused: %v", err)
	}
	target := filepath.Join(t.TempDir(), "dest", "mcharbor.tar")
	if _, err := f.svc.uploadBackupToLocalWithDestination(ctx, f.runID, "", location, checked, target, int64(len(body))); err != nil {
		t.Fatalf("the plain fetched copy did not upload: %v", err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, body) {
		t.Fatalf("uploaded %q (%v), want %q", got, err, body)
	}

	victim := filepath.Join(t.TempDir(), "victim")
	writeFile(t, victim, []byte("SECRET-ELSEWHERE"))
	if err := os.Remove(checked); err != nil {
		t.Fatal(err)
	}
	plantSymlink(t, victim, checked)
	swapped := filepath.Join(t.TempDir(), "dest", "mcharbor.tar")
	if _, err := f.svc.uploadBackupToLocalWithDestination(ctx, f.runID, "", location, checked, swapped, 16); err == nil {
		t.Fatal("the upload followed a link planted at the checked archive name")
	}
	if got, err := os.ReadFile(swapped); err == nil && bytes.Contains(got, []byte("SECRET-ELSEWHERE")) {
		t.Fatal("the link target was copied to the destination")
	}
}
