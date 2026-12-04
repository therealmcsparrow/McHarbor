// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestCopyArchiveViaTempReplacesAStalePartialWithoutFollowingIt: a hard link planted at the temporary name must
// be replaced, never truncated and written through, so the archive lands in dst and the victim is untouched.
func TestCopyArchiveViaTempReplacesAStalePartialWithoutFollowingIt(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.tar")
	dst := filepath.Join(dir, "out", "dst.tar")
	victim := filepath.Join(dir, "victim")
	writeFile(t, src, []byte("archive"))
	writeFile(t, victim, []byte("secret"))
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(victim, dst+".move"); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}

	if err := copyArchiveViaTemp(context.Background(), src, dst); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(dst); err != nil || string(got) != "archive" {
		t.Fatalf("dst = %q, %v", got, err)
	}
	if got, err := os.ReadFile(victim); err != nil || string(got) != "secret" {
		t.Fatalf("the planted link was written through or truncated: victim = %q, %v", got, err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("src must be removed after the copy: %v", err)
	}
}
