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
	done := make(chan error, 1)
	// The seam runs on the opener's goroutine, where t.Fatal is not allowed, so it reports through a channel.
	seamErr := make(chan error, 2)
	f.svc.afterArchiveValidated = func() {
		f.svc.afterArchiveValidated = nil
		if err := os.Rename(archive, archive+".moved"); err != nil {
			seamErr <- err
			return
		}
		if err := syscall.Mkfifo(archive, 0o600); err != nil {
			seamErr <- err
		}
	}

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
		select {
		case serr := <-seamErr:
			t.Fatalf("planting the FIFO failed, so the refusal proves nothing: %v", serr)
		default:
		}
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
