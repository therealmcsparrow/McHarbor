// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build unix

package container_backups

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"
)

// TestOpenRefusesAFIFOWithoutHanging: a FIFO swapped in at the archive name is refused at once; a blocking
// open would wait for a writer that never comes and hold the request forever.
func TestOpenRefusesAFIFOWithoutHanging(t *testing.T) {
	ctx := context.Background()
	f := newLocalCopyFixture(t, false, "success")
	f.finish(t)
	f.useTempRoot(t)
	release, err := f.svc.ensureLocalArchive(ctx, f.runID, f.archive)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	archive := f.svc.fetchedArchivePath(ctx, f.runID)
	afterArchiveValidated = func() {
		afterArchiveValidated = nil
		mustRename(t, archive, archive+".moved")
		if err := syscall.Mkfifo(archive, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { afterArchiveValidated = nil })

	done := make(chan error, 1)
	// goroutine lifecycle: ends when the open returns; the test fails at the deadline if it never does.
	go func() {
		file, err := f.svc.openValidatedArchive(ctx, f.runID, archive)
		if file != nil {
			closeLogged(file, "fifo archive")
			done <- nil
			return
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a FIFO at the archive name was opened")
		}
	case <-time.After(5 * time.Second):
		if writer, err := os.OpenFile(archive, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			closeLogged(writer, "fifo writer")
		}
		t.Fatal("opening a FIFO at the archive name hung")
	}
}
