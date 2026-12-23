// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
)

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

// TestUploadSaysWhichDiskIsFull: McHarbor's own disk filling up is neither a permission problem nor
// a full storage pool.
func TestUploadSaysWhichDiskIsFull(t *testing.T) {
	full := &os.PathError{Op: "write", Path: "/app/data/kvm-imports/x", Err: syscall.ENOSPC}
	if _, err := copyImportBytes(context.Background(), failingWriter{full}, strings.NewReader("disk")); !errors.Is(err, ErrImportNoSpace) {
		t.Errorf("a full disk = %v, want ErrImportNoSpace", err)
	}
	if _, err := copyImportBytes(context.Background(), failingWriter{os.ErrPermission}, strings.NewReader("disk")); !errors.Is(err, ErrImportStaging) {
		t.Errorf("an unwritable folder = %v, want ErrImportStaging", err)
	}
	detail := hostErrorDetail(errors.New("compute: writing the import source: write /var/lib/mcharbor/compute/imports/i1/a.vhdx: no space left on device"))
	if !strings.Contains(detail, "/var/lib/mcharbor") {
		t.Errorf("a full system disk reads as %q", detail)
	}
}
