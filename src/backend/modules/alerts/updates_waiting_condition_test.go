// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
)

var updatesWaitingNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

type updatesWaitingFixture struct {
	t      *testing.T
	db     *sql.DB
	source *platformSource
	seq    int
}

func newUpdatesWaitingFixture(t *testing.T) *updatesWaitingFixture {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "uw.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	return &updatesWaitingFixture{
		t: t, db: database,
		source: &platformSource{db: database, now: func() time.Time { return updatesWaitingNow }},
	}
}

func (f *updatesWaitingFixture) policy(id string, enabled, autoRestart bool) {
	f.t.Helper()
	if _, err := f.db.Exec(`INSERT INTO update_policies (id, name, enabled, auto_restart) VALUES (?, ?, ?, ?)`,
		id, "policy-"+id, enabled, autoRestart); err != nil {
		f.t.Fatal(err)
	}
}

// history records one row for a container, hoursAgo before the fixed clock.
func (f *updatesWaitingFixture) history(policy, container, status, reason string, hoursAgo int) {
	f.t.Helper()
	f.historyAt(f.exec, "", "env1", policy, container, status, reason, updatesWaitingNow.Add(-time.Duration(hoursAgo)*time.Hour).Format(time.RFC3339))
}

type execer func(query string, args ...any) (sql.Result, error)

func (f *updatesWaitingFixture) exec(query string, args ...any) (sql.Result, error) {
	return f.db.Exec(query, args...)
}

// historyAt records one row with an explicit id (empty = next sequence number),
// environment and raw timestamp, through run so a bulk test can use a transaction.
func (f *updatesWaitingFixture) historyAt(run execer, id, env, policy, container, status, reason, executedAt string) {
	f.t.Helper()
	if id == "" {
		f.seq++
		id = fmt.Sprintf("h%08d", f.seq)
	}
	if _, err := run(`INSERT INTO update_history (id, policy_id, container, old_image, new_image, status,
		environment_id, reason, executed_at) VALUES (?, ?, ?, 'a', 'b', ?, ?, ?, ?)`,
		id, policy, container, status, env, reason, executedAt); err != nil {
		f.t.Fatal(err)
	}
}

func hoursAgoRFC3339(hours int) string {
	return updatesWaitingNow.Add(-time.Duration(hours) * time.Hour).Format(time.RFC3339)
}

func (f *updatesWaitingFixture) eval(minHours string) map[string]alerting.AlertObservation {
	f.t.Helper()
	params := map[string]string{}
	if minHours != "" {
		params["min_hours"] = minHours
	}
	obs, err := f.source.Evaluate(context.Background(), alerting.EvaluateRequest{ConditionKey: conditionUpdatesWaiting, Params: params})
	if err != nil {
		f.t.Fatal(err)
	}
	out := map[string]alerting.AlertObservation{}
	for _, o := range obs {
		out[o.SubjectID] = o
	}
	return out
}

func TestUpdatesWaitingHeldByCooldownIsActive(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("p1", true, true)
	f.history("p1", "web", "skipped", "cooldown", 1)
	o, ok := f.eval("")["p1"]
	if !ok || !o.Active {
		t.Fatalf("cooldown hold: %+v", o)
	}
	if o.Context["waiting"] != "1" || o.Context["reasons"] != "cooldown" {
		t.Fatalf("context = %+v", o.Context)
	}
}

func TestUpdatesWaitingHeldByScanGateIsActive(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("p1", true, true)
	f.history("p1", "web", "skipped", "scan_gate", 1)
	f.history("p1", "db", "skipped", "scan_failed", 1)
	o := f.eval("")["p1"]
	if !o.Active || o.Context["waiting"] != "2" || o.Context["reasons"] != "scan_failed, scan_gate" {
		t.Fatalf("scan hold: %+v", o)
	}
}

func TestUpdatesWaitingPulledNotRestartedIsActive(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("pullonly", true, false)
	f.history("pullonly", "web", "success", "pulled", 1)
	f.policy("restarting", true, true)
	f.history("restarting", "web", "success", "pulled", 1)
	got := f.eval("")
	if !got["pullonly"].Active {
		t.Fatalf("a pull-only policy that pulled must be waiting: %+v", got["pullonly"])
	}
	if got["restarting"].Active {
		t.Fatalf("a policy that restarts is not waiting on a pull row: %+v", got["restarting"])
	}
}

func TestUpdatesWaitingAllAppliedIsInactive(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("p1", true, true)
	f.history("p1", "web", "skipped", "cooldown", 5)
	f.history("p1", "web", "success", "updated", 1)
	f.history("p1", "db", "success", "updated", 2)
	o, ok := f.eval("")["p1"]
	if !ok || o.Active {
		t.Fatalf("applied updates must resolve: %+v ok=%v", o, ok)
	}
}

func TestUpdatesWaitingThresholdIsRespected(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("p1", true, true)
	// The target has been held since 30h ago; the newest row is only 1h old,
	// because every run records the hold again.
	f.history("p1", "web", "skipped", "cooldown", 30)
	f.history("p1", "web", "skipped", "cooldown", 6)
	f.history("p1", "web", "skipped", "cooldown", 1)
	if !f.eval("24")["p1"].Active {
		t.Fatal("held for 30h must fire at a 24h threshold")
	}
	if f.eval("48")["p1"].Active {
		t.Fatal("held for 30h must not fire at a 48h threshold")
	}
	if !f.eval("0")["p1"].Active {
		t.Fatal("zero fires immediately")
	}
}

func TestUpdatesWaitingDisabledPolicyIsIgnored(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("off", false, true)
	f.history("off", "web", "skipped", "cooldown", 1)
	if o, ok := f.eval("")["off"]; ok {
		t.Fatalf("a disabled policy must not be reported: %+v", o)
	}
}

// TestUpdatesWaitingNoPolicyIsDroppedUnderLargeHistory guards the false all-clear:
// a global row cap used to cut off every policy sorted after it, so the engine
// resolved their open alerts.
func TestUpdatesWaitingNoPolicyIsDroppedUnderLargeHistory(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	const policies, containers, runs = 30, 3, 70
	for p := 0; p < policies; p++ {
		f.policy(fmt.Sprintf("p%02d", p), true, true)
	}
	tx, err := f.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for p := 0; p < policies; p++ {
		id := fmt.Sprintf("p%02d", p)
		for c := 0; c < containers; c++ {
			for r := runs; r >= 1; r-- {
				f.historyAt(tx.Exec, "", "env1", id, fmt.Sprintf("c%d", c), "skipped", "cooldown", hoursAgo(r))
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	got := f.eval("")
	if len(got) != policies {
		t.Fatalf("observations = %d, want %d", len(got), policies)
	}
	for id, o := range got {
		if !o.Active || o.Context["waiting"] != "3" {
			t.Fatalf("%s: %+v", id, o)
		}
	}
}

func hoursAgo(hours int) string { return hoursAgoRFC3339(hours) }

func TestUpdatesWaitingTieOnExecutedAtIsBrokenByID(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("later-wins", true, true)
	at := hoursAgoRFC3339(1)
	f.historyAt(f.exec, "a1", "env1", "later-wins", "web", "success", "updated", at)
	f.historyAt(f.exec, "a2", "env1", "later-wins", "web", "skipped", "cooldown", at)
	f.policy("applied-wins", true, true)
	f.historyAt(f.exec, "b1", "env1", "applied-wins", "web", "skipped", "cooldown", at)
	f.historyAt(f.exec, "b2", "env1", "applied-wins", "web", "success", "updated", at)
	got := f.eval("")
	if !got["later-wins"].Active {
		t.Fatalf("the higher id is the newer row: %+v", got["later-wins"])
	}
	if got["applied-wins"].Active {
		t.Fatalf("the higher id is the newer row: %+v", got["applied-wins"])
	}
}

func TestUpdatesWaitingCountsSeveralTargetsOfOnePolicy(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("p1", true, true)
	f.history("p1", "web", "skipped", "cooldown", 2)
	f.history("p1", "db", "success", "updated", 2)
	f.history("p1", "cache", "skipped", "scan_gate", 2)
	o := f.eval("")["p1"]
	if !o.Active || o.Context["waiting"] != "2" || o.Context["containers"] != "cache, web" {
		t.Fatalf("targets: %+v", o)
	}
}

func TestUpdatesWaitingSeparatesTheSameNameInTwoEnvironments(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("p1", true, true)
	f.historyAt(f.exec, "", "env1", "p1", "web", "success", "updated", hoursAgoRFC3339(1))
	f.historyAt(f.exec, "", "env2", "p1", "web", "skipped", "cooldown", hoursAgoRFC3339(2))
	if o := f.eval("")["p1"]; !o.Active || o.Context["waiting"] != "1" {
		t.Fatalf("env2's hold must not be hidden by env1's update: %+v", o)
	}
	f.historyAt(f.exec, "", "env2", "p1", "web", "success", "updated", hoursAgoRFC3339(0))
	if o := f.eval("")["p1"]; o.Active {
		t.Fatalf("env2 updated since: %+v", o)
	}
}

func TestUpdatesWaitingPolicyWithoutHistoryIsReportedInactive(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("fresh", true, true)
	o, ok := f.eval("")["fresh"]
	if !ok || o.Active {
		t.Fatalf("a policy with no history must resolve, not vanish: %+v ok=%v", o, ok)
	}
}

func TestUpdatesWaitingIgnoresAHoldNothingRecordsAnyMore(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("old", true, true)
	f.history("old", "gone", "skipped", "cooldown", 31*24)
	f.policy("recent", true, true)
	f.history("recent", "web", "skipped", "cooldown", 29*24)
	got := f.eval("")
	if got["old"].Active {
		t.Fatalf("a hold older than 30 days must not keep the alert open: %+v", got["old"])
	}
	if !got["recent"].Active {
		t.Fatalf("a hold inside 30 days still counts: %+v", got["recent"])
	}
}

func TestUpdatesWaitingSkipsAnUnreadableTimestamp(t *testing.T) {
	f := newUpdatesWaitingFixture(t)
	f.policy("bad", true, true)
	f.historyAt(f.exec, "", "env1", "bad", "web", "skipped", "cooldown", "not a time")
	f.policy("mixed", true, true)
	f.historyAt(f.exec, "", "env1", "mixed", "web", "skipped", "cooldown", "not a time")
	f.historyAt(f.exec, "", "env1", "mixed", "db", "skipped", "cooldown", hoursAgoRFC3339(1))
	f.policy("sqlite", true, true)
	f.historyAt(f.exec, "", "env1", "sqlite", "web", "skipped", "cooldown", updatesWaitingNow.Add(-time.Hour).Format("2006-01-02 15:04:05"))
	got := f.eval("")
	if got["bad"].Active {
		t.Fatalf("an unreadable row must be skipped, not counted as now: %+v", got["bad"])
	}
	if !got["mixed"].Active || got["mixed"].Context["waiting"] != "1" {
		t.Fatalf("the readable row still counts: %+v", got["mixed"])
	}
	if !got["sqlite"].Active {
		t.Fatalf("the SQLite default timestamp form is readable: %+v", got["sqlite"])
	}
}
