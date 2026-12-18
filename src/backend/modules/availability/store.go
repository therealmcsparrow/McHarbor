// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package availability

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Store is the data layer of the span table. Every timestamp it writes is timeLayout,
// so comparing two of them as text compares them as times.
type Store struct {
	db *sql.DB
}

// NewStore returns the span store over database.
func NewStore(database *sql.DB) *Store { return &Store{db: database} }

type openSpan struct {
	id, status, detail, startedAt, instanceID, name, group string
}

func readOpen(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, envID, subjType, subjID string) (*openSpan, error) {
	var o openSpan
	err := q.QueryRowContext(ctx, `SELECT id, status, detail, started_at, instance_id, subject_name, group_key
		FROM availability_spans
		WHERE environment_id = ? AND subject_type = ? AND subject_id = ? AND ended_at IS NULL
		LIMIT 1`, envID, subjType, subjID).Scan(&o.id, &o.status, &o.detail, &o.startedAt, &o.instanceID, &o.name, &o.group)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading open span: %w", err)
	}
	return &o, nil
}

// closeSpan ends span o at at, never before it started, so an out-of-order report
// leaves a zero-length span rather than a negative one.
func closeSpan(ctx context.Context, tx *sql.Tx, o *openSpan, at time.Time) error {
	started, err := parseTime(o.startedAt)
	if err != nil {
		return fmt.Errorf("parsing span start %q: %w", o.startedAt, err)
	}
	if at.Before(started) {
		at = started
	}
	now := formatTime(time.Now())
	res, err := tx.ExecContext(ctx, `UPDATE availability_spans
		SET ended_at = ?, duration_seconds = ?, updated_at = ?
		WHERE id = ? AND ended_at IS NULL`,
		formatTime(at), int64(at.Sub(started)/time.Second), now, o.id)
	if err != nil {
		return fmt.Errorf("closing span: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return errSpanMoved
	}
	return nil
}

// errSpanMoved means another writer closed the span this one read, between the read and
// the write; the caller re-reads and decides again rather than losing either report.
var errSpanMoved = errors.New("availability: the open span changed under this write")

// recordAttempts bounds the re-reads one Record makes when another writer races it.
const recordAttempts = 8

// retryable reports whether a write lost a race it can win by re-reading: the open span
// was closed under it, the one-open-span index refused a second open span, or the
// database was busy with the other writer.
func retryable(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errSpanMoved) || db.IsBusy(err) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") || strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "duplicate entry") || strings.Contains(msg, "database is locked")
}

// withRetry runs one read-decide-write transaction, re-running it from the read when it
// lost a race, so two concurrent reports for one subject both land in order.
func (s *Store) withRetry(ctx context.Context, fn func(tx *sql.Tx) error) error {
	var err error
	delay := 2 * time.Millisecond
	for attempt := 0; attempt < recordAttempts; attempt++ {
		err = db.TxContext(ctx, s.db, fn)
		if !retryable(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
	}
	return err
}

func insertSpan(ctx context.Context, tx *sql.Tx, sub Subject, status, detail string, at time.Time) error {
	now := formatTime(time.Now())
	if _, err := tx.ExecContext(ctx, `INSERT INTO availability_spans
		(id, environment_id, subject_type, subject_id, subject_name, group_key, instance_id, status, detail, started_at, confirmed_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		xid.New().String(), sub.EnvironmentID, sub.Type, sub.ID, sub.Name, sub.GroupKey, sub.InstanceID,
		status, detail, formatTime(at), formatTime(at), now, now); err != nil {
		return fmt.Errorf("opening span: %w", err)
	}
	return nil
}

// Record states that sub is in status at at. An unchanged status and detail write
// nothing; a change closes the open span at at and opens the next, in one transaction
// that is re-run from the read when a concurrent writer wins the race.
// It reports whether a new span was opened.
func (s *Store) Record(ctx context.Context, sub Subject, status, detail string, at time.Time) (bool, error) {
	if !validStatus(status) {
		return false, fmt.Errorf("availability: invalid status %q", status)
	}
	opened := false
	err := s.withRetry(ctx, func(tx *sql.Tx) error {
		opened = false
		open, err := readOpen(ctx, tx, sub.EnvironmentID, sub.Type, sub.ID)
		if err != nil {
			return err
		}
		if open != nil && open.status == status && open.detail == detail {
			if open.instanceID == sub.InstanceID && open.name == sub.Name && open.group == sub.GroupKey {
				return nil
			}
			// Same state, new instance or label: follow it so a later close matches.
			if _, err := tx.ExecContext(ctx, `UPDATE availability_spans SET instance_id = ?, subject_name = ?, group_key = ?, updated_at = ? WHERE id = ?`,
				sub.InstanceID, sub.Name, sub.GroupKey, formatTime(time.Now()), open.id); err != nil {
				return fmt.Errorf("updating open span: %w", err)
			}
			return nil
		}
		if open != nil {
			// The bus delivers concurrently, so a report can arrive after a newer one: an
			// observation not later than the open span's start never overrides it. At an
			// equal instant the two cannot be ordered, so the state already recorded stays.
			started, perr := parseTime(open.startedAt)
			if perr != nil {
				return fmt.Errorf("parsing span start %q: %w", open.startedAt, perr)
			}
			if !at.After(started) {
				return nil
			}
			if err := closeSpan(ctx, tx, open, at); err != nil {
				return err
			}
		}
		opened = true
		return insertSpan(ctx, tx, sub, status, detail, at)
	})
	if err != nil {
		return false, err
	}
	return opened, nil
}

// Close ends the open span of a subject that is gone. A non-empty instanceID must match
// the span's, so a late event about a replaced container cannot end its successor's span.
func (s *Store) Close(ctx context.Context, envID, subjType, subjID, instanceID string, at time.Time) (bool, error) {
	closed := false
	err := s.withRetry(ctx, func(tx *sql.Tx) error {
		closed = false
		open, err := readOpen(ctx, tx, envID, subjType, subjID)
		if err != nil || open == nil {
			return err
		}
		if instanceID != "" && open.instanceID != "" && open.instanceID != instanceID {
			return nil
		}
		closed = true
		return closeSpan(ctx, tx, open, at)
	})
	return closed, err
}

// CloseMissing closes every open span of subjType in envID whose subject is not in
// present, and returns how many it closed.
func (s *Store) CloseMissing(ctx context.Context, envID, subjType string, present map[string]bool, at time.Time) (int, error) {
	return s.CloseMissingIn(ctx, envID, subjType, "", present, at)
}

// CloseMissingIn is CloseMissing limited to the subjects whose id starts with scope, so
// one source (a Kubernetes cluster) reconciles only its own subjects of a shared type.
func (s *Store) CloseMissingIn(ctx context.Context, envID, subjType, scope string, present map[string]bool, at time.Time) (int, error) {
	open, err := s.openIDs(ctx, envID, subjType)
	if err != nil {
		return 0, err
	}
	var stale []string
	for _, id := range open {
		if strings.HasPrefix(id, scope) && !present[id] {
			stale = append(stale, id)
		}
	}
	n := 0
	for _, id := range stale {
		closed, err := s.Close(ctx, envID, subjType, id, "", at)
		if err != nil {
			return n, err
		}
		if closed {
			n++
		}
	}
	return n, nil
}

// RepairGap ends every open span that is not already unknown at heartbeat, the last
// moment McHarbor was watching, and opens an unknown span from there. It runs at start-up
// when the heartbeat is older than two ticks, so the outage is never counted as uptime.
func (s *Store) RepairGap(ctx context.Context, heartbeat time.Time) (int, error) {
	subs, err := s.openKnown(ctx, openKnownBeforeSQL, formatTime(heartbeat))
	if err != nil {
		return 0, err
	}
	return s.toUnknown(ctx, subs, "monitoring_gap", heartbeat)
}

// MarkUnknown turns the open spans of subjType in envID unknown from at, for subjects
// whose state cannot be read while their environment is unreachable.
func (s *Store) MarkUnknown(ctx context.Context, envID, subjType, detail string, at time.Time) error {
	return s.MarkUnknownIn(ctx, envID, subjType, "", detail, at)
}

// MarkUnknownIn is MarkUnknown limited to the subjects whose id starts with scope.
func (s *Store) MarkUnknownIn(ctx context.Context, envID, subjType, scope, detail string, at time.Time) error {
	subs, err := s.openKnown(ctx, openKnownInEnvSQL, envID, subjType)
	if err != nil {
		return err
	}
	inScope := subs[:0]
	for _, sub := range subs {
		if strings.HasPrefix(sub.ID, scope) {
			inScope = append(inScope, sub)
		}
	}
	_, err = s.toUnknown(ctx, inScope, detail, at)
	return err
}

// MarkTypeUnknown turns every open span of subjType unknown from at, in every environment:
// the source that reported it is gone, so its last state no longer stands.
func (s *Store) MarkTypeUnknown(ctx context.Context, subjType, detail string, at time.Time) (int, error) {
	subs, err := s.openKnown(ctx, openKnownOfTypeSQL, subjType)
	if err != nil {
		return 0, err
	}
	return s.toUnknown(ctx, subs, detail, at)
}

// ConfirmIn stamps the open spans of subjType in envID within scope as seen at at. A source
// calls it after a complete list, so a span it stops confirming can be found by the sweep.
func (s *Store) ConfirmIn(ctx context.Context, envID, subjType, scope string, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE availability_spans SET confirmed_at = ?
		WHERE environment_id = ? AND subject_type = ? AND ended_at IS NULL AND substr(subject_id, 1, ?) = ?`,
		formatTime(at), envID, subjType, len(scope), scope); err != nil {
		return fmt.Errorf("confirming spans: %w", err)
	}
	return nil
}

// scopeOf is the subject-id prefix up to and including the first "/", the scope a source
// reports under; an id without one has the empty scope.
func scopeOf(id string) string {
	if i := strings.IndexByte(id, '/'); i >= 0 {
		return id[:i+1]
	}
	return ""
}

// CloseScopesNotIn closes the open spans of subjType whose (environment, scope) the source
// no longer reports: a cluster deleted, unlinked from its environment, or relinked to
// another one. live maps an environment to the scopes the source still reports there.
func (s *Store) CloseScopesNotIn(ctx context.Context, subjType string, live map[string][]string, at time.Time) (int, error) {
	keep := map[string]bool{}
	for env, scopes := range live {
		for _, sc := range scopes {
			keep[env+"\x00"+sc] = true
		}
	}
	// No LIMIT: every open span of the type must be checked against the live scopes.
	rows, err := s.db.QueryContext(ctx, `SELECT environment_id, subject_id FROM availability_spans
		WHERE subject_type = ? AND ended_at IS NULL`, subjType)
	if err != nil {
		return 0, fmt.Errorf("listing open spans: %w", err)
	}
	type ref struct{ env, id string }
	var gone []ref
	func() {
		defer func() { closeutil.Report(rows.Close(), "rows") }()
		for rows.Next() {
			var r ref
			if err = rows.Scan(&r.env, &r.id); err != nil {
				return
			}
			if !keep[r.env+"\x00"+scopeOf(r.id)] {
				gone = append(gone, r)
			}
		}
		err = rows.Err()
	}()
	if err != nil {
		return 0, fmt.Errorf("reading open spans: %w", err)
	}
	n := 0
	for _, r := range gone {
		closed, err := s.Close(ctx, r.env, subjType, r.id, "", at)
		if err != nil {
			return n, err
		}
		if closed {
			n++
		}
	}
	return n, nil
}

// MarkStale turns unknown the open spans of subjType nobody confirmed since before: a
// source that stopped reporting without saying so no longer vouches for them.
func (s *Store) MarkStale(ctx context.Context, subjType string, before, at time.Time) (int, error) {
	subs, err := s.openKnown(ctx, openKnownStaleSQL, subjType, formatTime(before))
	if err != nil {
		return 0, err
	}
	return s.toUnknown(ctx, subs, "stale", at)
}

// OpenTypes lists the subject types that have an open span not already unknown.
func (s *Store) OpenTypes(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT subject_type FROM availability_spans
		WHERE ended_at IS NULL AND status <> 'unknown' LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing open subject types: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, fmt.Errorf("scanning open subject type: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading open subject types: %w", err)
	}
	return out, nil
}

// The two sweeps over open spans that are not already unknown. No LIMIT: a repair or an
// unreachable environment must reach every open span, not the first page of them.
const (
	openKnownBeforeSQL = `SELECT environment_id, subject_type, subject_id, subject_name, group_key, instance_id
		FROM availability_spans WHERE ended_at IS NULL AND status <> 'unknown' AND started_at < ?`
	openKnownInEnvSQL = `SELECT environment_id, subject_type, subject_id, subject_name, group_key, instance_id
		FROM availability_spans WHERE ended_at IS NULL AND status <> 'unknown' AND environment_id = ? AND subject_type = ?`
	openKnownOfTypeSQL = `SELECT environment_id, subject_type, subject_id, subject_name, group_key, instance_id
		FROM availability_spans WHERE ended_at IS NULL AND status <> 'unknown' AND subject_type = ?`
	openKnownStaleSQL = `SELECT environment_id, subject_type, subject_id, subject_name, group_key, instance_id
		FROM availability_spans WHERE ended_at IS NULL AND status <> 'unknown' AND subject_type = ?
		  AND COALESCE(confirmed_at, started_at) < ?`
)

// openIDs lists the subjects of subjType in envID that have an open span.
func (s *Store) openIDs(ctx context.Context, envID, subjType string) ([]string, error) {
	// No LIMIT: the reconcile must see every open span of the environment to close the stale ones.
	rows, err := s.db.QueryContext(ctx, `SELECT subject_id FROM availability_spans
		WHERE environment_id = ? AND subject_type = ? AND ended_at IS NULL`, envID, subjType)
	if err != nil {
		return nil, fmt.Errorf("listing open spans: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning open span: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading open spans: %w", err)
	}
	return out, nil
}

// openKnown runs one of the open-span sweeps above.
func (s *Store) openKnown(ctx context.Context, query string, args ...any) ([]Subject, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing open spans: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var subs []Subject
	for rows.Next() {
		var sub Subject
		if err := rows.Scan(&sub.EnvironmentID, &sub.Type, &sub.ID, &sub.Name, &sub.GroupKey, &sub.InstanceID); err != nil {
			return nil, fmt.Errorf("scanning open span: %w", err)
		}
		subs = append(subs, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading open spans: %w", err)
	}
	return subs, nil
}

func (s *Store) toUnknown(ctx context.Context, subs []Subject, detail string, at time.Time) (int, error) {
	n := 0
	for _, sub := range subs {
		opened, err := s.Record(ctx, sub, StatusUnknown, detail, at)
		if err != nil {
			return n, err
		}
		if opened {
			n++
		}
	}
	return n, nil
}

// Prune deletes closed spans that ended before cutoff, batch rows at a time so a large
// backlog never holds one long write lock. Open spans are current state and never pruned.
func (s *Store) Prune(ctx context.Context, cutoff time.Time, batch int) (int64, error) {
	var total int64
	for {
		res, err := s.db.ExecContext(ctx, `DELETE FROM availability_spans WHERE id IN (
			SELECT id FROM availability_spans WHERE ended_at IS NOT NULL AND ended_at < ? LIMIT ?)`,
			formatTime(cutoff), batch)
		if err != nil {
			return total, fmt.Errorf("pruning spans: %w", err)
		}
		n := db.RowsAffected(res)
		total += n
		if n < int64(batch) {
			return total, nil
		}
	}
}

// Spans returns the spans of one subject that overlap [from, to), oldest first.
//
// Rows written with whole seconds sort after nanosecond rows of the same second as text
// ("…05Z" > "…05.4Z"), so the window is widened by a second for the query, the computation
// clips to the exact window, and the result is ordered by parsed time, not by text.
func (s *Store) Spans(ctx context.Context, envID, subjType, subjID string, from, to time.Time) ([]Span, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, environment_id, subject_type, subject_id, subject_name, group_key, status, detail, started_at, ended_at
		FROM availability_spans
		WHERE environment_id = ? AND subject_type = ? AND subject_id = ?
		  AND started_at < ? AND (ended_at IS NULL OR ended_at > ?)
		ORDER BY started_at ASC
		LIMIT 100000`, envID, subjType, subjID, formatTime(to.Add(time.Second)), formatTime(from.Add(-time.Second)))
	if err != nil {
		return nil, fmt.Errorf("reading spans: %w", err)
	}
	out, err := scanSpans(rows)
	if err != nil {
		return nil, err
	}
	sortByStart(out)
	return out, nil
}

// sortByStart orders spans by parsed start time; an open span sorts after a closed one
// that starts at the same instant.
func sortByStart(spans []Span) {
	sort.SliceStable(spans, func(i, j int) bool {
		a, b := startOf(spans[i]), startOf(spans[j])
		if !a.Equal(b) {
			return a.Before(b)
		}
		return spans[i].EndedAt != nil && spans[j].EndedAt == nil
	})
}

// startOf parses a span's start; an unparseable one sorts first, as the zero time.
func startOf(sp Span) time.Time {
	t, err := parseTime(sp.StartedAt)
	if err != nil {
		return time.Time{}
	}
	return t
}

func scanSpans(rows *sql.Rows) ([]Span, error) {
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []Span{}
	for rows.Next() {
		var sp Span
		var ended sql.NullString
		if err := rows.Scan(&sp.ID, &sp.EnvironmentID, &sp.SubjectType, &sp.SubjectID, &sp.SubjectName, &sp.GroupKey, &sp.Status, &sp.Detail, &sp.StartedAt, &ended); err != nil {
			return nil, fmt.Errorf("scanning span: %w", err)
		}
		if ended.Valid {
			v := ended.String
			sp.EndedAt = &v
		}
		out = append(out, sp)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading spans: %w", err)
	}
	return out, nil
}

// FirstSeen returns when a subject's history begins, empty when it has none.
func (s *Store) FirstSeen(ctx context.Context, envID, subjType, subjID string) (string, error) {
	var first sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT MIN(started_at) FROM availability_spans
		WHERE environment_id = ? AND subject_type = ? AND subject_id = ?`, envID, subjType, subjID).Scan(&first); err != nil {
		return "", fmt.Errorf("reading first span: %w", err)
	}
	return first.String, nil
}

// subjectRow is one subject of the listing with its most recent span.
type subjectRow struct {
	Span
	firstSeen string
}

// Subjects lists the subjects of one environment whose type is in types, ordered by type
// and id, with the total for pagination. An empty types lists nothing.
func (s *Store) Subjects(ctx context.Context, envID string, types []string, limit, offset int) ([]subjectRow, int64, error) {
	allowed := make(map[string]bool, len(types))
	for _, t := range types {
		allowed[t] = true
	}
	all, err := s.subjectKeys(ctx, envID)
	if err != nil {
		return nil, 0, err
	}
	var keys []subjectKey
	for _, k := range all {
		if allowed[k.typ] {
			keys = append(keys, k)
		}
	}
	total := int64(len(keys))
	keys = keys[min(offset, len(keys)):min(offset+limit, len(keys))]
	out := make([]subjectRow, 0, len(keys))
	for _, k := range keys {
		latest, err := s.latestSpan(ctx, envID, k.typ, k.id)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, subjectRow{Span: latest, firstSeen: k.first})
	}
	return out, total, nil
}

// latestSpan returns a subject's most recent span. It reads the last few by text order and
// picks by parsed time, so a whole-second row and a nanosecond row of one second compare right.
func (s *Store) latestSpan(ctx context.Context, envID, subjType, subjID string) (Span, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, environment_id, subject_type, subject_id, subject_name, group_key, status, detail, started_at, ended_at
		FROM availability_spans
		WHERE environment_id = ? AND subject_type = ? AND subject_id = ?
		ORDER BY started_at DESC, created_at DESC LIMIT 4`, envID, subjType, subjID)
	if err != nil {
		return Span{}, fmt.Errorf("reading latest span: %w", err)
	}
	spans, err := scanSpans(rows)
	if err != nil {
		return Span{}, err
	}
	if len(spans) == 0 {
		return Span{}, fmt.Errorf("reading latest span: %w", sql.ErrNoRows)
	}
	sortByStart(spans)
	return spans[len(spans)-1], nil
}

// SeedFloor says whether a subject's next span may start earlier than now, and no earlier
// than what: ok is false while a known span is open (its history already stands); the
// floor is the open unknown span's start, the last closed span's end, or zero when the
// subject has no history.
func (s *Store) SeedFloor(ctx context.Context, envID, subjType, subjID string) (time.Time, bool, error) {
	latest, err := s.latestSpan(ctx, envID, subjType, subjID)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, true, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	if latest.EndedAt == nil {
		if latest.Status != StatusUnknown {
			return time.Time{}, false, nil
		}
		start, err := parseTime(latest.StartedAt)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("parsing span start %q: %w", latest.StartedAt, err)
		}
		return start, true, nil
	}
	end, err := parseTime(*latest.EndedAt)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("parsing span end %q: %w", *latest.EndedAt, err)
	}
	return end, true, nil
}

// subjectKey is one subject of an environment and when its history began.
type subjectKey struct{ typ, id, first string }

// maxSubjectsPerEnv bounds the subjects one environment's listing reads; a fleet's
// container names and pods are far below it.
const maxSubjectsPerEnv = 20000

// subjectKeys lists every subject with history in envID, ordered by type then id. The
// type filter and the page are applied in Go, so the query stays one fixed statement.
func (s *Store) subjectKeys(ctx context.Context, envID string) ([]subjectKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT subject_type, subject_id, MIN(started_at)
		FROM availability_spans WHERE environment_id = ?
		GROUP BY subject_type, subject_id
		ORDER BY subject_type ASC, subject_id ASC
		LIMIT ?`, envID, maxSubjectsPerEnv)
	if err != nil {
		return nil, fmt.Errorf("listing subjects: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []subjectKey
	for rows.Next() {
		var k subjectKey
		if err := rows.Scan(&k.typ, &k.id, &k.first); err != nil {
			return nil, fmt.Errorf("scanning subject: %w", err)
		}
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading subjects: %w", err)
	}
	return out, nil
}
