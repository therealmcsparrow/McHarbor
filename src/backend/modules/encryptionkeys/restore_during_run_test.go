// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/quiesce"
)

// downgradeEnv is an install that ran v1 only, was backed up, switched to the ring and rotated, so a
// run is about to convert its v1 values; preSwitch is what the pre-switch backup holds.
type downgradeEnv struct {
	*rekeyEnv
	preSwitch map[string]string
}

func newDowngradeEnv(t *testing.T) *downgradeEnv {
	t.Helper()
	database, _ := migratedDB(t)
	enc := newEnc(t, masterA)
	e := &rekeyEnv{t: t, db: database, enc: enc, log: &bytes.Buffer{}, clock: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
	e.exec(itemsTable)
	pre := map[string]string{}
	for i := range 8 {
		id := fmt.Sprintf("row-%d", i)
		v1, err := enc.EncryptMaster("secret-" + id)
		if err != nil {
			t.Fatal(err)
		}
		e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, id, v1)
		pre[id] = v1
	}
	if _, err := createFirstRing(context.Background(), NewStore(database), enc); err != nil {
		t.Fatal(err)
	}
	e.w = e.worker()
	e.rotate()
	return &downgradeEnv{rekeyEnv: e, preSwitch: pre}
}

// restorePreSwitch writes what a full restore of the pre-switch backup leaves: no ring rows, no runs,
// and the v1 values byte for byte as they were.
func (d *downgradeEnv) restorePreSwitch() {
	d.t.Helper()
	err := db.TxContext(context.Background(), d.db, func(tx *sql.Tx) error {
		for _, q := range []string{`DELETE FROM encryption_rekey_progress`, `DELETE FROM encryption_rekey_runs`, `DELETE FROM encryption_keys`} {
			if _, err := tx.ExecContext(context.Background(), q); err != nil {
				return err
			}
		}
		for id, v := range d.preSwitch {
			if _, err := tx.ExecContext(context.Background(), `UPDATE plugin_demo_items SET token = ? WHERE id = ?`, v, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		d.t.Fatal(err)
	}
}

// assertEveryV1Readable checks the restored instance as it boots: no ring, master A only.
func (d *downgradeEnv) assertEveryV1Readable() {
	d.t.Helper()
	fresh := newEnc(d.t, masterA)
	for id, want := range d.preSwitch {
		got := d.cell("plugin_demo_items", "token", id)
		if got != want {
			d.t.Errorf("%s was rewritten to %.24s… after the restore; want the restored v1 value", id, got)
			continue
		}
		if plain, err := fresh.Decrypt(got); err != nil || plain != "secret-"+id {
			d.t.Errorf("%s does not open after the restore: %q, %v", id, plain, err)
		}
	}
}

// TestRestoreDuringRunLeavesV1Readable is the documented downgrade path with a run active: switch,
// rotate, then a full restore of the pre-switch backup lands between a batch's read and its write.
// The batch notices its run is gone, rolls back and stops, so every restored v1 value still opens.
func TestRestoreDuringRunLeavesV1Readable(t *testing.T) {
	d := newDowngradeEnv(t)
	restored := false
	d.w.beforeWrite = func(Rule) {
		if !restored {
			restored = true
			d.restorePreSwitch()
		}
	}
	err := d.w.Tick(context.Background())
	if !restored {
		t.Fatal("the run never reached a batch write")
	}
	if !errors.Is(err, ErrRunGone) {
		t.Errorf("Tick = %v; want ErrRunGone", err)
	}
	d.assertEveryV1Readable()
	// A later tick on the same (stale) worker finds no run and no ring rows to act on.
	if err := d.w.Tick(context.Background()); err != nil {
		t.Fatalf("a tick after the restore: %v", err)
	}
	d.assertEveryV1Readable()
}

// TestMaintenanceGateStopsTheRun: a restore closes the maintenance gate before it writes; a batch
// that read its page before the gate closed writes nothing, the run stops, and no tick runs while the
// gate stays closed, so the restore's writes are never followed by the worker's.
func TestMaintenanceGateStopsTheRun(t *testing.T) {
	d := newDowngradeEnv(t)
	t.Cleanup(quiesce.End)
	d.w.beforeWrite = func(Rule) { quiesce.Begin("instance-restore") }
	if err := d.w.Tick(context.Background()); !errors.Is(err, errQuiesced) {
		t.Fatalf("Tick = %v; want the run paused for maintenance", err)
	}
	// Nothing was written once the gate closed: a copy or restore reading now sees what it drained.
	d.assertEveryV1Readable()
	d.restorePreSwitch()
	d.w.beforeWrite = nil
	if err := d.w.Tick(context.Background()); err != nil {
		t.Fatalf("a tick while the gate is closed: %v", err)
	}
	d.assertEveryV1Readable()
}

// TestReloaderSkipsTicksWhileQuiesced: the 30 s ring reload does not run while the gate is closed,
// so a half-restored ring is never installed between the restore's commit and the restart.
func TestReloaderSkipsTicksWhileQuiesced(t *testing.T) {
	e := newRekeyEnv(t)
	rl := NewReloader(NewStore(e.db), e.enc, slog.New(slog.DiscardHandler))
	rl.interval = 5 * time.Millisecond
	t.Cleanup(quiesce.End)
	quiesce.Begin("instance-restore")
	if err := rl.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(60 * time.Millisecond)
	if err := rl.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	rl.mu.Lock()
	reloads := rl.reloads
	rl.mu.Unlock()
	if reloads != 0 {
		t.Fatalf("the reloader ran %d times while the maintenance gate was closed", reloads)
	}
}
