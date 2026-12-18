// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
)

// waitJob polls the switcher until its job leaves the running state.
func waitJob(t *testing.T, sw *Switcher) *SwitchJob {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if j := sw.Job(); j != nil && j.Status != SwitchRunning {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the switch job never finished: %+v", sw.Job())
	return nil
}

// TestSwitchRefusedWhenNotPending guards a node whose key check refused its master key: it is not
// waiting for the switch, so neither the synchronous switch nor the job takes a backup or makes a ring.
func TestSwitchRefusedWhenNotPending(t *testing.T) {
	database, _ := migratedDB(t)
	seedUser(t, database)
	enc := newEnc(t, masterA)
	s := &switchEnv{rekeyEnv: &rekeyEnv{t: t, db: database, enc: enc}, check: &countingCheck{err: errors.New("key check refused")}}
	s.ring = NewReloader(NewStore(database), enc, quiet())
	if err := s.ring.Boot(context.Background(), s.check.check); err == nil {
		t.Fatal("Boot should report the refused key check")
	}
	if st := s.ring.State(); st.Loaded || st.Reason != ReasonKeyCheckFailed {
		t.Fatalf("State = %+v, want key_check_failed", st)
	}
	s.backup = &fakeBackup{db: database}
	s.sw = s.switcher(s.backup)
	if _, err := s.sw.SwitchToKeyRing(context.Background(), "user-1", true, ""); !errors.Is(err, ErrNotPendingSwitch) {
		t.Fatalf("SwitchToKeyRing = %v, want ErrNotPendingSwitch", err)
	}
	if _, err := s.sw.StartSwitch(context.Background(), "user-1", SwitchInput{WithBackup: true}); !errors.Is(err, ErrNotPendingSwitch) {
		t.Fatalf("StartSwitch = %v, want ErrNotPendingSwitch", err)
	}
	if s.backup.callCount() != 0 || rowCount(t, database) != 0 || s.sw.Job() != nil {
		t.Fatalf("a refused switch took %d backups, wrote %d ring rows, left job %+v", s.backup.callCount(), rowCount(t, database), s.sw.Job())
	}
}

// TestSwitchJobOutlivesTheRequest guards the detached job: the request's context ends while the
// backup still runs, and the job still finishes with the backup and the ring both in place. The
// operator's passphrase reaches the backup unchanged.
func TestSwitchJobOutlivesTheRequest(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	s.backup.gate = make(chan struct{})
	reqCtx, cancel := context.WithCancel(context.Background())
	job, err := s.sw.StartSwitch(reqCtx, "user-1", SwitchInput{WithBackup: true, Passphrase: "operator chosen passphrase"})
	if err != nil || job == nil || job.Status != SwitchRunning || job.ID == "" {
		t.Fatalf("StartSwitch = %+v, %v", job, err)
	}
	cancel()
	if _, err := s.sw.StartSwitch(context.Background(), "user-1", SwitchInput{}); !errors.Is(err, ErrSwitchRunning) {
		t.Fatalf("a second switch while one runs = %v, want ErrSwitchRunning", err)
	}
	close(s.backup.gate)
	done := waitJob(t, s.sw)
	if done.ID != job.ID || done.Status != SwitchDone || done.BackupID != "export-1" || done.AlreadySwitched || done.BackupNotPreSwitch || done.Code != "" {
		t.Fatalf("finished job %+v", done)
	}
	if s.backup.passphrase != "operator chosen passphrase" || s.backup.ringRows != 0 {
		t.Fatalf("backup got passphrase %q with %d ring rows", s.backup.passphrase, s.backup.ringRows)
	}
	if rowCount(t, s.db) != 2 || !s.ring.State().Loaded {
		t.Fatalf("after the job: rows %d, state %+v", rowCount(t, s.db), s.ring.State())
	}
}

// TestSwitchJobAsksForAPassphrase guards the CEO ruling: with no usable schedule key and no
// passphrase the switch is refused at once with ErrNoBackupKey, before any job or backup.
func TestSwitchJobAsksForAPassphrase(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	s.backup.checkErr = ibc.ErrNoBackupKey
	if _, err := s.sw.StartSwitch(context.Background(), "user-1", SwitchInput{WithBackup: true}); !errors.Is(err, ibc.ErrNoBackupKey) {
		t.Fatalf("StartSwitch = %v, want ErrNoBackupKey", err)
	}
	if s.backup.callCount() != 0 || s.sw.Job() != nil {
		t.Fatalf("backup calls %d, job %+v", s.backup.callCount(), s.sw.Job())
	}
	s.assertV1Only()
}

// TestFailedSwitchIsAudited: a switch whose backup fails leaves no ring and an encryption.switch
// audit row at warning severity naming the failure code, so a failed attempt is on the trail too.
func TestFailedSwitchIsAudited(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	s.backup.err = errors.New("disk full")
	if _, err := s.sw.StartSwitch(context.Background(), "user-1", SwitchInput{WithBackup: true, Passphrase: "operator chosen passphrase"}); err != nil {
		t.Fatal(err)
	}
	if done := waitJob(t, s.sw); done.Status != SwitchFailed {
		t.Fatalf("job %+v; want failed", done)
	}
	s.assertV1Only()
	got := s.switchAudits()
	if len(got) != 1 || !strings.HasPrefix(got[0], "warning|") || !strings.Contains(got[0], "failed") {
		t.Fatalf("audits %v; want one failed switch at warning", got)
	}
	if strings.Contains(got[0], "operator chosen passphrase") || strings.Contains(got[0], "disk full") {
		t.Fatalf("the audit row carries the passphrase or the raw error: %q", got[0])
	}
}

// TestSwitchPreflightDoesNotBlockStatus: the preflight's backup-key check can be slow (it decrypts a
// stored key), and the status page reads Job() every two seconds; it must not wait on that check.
func TestSwitchPreflightDoesNotBlockStatus(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	s.backup.checkGate = make(chan struct{})
	started := make(chan error, 1)
	go func() {
		_, err := s.sw.StartSwitch(context.Background(), "user-1", SwitchInput{WithBackup: true, Passphrase: "operator chosen passphrase"})
		started <- err
	}()
	time.Sleep(50 * time.Millisecond)
	read := make(chan struct{})
	go func() {
		s.sw.Job()
		close(read)
	}()
	select {
	case <-read:
	case <-time.After(2 * time.Second):
		close(s.backup.checkGate)
		t.Fatal("Job() waited on the preflight check")
	}
	close(s.backup.checkGate)
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	waitJob(t, s.sw)
}

// TestSwitchJobReportsARaceLostAfterTheBackup guards the cluster race: another node creates the ring
// while this node's backup runs, so the backup may already hold the new format; the job says so.
func TestSwitchJobReportsARaceLostAfterTheBackup(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	s.backup.during = func() {
		if _, err := createFirstRing(context.Background(), NewStore(s.db), newEnc(t, masterA)); err != nil {
			t.Errorf("the other node's ring: %v", err)
		}
	}
	if _, err := s.sw.StartSwitch(context.Background(), "user-1", SwitchInput{WithBackup: true}); err != nil {
		t.Fatal(err)
	}
	done := waitJob(t, s.sw)
	if done.Status != SwitchDone || !done.AlreadySwitched || !done.BackupNotPreSwitch || done.BackupID != "export-1" {
		t.Fatalf("finished job %+v; want already switched with a backup that is not a pre-switch copy", done)
	}
	if got := s.switchAudits(); len(got) != 0 {
		t.Fatalf("the losing node audited a switch: %v", got)
	}
}
