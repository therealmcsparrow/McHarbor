// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"context"
	"errors"
	"testing"

	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	core "github.com/therealmcsparrow/mcharbor/core/instancebackup"
)

// TestBackupBeforeUpgradeNeedsAScheduleKey guards the key-ring switch's backup: with no schedule key
// and no passphrase it refuses with ErrNoBackupKey and writes no export row; with one it returns a
// completed export carrying the note, outside every schedule so retention never deletes it.
func TestBackupBeforeUpgradeNeedsAScheduleKey(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if res, err := svc.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", ""); !errors.Is(err, ibc.ErrNoBackupKey) || res.ExportID != "" {
		t.Fatalf("with no schedule = %+v, %v; want ErrNoBackupKey", res, err)
	}
	if err := svc.CheckUpgradeKey(ctx, ""); !errors.Is(err, ibc.ErrNoBackupKey) {
		t.Fatalf("CheckUpgradeKey with no schedule = %v; want ErrNoBackupKey", err)
	}
	if _, total, err := svc.List(ctx, 1, 25); err != nil || total != 0 {
		t.Fatalf("a refused backup left %d export rows (%v)", total, err)
	}

	if _, err := svc.CreateSchedule(ctx, "admin", ScheduleInput{
		Name: "nightly", Cron: "0 3 * * *", Enabled: true, Passphrase: "long enough passphrase", RetentionCount: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.CheckUpgradeKey(ctx, ""); err != nil {
		t.Fatalf("CheckUpgradeKey with a schedule key = %v", err)
	}
	p := NewPreUpgrade(svc, &fakeUploader{})
	res, err := p.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", "")
	if err != nil {
		t.Fatalf("BackupBeforeUpgrade: %v", err)
	}
	if res = p.CopyUpgradeBackup(ctx, res); !res.KeptLocal || len(res.Copies) != 0 {
		t.Fatalf("a schedule with no storage location: %+v; want kept local", res)
	}
	e, err := svc.Get(ctx, res.ExportID)
	if err != nil {
		t.Fatal(err)
	}
	if e.Status != StatusCompleted || e.Note != "pre-key-ring upgrade" || e.ScheduleID != nil || e.FileName == "" || e.CreatedBy != "user-1" {
		t.Fatalf("export row: %+v", e)
	}
}

// assertOpensWith rehearses export id with passphrase and fails unless the restore rehearsal passes,
// which proves the export is sealed with exactly that key.
func assertOpensWith(t *testing.T, svc *Service, id, passphrase string) {
	t.Helper()
	if _, err := svc.StartVerify(context.Background(), id, core.Secret{Passphrase: passphrase}); err != nil {
		t.Fatal(err)
	}
	if e := waitVerified(t, svc, id); e.VerifyStatus != VerifyPassed {
		t.Fatalf("export %s does not open with %q: %+v", id, passphrase, e)
	}
}

// TestBackupBeforeUpgradeWithOperatorPassphrase guards the CEO ruling: with no usable schedule key
// the operator supplies a passphrase, the backup is sealed with it (it opens with it), and a
// passphrase shorter than an export accepts is refused before anything is written.
func TestBackupBeforeUpgradeWithOperatorPassphrase(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if err := svc.CheckUpgradeKey(ctx, "short"); !errors.Is(err, ibc.ErrPassphraseInvalid) {
		t.Fatalf("CheckUpgradeKey(short) = %v; want ErrPassphraseInvalid", err)
	}
	if res, err := svc.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", "short"); !errors.Is(err, ibc.ErrPassphraseInvalid) || res.ExportID != "" {
		t.Fatalf("short passphrase = %+v, %v; want ErrPassphraseInvalid", res, err)
	}
	if _, total, err := svc.List(ctx, 1, 25); err != nil || total != 0 {
		t.Fatalf("a refused backup left %d export rows (%v)", total, err)
	}
	const passphrase = "operator chosen passphrase"
	if err := svc.CheckUpgradeKey(ctx, passphrase); err != nil {
		t.Fatalf("CheckUpgradeKey(passphrase) = %v", err)
	}
	res, err := svc.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", passphrase)
	if err != nil {
		t.Fatalf("BackupBeforeUpgrade with a passphrase: %v", err)
	}
	assertOpensWith(t, svc, res.ExportID, passphrase)
}

// TestBackupBeforeUpgradeTriesEverySchedule guards the fallback: the first schedule's stored key no
// longer decrypts (set under another master key), so the second schedule's key seals the backup.
func TestBackupBeforeUpgradeTriesEverySchedule(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	broken, err := svc.CreateSchedule(ctx, "admin", ScheduleInput{
		Name: "broken", Cron: "0 3 * * *", Enabled: true, Passphrase: "first schedule passphrase", RetentionCount: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateSchedule(ctx, "admin", ScheduleInput{
		Name: "working", Cron: "0 4 * * *", Enabled: false, Passphrase: "second schedule passphrase", RetentionCount: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.db.ExecContext(ctx, `UPDATE instance_backup_schedules SET key_secret_enc = ? WHERE id = ?`,
		"enc:v1:bm90IGEgdmFsaWQgY2lwaGVydGV4dCBhdCBhbGw=", broken.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.CheckUpgradeKey(ctx, ""); err != nil {
		t.Fatalf("CheckUpgradeKey with one usable schedule = %v", err)
	}
	res, err := svc.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", "")
	if err != nil {
		t.Fatalf("BackupBeforeUpgrade: %v", err)
	}
	assertOpensWith(t, svc, res.ExportID, "second schedule passphrase")
}
