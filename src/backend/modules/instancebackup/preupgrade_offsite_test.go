// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"context"
	"errors"
	"testing"

	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
)

func copiesByLocation(copies []ibc.LocationCopy) map[string]ibc.LocationCopy {
	out := map[string]ibc.LocationCopy{}
	for _, c := range copies {
		out[c.LocationID] = c
	}
	return out
}

// backUpAndCopy runs the two steps the switch runs: the local backup, then (after the ring exists) the copy.
func backUpAndCopy(t *testing.T, p ibc.PreUpgrade, passphrase string) ibc.UpgradeBackup {
	t.Helper()
	b, err := p.BackupBeforeUpgrade(context.Background(), "user-1", "pre-key-ring upgrade", passphrase)
	if err != nil {
		t.Fatalf("BackupBeforeUpgrade: %v", err)
	}
	return p.CopyUpgradeBackup(context.Background(), b)
}

// TestPreSwitchBackupCopiedToTheScheduleLocations: sealed with a schedule's key, the backup goes to
// every storage location of that schedule through the scheduled run's upload path, keeps no schedule
// id (so no retention deletes it, here or remotely), and reports one result per location. The local
// step uploads nothing: the copy is its own step.
func TestPreSwitchBackupCopiedToTheScheduleLocations(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	seedLocation(t, svc, "loc-nas", "Office NAS")
	seedLocation(t, svc, "loc-s3", "Offsite object store")
	sc, err := svc.CreateSchedule(ctx, "admin", ScheduleInput{
		Name: "nightly", Cron: "0 3 * * *", Enabled: true, Passphrase: "long enough passphrase",
		LocationIDs: []string{"loc-nas", "loc-s3"}, RetentionCount: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	up := &fakeUploader{}
	p := NewPreUpgrade(svc, up)
	local, err := p.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(up.sent()) != 0 || local.ScheduleID != sc.ID {
		t.Fatalf("the local step uploaded %v or chose %q; want nothing sent and the schedule named", up.sent(), local.ScheduleID)
	}
	res := p.CopyUpgradeBackup(ctx, local)
	e, err := svc.Get(ctx, res.ExportID)
	if err != nil {
		t.Fatal(err)
	}
	if res.ScheduleID != sc.ID || res.KeptLocal || e.ScheduleID != nil {
		t.Fatalf("result %+v, export schedule %v; want the schedule's locations and no schedule on the export", res, e.ScheduleID)
	}
	sent := up.sent()
	if len(sent) != 2 || sent[0] != "loc-nas/mcharbor-instance/"+e.FileName || sent[1] != "loc-s3/mcharbor-instance/"+e.FileName {
		t.Fatalf("uploaded %v; want both locations", sent)
	}
	got := copiesByLocation(res.Copies)
	if len(got) != 2 || !got["loc-nas"].OK || !got["loc-s3"].OK || got["loc-nas"].Name != "Office NAS" {
		t.Fatalf("copies %+v", res.Copies)
	}
	// A schedule run's retention (count 1) never deletes the pre-switch copy.
	svc.RunSchedule(ctx, *sc, up)
	if removed := up.removed(); len(removed) != 0 {
		t.Fatalf("retention removed %v", removed)
	}
	if _, err := svc.Get(ctx, res.ExportID); err != nil {
		t.Fatalf("retention deleted the pre-switch backup: %v", err)
	}
}

// TestPreSwitchBackupCopyFailureIsReportedNotFatal: one location refusing the upload is reported with
// its reason and the other location still gets its copy; every location refusing is reported too.
func TestPreSwitchBackupCopyFailureIsReportedNotFatal(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	seedLocation(t, svc, "loc-broken", "Unreachable NAS")
	seedLocation(t, svc, "loc-good", "Offsite object store")
	if _, err := svc.CreateSchedule(ctx, "admin", ScheduleInput{
		Name: "nightly", Cron: "0 3 * * *", Enabled: true, Passphrase: "long enough passphrase",
		LocationIDs: []string{"loc-broken", "loc-good"}, RetentionCount: 1,
	}); err != nil {
		t.Fatal(err)
	}
	res := backUpAndCopy(t, NewPreUpgrade(svc, &fakeUploader{failFor: "loc-broken"}), "")
	got := copiesByLocation(res.Copies)
	if got["loc-broken"].OK || got["loc-broken"].Error == "" || !got["loc-good"].OK {
		t.Fatalf("copies %+v; want the broken one failed with a reason and the good one copied", res.Copies)
	}

	all := backUpAndCopy(t, NewPreUpgrade(svc, &fakeUploader{failWith: errors.New("no route to host")}), "")
	if all.ExportID == "" {
		t.Fatalf("every copy failing lost the backup: %+v", all)
	}
	for _, c := range all.Copies {
		if c.OK || c.Error == "" {
			t.Fatalf("copies %+v; want every one failed with a reason", all.Copies)
		}
	}
}

// TestPreSwitchBackupWithPassphrase: sealed with the operator's passphrase, the backup goes to the first
// enabled schedule's locations; with no enabled schedule it stays local and says so.
func TestPreSwitchBackupWithPassphrase(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	const passphrase = "operator chosen passphrase"
	up := &fakeUploader{}
	local := backUpAndCopy(t, NewPreUpgrade(svc, up), passphrase)
	if !local.KeptLocal || local.ScheduleID != "" || len(local.Copies) != 0 || len(up.sent()) != 0 {
		t.Fatalf("with no schedule: %+v sent %v; want kept local", local, up.sent())
	}

	seedLocation(t, svc, "loc-off", "Disabled schedule target")
	seedLocation(t, svc, "loc-on", "Enabled schedule target")
	if _, err := svc.CreateSchedule(ctx, "admin", ScheduleInput{
		Name: "disabled", Cron: "0 2 * * *", Enabled: false, Passphrase: "another long passphrase",
		LocationIDs: []string{"loc-off"}, RetentionCount: 1,
	}); err != nil {
		t.Fatal(err)
	}
	backUpAndCopy(t, NewPreUpgrade(svc, up), passphrase)
	if len(up.sent()) != 0 {
		t.Fatalf("a passphrase backup went to a disabled schedule's location: %v", up.sent())
	}
	enabled, err := svc.CreateSchedule(ctx, "admin", ScheduleInput{
		Name: "nightly", Cron: "0 3 * * *", Enabled: true, Passphrase: "long enough passphrase",
		LocationIDs: []string{"loc-on"}, RetentionCount: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	res := backUpAndCopy(t, NewPreUpgrade(svc, up), passphrase)
	if res.ScheduleID != enabled.ID || res.KeptLocal || len(res.Copies) != 1 || !res.Copies[0].OK || res.Copies[0].LocationID != "loc-on" {
		t.Fatalf("with an enabled schedule: %+v", res)
	}
	assertOpensWith(t, svc, res.ExportID, passphrase)
}
