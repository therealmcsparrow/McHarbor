// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build unix

package container_backups

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFetchFolderTrustNeedsAPrivateFolder: a fetch folder another user could have made, one with any mode
// but 0700, is never trusted, so a planted folder in a shared temp root is not read as a run's archive.
func TestFetchFolderTrustNeedsAPrivateFolder(t *testing.T) {
	root := t.TempDir()
	folder := fetchedFolderName("run7")
	if err := os.Mkdir(filepath.Join(root, folder), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, folder), 0o755); err != nil {
		t.Fatal(err)
	}
	rt, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer closeRoot(rt, root)
	if fetchFolderTrusted(rt, folder) {
		t.Fatal("a 0755 fetch folder was trusted")
	}
	if err := os.Chmod(filepath.Join(root, folder), 0o700); err != nil {
		t.Fatal(err)
	}
	if !fetchFolderTrusted(rt, folder) {
		t.Fatal("the folder this process made with 0700 was not trusted")
	}
}
