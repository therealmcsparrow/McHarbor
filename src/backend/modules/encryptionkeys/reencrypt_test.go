// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// rekeyEnv is one database with a ring, a worker on a fake clock, and the worker's log.
type rekeyEnv struct {
	t     *testing.T
	db    *sql.DB
	enc   *encryption.Service
	w     *Rekeyer
	log   *bytes.Buffer
	clock time.Time
}

func newRekeyEnv(t *testing.T) *rekeyEnv {
	t.Helper()
	database, _ := migratedDB(t)
	enc := newEnc(t, masterA)
	if _, err := createFirstRing(context.Background(), NewStore(database), enc); err != nil {
		t.Fatal(err)
	}
	e := &rekeyEnv{t: t, db: database, enc: enc, log: &bytes.Buffer{}, clock: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
	e.w = e.worker()
	return e
}

// worker returns a fresh Rekeyer over the same database, as a restarted node would build.
func (e *rekeyEnv) worker() *Rekeyer {
	w := NewRekeyer(NewStore(e.db), e.db, e.enc, slog.New(slog.NewTextHandler(e.log, nil)), nil, nil)
	w.batch, w.pause = 3, 0
	w.now = func() time.Time { return e.clock }
	return w
}

func (e *rekeyEnv) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.db.ExecContext(context.Background(), q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func (e *rekeyEnv) seal(plain string) string {
	e.t.Helper()
	v, err := e.enc.Encrypt(plain)
	if err != nil {
		e.t.Fatal(err)
	}
	return v
}

func (e *rekeyEnv) cell(table, col, id string) string {
	e.t.Helper()
	var v string
	q := `SELECT ` + col + ` FROM ` + table + ` WHERE id = ?` // SQL identifier: test constants
	if err := e.db.QueryRowContext(context.Background(), q, id).Scan(&v); err != nil {
		e.t.Fatalf("%s.%s %s: %v", table, col, id, err)
	}
	return v
}

// column returns every value a one-column query reads.
func (e *rekeyEnv) column(q string) []string {
	e.t.Helper()
	rows, err := e.db.QueryContext(context.Background(), q)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { db.CloseRows(rows) }()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *rekeyEnv) latest() *Run {
	e.t.Helper()
	r, err := NewStore(e.db).LatestRun(context.Background())
	if err != nil || r == nil {
		e.t.Fatalf("latest run: %v %v", r, err)
	}
	return r
}

func (e *rekeyEnv) rotate() string {
	e.t.Helper()
	kid, err := e.w.RotateDataKey(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	return kid
}

func (e *rekeyEnv) tick() {
	e.t.Helper()
	if err := e.w.Tick(context.Background()); err != nil {
		e.t.Fatal(err)
	}
}

func (e *rekeyEnv) keyState(kid string) (state string, cleanSince sql.NullString) {
	e.t.Helper()
	if err := e.db.QueryRowContext(context.Background(), `SELECT state, clean_since FROM encryption_keys WHERE kid = ?`, kid).Scan(&state, &cleanSince); err != nil {
		e.t.Fatal(err)
	}
	return state, cleanSince
}

// opensUnder asserts v is v2 under kid and opens to plain with one decrypt.
func (e *rekeyEnv) opensUnder(v, kid, plain string) {
	e.t.Helper()
	if got, format := encryption.KidOf(v); got != kid || format != "v2" {
		e.t.Errorf("value is %s under %q, want v2 under %q", format, got, kid)
		return
	}
	opened, err := e.enc.Decrypt(v)
	if err != nil || opened != plain {
		e.t.Errorf("value opens to %q (%v), want %q", opened, err, plain)
	}
}

const itemsTable = `CREATE TABLE plugin_demo_items (id TEXT PRIMARY KEY, token TEXT, blob TEXT, n INTEGER)`

// TestPluginDiscoveryFindsWholeCellValuesOnly checks which plugin tables and columns are found,
// that a composite key keeps its declared order, that a keyless SQLite table is walked by rowid,
// and that only a whole sealed cell is a candidate.
func TestPluginDiscoveryFindsWholeCellValuesOnly(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(itemsTable)
	e.exec(`CREATE TABLE plugin_demo_counts (id INTEGER PRIMARY KEY, secret TEXT)`)
	e.exec(`CREATE TABLE plugin_demo_pairs (a TEXT, b TEXT, v TEXT, PRIMARY KEY (b, a))`)
	e.exec(`CREATE TABLE plugin_demo_nokey (label TEXT, secret TEXT)`)
	e.exec(`CREATE TABLE notplugin_items (id TEXT PRIMARY KEY, token TEXT)`)

	disc, err := DiscoverPluginRules(context.Background(), e.db, db.DriverSQLite, Registry(), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Rule{}
	for _, r := range disc.Rules {
		got[r.Name()] = r
	}
	for _, want := range []string{"plugin_demo_items.token", "plugin_demo_items.blob", "plugin_demo_counts.secret"} {
		if _, ok := got[want]; !ok {
			t.Errorf("discovery missed %s (found %v)", want, disc.Rules)
		}
	}
	for _, not := range []string{"plugin_demo_items.id", "plugin_demo_items.n", "notplugin_items.token", "plugin_config.value_enc"} {
		if _, ok := got[not]; ok {
			t.Errorf("discovery should not list %s", not)
		}
	}
	if k := got["plugin_demo_counts.secret"].IntKeys; len(k) != 1 || !k[0] {
		t.Error("an INTEGER primary key should be marked as an integer key")
	}
	if k := got["plugin_demo_pairs.v"].Keys; len(k) != 2 || k[0] != "b" || k[1] != "a" {
		t.Errorf("composite key = %v, want [b a]: the declared key order, not the column order", k)
	}
	for _, not := range []string{"plugin_demo_pairs.a", "plugin_demo_pairs.b"} {
		if _, ok := got[not]; ok {
			t.Errorf("a key column must not be swept: %s", not)
		}
	}
	if k := got["plugin_demo_nokey.secret"].Keys; len(k) != 1 || k[0] != "rowid" {
		t.Errorf("a SQLite table without a primary key should be walked by rowid, got %v", k)
	}
	for _, s := range disc.Skipped {
		if strings.HasPrefix(s.Table, "plugin_demo_") {
			t.Errorf("no demo table should be skipped on SQLite: %v", s)
		}
	}

	v1, err := e.enc.EncryptMaster("p")
	if err != nil {
		t.Fatal(err)
	}
	rs := resealer{enc: e.enc, active: e.enc.ActiveKid()}
	cases := []struct {
		name        string
		cell        string
		changed     bool
		unconverted bool
	}{
		{"whole v1 cell", v1, true, false},
		{"whole cell with spaces around", "  " + v1 + "\n", true, false},
		{"current cell", e.seal("p"), false, false},
		{"plaintext", "hello", false, false},
		{"not a sealed value", "enc:nope", false, false},
		{"embedded in JSON", `{"k":"` + v1 + `"}`, false, true},
		{"embedded in text", "token " + v1, false, true},
		{"embedded current value", `{"k":"` + e.seal("p") + `"}`, false, false},
	}
	for _, c := range cases {
		r := rs.pluginCell(c.cell)
		if r.changed != c.changed || r.unconverted != c.unconverted || r.err != nil {
			t.Errorf("%s: changed=%v unconverted=%v err=%v, want changed=%v unconverted=%v", c.name, r.changed, r.unconverted, r.err, c.changed, c.unconverted)
		}
		if r.changed {
			e.opensUnder(r.value, e.enc.ActiveKid(), "p")
		}
	}
}

// TestPluginTableCellsReencrypted sweeps discovered plugin tables: whole cells move to the new
// key under a text, integer or composite key, an embedded value is counted, and it keeps the
// retiring key from its clean window.
func TestPluginTableCellsReencrypted(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(itemsTable)
	e.exec(`CREATE TABLE plugin_demo_counts (id INTEGER PRIMARY KEY, secret TEXT)`)
	e.exec(`CREATE TABLE plugin_demo_pairs (a TEXT, b TEXT, v TEXT, PRIMARY KEY (a, b))`)
	oldKid := e.enc.ActiveKid()
	for i := range 5 {
		e.exec(`INSERT INTO plugin_demo_items (id, token, blob, n) VALUES (?, ?, ?, ?)`, xid.New().String(), e.seal("tok"), "plain", i)
	}
	jsonID := xid.New().String()
	embedded := `{"k":"` + e.seal("deep") + `"}`
	e.exec(`INSERT INTO plugin_demo_items (id, token, blob, n) VALUES (?, ?, ?, 9)`, jsonID, e.seal("tok"), embedded)
	for range 4 {
		e.exec(`INSERT INTO plugin_demo_counts (secret) VALUES (?)`, e.seal("cnt"))
	}
	e.exec(`INSERT INTO plugin_demo_pairs (a, b, v) VALUES ('x', 'y', ?)`, e.seal("pair"))

	newKid := e.rotate()
	e.tick()

	tokens := e.column(`SELECT token FROM plugin_demo_items`)
	if len(tokens) != 6 {
		t.Fatalf("tokens = %d", len(tokens))
	}
	for _, v := range tokens {
		e.opensUnder(v, newKid, "tok")
	}
	var cnt string
	if err := e.db.QueryRowContext(context.Background(), `SELECT secret FROM plugin_demo_counts WHERE id = 4`).Scan(&cnt); err != nil {
		t.Fatal(err)
	}
	e.opensUnder(cnt, newKid, "cnt")
	if got := e.cell("plugin_demo_items", "blob", jsonID); got != embedded {
		t.Error("an embedded plugin value must be left as it is")
	}
	var pair string
	if err := e.db.QueryRowContext(context.Background(), `SELECT v FROM plugin_demo_pairs WHERE a = 'x' AND b = 'y'`).Scan(&pair); err != nil {
		t.Fatal(err)
	}
	e.opensUnder(pair, newKid, "pair")
	run := e.latest()
	if run.PluginUnconverted != 1 || run.SkippedTables != 0 || run.Failed != 0 || run.Done != 11 {
		t.Errorf("run = %+v, want 11 done, 1 unconverted, no skipped table", run)
	}
	if state, clean := e.keyState(oldKid); state != encryption.StateRetiring || clean.Valid {
		t.Errorf("old key = %s clean_since=%v; values it still seals must hold it retiring with no clean window", state, clean)
	}
}

// TestSweepResumesAfterCrash stops a run mid-way, restarts a fresh worker, and checks the run
// finishes from its saved position with every value sealed exactly once under the new key.
func TestSweepResumesAfterCrash(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(itemsTable)
	ids := make([]string, 10)
	for i := range ids {
		ids[i] = xid.New().String()
		e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, ids[i], e.seal("tok-"+ids[i]))
	}
	newKid := e.rotate()

	ctx, cancel := context.WithCancel(context.Background())
	batches := 0
	e.w.afterBatch = func(r Rule) {
		if r.Table == "plugin_demo_items" {
			batches++
			if batches == 2 {
				cancel()
			}
		}
	}
	if err := e.w.Tick(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("crashed tick = %v, want context.Canceled", err)
	}
	moved := 0
	for _, id := range ids {
		if kid, _ := encryption.KidOf(e.cell("plugin_demo_items", "token", id)); kid == newKid {
			moved++
		}
	}
	if moved != 6 {
		t.Fatalf("moved before the crash = %d, want 6 (two batches of 3)", moved)
	}
	if run := e.latest(); run.Status != RunRunning {
		t.Fatalf("crashed run status = %s, want running", run.Status)
	}

	restarted := e.worker()
	resumedBatches := 0
	restarted.afterBatch = func(r Rule) {
		if r.Table == "plugin_demo_items" {
			resumedBatches++
		}
	}
	if err := restarted.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if resumedBatches != 2 {
		t.Errorf("the restarted worker walked %d batches, want 2: it must resume after the saved row, not start over", resumedBatches)
	}
	for _, id := range ids {
		e.opensUnder(e.cell("plugin_demo_items", "token", id), newKid, "tok-"+id)
	}
	run := e.latest()
	if run.Status != RunDone || run.Done != 10 || run.Failed != 0 {
		t.Errorf("resumed run = %+v, want done with 10 moved", run)
	}
}

// TestCompareAndSwapKeepsConcurrentWrite changes a row between the sweep's read and its write
// and checks the concurrent value survives, with the retiring key kept out of its clean window.
func TestCompareAndSwapKeepsConcurrentWrite(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(itemsTable)
	oldKid := e.enc.ActiveKid()
	a, b := xid.New().String(), xid.New().String()
	e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, a, e.seal("a"))
	e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, b, e.seal("b"))
	stale := e.seal("written by a node that has not reloaded")
	newKid := e.rotate()

	once := sync.Once{}
	e.w.beforeWrite = func(r Rule) {
		if r.Table == "plugin_demo_items" && r.Value == "token" {
			once.Do(func() { e.exec(`UPDATE plugin_demo_items SET token = ? WHERE id = ?`, stale, a) })
		}
	}
	e.tick()

	if got := e.cell("plugin_demo_items", "token", a); got != stale {
		t.Error("the sweep overwrote a concurrent write")
	}
	e.opensUnder(e.cell("plugin_demo_items", "token", b), newKid, "b")
	if run := e.latest(); run.Done != 1 {
		t.Errorf("done = %d, want 1 (the concurrent row is not counted)", run.Done)
	}
	if state, clean := e.keyState(oldKid); state != encryption.StateRetiring || clean.Valid {
		t.Errorf("old key = %s clean_since=%v; the stale write must keep it retiring", state, clean)
	}
}

// TestFailedRowSkippedAndCounted puts an unopenable value between good ones and checks it is
// left alone, counted, and logged by table, column and row only.
func TestFailedRowSkippedAndCounted(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(itemsTable)
	oldKid := e.enc.ActiveKid()
	good1, bad, good2 := xid.New().String(), xid.New().String(), xid.New().String()
	broken := "enc:v2:" + oldKid + ":QUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFB"
	e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, good1, e.seal("first-plain"))
	e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, bad, broken)
	e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, good2, e.seal("second-plain"))
	newKid := e.rotate()
	e.tick()

	e.opensUnder(e.cell("plugin_demo_items", "token", good1), newKid, "first-plain")
	e.opensUnder(e.cell("plugin_demo_items", "token", good2), newKid, "second-plain")
	if got := e.cell("plugin_demo_items", "token", bad); got != broken {
		t.Error("a failed row must keep its value")
	}
	run := e.latest()
	if run.Failed != 1 || run.Done != 2 || run.Status != RunDone {
		t.Errorf("run = %+v, want 2 done and 1 failed", run)
	}
	logged := e.log.String()
	if !strings.Contains(logged, "plugin_demo_items") || !strings.Contains(logged, bad) {
		t.Errorf("the failed row is not logged by table and row: %s", logged)
	}
	for _, secret := range []string{broken, "QUFBQUFB", "first-plain", "second-plain"} {
		if strings.Contains(logged, secret) {
			t.Errorf("the log carries a value: %q", secret)
		}
	}
}

// TestRetireNeedsTwoCleanSweeps walks a retiring key through its window: a sweep that moved
// values is not clean, the first sweep that finds nothing opens the window, a sweep inside ten
// minutes does not retire, a stale write found later closes the window again, and only two
// sweeps that each found nothing, ten minutes apart, retire the key.
func TestRetireNeedsTwoCleanSweeps(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(itemsTable)
	oldKid := e.enc.ActiveKid()
	e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, xid.New().String(), e.seal("one"))
	stale := e.seal("late write")
	e.rotate()
	expect := func(step, wantState string, wantWindow bool) {
		t.Helper()
		state, clean := e.keyState(oldKid)
		if state != wantState || clean.Valid != wantWindow {
			t.Fatalf("%s: key is %s with clean_since=%v, want %s with window=%v", step, state, clean, wantState, wantWindow)
		}
	}

	e.tick()
	expect("the rotation sweep moved a value", encryption.StateRetiring, false)

	e.clock = e.clock.Add(10 * time.Minute)
	e.tick()
	if run := e.latest(); run.Reason != ReasonFollowUp {
		t.Fatalf("no follow-up sweep ran (%s)", run.Reason)
	}
	expect("the first sweep that found nothing", encryption.StateRetiring, true)

	e.clock = e.clock.Add(time.Minute)
	if _, err := e.w.StartRun(context.Background(), ReasonManual); err != nil {
		t.Fatal(err)
	}
	e.tick()
	expect("a second clean sweep inside ten minutes", encryption.StateRetiring, true)

	e.clock = e.clock.Add(5 * time.Minute)
	e.tick()
	if run := e.latest(); run.Reason != ReasonManual {
		t.Fatalf("a follow-up started before ten minutes passed (%s)", run.Reason)
	}

	e.clock = e.clock.Add(5 * time.Minute)
	e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, xid.New().String(), stale)
	e.tick()
	if run := e.latest(); run.Reason != ReasonFollowUp {
		t.Fatalf("no follow-up sweep ran (%s)", run.Reason)
	}
	expect("a sweep that found a late write", encryption.StateRetiring, false)

	e.clock = e.clock.Add(10 * time.Minute)
	e.tick()
	expect("the next sweep that found nothing", encryption.StateRetiring, true)

	e.clock = e.clock.Add(10 * time.Minute)
	e.tick()
	expect("two sweeps that found nothing, ten minutes apart", encryption.StateRetired, false)
	if _, err := e.enc.Decrypt(stale); err != nil {
		t.Errorf("a retired key must still open old values (backups): %v", err)
	}
}

// TestVaultValuesResealedAsV2a moves vault values to v2a bound to their secret, refuses a v2
// value found in a vault row, and checks a re-sealed value does not open for another secret.
func TestVaultValuesResealedAsV2a(t *testing.T) {
	e := newRekeyEnv(t)
	s1, s2, ver := xid.New().String(), xid.New().String(), xid.New().String()
	v1, err := e.enc.EncryptMaster("vault-one")
	if err != nil {
		t.Fatal(err)
	}
	v1Old, err := e.enc.EncryptMaster("vault-old")
	if err != nil {
		t.Fatal(err)
	}
	pasted := e.seal("pasted")
	e.exec(`PRAGMA foreign_keys = OFF`)
	for _, s := range []struct{ id, value string }{{s1, v1}, {s2, pasted}} {
		e.exec(`INSERT INTO secrets (id, name, scope_key, value, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
			s.id, "S_"+s.id, "global:"+s.id, s.value, "2026-12-17T00:00:00Z", "2026-12-17T00:00:00Z")
	}
	e.exec(`INSERT INTO secret_versions (id, secret_id, version, value) VALUES (?, ?, 1, ?)`, ver, s1, v1Old)

	if _, err := e.w.StartRun(context.Background(), ReasonManual); err != nil {
		t.Fatal(err)
	}
	e.tick()

	active := e.enc.ActiveKid()
	for _, c := range []struct{ table, id, plain string }{{"secrets", s1, "vault-one"}, {"secret_versions", ver, "vault-old"}} {
		got := e.cell(c.table, "value", c.id)
		if kid, format := encryption.KidOf(got); kid != active || format != "v2a" {
			t.Errorf("%s: %s under %q, want v2a under the active key", c.table, format, kid)
		}
		if opened, err := e.enc.DecryptWithAAD(got, "secret:"+s1); err != nil || opened != c.plain {
			t.Errorf("%s: opens to %q (%v), want %q", c.table, opened, err, c.plain)
		}
		if _, err := e.enc.DecryptWithAAD(got, "secret:"+s2); err == nil {
			t.Errorf("%s: a vault value opened for another secret", c.table)
		}
	}
	if got := e.cell("secrets", "value", s2); got != pasted {
		t.Error("a v2 value in a vault row must not be sealed into vault data")
	}
	if run := e.latest(); run.Failed != 1 || run.Done != 2 {
		t.Errorf("run = %+v, want 2 done and the pasted v2 value failed", run)
	}
}

// TestRotateDataKeyOneActive rotates repeatedly and concurrently and checks exactly one data key
// is active, the ring seals under it, and every earlier key is kept as retiring.
func TestRotateDataKeyOneActive(t *testing.T) {
	e := newRekeyEnv(t)
	first := e.enc.ActiveKid()
	k1 := e.rotate()
	k2 := e.rotate()
	if k1 == first || k2 == k1 {
		t.Fatal("rotation reused a kid")
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.worker().RotateDataKey(context.Background()); err != nil {
				t.Logf("concurrent rotation refused: %v", err)
			}
		}()
	}
	wg.Wait()

	if n := activeCount(t, e.db, encryption.KindData); n != 1 {
		t.Fatalf("active data keys = %d, want 1", n)
	}
	var dbActive string
	if err := e.db.QueryRowContext(context.Background(), `SELECT kid FROM encryption_keys WHERE kind = 'data' AND state = 'active'`).Scan(&dbActive); err != nil {
		t.Fatal(err)
	}
	if err := (NewReloader(NewStore(e.db), e.enc, quiet())).Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.enc.ActiveKid() != dbActive {
		t.Errorf("ring seals under %s, database active is %s", e.enc.ActiveKid(), dbActive)
	}
	for _, kid := range []string{first, k1} {
		if state, _ := e.keyState(kid); state != encryption.StateRetiring {
			t.Errorf("earlier key %s is %s, want retiring", kid, state)
		}
	}
	if n := activeCount(t, e.db, encryption.KindHMAC); n != 1 {
		t.Errorf("rotation touched the hmac key: %d active", n)
	}
}

// TestPluginCompositeKeyTableReencrypted sweeps a plugin table keyed on two columns, shaped like
// the podman kube specs table, across several batches that cross a key boundary, and a keyless
// table by rowid.
func TestPluginCompositeKeyTableReencrypted(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(`CREATE TABLE plugin_addon_demo_kube_specs (
		environment_id TEXT NOT NULL,
		pod_name       TEXT NOT NULL,
		yaml_enc       TEXT NOT NULL,
		updated_at     TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (environment_id, pod_name))`)
	e.exec(`CREATE TABLE plugin_demo_nokey (label TEXT, secret TEXT)`)
	type spec struct{ env, pod string }
	var specs []spec
	for _, env := range []string{"env-a", "env-b", "env-c"} {
		for _, pod := range []string{"api", "db", "web"} {
			specs = append(specs, spec{env, pod})
			e.exec(`INSERT INTO plugin_addon_demo_kube_specs (environment_id, pod_name, yaml_enc) VALUES (?, ?, ?)`, env, pod, e.seal("yaml:"+env+"/"+pod))
		}
	}
	for i := range 4 {
		e.exec(`INSERT INTO plugin_demo_nokey (label, secret) VALUES (?, ?)`, "same-label", e.seal("nokey-"+string(rune('0'+i))))
	}
	newKid := e.rotate()
	e.tick()

	for _, s := range specs {
		var v string
		if err := e.db.QueryRowContext(context.Background(),
			`SELECT yaml_enc FROM plugin_addon_demo_kube_specs WHERE environment_id = ? AND pod_name = ?`, s.env, s.pod).Scan(&v); err != nil {
			t.Fatal(err)
		}
		e.opensUnder(v, newKid, "yaml:"+s.env+"/"+s.pod)
	}
	for i, v := range e.column(`SELECT secret FROM plugin_demo_nokey ORDER BY rowid`) {
		e.opensUnder(v, newKid, "nokey-"+string(rune('0'+i)))
	}
	run := e.latest()
	if run.Done != 13 || run.Failed != 0 || run.SkippedTables != 0 {
		t.Errorf("run = %+v, want 13 done and nothing skipped", run)
	}
}

// TestRotateDataKeyReturnsKidWhenReloadFails checks a rotation whose commit succeeded but whose
// ring reload failed still returns the new kid with the error, so a caller does not rotate again.
func TestRotateDataKeyReturnsKidWhenReloadFails(t *testing.T) {
	e := newRekeyEnv(t)
	boom := errors.New("ring read failed")
	e.w.keys = func(context.Context) ([]encryption.WrappedKey, error) { return nil, boom }
	kid, err := e.w.RotateDataKey(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the reload failure", err)
	}
	if kid == "" {
		t.Fatal("a committed rotation must return its kid with the error")
	}
	if state, _ := e.keyState(kid); state != encryption.StateActive {
		t.Errorf("returned kid is %s in the database, want active", state)
	}
}

// TestUnknownKidCountedWithoutReloadPerCell puts values under a kid no ring knows and checks they
// are counted as failed with the unknown-key reason and never trigger a ring reload per cell.
func TestUnknownKidCountedWithoutReloadPerCell(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(itemsTable)
	reloads := 0
	e.enc.SetReloader(func(context.Context) error { reloads++; return nil })
	for range 3 {
		e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, xid.New().String(), "enc:v2:"+xid.New().String()+":QUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFB")
	}
	good := xid.New().String()
	e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, good, e.seal("ok"))
	newKid := e.rotate()
	e.tick()

	if reloads != 0 {
		t.Errorf("the sweep reloaded the ring %d times for unknown kids, want none per cell", reloads)
	}
	e.opensUnder(e.cell("plugin_demo_items", "token", good), newKid, "ok")
	if run := e.latest(); run.Failed != 3 || run.Done != 1 {
		t.Errorf("run = %+v, want 3 failed and 1 done", run)
	}
	if !strings.Contains(e.log.String(), "unknown key id") {
		t.Error("an unknown kid is not logged with its reason")
	}
}
