// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"testing"
	"time"
)

// afterRestart is the same install seen by a process that ran no switch itself.
func (s *switchEnv) afterRestart() *Switcher { return s.switcher(s.backup) }

// TestSwitchJobSurvivesARestart: the outcome of a finished switch is still on the status page of a
// process that did not run it, for a week.
func TestSwitchJobSurvivesARestart(t *testing.T) {
	ctx := context.Background()
	s := pendingInstall(t, newEnc(t, masterA), nil)
	if job, err := s.afterRestart().StoredJob(ctx); err != nil || job != nil {
		t.Fatalf("before any switch: %+v, %v; want none", job, err)
	}
	if _, err := s.sw.StartSwitch(ctx, "user-1", SwitchInput{WithBackup: true}); err != nil {
		t.Fatal(err)
	}
	done := waitJob(t, s.sw)
	if err := s.sw.Stop(ctx); err != nil { // waits until the outcome is stored
		t.Fatal(err)
	}
	job, err := s.afterRestart().StoredJob(ctx)
	if err != nil || job == nil || job.ID != done.ID || job.Status != SwitchDone || job.BackupID != done.BackupID {
		t.Fatalf("after a restart: %+v, %v; want %+v", job, err, done)
	}
	if old, err := s.ring.store.StoredSwitchJob(ctx, time.Now().Add(switchShown+time.Hour)); err != nil || old != nil {
		t.Fatalf("after a week: %+v, %v; want none", old, err)
	}
}

// TestSwitchJobCutOffReadsAsInterrupted: a job without a heartbeat belongs to a node that is gone, while
// one with a heartbeat still runs on another node.
func TestSwitchJobCutOffReadsAsInterrupted(t *testing.T) {
	ctx := context.Background()
	s := pendingInstall(t, newEnc(t, masterA), nil)
	s.backup.copyGate = make(chan struct{})
	if _, err := s.sw.StartSwitch(ctx, "user-1", SwitchInput{WithBackup: true}); err != nil {
		t.Fatal(err)
	}
	var stored *SwitchJob
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		var err error
		if stored, err = s.afterRestart().StoredJob(ctx); err != nil {
			t.Fatal(err)
		}
		if stored != nil && stored.Status == SwitchCopying {
			break
		}
	}
	later, err := s.ring.store.StoredSwitchJob(ctx, time.Now().Add(switchStale+time.Minute))
	touched := s.ring.store.TouchSwitchJob(ctx, stored.ID)
	close(s.backup.copyGate)
	if stored.Status != SwitchCopying {
		t.Fatalf("another node sees %+v; want copying", stored)
	}
	if err != nil || later == nil || later.Status != SwitchInterrupted || later.BackupID != "export-1" {
		t.Fatalf("without a heartbeat: %+v, %v; want interrupted with the backup named", later, err)
	}
	if touched != nil {
		t.Fatal(touched)
	}
	waitJob(t, s.sw)
}
