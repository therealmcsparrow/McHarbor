// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// sealMaster is the master key of the seal enableRow turns on.
var sealMaster = bytes.Repeat([]byte{7}, 32)

func enableRow(t *testing.T, database *sql.DB) {
	t.Helper()
	check, err := MasterCheck(sealMaster, "seal1")
	if err != nil {
		t.Fatal(err)
	}
	s := NewStore(database)
	cfg := DefaultConfig()
	cfg.State, cfg.Mode, cfg.SealID, cfg.MasterCheck = ConfigEnabled, ModePassphrase, "seal1", check
	if err := s.Tx(context.Background(), func(tx *sql.Tx) error { return s.SaveConfigTx(context.Background(), tx, &cfg) }); err != nil {
		t.Fatal(err)
	}
}

// TestBootFreshInstallGeneratesKeyAfterTheDatabase guards the boot reorder: with the seal off and no
// master configured, Boot (which runs after db.Migrate) generates the key file and installs it.
func TestBootFreshInstallGeneratesKeyAfterTheDatabase(t *testing.T) {
	dir := t.TempDir()
	enc := encryption.NewSealed()
	c, err := Boot(context.Background(), BootDeps{DB: migratedDB(t), Enc: enc, DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if c.State() != StateDisabled || c.Sealed() || enc.Sealed() {
		t.Fatalf("fresh boot: state %s, enc sealed %v; want disabled and unsealed", c.State(), enc.Sealed())
	}
	if !encryption.KeyFileExists(dir) {
		t.Fatal("a fresh install must generate DATA_DIR/.encryption_key")
	}
}

// TestBootWithMasterLeavesItAlone guards existing installs: a configured master is kept and no key
// file is written.
func TestBootWithMasterLeavesItAlone(t *testing.T) {
	dir := t.TempDir()
	enc := encryption.NewSealed()
	if err := enc.InstallMaster(mustKey(t)); err != nil {
		t.Fatal(err)
	}
	before := enc.KeyMaterial()
	if _, err := Boot(context.Background(), BootDeps{DB: migratedDB(t), Enc: enc, DataDir: dir}); err != nil {
		t.Fatal(err)
	}
	if encryption.KeyFileExists(dir) || string(enc.KeyMaterial()) != string(before) {
		t.Fatal("a configured master must be kept and no key file generated")
	}
}

// TestBootSealedIgnoresConfiguredMaster guards the sealed start: with the seal on the node stays sealed,
// drops a configured master (it opens nothing current) and never generates a key file.
func TestBootSealedIgnoresConfiguredMaster(t *testing.T) {
	dir, database := t.TempDir(), migratedDB(t)
	enableRow(t, database)
	enc := encryption.NewSealed()
	if err := enc.InstallMaster(mustKey(t)); err != nil {
		t.Fatal(err)
	}
	c, err := Boot(context.Background(), BootDeps{DB: database, Enc: enc, DataDir: dir, NodeID: "node1",
		MasterSource: encryption.MasterSourceEnv})
	if err != nil {
		t.Fatal(err)
	}
	if !c.Sealed() || !enc.Sealed() || !c.IgnoredMaterial() {
		t.Fatalf("sealed boot: state %s, enc sealed %v, ignored %v", c.State(), enc.Sealed(), c.IgnoredMaterial())
	}
	if encryption.KeyFileExists(dir) {
		t.Fatal("a sealed boot must not generate a key file")
	}
	var state string
	if err := database.QueryRow(`SELECT state FROM seal_node_state WHERE id = 'node1'`).Scan(&state); err != nil || state != string(StateSealed) {
		t.Fatalf("node row = %q, %v; want sealed", state, err)
	}

	again, err := Boot(context.Background(), BootDeps{DB: database, Enc: encryption.NewSealed(), DataDir: dir})
	if err != nil || !again.Sealed() || again.IgnoredMaterial() {
		t.Fatalf("sealed boot without material: %v, sealed %v, ignored %v", err, again.Sealed(), again.IgnoredMaterial())
	}
}

// TestBootDisabledMovesALeftoverBootKeyBack guards a crash between enable's data-dir step and its
// commit: the seal is off, so database.json goes back under the master and the boot key goes.
func TestBootDisabledMovesALeftoverBootKeyBack(t *testing.T) {
	dir := t.TempDir()
	enc := encryption.NewSealed()
	if err := enc.InstallMaster(mustKey(t)); err != nil {
		t.Fatal(err)
	}
	if err := dbconfig.Save(dir, enc, dbconfig.Stored{Driver: "postgres", DSN: "postgres://u:p@h/db"}); err != nil {
		t.Fatal(err)
	}
	if err := dbconfig.ConvertToBoot(dir, enc); err != nil {
		t.Fatal(err)
	}
	if _, err := Boot(context.Background(), BootDeps{DB: migratedDB(t), Enc: enc, DataDir: dir}); err != nil {
		t.Fatal(err)
	}
	if dbconfig.BootKeyExists(dir) {
		t.Fatal("the leftover boot key must be removed")
	}
	if got, err := dbconfig.Load(dir, enc); err != nil || got.DSN != "postgres://u:p@h/db" {
		t.Fatalf("database.json after the move = %v", err)
	}
}

func sealedController(t *testing.T, post func(context.Context) error) (*Controller, *encryption.Service) {
	t.Helper()
	database := migratedDB(t)
	enableRow(t, database)
	enc := encryption.NewSealed()
	c, err := Boot(context.Background(), BootDeps{DB: database, Enc: enc, DataDir: t.TempDir(), NodeID: "n1", PostUnseal: post})
	if err != nil {
		t.Fatal(err)
	}
	return c, enc
}

// TestInstallRunsPostUnsealThenHooksInOrder guards the post-unseal sequence: the platform step runs
// with the master installed, then every OnUnseal hook, in registration order, and Wait returns.
func TestInstallRunsPostUnsealThenHooksInOrder(t *testing.T) {
	var mu sync.Mutex
	var order []string
	var c *Controller
	var enc *encryption.Service
	c, enc = sealedController(t, func(context.Context) error {
		mu.Lock()
		defer mu.Unlock()
		if enc.Sealed() {
			order = append(order, "post-without-master")
		}
		order = append(order, "post")
		return nil
	})
	for _, name := range []string{"a", "b", "c"} {
		c.OnUnseal(name, func(context.Context) {
			mu.Lock()
			defer mu.Unlock()
			order = append(order, name)
		})
	}
	waited := make(chan error, 1)
	go func() { waited <- c.Wait(context.Background()) }()
	if err := c.Install(context.Background(), sealMaster, "passphrase"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-waited:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Wait did not return after the unseal")
	}
	c.WaitHooks()
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(order, ",") != "post,a,b,c" {
		t.Fatalf("order = %v, want post,a,b,c", order)
	}
	if c.State() != StateUnsealed {
		t.Fatalf("state = %s", c.State())
	}
}

// TestInstallSealsAgainWhenTheRingRefuses guards the rollback: a master that does not open the ring
// leaves the node sealed, with no master installed and no hook run.
func TestInstallSealsAgainWhenTheRingRefuses(t *testing.T) {
	c, enc := sealedController(t, func(context.Context) error { return errors.New("ring does not open") })
	ran := false
	c.OnUnseal("x", func(context.Context) { ran = true })
	err := c.Install(context.Background(), sealMaster, "passphrase")
	c.WaitHooks()
	if !errors.Is(err, ErrRingRefused) {
		t.Fatalf("Install = %v, want ErrRingRefused", err)
	}
	if !c.Sealed() || !enc.Sealed() || ran {
		t.Fatalf("after a refused ring: sealed %v, enc sealed %v, hook ran %v", c.Sealed(), enc.Sealed(), ran)
	}
}

// TestInstallRefusesAnotherSealsMaster guards an unseal that races a rekey on another node: a master that
// is not the current seal's is never installed.
func TestInstallRefusesAnotherSealsMaster(t *testing.T) {
	c, enc := sealedController(t, nil)
	if err := c.Install(context.Background(), mustKey(t), "passphrase"); !errors.Is(err, ErrEnvelopeOpen) || !enc.Sealed() || !c.Sealed() {
		t.Fatalf("Install of another master = %v, sealed %v", err, c.Sealed())
	}
}

func TestWaitHonoursContextAndSealRunsHooks(t *testing.T) {
	c, enc := sealedController(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := c.Wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Wait while sealed = %v, want the context's error", err)
	}
	if err := c.Install(context.Background(), sealMaster, "passphrase"); err != nil {
		t.Fatal(err)
	}
	sealed := false
	c.OnSeal("x", func() { sealed = true })
	c.Seal(context.Background(), "manual")
	if !sealed || !enc.Sealed() || !c.Sealed() {
		t.Fatal("Seal must drop the master and run the OnSeal hooks")
	}
}

func TestRunNowOrOnUnseal(t *testing.T) {
	ran := 0
	RunNowOrOnUnseal(context.Background(), nil, "x", func(context.Context) { ran++ })
	var nilCtl *Controller
	RunNowOrOnUnseal(context.Background(), nilCtl, "x", func(context.Context) { ran++ })
	if ran != 2 {
		t.Fatalf("without a sealed gate the sweep must run now; ran %d", ran)
	}
	c, _ := sealedController(t, nil)
	RunNowOrOnUnseal(context.Background(), c, "x", func(context.Context) { ran++ })
	if ran != 2 {
		t.Fatal("a sealed gate must defer the sweep")
	}
	if err := c.Install(context.Background(), sealMaster, "passphrase"); err != nil {
		t.Fatal(err)
	}
	c.WaitHooks()
	if ran != 3 {
		t.Fatalf("the deferred sweep must run after the unseal; ran %d", ran)
	}
}

// TestLockoutDelay guards the escalation: nothing up to nine failures, 2^(n-10) minutes from the
// tenth, an hour at most, and never permanent.
func TestLockoutDelay(t *testing.T) {
	cases := map[int]time.Duration{0: 0, 9: 0, 10: time.Minute, 11: 2 * time.Minute, 15: 32 * time.Minute, 16: time.Hour, 1000: time.Hour}
	for n, want := range cases {
		if got := LockoutDelay(n); got != want {
			t.Errorf("LockoutDelay(%d) = %s, want %s", n, got, want)
		}
	}
}

func TestRecordAndResetFailures(t *testing.T) {
	database := migratedDB(t)
	enableRow(t, database)
	s := NewStore(database)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	var cfg Config
	var err error
	for range 10 {
		if cfg, err = s.RecordFailure(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if cfg.FailedAttempts != 10 || !cfg.LockedUntil.Equal(now.Add(time.Minute)) {
		t.Fatalf("after ten failures: %d, locked until %s", cfg.FailedAttempts, cfg.LockedUntil)
	}
	stored, err := s.Config(context.Background())
	if err != nil || !stored.LockedUntil.Equal(now.Add(time.Minute)) || !stored.Enabled() {
		t.Fatalf("stored lockout = %s, %v", stored.LockedUntil, err)
	}
	if err := s.ResetFailures(context.Background()); err != nil {
		t.Fatal(err)
	}
	if stored, err = s.Config(context.Background()); err != nil || stored.FailedAttempts != 0 || !stored.LockedUntil.IsZero() {
		t.Fatal("ResetFailures must clear the counter and the lockout")
	}
}

// TestRefuseAnswersSealedWithRetryAfter guards the consumer refusal shape.
func TestRefuseAnswersSealedWithRetryAfter(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if !Refuse(w, r, encryption.ErrVaultSealed) {
		t.Fatal("Refuse must answer the sealed vault")
	}
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "30" || !strings.Contains(w.Body.String(), string(ErrVaultSealed)) {
		t.Fatalf("Refuse wrote %d %q %s", w.Code, w.Header().Get("Retry-After"), w.Body.String())
	}
	if Refuse(httptest.NewRecorder(), r, errors.New("other")) {
		t.Fatal("Refuse must leave other errors to the caller")
	}
}

// rowWithMaster writes an enabled (or disabling) config whose master check matches master.
func rowWithMaster(t *testing.T, database *sql.DB, state ConfigState, master []byte) {
	t.Helper()
	s := NewStore(database)
	check, err := MasterCheck(master, "seal1")
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.State, cfg.Mode, cfg.SealID, cfg.MasterCheck = state, ModePassphrase, "seal1", check
	if err := s.Tx(context.Background(), func(tx *sql.Tx) error { return s.SaveConfigTx(context.Background(), tx, &cfg) }); err != nil {
		t.Fatal(err)
	}
}

type recordingAuditor struct{ entries []audit.Entry }

func (a *recordingAuditor) RecordContext(_ context.Context, _, _ string, e audit.Entry) error {
	a.entries = append(a.entries, e)
	return nil
}

// TestBootFlagsTheCurrentMasterOnDisk guards I2's boot half: the seal on with its own master
// configured in plain form is an error-severity audit row and a status warning, not only a log line.
func TestBootFlagsTheCurrentMasterOnDisk(t *testing.T) {
	database, master := migratedDB(t), mustKey(t)
	rowWithMaster(t, database, ConfigEnabled, master)
	enc := encryption.NewSealed()
	if err := enc.InstallMaster(master); err != nil {
		t.Fatal(err)
	}
	c, err := Boot(context.Background(), BootDeps{DB: database, Enc: enc, DataDir: t.TempDir(), MasterSource: encryption.MasterSourceDataDir})
	if err != nil {
		t.Fatal(err)
	}
	if !c.Sealed() || !c.CurrentKeyOnDisk() {
		t.Fatalf("sealed %v, current key on disk %v", c.Sealed(), c.CurrentKeyOnDisk())
	}
	a := &recordingAuditor{}
	c.SetAuditor(context.Background(), a)
	found := false
	for _, e := range a.entries {
		found = found || (e.Action == ActionKeyExposed && e.Severity == "error")
	}
	if !found {
		t.Fatalf("audit = %+v, want an error-severity %s row", a.entries, ActionKeyExposed)
	}
	other := encryption.NewSealed()
	if err := other.InstallMaster(mustKey(t)); err != nil {
		t.Fatal(err)
	}
	c2, err := Boot(context.Background(), BootDeps{DB: database, Enc: other, DataDir: t.TempDir()})
	if err != nil || c2.CurrentKeyOnDisk() {
		t.Fatal("an old (pre-seal) key on disk is not the current master")
	}
}

// TestBootRevertsAnInterruptedDisableWithoutItsKey guards the other branch: "disabling" with no key file
// (or another key) goes back to enabled and stays sealed, never generating a fresh key.
func TestBootRevertsAnInterruptedDisableWithoutItsKey(t *testing.T) {
	database, dir := migratedDB(t), t.TempDir()
	rowWithMaster(t, database, ConfigDisabling, mustKey(t))
	c, err := Boot(context.Background(), BootDeps{DB: database, Enc: encryption.NewSealed(), DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := c.Store().Config(context.Background())
	if err != nil || cfg.State != ConfigEnabled || !c.Sealed() || encryption.KeyFileExists(dir) {
		t.Fatalf("state %s, sealed %v, key file %v, %v", cfg.State, c.Sealed(), encryption.KeyFileExists(dir), err)
	}
}

// TestInstallRemovesThePreSealKeyFile guards enable's step 5 retry: a key file holding exactly the
// previous master is removed at the next unseal, any other key file is left alone.
func TestInstallRemovesThePreSealKeyFile(t *testing.T) {
	for _, tc := range []struct {
		name   string
		same   bool
		remove bool
	}{{"pre-seal key", true, true}, {"unrelated key", false, false}} {
		t.Run(tc.name, func(t *testing.T) {
			database, dir := migratedDB(t), t.TempDir()
			master, previous := mustKey(t), mustKey(t)
			rowWithMaster(t, database, ConfigEnabled, master)
			env, err := SealPreviousMaster("seal1", "prev1", master, previous)
			if err != nil {
				t.Fatal(err)
			}
			s := NewStore(database)
			if err := s.Tx(context.Background(), func(tx *sql.Tx) error { return s.InsertEnvelopeTx(context.Background(), tx, env, "", "") }); err != nil {
				t.Fatal(err)
			}
			onDisk := previous
			if !tc.same {
				onDisk = mustKey(t)
			}
			if err := encryption.ReplaceKeyFile(dir, onDisk); err != nil {
				t.Fatal(err)
			}
			c, err := Boot(context.Background(), BootDeps{DB: database, Enc: encryption.NewSealed(), DataDir: dir})
			if err != nil {
				t.Fatal(err)
			}
			if err := c.Install(context.Background(), master, "passphrase"); err != nil {
				t.Fatal(err)
			}
			if !c.Encryption().HasPreviousMaster() {
				t.Fatal("Install must load the previous master")
			}
			if encryption.KeyFileExists(dir) == tc.remove {
				t.Fatalf("key file exists %v, want removed %v", encryption.KeyFileExists(dir), tc.remove)
			}
		})
	}
}

// TestSlotQueueIsBounded guards I1: past MaxSlotWaiters a request is refused at once instead of queueing.
func TestSlotQueueIsBounded(t *testing.T) {
	c, _ := sealedController(t, nil)
	release, ok := c.AcquireKDF(context.Background(), time.Second)
	if !ok {
		t.Fatal("first acquire")
	}
	defer release()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for range MaxSlotWaiters {
		wg.Go(func() {
			if r, ok := c.AcquireKDF(ctx, time.Minute); ok {
				r()
			}
		})
	}
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	if _, ok := c.AcquireKDF(context.Background(), time.Minute); ok || time.Since(start) > time.Second {
		t.Fatalf("a request past the queue bound: ok %v after %s; want refused at once", ok, time.Since(start))
	}
	cancel()
	wg.Wait()
}

func TestBootKeyFileIsNotInsideTheAnswer(t *testing.T) {
	dir := t.TempDir()
	if _, err := Boot(context.Background(), BootDeps{DB: migratedDB(t), Enc: encryption.NewSealed(), DataDir: dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, dbconfig.BootKeyFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a boot with the seal off must not create a boot key")
	}
}
