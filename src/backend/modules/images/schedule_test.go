// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package images

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

func newScheduleDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "images.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() }) //nolint:errcheck // test teardown
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, id := range []string{"env-test", "env-b"} {
		if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES (?, ?)`, id, id); err != nil {
			t.Fatalf("seed environment: %v", err)
		}
	}
	return database
}

func TestScheduleTableIsLedgeredToTheModule(t *testing.T) {
	database := newScheduleDB(t)
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE name = ?`, "images/182_image_cleanup_schedules.sql").Scan(&n); err != nil || n != 1 {
		t.Fatalf("ledger rows = %d, err %v; want the module-owned migration exactly once", n, err)
	}
}

func TestScheduleSaveValidatesAndDefaults(t *testing.T) {
	store := NewScheduleStore(newScheduleDB(t))
	ctx := context.Background()

	if _, err := store.Save(ctx, "env-test", ScheduleInput{Enabled: true, Cron: "not a cron"}); !errors.Is(err, ErrInvalidCron) {
		t.Fatalf("a bad cron: err = %v, want ErrInvalidCron", err)
	}
	if _, err := store.Save(ctx, "env-test", ScheduleInput{Enabled: true, Cron: "0 3 * * 0", OlderThanDays: -2}); !errors.Is(err, ErrInvalidPruneOptions) {
		t.Fatalf("negative days: err = %v, want ErrInvalidPruneOptions", err)
	}
	s, err := store.Save(ctx, "env-test", ScheduleInput{Enabled: true, Cron: "0 3 * * 0", KeepLabels: []string{" keep ", "keep", "a=b"}})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if s.OlderThanDays != 14 {
		t.Errorf("OlderThanDays = %d, want the default 14 (a schedule never means any age)", s.OlderThanDays)
	}
	if len(s.KeepLabels) != 2 || s.KeepLabels[0] != "keep" || s.KeepLabels[1] != "a=b" {
		t.Errorf("KeepLabels = %v, want trimmed and de-duplicated", s.KeepLabels)
	}
	if s.NextRunAt == "" {
		t.Error("an enabled schedule needs a next run")
	}
}

func TestScheduleCRUD(t *testing.T) {
	store := NewScheduleStore(newScheduleDB(t))
	ctx := context.Background()

	if got, err := store.Get(ctx, "env-test"); err != nil || got != nil {
		t.Fatalf("Get before save = %v, %v; want nil, nil", got, err)
	}
	first, err := store.Save(ctx, "env-test", ScheduleInput{Enabled: true, Cron: "0 3 * * 0", OlderThanDays: 30, DanglingOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Save(ctx, "env-test", ScheduleInput{Enabled: false, Cron: "15 4 * * *", OlderThanDays: 7})
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Errorf("a second save must update the environment's one schedule, got a new id")
	}
	if second.Enabled || second.Cron != "15 4 * * *" || second.OlderThanDays != 7 || second.DanglingOnly || second.NextRunAt != "" {
		t.Errorf("update not applied: %+v", second)
	}
	ok, err := store.Delete(ctx, "env-test")
	if err != nil || !ok {
		t.Fatalf("delete = %v, %v", ok, err)
	}
	again, err := store.Delete(ctx, "env-test")
	if err != nil {
		t.Fatalf("second delete: %v", err)
	}
	if again {
		t.Error("deleting a missing schedule reported success")
	}
}

type recordedAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
	users   []string
}

func (r *recordedAudit) RecordContext(_ context.Context, userID, _ string, e audit.Entry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, e)
	r.users = append(r.users, userID)
	return nil
}

type runnerFixture struct {
	db     *sql.DB
	store  *ScheduleStore
	daemon *fakeDaemon
	runner *ScheduleRunner
	audit  *recordedAudit
	leader bool
}

func newRunnerFixture(t *testing.T, d *fakeDaemon) *runnerFixture {
	t.Helper()
	database := newScheduleDB(t)
	svc := newPruneService(t, d)
	f := &runnerFixture{db: database, store: NewScheduleStore(database), daemon: d, audit: &recordedAudit{}, leader: true}
	f.runner = NewScheduleRunner(f.store, svc, f.audit, func(context.Context) bool { return f.leader }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	f.runner.now = func() time.Time { return d.now }
	f.store.now = func() time.Time { return d.now }
	return f
}

// dueAt makes the schedule on env-test due now by moving its next run into the past.
func (f *runnerFixture) dueAt(t *testing.T, in ScheduleInput) {
	t.Helper()
	if _, err := f.store.Save(context.Background(), "env-test", in); err != nil {
		t.Fatal(err)
	}
	past := f.daemon.now.Add(-time.Minute).UTC().Format(time.RFC3339)
	if _, err := f.db.Exec(`UPDATE image_cleanup_schedules SET next_run_at = ?`, past); err != nil {
		t.Fatal(err)
	}
}

func twoImages() []fakeImage {
	return []fakeImage{
		{ID: "sha256:stale", Tags: []string{"old:1"}, AgeDays: 40, Size: 100},
		{ID: "sha256:fresh", Tags: []string{"new:1"}, AgeDays: 2, Size: 50},
		{ID: "sha256:kept", Tags: []string{"kept:1"}, AgeDays: 40, Size: 25, Labels: map[string]string{"keep": "1"}},
	}
}

func TestScheduledRunRemovesOnlyMatchesAndRecordsTheResult(t *testing.T) {
	f := newRunnerFixture(t, &fakeDaemon{images: twoImages()})
	f.dueAt(t, ScheduleInput{Enabled: true, Cron: "0 3 * * *", OlderThanDays: 14, KeepLabels: []string{"keep"}})

	f.runner.Tick(context.Background())
	f.runner.Wait()

	if got := f.daemon.removedIDs(); !sortedEqual(got, []string{"sha256:stale"}) {
		t.Fatalf("removed %v, want only the old unlabelled image", got)
	}
	s, err := f.store.Get(context.Background(), "env-test")
	if err != nil || s == nil {
		t.Fatalf("get: %v %v", s, err)
	}
	if s.LastRunAt == "" || s.LastResult == nil || s.LastResult.Removed != 1 || s.LastResult.BytesFreed != 100 {
		t.Fatalf("result not recorded: %+v", s.LastResult)
	}
	if s.NextRunAt <= f.daemon.now.UTC().Format(time.RFC3339) {
		t.Errorf("next run %q was not moved into the future", s.NextRunAt)
	}
	if len(f.audit.entries) != 1 || f.audit.entries[0].Action != "images.prune_scheduled" || f.audit.users[0] != "system" ||
		f.audit.entries[0].EnvironmentID != "env-test" || !strings.Contains(f.audit.entries[0].Details, "1") {
		t.Fatalf("audit %+v users %v, want one images.prune_scheduled entry by the system actor with counts", f.audit.entries, f.audit.users)
	}
}

func TestScheduledRunRecordsRefusedImagesForTheStatusError(t *testing.T) {
	d := &fakeDaemon{images: twoImages(), failRemove: map[string]bool{"sha256:stale": true}}
	f := newRunnerFixture(t, d)
	f.dueAt(t, ScheduleInput{Enabled: true, Cron: "0 3 * * *", OlderThanDays: 14})

	f.runner.Tick(context.Background())
	f.runner.Wait()

	s, err := f.store.Get(context.Background(), "env-test")
	if err != nil {
		t.Fatal(err)
	}
	if s == nil || s.LastResult == nil || len(s.LastResult.Errors) == 0 || !strings.Contains(s.LastResult.Errors[0], "conflict") {
		t.Fatalf("the daemon's refusal was not kept: %+v", s)
	}
}

func TestScheduledRunFailureIsRecordedNotLost(t *testing.T) {
	d := &fakeDaemon{images: twoImages(), failList: true}
	f := newRunnerFixture(t, d)
	f.dueAt(t, ScheduleInput{Enabled: true, Cron: "0 3 * * *", OlderThanDays: 14})

	f.runner.Tick(context.Background())
	f.runner.Wait()

	s, err := f.store.Get(context.Background(), "env-test")
	if err != nil {
		t.Fatal(err)
	}
	if s == nil || s.LastResult == nil || s.LastResult.Error == "" {
		t.Fatalf("a failed run left no error: %+v", s)
	}
	if len(d.removedIDs()) != 0 {
		t.Errorf("removed %v on a failed run", d.removedIDs())
	}
}

func TestRunnerLeavesDisabledNotDueAndFollowerSchedulesAlone(t *testing.T) {
	f := newRunnerFixture(t, &fakeDaemon{images: twoImages()})
	f.dueAt(t, ScheduleInput{Enabled: true, Cron: "0 3 * * *", OlderThanDays: 14})

	f.leader = false
	f.runner.Tick(context.Background())
	f.runner.Wait()
	if len(f.daemon.removedIDs()) != 0 {
		t.Fatal("a non-leader node ran the cleanup")
	}

	f.leader = true
	if _, err := f.db.Exec(`UPDATE image_cleanup_schedules SET enabled = 0`); err != nil {
		t.Fatal(err)
	}
	f.runner.Tick(context.Background())
	f.runner.Wait()
	if len(f.daemon.removedIDs()) != 0 {
		t.Fatal("a disabled schedule ran")
	}

	future := f.daemon.now.Add(time.Hour).UTC().Format(time.RFC3339)
	if _, err := f.db.Exec(`UPDATE image_cleanup_schedules SET enabled = 1, next_run_at = ?`, future); err != nil {
		t.Fatal(err)
	}
	f.runner.Tick(context.Background())
	f.runner.Wait()
	if len(f.daemon.removedIDs()) != 0 {
		t.Fatal("a schedule that is not due ran")
	}
}

func TestRunnerFiresADueScheduleOnlyOnce(t *testing.T) {
	f := newRunnerFixture(t, &fakeDaemon{images: twoImages()})
	f.dueAt(t, ScheduleInput{Enabled: true, Cron: "0 3 * * *", OlderThanDays: 14})

	ctx := context.Background()
	due, err := f.store.due(ctx, f.daemon.now)
	if err != nil || len(due) != 1 {
		t.Fatalf("due = %v, %v; want the one schedule", due, err)
	}
	// Two nodes (or two ticks) read the same schedule with the same old next_run_at.
	first, err := f.store.claim(ctx, due[0], f.daemon.now)
	if err != nil || !first {
		t.Fatalf("first claim = %v, %v; want true", first, err)
	}
	second, err := f.store.claim(ctx, due[0], f.daemon.now)
	if err != nil {
		t.Fatal(err)
	}
	if second {
		t.Fatal("a second claim of the same due time succeeded, so it would run twice")
	}

	f.runner.Tick(context.Background())
	f.runner.Wait()
	if len(f.audit.entries) != 0 {
		t.Fatalf("a claimed schedule ran again: %d runs", len(f.audit.entries))
	}
}

type heldGate struct{ held bool }

func (g *heldGate) InMaintenance(context.Context, string) bool { return g.held }

func TestRunnerSkipsAHeldEnvironmentAndDoesNotMakeItUpLater(t *testing.T) {
	f := newRunnerFixture(t, &fakeDaemon{images: twoImages()})
	gate := &heldGate{held: true}
	SetMaintenanceGate(gate)
	t.Cleanup(func() { SetMaintenanceGate(nil) })
	f.dueAt(t, ScheduleInput{Enabled: true, Cron: "0 3 * * *", OlderThanDays: 14})

	f.runner.Tick(context.Background())
	f.runner.Wait()

	if len(f.daemon.removedIDs()) != 0 {
		t.Fatalf("an environment in maintenance had images removed: %v", f.daemon.removedIDs())
	}
	s, err := f.store.Get(context.Background(), "env-test")
	if err != nil || s == nil || s.LastResult == nil || s.LastResult.Skipped != skippedMaintenance {
		t.Fatalf("the skipped run was not recorded: %+v (%v)", s, err)
	}
	if s.NextRunAt <= f.daemon.now.UTC().Format(time.RFC3339) {
		t.Fatalf("next run %q was not advanced", s.NextRunAt)
	}

	gate.held = false
	f.runner.Tick(context.Background())
	f.runner.Wait()
	if len(f.daemon.removedIDs()) != 0 {
		t.Fatal("the held run was made up after maintenance ended")
	}
}

func TestScheduleRefusesTooShortIntervalsAndNonEnvironments(t *testing.T) {
	store := NewScheduleStore(newScheduleDB(t))
	ctx := context.Background()

	if _, err := store.Save(ctx, "env-test", ScheduleInput{Enabled: true, Cron: "*/5 * * * *"}); !errors.Is(err, ErrIntervalTooShort) {
		t.Errorf("every 5 minutes: err = %v, want ErrIntervalTooShort", err)
	}
	if _, err := store.Save(ctx, "env-test", ScheduleInput{Enabled: true, Cron: "0,10 3 * * *"}); !errors.Is(err, ErrIntervalTooShort) {
		t.Errorf("two runs 10 minutes apart: err = %v, want ErrIntervalTooShort", err)
	}
	if _, err := store.Save(ctx, "env-test", ScheduleInput{Enabled: true, Cron: "*/15 * * * *"}); err != nil {
		t.Errorf("every 15 minutes is the minimum and must pass: %v", err)
	}
	if _, err := store.Save(ctx, "a-kubernetes-cluster-id", ScheduleInput{Enabled: true, Cron: "0 3 * * 0"}); !errors.Is(err, ErrUnknownEnvironment) {
		t.Errorf("an id with no environments row (a Kubernetes cluster): err = %v, want ErrUnknownEnvironment", err)
	}
}

func TestScheduleAcceptsALeapDayOnlyCron(t *testing.T) {
	store := NewScheduleStore(newScheduleDB(t))
	s, err := store.Save(context.Background(), "env-test", ScheduleInput{Enabled: true, Cron: "0 3 29 2 *"})
	if err != nil {
		t.Fatalf("a leap-day cron is rare, not frequent: %v", err)
	}
	next, perr := time.Parse(time.RFC3339, s.NextRunAt)
	if perr != nil || next.Local().Day() != 29 || next.Local().Month() != time.February {
		t.Fatalf("next run %q (%v), want a 29 February", s.NextRunAt, perr)
	}
	if time.Until(next) < time.Hour {
		t.Fatalf("next run %q is not a real future leap day", s.NextRunAt)
	}
}

func TestScheduleRefusesACronThatNeverFires(t *testing.T) {
	store := NewScheduleStore(newScheduleDB(t))
	ctx := context.Background()
	for _, spec := range []string{"* * 31 2 *", "0 0 30 2 *"} {
		if _, err := store.Save(ctx, "env-test", ScheduleInput{Enabled: true, Cron: spec}); !errors.Is(err, ErrNeverRuns) {
			t.Errorf("%q: err = %v, want ErrNeverRuns", spec, err)
		}
		if got := nextRun(true, spec, time.Now()); got != "" {
			t.Errorf("%q: nextRun = %q, want no next run instead of a one-minute fallback", spec, got)
		}
	}
	if s, err := store.Save(ctx, "env-test", ScheduleInput{Enabled: false, Cron: "0 0 30 2 *"}); err != nil || s.NextRunAt != "" {
		t.Errorf("a disabled schedule is stored without a next run: %v %v", s, err)
	}
}

func TestNextWithinKeepsTheRepeatedHourOnADSTFallBackDay(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Skipf("no tz database: %v", err)
	}
	old := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = old })

	from := time.Date(2026, 10, 25, 0, 0, 0, 0, loc) // the clocks go back from 03:00 to 02:00
	next, ok := nextWithin("30 23 25 10 *", from, 1)
	if !ok || next.Hour() != 23 || next.Minute() != 30 || next.Day() != 25 || next.Year() != 2026 {
		t.Fatalf("next = %v (%v), want 23:30 on 25 October 2026, not the next year's", next, ok)
	}
}

func TestRunnerStartStopsWithItsContext(t *testing.T) {
	f := newRunnerFixture(t, &fakeDaemon{})
	ctx, cancel := context.WithCancel(context.Background())
	f.runner.Start(ctx)
	cancel()
	done := make(chan struct{})
	go func() { f.runner.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the runner goroutine outlived its context")
	}
}
