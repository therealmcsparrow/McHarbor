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
	if id, err := svc.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", ""); !errors.Is(err, ibc.ErrNoBackupKey) || id != "" {
		t.Fatalf("with no schedule = %q, %v; want ErrNoBackupKey", id, err)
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
	id, err := svc.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", "")
	if err != nil {
		t.Fatalf("BackupBeforeUpgrade: %v", err)
	}
	e, err := svc.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if e.Status != StatusCompleted || e.Note != "pre-key-ring upgrade" || e.ScheduleID != nil || e.FileName == "" || e.CreatedBy != "user-1" {
		t.Fatalf("export row: %+v", e)
	}
	var _ ibc.PreUpgrade = svc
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
	if id, err := svc.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", "short"); !errors.Is(err, ibc.ErrPassphraseInvalid) || id != "" {
		t.Fatalf("short passphrase = %q, %v; want ErrPassphraseInvalid", id, err)
	}
	if _, total, err := svc.List(ctx, 1, 25); err != nil || total != 0 {
		t.Fatalf("a refused backup left %d export rows (%v)", total, err)
	}
	const passphrase = "operator chosen passphrase"
	if err := svc.CheckUpgradeKey(ctx, passphrase); err != nil {
		t.Fatalf("CheckUpgradeKey(passphrase) = %v", err)
	}
	id, err := svc.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", passphrase)
	if err != nil {
		t.Fatalf("BackupBeforeUpgrade with a passphrase: %v", err)
	}
	assertOpensWith(t, svc, id, passphrase)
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
	id, err := svc.BackupBeforeUpgrade(ctx, "user-1", "pre-key-ring upgrade", "")
	if err != nil {
		t.Fatalf("BackupBeforeUpgrade: %v", err)
	}
	assertOpensWith(t, svc, id, "second schedule passphrase")
}
