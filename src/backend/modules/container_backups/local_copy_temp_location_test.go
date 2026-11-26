// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// regularFilesUnder lists every regular file below root, so a test can see what a code path left behind.
func regularFilesUnder(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.Type().IsRegular() {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestFetchedBackArchiveStagesInTheBackupTempLocation reproduces the report that a backup still leaves a
// copy under the McHarbor data path although a backup temp location is configured: a dropped run that
// is fetched back for a restore or download is written to <data>/backups/containers instead of the temp root.
func TestFetchedBackArchiveStagesInTheBackupTempLocation(t *testing.T) {
	f := newLocalCopyFixture(t, false, "success")
	f.finish(t)
	tempRoot := t.TempDir()
	configureTempRoot(f.database, f.svc.dataDir, func(k string) string {
		if k == tempDirEnv {
			return tempRoot
		}
		return ""
	})
	t.Cleanup(func() { configureTempRoot(f.database, f.svc.dataDir, os.Getenv) })

	release, err := f.svc.ensureLocalArchive(context.Background(), f.runID, f.archive)
	defer release()
	if err != nil {
		t.Fatal(err)
	}
	if left := regularFilesUnder(t, f.svc.backupDir()); len(left) != 0 {
		t.Fatalf("the fetched archive was written under the server data path %s, not the backup temp location %s: %v", f.svc.backupDir(), tempRoot, left)
	}
	if got := regularFilesUnder(t, tempRoot); len(got) == 0 {
		t.Fatalf("nothing was staged in the backup temp location %s", tempRoot)
	}
}
