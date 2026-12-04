// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadCatalogDirIgnoresStagingIndex(t *testing.T) {
	root := t.TempDir()
	entry := `{"id":"debian-12","kind":"cloud_image","distro":"debian","release":"12","arch":"amd64","displayName":"Debian 12","sourceUrl":"https://example.test/d.qcow2"}`
	files := map[string]string{
		"debian-12.json": entry,
		"index.json":     `{"version":"1","images":[]}`,
		"INDEX.JSON":     `{"version":"1","images":[]}`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Skipf("filesystem cannot hold %s: %v", name, err)
		}
	}

	entries, skipped, err := readCatalogDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 {
		t.Fatalf("index.json must be ignored silently, got skips: %v", skipped)
	}
	if len(entries) != 1 || entries[0].ID != "debian-12" {
		t.Fatalf("real entries must still load, got %+v", entries)
	}
}
