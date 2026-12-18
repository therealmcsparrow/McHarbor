// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

var (
	rawMasterA = bytes.Repeat([]byte{3}, 32)
	masterB    = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{4}, 32))
)

// wrappedRows returns kid -> stored wrapped value, to prove a refused or rolled-back boot wrote nothing.
func wrappedRows(t *testing.T, store *Store) map[string]string {
	t.Helper()
	keys, err := store.Keys(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, k := range keys {
		out[k.Kid] = k.Wrapped
	}
	return out
}

// changedMaster returns a Service on master B with master A configured as previous.
func changedMaster(t *testing.T) *encryption.Service {
	t.Helper()
	enc := newEnc(t, masterB)
	if err := enc.SetPreviousMaster(rawMasterA); err != nil {
		t.Fatal(err)
	}
	return enc
}

// oldInstance boots a ring under master A and returns it with a v2 value and a v1 value sealed
// under master A, the state an instance is in right before its operator changes ENCRYPTION_KEY.
func oldInstance(t *testing.T) (e *rekeyEnv, v2, v1 string) {
	t.Helper()
	e = newRekeyEnv(t)
	e.exec(itemsTable)
	v2 = e.seal("ring-value")
	var err error
	if v1, err = e.enc.EncryptMaster("legacy-value"); err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO plugin_demo_items (id, token, blob) VALUES (?, ?, ?)`, "row-v2", v2, "plain")
	e.exec(`INSERT INTO plugin_demo_items (id, token, blob) VALUES (?, ?, ?)`, "row-v1", v1, "plain")
	return e, v2, v1
}

// TestMasterChangeRewrapsRing guards the config-route master change: a ring wrapped by the old master
// is re-wrapped by the new one at boot, keeps its kids and HMAC key, opens every old value, and then
// boots on the new master alone; the boot starts a sweep that moves the old-master v1 values to v2.
func TestMasterChangeRewrapsRing(t *testing.T) {
	e, v2, v1 := oldInstance(t)
	oldKid, oldHash := e.enc.ActiveKid(), e.enc.StableHash("fp")
	store := NewStore(e.db)
	before := wrappedRows(t, store)

	enc := changedMaster(t)
	rl := NewReloader(store, enc, quiet())
	c := &countingCheck{}
	if err := rl.Boot(context.Background(), c.check); err != nil {
		t.Fatalf("Boot after a master change: %v", err)
	}
	if rl.MasterRewrapped() != len(before) || c.calls != 1 {
		t.Fatalf("rewrapped %d rows (want %d), checks %d", rl.MasterRewrapped(), len(before), c.calls)
	}
	after := wrappedRows(t, store)
	if !slices.Equal(slices.Sorted(maps.Keys(after)), slices.Sorted(maps.Keys(before))) {
		t.Fatal("the rewrap changed the set of kids")
	}
	for kid, w := range after {
		if w == before[kid] {
			t.Fatalf("key %s was not re-wrapped", kid)
		}
	}
	if enc.ActiveKid() != oldKid || enc.StableHash("fp") != oldHash {
		t.Fatal("the rewrap changed the active kid or the HMAC key")
	}
	for v, want := range map[string]string{v2: "ring-value", v1: "legacy-value"} {
		if got, err := enc.Decrypt(v); err != nil || got != want {
			t.Fatalf("Decrypt after the rewrap = %q, %v", got, err)
		}
	}
	if err := bootNode(context.Background(), store, newEnc(t, masterB), (&countingCheck{}).check); err != nil {
		t.Fatalf("the re-wrapped ring must boot on the new master alone: %v", err)
	}

	w := NewRekeyer(store, e.db, enc, quiet(), nil, nil)
	afterMasterChange(context.Background(), testApp(e), rl, w)
	if run, err := store.RunningRun(context.Background()); err != nil || run == nil || run.Reason != ReasonMasterChange {
		t.Fatalf("no master-change run was started: %+v %v", run, err)
	}
	if got := auditedActions(t, e); !slices.Equal(got, []string{ActionMasterRewrap + "/warning"}) {
		t.Fatalf("audited %v, want one master_rewrap at warning", got)
	}
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	moved := e.cell("plugin_demo_items", "token", "row-v1")
	if kid, format := encryption.KidOf(moved); format != "v2" || kid != oldKid {
		t.Fatalf("the sweep left the old-master v1 value as %s", format)
	}
	if got, err := enc.Decrypt(moved); err != nil || got != "legacy-value" {
		t.Fatalf("the swept value opens to %q, %v", got, err)
	}
}

// TestMasterChangeWithoutPreviousRefusesClearly guards against a lockout by mistake: a new master
// with no previous one, or a wrong previous one, refuses to boot with a named error that names the
// env vars, and the stored ring is left byte for byte as it was.
func TestMasterChangeWithoutPreviousRefusesClearly(t *testing.T) {
	e, _, _ := oldInstance(t)
	store := NewStore(e.db)
	before := wrappedRows(t, store)

	wrongPrev := newEnc(t, masterB)
	if err := wrongPrev.SetPreviousMaster(bytes.Repeat([]byte{9}, 32)); err != nil {
		t.Fatal(err)
	}
	for name, enc := range map[string]*encryption.Service{"no previous": newEnc(t, masterB), "wrong previous": wrongPrev} {
		c := &countingCheck{}
		err := bootNode(context.Background(), store, enc, c.check)
		if !errors.Is(err, ErrMasterKeyMismatch) || !errors.Is(err, ErrKeyRing) {
			t.Fatalf("%s: Boot = %v, want ErrMasterKeyMismatch", name, err)
		}
		for _, env := range []string{"ENCRYPTION_KEY", "ENCRYPTION_KEY_PREVIOUS"} {
			if !strings.Contains(err.Error(), env) {
				t.Fatalf("%s: the refusal does not name %s: %v", name, env, err)
			}
		}
		if c.calls != 0 || enc.ActiveKid() != "" {
			t.Fatalf("%s: a refused boot ran the key check or loaded a ring", name)
		}
		if !maps.Equal(wrappedRows(t, store), before) {
			t.Fatalf("%s: a refused boot changed the stored ring", name)
		}
	}
}

// TestCrashMidRewrapRecovers guards a crash between the first and the last re-wrapped row: the
// transaction rolls back so the ring stays on the old master, and the next boot re-wraps again.
func TestCrashMidRewrapRecovers(t *testing.T) {
	e, v2, v1 := oldInstance(t)
	store := NewStore(e.db)
	before := wrappedRows(t, store)

	crashing := NewStore(e.db)
	crashing.rewrapHook = func(i int) error {
		if i == 1 {
			return errors.New("simulated crash after the first row")
		}
		return nil
	}
	enc := changedMaster(t)
	if err := bootNode(context.Background(), crashing, enc, (&countingCheck{}).check); err == nil {
		t.Fatal("a crash mid-rewrap must fail the boot")
	}
	if !maps.Equal(wrappedRows(t, store), before) {
		t.Fatal("a crashed rewrap left part of the ring re-wrapped")
	}
	if err := bootNode(context.Background(), store, newEnc(t, masterA), (&countingCheck{}).check); err != nil {
		t.Fatalf("after a crashed rewrap the old master must still open the ring: %v", err)
	}

	again := changedMaster(t)
	if err := bootNode(context.Background(), store, again, (&countingCheck{}).check); err != nil {
		t.Fatalf("the next boot must re-wrap: %v", err)
	}
	for v, want := range map[string]string{v2: "ring-value", v1: "legacy-value"} {
		if got, err := again.Decrypt(v); err != nil || got != want {
			t.Fatalf("Decrypt after the recovered rewrap = %q, %v", got, err)
		}
	}
}

// TestPreviousMasterNoLongerNeededReported guards the status answer: while an old-master v1 value, a
// legacy fingerprint or database.json sealed under the old master remains, the previous master is
// reported needed with a reason for each, and once all three are moved it is not.
func TestPreviousMasterNoLongerNeededReported(t *testing.T) {
	e, _, _ := oldInstance(t)
	dataDir := t.TempDir()
	if err := dbconfig.Save(dataDir, e.enc, dbconfig.Stored{Driver: string(db.DriverPostgres), DSN: "postgres://u:p@h/db"}); err != nil {
		t.Fatal(err)
	}
	store := NewStore(e.db)
	enc := changedMaster(t)
	legacy := 2
	counter := func(context.Context) (map[string]int, error) { return map[string]int{"t.fp": legacy}, nil }
	status := NewMasterStatus(e.db, enc, dataDir, counter)
	// Before the boot re-wraps it, the stored ring is still on the old master.
	if _, reasons, err := status.PreviousMasterNeeded(context.Background()); err != nil || !slices.Contains(reasons, ReasonPreviousKeyRing) {
		t.Fatalf("an old-master ring must be a reason: %v %v", reasons, err)
	}
	rl := NewReloader(store, enc, quiet())
	if err := rl.Boot(context.Background(), (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}

	needed, reasons, err := status.PreviousMasterNeeded(context.Background())
	if err != nil || !needed || slices.Contains(reasons, ReasonPreviousKeyRing) {
		t.Fatalf("PreviousMasterNeeded = %v, %v, %v; want true without key_ring", needed, reasons, err)
	}
	for _, want := range []string{ReasonPreviousV1Values, ReasonPreviousFingerprints, ReasonPreviousDBConfig} {
		if !slices.Contains(reasons, want) {
			t.Fatalf("reasons %v lack %q", reasons, want)
		}
	}

	w := NewRekeyer(store, e.db, enc, quiet(), nil, nil)
	if err := startMasterChangeRun(context.Background(), w); err != nil {
		t.Fatal(err)
	}
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := dbconfig.ResealPrevious(dataDir, enc); err != nil {
		t.Fatal(err)
	}
	legacy = 0
	needed, reasons, err = status.PreviousMasterNeeded(context.Background())
	if err != nil || needed || len(reasons) != 0 {
		t.Fatalf("after the sweep, reseal and re-fingerprint: %v, %v, %v; want false", needed, reasons, err)
	}

	// A v1 value inside a larger plugin cell is not moved by the sweep, so it keeps the key needed.
	oldOnly := newEnc(t, masterA)
	embedded, err := oldOnly.EncryptMaster("inside-json")
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO plugin_demo_items (id, token, blob) VALUES (?, ?, ?)`, "row-json", "plain", `{"k":"`+embedded+`"}`)
	needed, reasons, err = status.PreviousMasterNeeded(context.Background())
	if err != nil || !needed || !slices.Equal(reasons, []string{ReasonPreviousV1Values}) {
		t.Fatalf("an embedded old-master v1 value: %v, %v, %v; want needed for v1 values", needed, reasons, err)
	}

	if needed, _, err := NewMasterStatus(e.db, newEnc(t, masterB), dataDir).PreviousMasterNeeded(context.Background()); err != nil || needed {
		t.Fatalf("with no previous master configured nothing can need it: %v %v", needed, err)
	}
}

func testApp(e *rekeyEnv) *router.AppDeps {
	return &router.AppDeps{DB: e.db, AuditLog: audit.NewLogger(e.db, "test-secret"), Logger: quiet()}
}

// auditedActions lists "action/severity" of every encryption audit row, oldest first.
func auditedActions(t *testing.T, e *rekeyEnv) []string {
	t.Helper()
	return e.column(`SELECT action || '/' || severity FROM audit_logs WHERE action LIKE 'encryption.%' ORDER BY created_at, id`)
}

// TestUpgradeAndKeyChangeInOneBootSweeps guards the boot where the upgrade to the ring and a master
// change land together: no ring exists, the key check accepts the old key's digest, and the first ring
// is created under the new key. That boot must still be audited, logged and swept, once, so the v1
// values sealed with the old key move; a first ring with no previous master is no master change.
func TestUpgradeAndKeyChangeInOneBootSweeps(t *testing.T) {
	database, _ := migratedDB(t)
	e := &rekeyEnv{t: t, db: database}
	e.exec(itemsTable)
	old := newEnc(t, masterA)
	v1, err := old.EncryptMaster("pre-upgrade")
	if err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, "row-old", v1)

	enc := changedMaster(t)
	e.enc = enc
	rl := NewReloader(NewStore(database), enc, quiet())
	if err := rl.Boot(context.Background(), (&countingCheck{}).check); err != nil {
		t.Fatalf("Boot: %v", err)
	}
	if rl.MasterRewrapped() != 0 || enc.ActiveKid() == "" {
		t.Fatal("this boot should create a first ring, not re-wrap one")
	}
	w := NewRekeyer(NewStore(database), database, enc, quiet(), nil, nil)
	afterMasterChange(context.Background(), testApp(e), rl, w)
	afterMasterChange(context.Background(), testApp(e), rl, w)
	if got := auditedActions(t, e); !slices.Equal(got, []string{ActionMasterChange + "/warning"}) {
		t.Fatalf("audited %v, want one master_change at warning", got)
	}
	if run, err := NewStore(database).RunningRun(context.Background()); err != nil || run == nil || run.Reason != ReasonMasterChange {
		t.Fatalf("no master-change run was started: %+v %v", run, err)
	}
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	moved := e.cell("plugin_demo_items", "token", "row-old")
	if _, format := encryption.KidOf(moved); format != "v2" {
		t.Fatalf("the old-key v1 value was left as %s", format)
	}
	if got, err := enc.Decrypt(moved); err != nil || got != "pre-upgrade" {
		t.Fatalf("moved value opens to %q, %v", got, err)
	}

	plainDB, _ := migratedDB(t)
	plain := NewReloader(NewStore(plainDB), newEnc(t, masterB), quiet())
	if err := plain.Boot(context.Background(), (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}
	if _, ok := plain.TakeMasterChange(); ok {
		t.Fatal("a first ring with no previous master configured is not a master change")
	}
}

// TestCellScanFailsSafe guards the v1 scan: a JSON-escaped `\/` does not cut a value short, a value
// the current key opens (whole, escaped, or inside identity config's wrapper) does not count, and an
// old-key or undecodable v1 value does.
func TestCellScanFailsSafe(t *testing.T) {
	cur := changedMaster(t)
	old := newEnc(t, masterA)
	m := NewMasterStatus(nil, cur, "")
	withSlash := func(enc *encryption.Service) string {
		t.Helper()
		for range 500 {
			v, err := enc.EncryptMaster("slash")
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(v, "/") {
				return v
			}
		}
		t.Fatal("no value with a slash in 500 tries")
		return ""
	}
	curV, oldV := withSlash(cur), withSlash(old)
	escape := func(v string) string { return strings.ReplaceAll(v, "/", `\/`) }
	cases := map[string]bool{
		curV:                               false,
		`{"k":"` + escape(curV) + `"}`:     false,
		`{"k":"enc:v1:` + curV + `"}`:      false,
		`{"k":"` + escape(oldV) + `"}`:     true,
		oldV:                               true,
		"enc:v1:!!not-base64":              true,
		`{"a":"enc:v1:","b":"plain text"}`: true,
		"no sealed value here":             false,
	}
	for cell, want := range cases {
		if got := m.cellNeedsPrevious(cell); got != want {
			t.Errorf("cellNeedsPrevious(%.40q) = %v, want %v", cell, got, want)
		}
	}
}

// TestPreviousMasterFromEnv guards the env input, read here and not in core/config: base64 of 32
// bytes from the variable or its _FILE, both set refused (as core/config refuses ENCRYPTION_KEY set
// both ways), and an empty file or a bad key refused rather than ignored.
func TestPreviousMasterFromEnv(t *testing.T) {
	good := base64.StdEncoding.EncodeToString(rawMasterA)
	file := filepath.Join(t.TempDir(), "prev")
	if err := os.WriteFile(file, []byte("  "+good+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(empty, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, value, path string
		want              []byte
		fail              bool
	}{
		{name: "unset"},
		{name: "value", value: good, want: rawMasterA},
		{name: "file", path: file, want: rawMasterA},
		{name: "both", value: good, path: file, fail: true},
		{name: "empty file", path: empty, fail: true},
		{name: "missing file", path: filepath.Join(t.TempDir(), "nope"), fail: true},
		{name: "not base64", value: "%%%", fail: true},
		{name: "short", value: base64.StdEncoding.EncodeToString([]byte("short")), fail: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(EnvPreviousKey, tc.value)
			t.Setenv(EnvPreviousKeyFile, tc.path)
			got, err := PreviousMasterFromEnv()
			if tc.fail {
				if err == nil {
					t.Fatal("want a refusal")
				}
				if strings.Contains(err.Error(), good) {
					t.Fatal("the refusal quotes the key")
				}
				return
			}
			if err != nil || !bytes.Equal(got, tc.want) {
				t.Fatalf("PreviousMasterFromEnv = %x, %v", got, err)
			}
		})
	}
}
