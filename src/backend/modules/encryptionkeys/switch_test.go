// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// seedUser makes database look like an install someone has used: one real account.
func seedUser(t *testing.T, database *sql.DB) {
	t.Helper()
	if _, err := database.ExecContext(context.Background(),
		`INSERT INTO users (id, username, password_hash) VALUES ('u1', 'admin', 'x')`); err != nil {
		t.Fatal(err)
	}
}

// fakeBackup stands in for the instance-backup module and records how many ring rows existed when
// it was asked, so a test can prove the backup ran before the ring was written.
type fakeBackup struct {
	db         *sql.DB
	mu         sync.Mutex
	calls      int
	ringRows   int
	note       string
	createdBy  string
	passphrase string
	err        error
	// checkErr is what CheckUpgradeKey answers; ErrNoBackupKey stands for "a passphrase is required".
	checkErr error
	// gate, when set, holds the backup until it is closed, so a test can act while it runs.
	gate chan struct{}
	// during runs inside the backup, after the gate, as another node acting meanwhile.
	during func()
	// checkGate, when set, holds CheckUpgradeKey (the preflight's slow decrypt) until it is closed.
	checkGate chan struct{}
	// copies is what the copy step reports about the storage locations; none means it stayed local.
	copies []ibc.LocationCopy
	// copyGate, when set, holds the copy step until it is closed; copied counts copy steps.
	copyGate chan struct{}
	copied   int
}

func (f *fakeBackup) BackupBeforeUpgrade(ctx context.Context, createdBy, note, passphrase string) (ibc.UpgradeBackup, error) {
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return ibc.UpgradeBackup{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.note, f.createdBy, f.passphrase = note, createdBy, passphrase
	if err := f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM encryption_keys`).Scan(&f.ringRows); err != nil {
		return ibc.UpgradeBackup{}, err
	}
	if f.during != nil {
		f.during()
	}
	if f.err != nil {
		return ibc.UpgradeBackup{}, f.err
	}
	return ibc.UpgradeBackup{ExportID: "export-1"}, nil
}

func (f *fakeBackup) CopyUpgradeBackup(ctx context.Context, b ibc.UpgradeBackup) ibc.UpgradeBackup {
	if f.copyGate != nil {
		select {
		case <-f.copyGate:
		case <-ctx.Done():
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copied++
	b.Copies, b.KeptLocal = f.copies, len(f.copies) == 0
	return b
}

func (f *fakeBackup) CheckUpgradeKey(ctx context.Context, _ string) error {
	if f.checkGate != nil {
		select {
		case <-f.checkGate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checkErr
}

func (f *fakeBackup) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// switchEnv is an existing install booted on this release: data, no ring, state pending_switch.
type switchEnv struct {
	*rekeyEnv
	ring   *Reloader
	check  *countingCheck
	backup *fakeBackup
	sw     *Switcher
}

func pendingInstall(t *testing.T, enc *encryption.Service, prepare func(e *rekeyEnv)) *switchEnv {
	t.Helper()
	database, _ := migratedDB(t)
	seedUser(t, database)
	e := &rekeyEnv{t: t, db: database, enc: enc}
	if prepare != nil {
		prepare(e)
	}
	s := &switchEnv{rekeyEnv: e, check: &countingCheck{}, backup: &fakeBackup{db: database}}
	s.ring = NewReloader(NewStore(database), enc, quiet())
	if err := s.ring.Boot(context.Background(), s.check.check); err != nil {
		t.Fatalf("Boot: %v", err)
	}
	s.sw = s.switcher(s.backup)
	return s
}

func (s *switchEnv) switcher(backup ibc.PreUpgrade) *Switcher {
	app := &router.AppDeps{DB: s.db, AuditLog: audit.NewLogger(s.db, "test-secret"), Logger: quiet()}
	return NewSwitcher(s.ring, NewRekeyer(NewStore(s.db), s.db, s.enc, quiet(), nil, nil), app, backup)
}

func (s *switchEnv) assertV1Only() {
	s.t.Helper()
	if n := rowCount(s.t, s.db); n != 0 || s.enc.ActiveKid() != "" {
		s.t.Fatalf("ring rows %d, active kid %q; want no ring", n, s.enc.ActiveKid())
	}
	if st := s.ring.State(); st.Loaded || st.Reason != ReasonPendingSwitch || !s.ring.PendingSwitch() {
		s.t.Fatalf("State = %+v, want pending_switch", st)
	}
	if _, format := encryption.KidOf(s.seal("still v1")); format != "v1" {
		s.t.Fatalf("a value written while pending is %s, want v1", format)
	}
}

// switchAudits returns the encryption.switch rows as "severity|details".
func (s *switchEnv) switchAudits() []string {
	s.t.Helper()
	return s.column(`SELECT severity || '|' || COALESCE(details, '') FROM audit_logs WHERE action = 'encryption.switch' ORDER BY created_at, id`)
}

// TestExistingInstallWaitsForSwitch guards the upgrade boot of an install that holds data (a real
// account, an environment or a vault secret): no ring is written, the state says pending_switch, the
// key check still ran, and everything keeps working on v1.
func TestExistingInstallWaitsForSwitch(t *testing.T) {
	for name, seed := range map[string]string{
		"user":        `INSERT INTO users (id, username, password_hash) VALUES ('u1', 'admin', 'x')`,
		"environment": `INSERT INTO environments (id, name) VALUES ('env1', 'local')`,
		"secret":      `INSERT INTO secrets (id, name, scope_key, value) VALUES ('s1', 'db', 'global', 'enc:v1:x')`,
	} {
		database, _ := migratedDB(t)
		if _, err := database.ExecContext(context.Background(), seed); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		enc := newEnc(t, masterA)
		c := &countingCheck{}
		rl := NewReloader(NewStore(database), enc, quiet())
		if err := rl.Boot(context.Background(), c.check); err != nil {
			t.Fatalf("%s: Boot = %v", name, err)
		}
		s := &switchEnv{rekeyEnv: &rekeyEnv{t: t, db: database, enc: enc}, ring: rl}
		s.assertV1Only()
		if c.calls != 1 {
			t.Fatalf("%s: key check ran %d times, want 1", name, c.calls)
		}
		// A later boot of the same install still waits.
		again := NewReloader(NewStore(database), newEnc(t, masterA), quiet())
		if err := again.Boot(context.Background(), (&countingCheck{}).check); err != nil || !again.PendingSwitch() || rowCount(t, database) != 0 {
			t.Fatalf("%s: second boot = %v, pending %v, rows %d", name, err, again.PendingSwitch(), rowCount(t, database))
		}
	}
}

// TestFreshInstallCreatesRing guards the first start on an empty database: the migrations' own
// placeholder owner is not data, so the ring is created at once and nothing is pending.
func TestFreshInstallCreatesRing(t *testing.T) {
	database, _ := migratedDB(t)
	enc := newEnc(t, masterA)
	rl := NewReloader(NewStore(database), enc, quiet())
	if err := rl.Boot(context.Background(), (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}
	if rowCount(t, database) != 2 || enc.ActiveKid() == "" || rl.PendingSwitch() || !rl.State().Loaded {
		t.Fatalf("fresh boot: rows %d, kid %q, state %+v", rowCount(t, database), enc.ActiveKid(), rl.State())
	}
}

// TestSwitchWithBackupBacksUpFirst guards "Back up and switch": the backup runs while no ring row
// exists, and only then is the ring created, the key check re-run (digest move) and the switch audited.
func TestSwitchWithBackupBacksUpFirst(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	b, err := s.sw.SwitchToKeyRing(context.Background(), "user-1", true, "")
	if err != nil || b.ExportID != "export-1" {
		t.Fatalf("SwitchToKeyRing = %+v, %v", b, err)
	}
	if s.backup.calls != 1 || s.backup.ringRows != 0 || s.backup.note != BackupNote || s.backup.createdBy != "user-1" {
		t.Fatalf("backup calls %d, ring rows at backup %d, note %q, by %q", s.backup.calls, s.backup.ringRows, s.backup.note, s.backup.createdBy)
	}
	if rowCount(t, s.db) != 2 || s.enc.ActiveKid() == "" || s.ring.PendingSwitch() || !s.ring.State().Loaded {
		t.Fatalf("after the switch: rows %d, state %+v", rowCount(t, s.db), s.ring.State())
	}
	if _, format := encryption.KidOf(s.seal("new")); format != "v2" {
		t.Fatalf("a value written after the switch is %s, want v2", format)
	}
	if s.check.calls != 2 {
		t.Fatalf("key check ran %d times, want boot + switch", s.check.calls)
	}
	got := s.switchAudits()
	if len(got) != 1 || !strings.HasPrefix(got[0], "info|") || !strings.Contains(got[0], "export-1") || !strings.Contains(got[0], "with_backup=true") {
		t.Fatalf("switch audit rows %v", got)
	}
}

// TestSwitchBackupFailureChangesNothing guards a failed or impossible backup: the error reaches the
// caller unchanged in kind, no ring row is written, nothing is audited as switched, still v1.
func TestSwitchBackupFailureChangesNothing(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	s.backup.err = fmt.Errorf("reading the schedule key: %w", ibc.ErrNoBackupKey)
	if _, err := s.sw.SwitchToKeyRing(context.Background(), "user-1", true, ""); !errors.Is(err, ibc.ErrNoBackupKey) {
		t.Fatalf("SwitchToKeyRing = %v, want ErrNoBackupKey", err)
	}
	s.assertV1Only()

	s.backup.err = fmt.Errorf("%w: disk full", ibc.ErrBackupFailed)
	if _, err := s.sw.SwitchToKeyRing(context.Background(), "user-1", true, ""); !errors.Is(err, ibc.ErrBackupFailed) {
		t.Fatalf("SwitchToKeyRing = %v, want ErrBackupFailed", err)
	}
	s.assertV1Only()

	if _, err := s.switcher(nil).SwitchToKeyRing(context.Background(), "user-1", true, ""); !errors.Is(err, ErrBackupUnavailable) {
		t.Fatalf("with no backup provider = %v, want ErrBackupUnavailable", err)
	}
	s.assertV1Only()
	if got := s.switchAudits(); len(got) != 0 || s.check.calls != 1 {
		t.Fatalf("a refused switch audited %v / ran the check %d times", got, s.check.calls)
	}
}

// TestSwitchWithoutBackup guards "Switch without a backup": no backup is asked for, the ring is
// created, the switch is audited at warning, and a second switch is refused as already done.
func TestSwitchWithoutBackup(t *testing.T) {
	s := pendingInstall(t, newEnc(t, masterA), nil)
	b, err := s.sw.SwitchToKeyRing(context.Background(), "user-1", false, "")
	if err != nil || b.ExportID != "" || s.backup.calls != 0 {
		t.Fatalf("SwitchToKeyRing = %+v, %v; backup calls %d", b, err, s.backup.calls)
	}
	if rowCount(t, s.db) != 2 || activeCount(t, s.db, encryption.KindData) != 1 || !s.ring.State().Loaded {
		t.Fatalf("rows %d, state %+v", rowCount(t, s.db), s.ring.State())
	}
	got := s.switchAudits()
	if len(got) != 1 || !strings.HasPrefix(got[0], "warning|") || !strings.Contains(got[0], "with_backup=false") {
		t.Fatalf("switch audit rows %v", got)
	}
	if _, err := s.sw.SwitchToKeyRing(context.Background(), "user-1", true, ""); !errors.Is(err, ErrAlreadySwitched) || s.backup.calls != 0 {
		t.Fatalf("second switch = %v (backup calls %d), want ErrAlreadySwitched before any backup", err, s.backup.calls)
	}
	if run, err := NewStore(s.db).RunningRun(context.Background()); err != nil || run != nil {
		t.Fatalf("no master change, yet a run started: %+v %v", run, err)
	}
}

// TestConcurrentSwitchOneRing guards two nodes switching at once on one database: one ring, one
// success, the other ErrAlreadySwitched, and both nodes end on the same keys.
func TestConcurrentSwitchOneRing(t *testing.T) {
	for round := range 5 {
		_, path := migratedDB(t)
		seedUser(t, openDB(t, path))
		nodes := make([]*switchEnv, 2)
		for i := range nodes {
			database := openDB(t, path)
			enc := newEnc(t, masterA)
			s := &switchEnv{rekeyEnv: &rekeyEnv{t: t, db: database, enc: enc}, check: &countingCheck{}}
			s.ring = NewReloader(NewStore(database), enc, quiet())
			if err := s.ring.Boot(context.Background(), s.check.check); err != nil || !s.ring.PendingSwitch() {
				t.Fatalf("round %d node %d: Boot = %v, pending %v", round, i, err, s.ring.PendingSwitch())
			}
			s.sw = s.switcher(nil)
			nodes[i] = s
		}
		errs := make([]error, 2)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range nodes {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, errs[i] = nodes[i].sw.SwitchToKeyRing(context.Background(), "user-1", false, "")
			}()
		}
		close(start)
		wg.Wait()
		ok := 0
		for i, err := range errs {
			switch {
			case err == nil:
				ok++
			case !errors.Is(err, ErrAlreadySwitched):
				t.Fatalf("round %d node %d: %v", round, i, err)
			}
		}
		db0 := nodes[0].db
		if ok != 1 || rowCount(t, db0) != 2 || activeCount(t, db0, encryption.KindData) != 1 {
			t.Fatalf("round %d: %d successes, %d rows", round, ok, rowCount(t, db0))
		}
		if k := nodes[0].enc.ActiveKid(); k == "" || k != nodes[1].enc.ActiveKid() {
			t.Fatalf("round %d: nodes disagree on the active kid", round)
		}
		if got := nodes[0].switchAudits(); len(got) != 1 {
			t.Fatalf("round %d: %d switch audit rows, want 1", round, len(got))
		}
	}
}

// TestSwitchRunsMasterChangeHandling guards a switch on an install whose master was changed while it
// waited (ENCRYPTION_KEY_PREVIOUS set): the switch audits the master change and starts the sweep that
// moves the old master's v1 values onto the new ring.
func TestSwitchRunsMasterChangeHandling(t *testing.T) {
	var v1 string
	s := pendingInstall(t, changedMaster(t), func(e *rekeyEnv) {
		e.exec(itemsTable)
		var err error
		if v1, err = newEnc(t, masterA).EncryptMaster("before-switch"); err != nil {
			t.Fatal(err)
		}
		e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, "row-old", v1)
	})
	if !s.ring.PendingSwitch() {
		t.Fatal("the install should wait for the switch")
	}
	if _, err := s.sw.SwitchToKeyRing(context.Background(), "user-1", false, ""); err != nil {
		t.Fatal(err)
	}
	got := auditedActions(t, s.rekeyEnv)
	if !slices.Equal(got, []string{ActionSwitch + "/warning", ActionMasterChange + "/warning"}) {
		t.Fatalf("audited %v, want the switch then the master change", got)
	}
	run, err := NewStore(s.db).RunningRun(context.Background())
	if err != nil || run == nil || run.Reason != ReasonMasterChange {
		t.Fatalf("no master-change run was started: %+v %v", run, err)
	}
	w := NewRekeyer(NewStore(s.db), s.db, s.enc, quiet(), nil, nil)
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	moved := s.cell("plugin_demo_items", "token", "row-old")
	if _, format := encryption.KidOf(moved); format != "v2" {
		t.Fatalf("the old-master v1 value was left as %s", format)
	}
	if opened, err := s.enc.Decrypt(moved); err != nil || opened != "before-switch" {
		t.Fatalf("moved value opens to %q, %v", opened, err)
	}
}
