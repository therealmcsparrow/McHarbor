// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// failCatalogFor makes the primary-key query (and, with columns, the column read) fail for one table,
// the way a plugin table the catalog cannot describe fails on a live database.
func failCatalogFor(t *testing.T, table string, columns bool) {
	t.Helper()
	pk, ct := primaryKeyOf, columnTypesOf
	t.Cleanup(func() { primaryKeyOf, columnTypesOf = pk, ct })
	primaryKeyOf = func(ctx context.Context, database *sql.DB, driver db.Driver, name string) ([]string, error) {
		if name == table {
			return nil, errors.New("simulated catalog failure")
		}
		return pk(ctx, database, driver, name)
	}
	if columns {
		columnTypesOf = func(ctx context.Context, database *sql.DB, driver db.Driver, name string) ([]columnType, error) {
			if name == table {
				return nil, errors.New("simulated catalog failure")
			}
			return ct(ctx, database, driver, name)
		}
	}
}

// TestUnreadablePluginTableDoesNotStallTheSweep: a plugin table whose key cannot be read is skipped
// and reported (its cells still count toward the retire check), the rest of the sweep finishes, and
// a retiring key with no value left anywhere still retires after two clean sweeps.
func TestUnreadablePluginTableDoesNotStallTheSweep(t *testing.T) {
	for _, columns := range []bool{false, true} {
		e := newRekeyEnv(t)
		e.exec(itemsTable)
		e.exec(`CREATE TABLE plugin_demo_broken (id TEXT PRIMARY KEY, secret TEXT)`)
		failCatalogFor(t, "plugin_demo_broken", columns)
		oldKid := e.enc.ActiveKid()
		ids := []string{xid.New().String(), xid.New().String()}
		for _, id := range ids {
			e.exec(`INSERT INTO plugin_demo_items (id, token) VALUES (?, ?)`, id, e.seal("tok"))
		}
		e.exec(`INSERT INTO plugin_demo_broken (id, secret) VALUES ('b1', 'plain')`)

		newKid := e.rotate()
		e.tick()
		run := e.latest()
		if run.Status != RunDone {
			t.Fatalf("columns=%v: the run did not finish: %+v", columns, run)
		}
		for _, id := range ids {
			e.opensUnder(e.cell("plugin_demo_items", "token", id), newKid, "tok")
		}
		if run.Failed < 1 {
			t.Errorf("columns=%v: the unreadable table is not counted as failed: %+v", columns, run)
		}
		first, err := NewStore(e.db).firstFailedColumn(context.Background(), run.ID)
		if err != nil || !strings.HasPrefix(first, "plugin_demo_broken.") {
			t.Errorf("columns=%v: first failed column = %q, %v; want the unreadable table named", columns, first, err)
		}
		if !strings.Contains(e.log.String(), "plugin_demo_broken") {
			t.Errorf("columns=%v: the skip is not logged", columns)
		}

		// Nothing under the old key is left anywhere, so two clean follow-up sweeps ten minutes apart
		// retire it (the first sweep moved values, so it was not clean itself).
		e.clock = e.clock.Add(retireWindow + time.Minute)
		e.tick()
		if state, clean := e.keyState(oldKid); state != encryption.StateRetiring || !clean.Valid {
			t.Fatalf("columns=%v: after a sweep that found no value: %s clean=%v", columns, state, clean)
		}
		e.clock = e.clock.Add(retireWindow + time.Minute)
		e.tick()
		if state, _ := e.keyState(oldKid); state != encryption.StateRetired {
			t.Errorf("columns=%v: the old key is %s; one unreadable table must not hold retirement forever", columns, state)
		}
	}
}

// TestUnreadableTableWithOldKeyValueKeepsKey: a table whose key cannot be read but whose columns can
// still holds a value under the retiring key, so the census keeps the key retiring.
func TestUnreadableTableWithOldKeyValueKeepsKey(t *testing.T) {
	e := newRekeyEnv(t)
	e.exec(`CREATE TABLE plugin_demo_broken (id TEXT PRIMARY KEY, secret TEXT)`)
	failCatalogFor(t, "plugin_demo_broken", false)
	oldKid := e.enc.ActiveKid()
	e.exec(`INSERT INTO plugin_demo_broken (id, secret) VALUES ('b1', ?)`, e.seal("left"))
	e.rotate()
	e.tick()
	if run := e.latest(); run.Status != RunDone {
		t.Fatalf("the run did not finish: %+v", run)
	}
	if state, clean := e.keyState(oldKid); state != encryption.StateRetiring || clean.Valid {
		t.Errorf("old key = %s clean=%v; a value it still seals must hold it", state, clean)
	}
}

// TestPreviousMasterReportSurvivesUnreadableTable: the status answer does not fail on a table the
// catalog cannot describe; it names that table as blocking (fail safe), and a table whose key alone
// is unreadable is still scanned, so it clears once nothing there needs the previous master.
func TestPreviousMasterReportSurvivesUnreadableTable(t *testing.T) {
	e, _, _ := oldInstance(t)
	e.exec(`CREATE TABLE plugin_demo_broken (id TEXT PRIMARY KEY, secret TEXT)`)
	enc := changedMaster(t)
	rl := NewReloader(NewStore(e.db), enc, quiet())
	if err := rl.Boot(context.Background(), (&countingCheck{}).check); err != nil {
		t.Fatal(err)
	}
	w := NewRekeyer(NewStore(e.db), e.db, enc, quiet(), nil, nil)
	if err := startMasterChangeRun(context.Background(), w); err != nil {
		t.Fatal(err)
	}
	failCatalogFor(t, "plugin_demo_broken", false)
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	status := NewMasterStatus(e.db, enc, t.TempDir())
	report, err := status.PreviousMasterReport(context.Background())
	if err != nil || report.Needed {
		t.Fatalf("key-only failure: %+v, %v; want not needed once the readable tables are clean", report, err)
	}

	failCatalogFor(t, "plugin_demo_broken", true)
	report, err = status.PreviousMasterReport(context.Background())
	if err != nil || !report.Needed || !slices.Contains(report.Reasons, ReasonPreviousV1Values) || !strings.HasPrefix(report.BlockingColumn, "plugin_demo_broken") {
		t.Fatalf("unreadable table: %+v, %v; want needed, naming the table", report, err)
	}
}

// TestPostgresPrimaryKeyQueryStopsAtKeyColumns keeps the INCLUDE columns of a Postgres primary key out
// of the walk key: indkey lists them after the key columns, indnkeyatts counts only the key.
func TestPostgresPrimaryKeyQueryStopsAtKeyColumns(t *testing.T) {
	if !strings.Contains(primaryKeyQuery(db.DriverPostgres), "k.ord <= x.indnkeyatts") {
		t.Fatal("the Postgres primary-key query does not stop at indnkeyatts")
	}
}
