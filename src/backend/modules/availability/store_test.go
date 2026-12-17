// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/db"
)

var t0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func newTestDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "a.db")+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"e1", "e2"} {
		if _, err := database.Exec(`INSERT INTO environments (id, name) VALUES (?, ?)`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	return database
}

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func ctr(name string) Subject {
	return Subject{EnvironmentID: "e1", Type: SubjectContainer, ID: name, Name: name, InstanceID: "id-" + name}
}

func countRows(t *testing.T, database *sql.DB, where string, args ...any) int {
	t.Helper()
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM availability_spans WHERE `+where, args...).Scan(&n); err != nil { // SQL identifier: where is a test-fixed clause
		t.Fatal(err)
	}
	return n
}

func auditRows(t *testing.T, database *sql.DB, action string) int {
	t.Helper()
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = ?`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRecordIsIdempotent: the event feed and the reconcile tick both report the same
// state, and neither may add a row for a state that did not change.
func TestRecordIsIdempotent(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	for i := range 3 {
		if _, err := s.Record(t.Context(), ctr("web"), StatusUp, "running", t0.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if n := countRows(t, database, "1=1"); n != 1 {
		t.Fatalf("three identical reports wrote %d spans, want 1", n)
	}
}

// TestRecordClosesOnTransition: a new status closes the open span at the moment of change
// and opens exactly one new one, so a subject never has two open spans.
func TestRecordClosesOnTransition(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	steps := []struct {
		status, detail string
		at             time.Duration
	}{
		{StatusUp, "running", 0},
		{StatusDegraded, "unhealthy", 10 * time.Minute},
		{StatusDown, "stopped", 25 * time.Minute},
	}
	for _, st := range steps {
		if _, err := s.Record(t.Context(), ctr("web"), st.status, st.detail, t0.Add(st.at)); err != nil {
			t.Fatal(err)
		}
	}
	if n := countRows(t, database, "ended_at IS NULL"); n != 1 {
		t.Fatalf("open spans = %d, want 1", n)
	}
	var ended string
	var dur int64
	if err := database.QueryRow(`SELECT ended_at, duration_seconds FROM availability_spans WHERE status = 'degraded'`).Scan(&ended, &dur); err != nil {
		t.Fatal(err)
	}
	if ended != formatTime(t0.Add(25*time.Minute)) || dur != 15*60 {
		t.Fatalf("degraded span ended %s after %ds, want %s after 900s", ended, dur, formatTime(t0.Add(25*time.Minute)))
	}
}

// TestRecordIgnoresAStaleReport: events reach the recorder out of order, and a stop
// observed before the current span began must not end it.
func TestRecordIgnoresAStaleReport(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	if _, err := s.Record(t.Context(), ctr("web"), StatusUp, "running", t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	opened, err := s.Record(t.Context(), ctr("web"), StatusDown, "stopped", t0)
	if err != nil {
		t.Fatal(err)
	}
	if opened || countRows(t, database, "status = 'up' AND ended_at IS NULL") != 1 {
		t.Fatal("a report older than the open span replaced it")
	}
}

// TestSubSecondOrder: a restart inside one second, die at .2 and start at .7, keeps its
// order at full precision whichever order the two events arrive in.
func TestSubSecondOrder(t *testing.T) {
	die, start := t0.Add(200*time.Millisecond), t0.Add(700*time.Millisecond)

	startFirst := newTestDB(t)
	s := NewStore(startFirst)
	if _, err := s.Record(t.Context(), ctr("web"), StatusUp, "running", start); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Record(t.Context(), ctr("web"), StatusDown, "stopped", die); err != nil {
		t.Fatal(err)
	}
	if countRows(t, startFirst, "1=1") != 1 || countRows(t, startFirst, "status = 'up' AND ended_at IS NULL") != 1 {
		t.Fatal("a die older than the start closed the newer up span")
	}

	dieFirst := newTestDB(t)
	s = NewStore(dieFirst)
	if _, err := s.Record(t.Context(), ctr("web"), StatusDown, "stopped", die); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Record(t.Context(), ctr("web"), StatusUp, "running", start); err != nil {
		t.Fatal(err)
	}
	var started, ended string
	if err := dieFirst.QueryRow(`SELECT started_at, ended_at FROM availability_spans WHERE status = 'down'`).Scan(&started, &ended); err != nil {
		t.Fatal(err)
	}
	if started != formatTime(die) || ended != formatTime(start) {
		t.Fatalf("down span %s..%s, want %s..%s", started, ended, formatTime(die), formatTime(start))
	}
	if countRows(t, dieFirst, "status = 'up' AND ended_at IS NULL AND started_at = ?", formatTime(start)) != 1 {
		t.Fatal("the start did not open the up span at .7")
	}
}

// TestEqualInstantKeepsTheRecordedState: two different states at the same instant cannot be
// ordered, so the one already recorded stays and nothing is closed at zero length.
func TestEqualInstantKeepsTheRecordedState(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	at := t0.Add(123456789 * time.Nanosecond)
	if _, err := s.Record(t.Context(), ctr("web"), StatusUp, "running", at); err != nil {
		t.Fatal(err)
	}
	opened, err := s.Record(t.Context(), ctr("web"), StatusDown, "stopped", at)
	if err != nil || opened {
		t.Fatalf("equal-instant report opened=%v err=%v", opened, err)
	}
	if countRows(t, database, "1=1") != 1 {
		t.Fatal("an equal-instant report wrote a span")
	}
}

// TestOldWholeSecondRowsStillRead: a span stored before timestamps carried nanoseconds
// parses, and a later report closes it.
func TestOldWholeSecondRowsStillRead(t *testing.T) {
	database := newTestDB(t)
	if _, err := database.Exec(`INSERT INTO availability_spans (id, environment_id, subject_type, subject_id, status, started_at, created_at, updated_at)
		VALUES ('old', 'e1', 'container', 'web', 'up', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := NewStore(database).Record(t.Context(), ctr("web"), StatusDown, "stopped", t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var dur int64
	if err := database.QueryRow(`SELECT duration_seconds FROM availability_spans WHERE id = 'old'`).Scan(&dur); err != nil {
		t.Fatal(err)
	}
	if dur != 60 {
		t.Fatalf("old span duration = %d, want 60", dur)
	}
}

// TestMixedPrecisionRowsOrderByTime: a whole-second row and a nanosecond row inside the same
// second sort wrong as text ("…05Z" > "…05.4…Z"); the reader orders them by time instead.
func TestMixedPrecisionRowsOrderByTime(t *testing.T) {
	database := newTestDB(t)
	if _, err := database.Exec(`INSERT INTO availability_spans (id, environment_id, subject_type, subject_id, status, started_at, ended_at, created_at, updated_at)
		VALUES ('old', 'e1', 'container', 'web', 'down', '2026-12-01T00:00:05Z', '2026-12-01T00:00:05.400000000Z', 'x', 'x'),
		       ('new', 'e1', 'container', 'web', 'up', '2026-12-01T00:00:05.400000000Z', NULL, 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	s := NewStore(database)
	latest, err := s.latestSpan(t.Context(), "e1", SubjectContainer, "web")
	if err != nil {
		t.Fatal(err)
	}
	if latest.ID != "new" {
		t.Fatalf("latest = %s, want the nanosecond row that started later", latest.ID)
	}
	spans, err := s.Spans(t.Context(), "e1", SubjectContainer, "web", t0, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(spans) != 2 || spans[0].ID != "old" || spans[1].ID != "new" {
		t.Fatalf("spans = %+v, want old then new", spans)
	}
}

// TestRetryablePaths: Record re-reads on each race it can win, and on nothing else.
func TestRetryablePaths(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{errSpanMoved, true},
		{fmt.Errorf("opening span: %w", errSpanMoved), true},
		{errors.New("constraint failed: UNIQUE constraint failed: availability_spans.environment_id"), true},
		{errors.New(`pq: duplicate key value violates unique constraint "idx_availability_spans_open"`), true},
		{errors.New("Error 1062: Duplicate entry 'e1-container-web' for key"), true},
		{errors.New("database is locked (5) (SQLITE_BUSY)"), true},
		{errors.New("no such table: availability_spans"), false},
		{nil, false},
	}
	for _, c := range cases {
		if got := retryable(c.err); got != c.want {
			t.Errorf("retryable(%v) = %v, want %v", c.err, got, c.want)
		}
	}
}

// TestRecordRetriesAMovedSpan: a Record whose open span another writer closed between its
// read and its write re-reads and lands, instead of failing or opening a second span.
func TestRecordRetriesAMovedSpan(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	if _, err := s.Record(t.Context(), ctr("web"), StatusUp, "running", t0); err != nil {
		t.Fatal(err)
	}
	attempt := 0
	err := s.withRetry(t.Context(), func(tx *sql.Tx) error {
		attempt++
		open, err := readOpen(t.Context(), tx, "e1", SubjectContainer, "web")
		if err != nil {
			return err
		}
		if attempt == 1 {
			// Stand-in for another writer closing the span between this read and this write.
			if _, err := tx.Exec(`UPDATE availability_spans SET ended_at = ? WHERE id = ?`, formatTime(t0.Add(time.Second)), open.id); err != nil {
				return err
			}
		}
		return closeSpan(t.Context(), tx, open, t0.Add(2*time.Second))
	})
	if err != nil || attempt != 2 {
		t.Fatalf("err = %v after %d attempts, want one retry that lands", err, attempt)
	}
	var ended string
	if err := database.QueryRow(`SELECT ended_at FROM availability_spans WHERE subject_id = 'web'`).Scan(&ended); err != nil {
		t.Fatal(err)
	}
	if ended != formatTime(t0.Add(2*time.Second)) {
		t.Fatalf("ended_at = %s, want the retried write's", ended)
	}
}

// TestConcurrentRecordLosesNothing: two writers racing on one subject both land: every
// report is applied in time order and exactly one span stays open.
func TestConcurrentRecordLosesNothing(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	const n = 40
	var wg sync.WaitGroup
	errs := make(chan error, 2*n)
	for w := range 2 {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := range n {
				status := StatusUp
				if w == 1 {
					status = StatusDown
				}
				at := t0.Add(time.Duration(2*i+w) * time.Millisecond)
				if _, err := s.Record(context.Background(), ctr("web"), status, status, at); err != nil {
					errs <- err
				}
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("a concurrent report failed: %v", err)
	}
	if countRows(t, database, "ended_at IS NULL") != 1 {
		t.Fatal("concurrent writers left more or fewer than one open span")
	}
	var overlaps int
	if err := database.QueryRow(`SELECT COUNT(*) FROM availability_spans a JOIN availability_spans b
		ON a.id <> b.id AND a.started_at < COALESCE(b.ended_at, '9999') AND b.started_at < COALESCE(a.ended_at, '9999')`).Scan(&overlaps); err != nil {
		t.Fatal(err)
	}
	if overlaps != 0 {
		t.Fatalf("%d overlapping span pairs", overlaps)
	}
}

// TestCloseIgnoresAReplacedInstance: a late destroy of the container a recreate replaced
// must not close the span of the new container that now carries the name.
func TestCloseIgnoresAReplacedInstance(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	sub := ctr("web")
	sub.InstanceID = "new"
	if _, err := s.Record(t.Context(), sub, StatusUp, "running", t0); err != nil {
		t.Fatal(err)
	}
	closed, err := s.Close(t.Context(), "e1", SubjectContainer, "web", "old", t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if closed || countRows(t, database, "ended_at IS NULL") != 1 {
		t.Fatal("a destroy of the replaced instance closed the live span")
	}
	if closed, err = s.Close(t.Context(), "e1", SubjectContainer, "web", "new", t0.Add(time.Minute)); err != nil || !closed {
		t.Fatalf("destroy of the live instance: closed=%v err=%v", closed, err)
	}
}

// TestCloseMissing: a subject the reconcile no longer sees (removed while nobody watched)
// has its open span closed, and a present one is left alone.
func TestCloseMissing(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	for _, n := range []string{"a", "b"} {
		if _, err := s.Record(t.Context(), ctr(n), StatusUp, "running", t0); err != nil {
			t.Fatal(err)
		}
	}
	other := Subject{EnvironmentID: "e2", Type: SubjectContainer, ID: "c", Name: "c"}
	if _, err := s.Record(t.Context(), other, StatusUp, "running", t0); err != nil {
		t.Fatal(err)
	}
	n, err := s.CloseMissing(t.Context(), "e1", SubjectContainer, map[string]bool{"a": true}, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || countRows(t, database, "subject_id = 'b' AND ended_at IS NULL") != 0 {
		t.Fatalf("closed %d, want b closed only", n)
	}
	if countRows(t, database, "subject_id IN ('a','c') AND ended_at IS NULL") != 2 {
		t.Fatal("a present subject or another environment's subject was closed")
	}
}

// TestRepairGap: after downtime longer than two ticks every open span ends at the last
// heartbeat and an unknown span covers the gap, so the outage never reads as uptime.
func TestRepairGap(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	if _, err := s.Record(t.Context(), ctr("web"), StatusUp, "running", t0); err != nil {
		t.Fatal(err)
	}
	beat := t0.Add(time.Hour)
	n, err := s.RepairGap(t.Context(), beat)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("repaired %d, want 1", n)
	}
	var status, started string
	if err := database.QueryRow(`SELECT status, started_at FROM availability_spans WHERE ended_at IS NULL`).Scan(&status, &started); err != nil {
		t.Fatal(err)
	}
	if status != StatusUnknown || started != formatTime(beat) {
		t.Fatalf("open span after repair = %s from %s, want unknown from %s", status, started, formatTime(beat))
	}
	if n, err := s.RepairGap(t.Context(), beat); err != nil || n != 0 {
		t.Fatalf("second repair touched %d (err %v), want 0", n, err)
	}
}

// TestPruneKeepsOpenSpans: retention deletes closed spans that ended before the cutoff,
// in batches, and never an open span however old it is.
func TestPruneKeepsOpenSpans(t *testing.T) {
	database := newTestDB(t)
	s := NewStore(database)
	for i := range 7 {
		st := StatusUp
		if i%2 == 1 {
			st = StatusDown
		}
		if _, err := s.Record(t.Context(), ctr("web"), st, st, t0.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	deleted, err := s.Prune(t.Context(), t0.Add(100*24*time.Hour), 2)
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 6 {
		t.Fatalf("pruned %d, want the 6 closed spans", deleted)
	}
	if countRows(t, database, "ended_at IS NULL") != 1 {
		t.Fatal("prune deleted the open span")
	}
	if deleted, err := s.Prune(t.Context(), t0, 2); err != nil || deleted != 0 {
		t.Fatalf("prune before any end deleted %d (err %v)", deleted, err)
	}
}
