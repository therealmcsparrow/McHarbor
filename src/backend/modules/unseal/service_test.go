// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	"github.com/therealmcsparrow/mcharbor/core/contracts/keyring"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/inapp"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"

	_ "modernc.org/sqlite"
)

const (
	pass1 = "correct horse battery staple"
	pass2 = "a different long passphrase"
)

// fakeRing is the keyring contract over an in-memory ring; RewrapTx swaps the rows at once, so it
// does not model a rollback (encryptionkeys' own tests cover that).
type fakeRing struct {
	mu      sync.Mutex
	keys    []encryption.WrappedKey
	loaded  bool
	active  bool
	rotated int
	enc     *encryption.Service
	report  keyring.PreviousReport
	// shared is the ring whose rows this node reads and writes; nil keeps them here.
	shared *fakeRing
}

func (f *fakeRing) PreviousMasterReport(context.Context) (keyring.PreviousReport, error) {
	return f.report, nil
}

// fakeCluster is a membership with the given peers alive.
type fakeCluster struct{ peers []clusterc.Instance }

func (c fakeCluster) Info() clusterc.Readiness { return c }
func (c fakeCluster) Ready(context.Context) (bool, []clusterc.ReadyCheck) {
	return true, nil
}
func (c fakeCluster) Membership() clusterc.Membership { return c }
func (c fakeCluster) NodeID() string                  { return "node1" }
func (c fakeCluster) Role() string                    { return "" }
func (c fakeCluster) State() string                   { return "" }
func (c fakeCluster) List(context.Context) ([]clusterc.Instance, error) {
	return c.peers, nil
}

func (f *fakeRing) Loaded() bool                                  { return f.loaded }
func (f *fakeRing) RunActive(context.Context) (bool, error)       { return f.active, nil }
func (f *fakeRing) Reload(context.Context) error                  { return f.enc.LoadRing(f.snapshot()) }
func (f *fakeRing) RotateDataKey(context.Context) (string, error) { f.rotated++; return "kid", nil }
func (f *fakeRing) Keys(context.Context) ([]encryption.WrappedKey, error) {
	return f.snapshot(), nil
}

func (f *fakeRing) snapshot() []encryption.WrappedKey {
	if f.shared != nil {
		return f.shared.snapshot()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]encryption.WrappedKey(nil), f.keys...)
}

func (f *fakeRing) RewrapTx(ctx context.Context, tx *sql.Tx, old map[string]string, keys []encryption.WrappedKey) error {
	if f.shared != nil {
		return f.shared.RewrapTx(ctx, tx, old, keys)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, k := range f.keys {
		for _, n := range keys {
			if n.Kid == k.Kid {
				if old[k.Kid] != k.Wrapped {
					return errors.New("race")
				}
				f.keys[i] = n
			}
		}
	}
	return nil
}

type fixture struct {
	svc     *Service
	enc     *encryption.Service
	ring    *fakeRing
	db      *sql.DB
	dataDir string
	ctl     *core.Controller
	v1      string
	v2      string
	notices []inapp.Record
}

func openDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { database.Close() }) //nolint:errcheck,gosec // test teardown
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	return database
}

// newFixture is an unsealed install with the seal off: a generated key file, a loaded ring, a v1 value
// under the original master and a v2 value under the ring.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{enc: enc, dataDir: dir, db: openDB(t)}
	f.v1, err = enc.EncryptMaster("v1 value")
	if err != nil {
		t.Fatal(err)
	}
	ring := &fakeRing{loaded: true, enc: enc}
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := enc.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		ring.keys = append(ring.keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := enc.LoadRing(ring.keys); err != nil {
		t.Fatal(err)
	}
	f.v2, err = enc.Encrypt("v2 value")
	if err != nil {
		t.Fatal(err)
	}
	f.ring = ring
	f.boot(t, enc)
	return f
}

// boot builds the controller and service the way the platform does, over enc.
func (f *fixture) boot(t *testing.T, enc *encryption.Service) {
	t.Helper()
	f.enc = enc
	f.ring.enc = enc
	ctl, err := core.Boot(context.Background(), core.BootDeps{DB: f.db, Enc: enc, DataDir: f.dataDir, NodeID: "node1", Driver: "sqlite",
		MasterSource: encryption.MasterSourceDataDir,
		PostUnseal:   func(ctx context.Context) error { return f.ring.Reload(ctx) }})
	if err != nil {
		t.Fatal(err)
	}
	f.ctl = ctl
	f.svc = NewService(Deps{Controller: ctl, Ring: f.ring, Driver: "sqlite", Notify: func(_ context.Context, rec inapp.Record) error {
		f.notices = append(f.notices, rec)
		return nil
	}})
}

// auditText returns every audit row's action and details, for the no-secret scan.
func auditText(t *testing.T, f *fixture) string {
	t.Helper()
	rows, err := f.db.Query(`SELECT action, COALESCE(details, '') FROM audit_logs`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close() //nolint:errcheck // test read
	var b strings.Builder
	for rows.Next() {
		var a, d string
		if err := rows.Scan(&a, &d); err != nil {
			t.Fatal(err)
		}
		b.WriteString(a + " " + d + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func (f *fixture) config(t *testing.T) core.Config {
	t.Helper()
	cfg, err := f.ctl.Store().Config(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func (f *fixture) enable(t *testing.T) EnableResult {
	t.Helper()
	res, err := f.svc.Enable(context.Background(), "admin", EnableInput{Openers: Openers{Passphrase: pass1}})
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	return res
}

func (f *fixture) assertValuesOpen(t *testing.T) {
	t.Helper()
	if got, err := f.enc.Decrypt(f.v1); err != nil || got != "v1 value" {
		t.Fatalf("v1 value = %q, %v", got, err)
	}
	if got, err := f.enc.Decrypt(f.v2); err != nil || got != "v2 value" {
		t.Fatalf("v2 value = %q, %v", got, err)
	}
}

// TestEnableMovesTheMasterIntoEnvelopes guards enable: a new master installed, the ring re-wrapped
// under it, the old master kept as previous (v1 still opens), the key file gone, a recovery key once.
func TestEnableMovesTheMasterIntoEnvelopes(t *testing.T) {
	f := newFixture(t)
	old := f.enc.KeyMaterial()
	res := f.enable(t)
	if !strings.HasPrefix(res.RecoveryKey, "MHR1-") || !res.KeyFileRemoved || !res.RotationStarted {
		t.Fatalf("EnableResult = %+v", res)
	}
	if string(f.enc.KeyMaterial()) == string(old) {
		t.Fatal("enable must install a new master")
	}
	if encryption.KeyFileExists(f.dataDir) {
		t.Fatal("enable must remove DATA_DIR/.encryption_key")
	}
	f.assertValuesOpen(t)
	if f.ctl.State() != core.StateUnsealed {
		t.Fatalf("state after enable = %s", f.ctl.State())
	}
	// The stored ring now unwraps with the new master only.
	other := encryption.NewSealed()
	if err := other.InstallMaster(old); err != nil {
		t.Fatal(err)
	}
	if err := other.LoadRing(f.ring.snapshot()); err == nil {
		t.Fatal("the stored ring must no longer open with the old master")
	}
	cfg, err := f.ctl.Store().Config(context.Background())
	if err != nil || !cfg.Enabled() || cfg.PeerHandover != core.PeerHandoverAutomatic || cfg.ResetWithoutPassphrase != core.ResetAllowed {
		t.Fatalf("config after enable = %+v, %v", cfg, err)
	}
	if _, err := f.svc.Enable(context.Background(), "admin", EnableInput{Openers: Openers{Passphrase: pass1}}); !errors.Is(err, errAlreadyEnabled) {
		t.Fatalf("second enable = %v", err)
	}
}

// TestRestartSealedThenUnseal guards the whole cycle: a node that restarts after enable boots sealed
// (no key file, nothing opens), and the passphrase unseals it with every value readable again.
func TestRestartSealedThenUnseal(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	master, src, err := encryption.LoadMaster(f.dataDir, "")
	if err != nil || master != nil || src != encryption.MasterSourceNone {
		t.Fatalf("after enable LoadMaster = %v, %q, %v; want no master", master, src, err)
	}
	f.boot(t, encryption.NewSealed())
	if !f.ctl.Sealed() {
		t.Fatal("a restart after enable must boot sealed")
	}
	if _, err := f.enc.Decrypt(f.v2); !errors.Is(err, encryption.ErrVaultSealed) {
		t.Fatalf("decrypt while sealed = %v", err)
	}
	st, err := f.svc.Status(context.Background())
	if err != nil || !st.Sealed || !st.Enabled || st.Mode != "passphrase" {
		t.Fatalf("Status = %+v, %v", st, err)
	}
	if _, err := f.svc.Unseal(context.Background(), Credential{Passphrase: pass2}); !errors.Is(err, errBadCredential) {
		t.Fatalf("wrong passphrase = %v", err)
	}
	if !f.ctl.Sealed() {
		t.Fatal("a wrong passphrase must leave the node sealed")
	}
	res, err := f.svc.Unseal(context.Background(), Credential{Passphrase: pass1})
	if err != nil || res.Method != MethodPassphrase || res.EnvelopeID == "" {
		t.Fatalf("Unseal = %+v, %v", res, err)
	}
	f.assertValuesOpen(t)
	if f.config(t).FailedAttempts != 0 {
		t.Fatal("a successful unseal must reset the failure counter")
	}
	if _, err := f.svc.Unseal(context.Background(), Credential{Passphrase: "garbage"}); !errors.Is(err, errAlreadyUnsealed) {
		t.Fatalf("unseal on an unsealed node = %v, want errAlreadyUnsealed without checking the credential", err)
	}
}

func TestUnsealWithRecoveryKey(t *testing.T) {
	f := newFixture(t)
	res := f.enable(t)
	f.boot(t, encryption.NewSealed())
	if _, err := f.svc.Unseal(context.Background(), Credential{RecoveryKey: "MHR1-0000"}); !errors.Is(err, core.ErrMalformedRecoveryKey) {
		t.Fatalf("malformed recovery key = %v", err)
	}
	if f.config(t).FailedAttempts != 0 {
		t.Fatal("a recovery-key typo must not count toward the lockout")
	}
	got, err := f.svc.Unseal(context.Background(), Credential{RecoveryKey: strings.ToLower(res.RecoveryKey)})
	if err != nil || got.Method != MethodRecovery {
		t.Fatalf("Unseal with the recovery key = %+v, %v", got, err)
	}
	f.assertValuesOpen(t)
}

// TestLockoutAfterTenFailures guards the lockout: from the tenth failure even the right passphrase is
// refused until the delay passes, and the refusal names when.
func TestLockoutAfterTenFailures(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.boot(t, encryption.NewSealed())
	var last error
	for range 10 {
		_, last = f.svc.Unseal(context.Background(), Credential{Passphrase: pass2})
	}
	var fail *failure
	if !errors.As(last, &fail) || !fail.LockStarted || fail.Until.IsZero() {
		t.Fatalf("tenth failure = %v, want the lockout to start", last)
	}
	_, err := f.svc.Unseal(context.Background(), Credential{Passphrase: pass1})
	var locked *lockedError
	if !errors.As(err, &locked) {
		t.Fatalf("right passphrase during the lockout = %v, want lockedError", err)
	}
	if !f.ctl.Sealed() {
		t.Fatal("the lockout must keep the node sealed")
	}
}

func TestSealNowAndChangePassphrase(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	if err := f.svc.ChangePassphrase(context.Background(), "admin", PassphraseInput{Credential: Credential{Passphrase: pass2}, NewPassphrase: pass2}); !errors.Is(err, errBadCredential) {
		t.Fatalf("change with a wrong credential = %v", err)
	}
	if err := f.svc.ChangePassphrase(context.Background(), "admin", PassphraseInput{Credential: Credential{Passphrase: pass1}, NewPassphrase: "short"}); !errors.Is(err, core.ErrPassphraseTooShort) {
		t.Fatalf("short new passphrase = %v", err)
	}
	if err := f.svc.ChangePassphrase(context.Background(), "admin", PassphraseInput{Credential: Credential{Passphrase: pass1}, NewPassphrase: pass2}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SealNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !f.ctl.Sealed() || !f.enc.Sealed() {
		t.Fatal("SealNow must drop the master")
	}
	if _, err := f.svc.Unseal(context.Background(), Credential{Passphrase: pass1}); !errors.Is(err, errBadCredential) {
		t.Fatalf("old passphrase after a change = %v", err)
	}
	if _, err := f.svc.Unseal(context.Background(), Credential{Passphrase: pass2}); err != nil {
		t.Fatalf("new passphrase = %v", err)
	}
	f.assertValuesOpen(t)
}

// TestResetCredentialsFollowsTheSetting guards CEO decision 5: allowed by default, refused once the
// setting is disallowed, and changing the setting needs the credential.
func TestResetCredentialsFollowsTheSetting(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	if _, err := f.svc.ResetCredentials(context.Background(), "admin", "admin", ResetInput{NewPassphrase: pass2}); !errors.Is(err, errConfirmRequired) {
		t.Fatalf("reset without the typed confirmation = %v", err)
	}
	res, err := f.svc.ResetCredentials(context.Background(), "admin", "admin", ResetInput{NewPassphrase: pass2, Confirm: ConfirmReset})
	if err != nil || !strings.HasPrefix(res.RecoveryKey, "MHR1-") {
		t.Fatalf("reset = %+v, %v", res, err)
	}
	if _, err := f.svc.UpdateSettings(context.Background(), "admin", SettingsInput{PeerHandover: core.PeerHandoverAutomatic, ResetWithoutPassphrase: core.ResetDisallowed}); !errors.Is(err, errNoCredential) {
		t.Fatalf("settings without a credential = %v", err)
	}
	if _, err := f.svc.UpdateSettings(context.Background(), "admin", SettingsInput{Credential: Credential{Passphrase: pass2}, PeerHandover: "sometimes", ResetWithoutPassphrase: core.ResetDisallowed}); !errors.Is(err, errInvalidSetting) {
		t.Fatalf("invalid setting = %v", err)
	}
	out, err := f.svc.UpdateSettings(context.Background(), "admin", SettingsInput{Credential: Credential{Passphrase: pass2}, PeerHandover: core.PeerHandoverPairing, ResetWithoutPassphrase: core.ResetDisallowed})
	if err != nil || out.ResetWithoutPassphrase != core.ResetDisallowed || out.PeerHandover != core.PeerHandoverPairing {
		t.Fatalf("settings = %+v, %v", out, err)
	}
	if _, err := f.svc.ResetCredentials(context.Background(), "admin", "admin", ResetInput{NewPassphrase: pass1, Confirm: ConfirmReset}); !errors.Is(err, errResetDisallowed) {
		t.Fatalf("reset while disallowed = %v", err)
	}
	f.boot(t, encryption.NewSealed())
	if _, err := f.svc.Unseal(context.Background(), Credential{RecoveryKey: res.RecoveryKey}); err != nil {
		t.Fatalf("the reissued recovery key must unseal: %v", err)
	}
}

// TestDisableRestoresTheKeyFile guards disable: it needs the confirmation and a credential, writes the
// master back to DATA_DIR/.encryption_key, and a restart then boots unsealed with every value readable.
func TestDisableRestoresTheKeyFile(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	if _, err := f.svc.Disable(context.Background(), "admin", DisableInput{Credential: Credential{Passphrase: pass1}}); !errors.Is(err, errConfirmRequired) {
		t.Fatalf("disable without the confirmation = %v", err)
	}
	if _, err := f.svc.Disable(context.Background(), "admin", DisableInput{Credential: Credential{Passphrase: pass2}, Confirm: ConfirmDisable}); !errors.Is(err, errBadCredential) {
		t.Fatalf("disable with a wrong passphrase = %v", err)
	}
	res, err := f.svc.Disable(context.Background(), "admin", DisableInput{Credential: Credential{Passphrase: pass1}, Confirm: ConfirmDisable})
	if err != nil || res.MasterKey != "" {
		t.Fatalf("disable on SQLite = %+v, %v; want no master in the answer", res, err)
	}
	master, src, err := encryption.LoadMaster(f.dataDir, "")
	if err != nil || src != encryption.MasterSourceDataDir || string(master) != string(f.enc.KeyMaterial()) {
		t.Fatalf("key file after disable: %q, %v", src, err)
	}
	for _, kind := range []core.Kind{core.KindPassphrase, core.KindRecovery} {
		if _, ok, err := f.ctl.Store().EnvelopeOfAnySeal(context.Background(), kind); err != nil || ok {
			t.Fatalf("disable must delete the %s envelope (%v)", kind, err)
		}
	}
	if _, ok, err := f.ctl.Store().EnvelopeOfAnySeal(context.Background(), core.KindPreviousMaster); err != nil || !ok {
		t.Fatalf("disable must keep the previous-master envelope until nothing needs it (%v)", err)
	}
	restarted, err := encryption.New(f.dataDir, "")
	if err != nil {
		t.Fatal(err)
	}
	f.boot(t, restarted)
	if f.ctl.State() != core.StateDisabled {
		t.Fatalf("state after a restart = %s", f.ctl.State())
	}
	if err := f.ring.Reload(context.Background()); err != nil {
		t.Fatalf("the ring must open with the restored key file: %v", err)
	}
	// The v1 value is under the master from before the seal: it opens only if boot reloaded it.
	f.assertValuesOpen(t)
}

// TestDisableRefusesWhileThePreviousMasterIsNeeded guards C1: a disable that would strand values
// under the pre-seal master is refused with the report, and nothing changes.
func TestDisableRefusesWhileThePreviousMasterIsNeeded(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.ring.report = keyring.PreviousReport{Needed: true, Reasons: []string{"v1_values"}, BlockingColumn: "registries.password"}
	_, err := f.svc.Disable(context.Background(), "admin", DisableInput{Credential: Credential{Passphrase: pass1}, Confirm: ConfirmDisable})
	var needed *previousNeededError
	if !errors.As(err, &needed) || needed.Report.BlockingColumn != "registries.password" {
		t.Fatalf("disable while the previous master is needed = %v", err)
	}
	if !f.config(t).Enabled() || encryption.KeyFileExists(f.dataDir) {
		t.Fatal("a refused disable must leave the seal on and write no key file")
	}
}

// TestDisableRefusesWhenThePreviousMasterIsNotLoaded guards the fail-safe: an envelope that did not
// load makes the report blind, so disable refuses rather than trusting "nothing needed".
func TestDisableRefusesWhenThePreviousMasterIsNotLoaded(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	if _, err := f.db.Exec(`UPDATE seal_envelopes SET wrapped = 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA' WHERE kind = 'previous_master'`); err != nil {
		t.Fatal(err)
	}
	f.boot(t, encryption.NewSealed())
	if _, err := f.svc.Unseal(context.Background(), Credential{Passphrase: pass1}); err != nil {
		t.Fatal(err)
	}
	if f.enc.HasPreviousMaster() {
		t.Fatal("a corrupt previous-master envelope must not load")
	}
	if _, err := f.svc.Disable(context.Background(), "admin", DisableInput{Credential: Credential{Passphrase: pass1}, Confirm: ConfirmDisable}); !errors.Is(err, errPreviousNotLoaded) {
		t.Fatalf("disable with the previous master stored but not loaded = %v", err)
	}
}

// TestPrunePreviousMasterOnlyWhenClean guards the envelope's lifetime: it goes only once the report is
// clean and the key is loaded.
func TestPrunePreviousMasterOnlyWhenClean(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	present := func() bool {
		_, ok, err := f.ctl.Store().EnvelopeOfAnySeal(context.Background(), core.KindPreviousMaster)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	f.ring.report = keyring.PreviousReport{Needed: true}
	if err := f.svc.PrunePreviousMaster(context.Background()); err != nil || !present() {
		t.Fatalf("prune while needed = %v, present %v", err, present())
	}
	f.ring.report = keyring.PreviousReport{}
	if err := f.svc.PrunePreviousMaster(context.Background()); err != nil || present() {
		t.Fatalf("prune when clean = %v, present %v", err, present())
	}
}

// TestDisableInterruptedBeforeCommitFinishesAtBoot guards I2: a disable whose commit fails leaves the
// state "disabling" with the key file, and the next start finishes it instead of booting sealed.
func TestDisableInterruptedBeforeCommitFinishesAtBoot(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.svc.beforeFinish = func() error { return errors.New("database went away") }
	if _, err := f.svc.Disable(context.Background(), "admin", DisableInput{Credential: Credential{Passphrase: pass1}, Confirm: ConfirmDisable}); err == nil {
		t.Fatal("a failed commit must fail the disable")
	}
	if f.config(t).State != core.ConfigDisabling || !encryption.KeyFileExists(f.dataDir) {
		t.Fatalf("after a failed commit: state %s, key file %v", f.config(t).State, encryption.KeyFileExists(f.dataDir))
	}
	// A half-finished disable still needs the credential to loosen the settings.
	if _, err := f.svc.UpdateSettings(context.Background(), "admin", SettingsInput{PeerHandover: core.PeerHandoverAutomatic, ResetWithoutPassphrase: core.ResetAllowed}); !errors.Is(err, errNoCredential) {
		t.Fatalf("settings during an interrupted disable = %v, want %v", err, errNoCredential)
	}
	restarted, err := encryption.New(f.dataDir, "")
	if err != nil {
		t.Fatal(err)
	}
	f.boot(t, restarted)
	if f.ctl.State() != core.StateDisabled || f.config(t).State != core.ConfigDisabled {
		t.Fatalf("the next start must finish the disable; node %s, config %s", f.ctl.State(), f.config(t).State)
	}
	if err := f.ring.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	f.assertValuesOpen(t)
}

// TestDisableKeyWriteFailureRollsBack guards I2's other half: when the key file cannot be written the
// seal stays on and no key file is left.
func TestDisableKeyWriteFailureRollsBack(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.svc.writeKeyFile = func(string, []byte) error { return errors.New("disk full") }
	if _, err := f.svc.Disable(context.Background(), "admin", DisableInput{Credential: Credential{Passphrase: pass1}, Confirm: ConfirmDisable}); err == nil {
		t.Fatal("a failed key write must fail the disable")
	}
	if f.config(t).State != core.ConfigEnabled || encryption.KeyFileExists(f.dataDir) {
		t.Fatalf("after a failed key write: state %s, key file %v", f.config(t).State, encryption.KeyFileExists(f.dataDir))
	}
}

// TestLockoutWrittenWhileWaitingHolds guards I1: a request queued for the operation slot re-reads the
// config, so a lockout that started while it waited refuses it, right passphrase or not.
func TestLockoutWrittenWhileWaitingHolds(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.boot(t, encryption.NewSealed())
	release, ok := f.ctl.AcquireKDF(context.Background(), time.Second)
	if !ok {
		t.Fatal("could not take the slot")
	}
	result := make(chan error, 1)
	go func() {
		_, err := f.svc.Unseal(context.Background(), Credential{Passphrase: pass1})
		result <- err
	}()
	time.Sleep(100 * time.Millisecond)
	for range 10 {
		if _, err := f.ctl.Store().RecordFailure(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	release()
	var locked *lockedError
	if err := <-result; !errors.As(err, &locked) {
		t.Fatalf("a request that waited through the start of a lockout = %v, want lockedError", err)
	}
	if !f.ctl.Sealed() {
		t.Fatal("it must stay sealed")
	}
}

// TestUnsealBusySlotAnswersBusy guards the spec's 429: a request that cannot get the slot in time is
// refused rather than queued without end.
func TestUnsealBusySlotAnswersBusy(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.boot(t, encryption.NewSealed())
	orig := kdfWait
	kdfWait = 50 * time.Millisecond
	t.Cleanup(func() { kdfWait = orig })
	release, ok := f.ctl.AcquireKDF(context.Background(), time.Second)
	if !ok {
		t.Fatal("could not take the slot")
	}
	defer release()
	if _, err := f.svc.Unseal(context.Background(), Credential{Passphrase: pass1}); !errors.Is(err, errBusy) {
		t.Fatalf("unseal with the slot held = %v, want errBusy", err)
	}
}

// TestAdminUnsealIgnoresTheAnonymousLockout guards I3: an anonymous client holding the lockout cannot
// keep a signed-in administrator out, and the administrator's mistakes do not feed the lockout.
func TestAdminUnsealIgnoresTheAnonymousLockout(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.boot(t, encryption.NewSealed())
	for range 10 {
		if _, err := f.svc.Unseal(context.Background(), Credential{Passphrase: pass2}); err == nil {
			t.Fatal("a wrong passphrase unsealed")
		}
	}
	before := f.config(t).FailedAttempts
	if _, err := f.svc.AdminUnseal(context.Background(), Credential{Passphrase: pass2}); !errors.Is(err, errBadCredential) {
		t.Fatalf("admin unseal with a wrong passphrase = %v", err)
	}
	if f.config(t).FailedAttempts != before {
		t.Fatal("an administrator's failure must not count toward the anonymous lockout")
	}
	res, err := f.svc.AdminUnseal(context.Background(), Credential{Passphrase: pass1})
	if err != nil || res.Method != MethodPassphrase || res.EnvelopeID == "" {
		t.Fatalf("admin unseal during the lockout = %+v, %v", res, err)
	}
	f.assertValuesOpen(t)
}

// TestResetNotifiesEveryAdministrator guards CEO decision 5: a reset posts an error-level notice that
// names who did it and carries no secret.
func TestResetNotifiesEveryAdministrator(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	res, err := f.svc.ResetCredentials(context.Background(), "u1", "alice", ResetInput{NewPassphrase: pass2, Confirm: ConfirmReset})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.notices) != 1 || f.notices[0].Level != "error" || !strings.Contains(f.notices[0].Message, "alice") {
		t.Fatalf("notices = %+v", f.notices)
	}
	if strings.Contains(f.notices[0].Message, res.RecoveryKey) || strings.Contains(f.notices[0].Message, pass2) {
		t.Fatal("the notice must not carry a credential")
	}
}

// TestResetRefusesAMasterThatDoesNotMatch guards I5: a master in memory that fails the master check is
// never used to reissue credentials.
func TestResetRefusesAMasterThatDoesNotMatch(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	if _, err := f.db.Exec(`UPDATE seal_config SET master_check = ?`, strings.Repeat("0", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ResetCredentials(context.Background(), "u1", "alice", ResetInput{NewPassphrase: pass2, Confirm: ConfirmReset}); !errors.Is(err, errMasterMismatch) {
		t.Fatalf("reset with a mismatched master = %v", err)
	}
	if len(f.notices) != 0 {
		t.Fatal("a refused reset must notify nobody")
	}
}

func TestDisableOnSharedDatabaseReturnsMasterOnce(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.svc.d.Driver = "postgres"
	res, err := f.svc.Disable(context.Background(), "admin", DisableInput{Credential: Credential{Passphrase: pass1}, Confirm: ConfirmDisable})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(res.MasterKey)
	if err != nil || string(raw) != string(f.enc.KeyMaterial()) {
		t.Fatal("a shared database must get the master once, base64")
	}
}

// TestEnablePreconditions guards the refusals that keep enable safe.
func TestEnablePreconditions(t *testing.T) {
	f := newFixture(t)
	cases := map[string]struct {
		prep func()
		in   EnableInput
		want error
	}{
		"short passphrase":     {func() {}, EnableInput{Openers: Openers{Passphrase: "short"}}, core.ErrPassphraseTooShort},
		"skip without confirm": {func() {}, EnableInput{Openers: Openers{Passphrase: pass1}, SkipRecoveryKey: true}, errConfirmRequired},
		"no ring":              {func() { f.ring.loaded = false }, EnableInput{Openers: Openers{Passphrase: pass1}}, errRingNotLoaded},
		"run active":           {func() { f.ring.loaded, f.ring.active = true, true }, EnableInput{Openers: Openers{Passphrase: pass1}}, errRunActive},
		"live peer": {func() {
			f.ring.active = false
			f.svc.d.Cluster = fakeCluster{peers: []clusterc.Instance{{ID: "node1", Alive: true, Self: true}, {ID: "node2", Alive: true}}}
		}, EnableInput{Openers: Openers{Passphrase: pass1}}, errClusterUnsupported},
		"previous needed": {func() {
			f.svc.d.Cluster = fakeCluster{peers: []clusterc.Instance{{ID: "node1", Alive: true, Self: true}, {ID: "node2"}}}
			f.ring.report = keyring.PreviousReport{Needed: true}
		}, EnableInput{Openers: Openers{Passphrase: pass1}}, &previousNeededError{}},
		"demo": {func() { f.ring.report = keyring.PreviousReport{}; f.svc.d.Demo = func() bool { return true } }, EnableInput{Openers: Openers{Passphrase: pass1}}, errDemo},
	}
	for _, name := range []string{"short passphrase", "skip without confirm", "no ring", "run active", "live peer", "previous needed", "demo"} {
		c := cases[name]
		c.prep()
		_, err := f.svc.Enable(context.Background(), "admin", c.in)
		var needed *previousNeededError
		if errors.As(c.want, new(*previousNeededError)) {
			if !errors.As(err, &needed) {
				t.Errorf("%s: Enable = %v, want previousNeededError", name, err)
			}
			continue
		}
		if !errors.Is(err, c.want) {
			t.Errorf("%s: Enable = %v, want %v", name, err, c.want)
		}
	}
	f.svc.d.Demo = func() bool { return false }
	res, err := f.svc.Enable(context.Background(), "admin", EnableInput{Openers: Openers{Passphrase: pass1}, SkipRecoveryKey: true, Confirm: ConfirmSkipRecovery})
	if err != nil || res.RecoveryKey != "" {
		t.Fatalf("enable without a recovery key = %+v, %v", res, err)
	}
	v, err := f.svc.Config(context.Background())
	if err != nil || v.HasRecoveryKey || len(v.Envelopes) != 1 {
		t.Fatalf("Config = %+v, %v; want one passphrase envelope and no recovery key", v, err)
	}
}
