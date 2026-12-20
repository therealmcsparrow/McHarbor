// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// storedLeakMaxLines bounds the stored lines one environment hands one run.
const storedLeakMaxLines = 100_000

// storedLeakFirstWindow is how far back the first run reads, when no earlier run started.
const storedLeakFirstWindow = 24 * time.Hour

// storedLeakSource pages through each opted-in environment's stored logs since the last run and
// hands them to the leak scan. The query is structured (a time window, no text): no value is ever
// sent to the store, and matching happens here. It reads nothing when no log store is loaded.
type storedLeakSource struct {
	db     *sql.DB
	stored *storedService
	now    func() time.Time
	// maxLines is the per-environment line cap; 0 means storedLeakMaxLines (a test lowers it).
	maxLines int
}

// Kind implements leakscanc.Source.
func (storedLeakSource) Kind() string { return leakscanc.KindStoredLogs }

// Scan implements leakscanc.Source.
func (l storedLeakSource) Scan(ctx context.Context, scope leakscanc.Scope, emit func(leakscanc.Chunk) error) error {
	if _, ok := l.stored.store(); !ok || l.stored.plugins == nil {
		return nil
	}
	envs, err := l.environments(ctx)
	if err != nil {
		return err
	}
	return l.scanEnvironments(ctx, envs, scope, emit)
}

// scanEnvironments reads each opted-in environment's window. A window starts where the last window
// read in full for that environment ended (its cursor), so a failed or budget-stopped run is read
// again rather than skipped; a first window reaches back storedLeakFirstWindow.
func (l storedLeakSource) scanEnvironments(ctx context.Context, envs []string, scope leakscanc.Scope, emit func(leakscanc.Chunk) error) error {
	store, ok := l.stored.store()
	if !ok {
		return nil
	}
	path, ok := store.Routes["query"]
	if !ok {
		return nil
	}
	end := l.now().UTC()
	var failures []error
	for _, env := range envs {
		if !scope.Reads(env, false) {
			continue
		}
		key := "window/" + env
		w := windowState{start: end.Add(-storedLeakFirstWindow)}
		if scope.Cursor != nil {
			if parsed, ok := parseWindow(scope.Cursor(ctx, key)); ok {
				w = parsed
			} else if scope.SetCursor != nil {
				// The first window's start is recorded before it is read, so a failed first run
				// is retried from the same point instead of sliding forward.
				if err := scope.SetCursor(ctx, key, w.String()); err != nil {
					return err
				}
			}
		}
		// A window cut short by the line cap is finished first; a new window runs to now.
		winEnd, next := end, end
		if !w.until.IsZero() {
			winEnd, next = w.until, w.next
		}
		if winEnd.Sub(w.start) > storedMaxRange {
			w.start = winEnd.Add(-storedMaxRange)
		}
		oldest, atOldest, capped, err := l.scanWindow(ctx, store, path, env, w.start, winEnd, w.skip, emit)
		if errors.Is(err, leakscanc.ErrBudget) || ctx.Err() != nil {
			return err
		}
		if err != nil {
			// The window stays where it was: the next run reads it again from the same start.
			failures = append(failures, err)
			continue
		}
		after := windowState{start: next}
		if capped {
			// Pages come newest first, so the cap leaves [start, oldest] unread: the next run reads
			// that part before moving on to next. The lines already read at oldest's own timestamp
			// are counted in skip, so a timestamp shared by more lines than the cap still advances.
			after = windowState{start: w.start, until: oldest.Add(time.Nanosecond), next: next, skip: atOldest}
		}
		if scope.SetCursor != nil {
			if err := scope.SetCursor(ctx, key, after.String()); err != nil {
				return err
			}
		}
	}
	return errors.Join(failures...)
}

// windowState is a stored-log environment's position: the next window starts at start; when a
// window was cut by the line cap, until is where the unread part ends and next is where the window
// after it starts. skip is how many lines stamped just before until were read already, so the
// resumed read drops them: a (timestamp, offset) position.
type windowState struct {
	start, until, next time.Time
	skip               int
}

func (w windowState) String() string {
	if w.until.IsZero() {
		return w.start.Format(time.RFC3339Nano)
	}
	s := w.start.Format(time.RFC3339Nano) + "|" + w.until.Format(time.RFC3339Nano) + "|" + w.next.Format(time.RFC3339Nano)
	if w.skip > 0 {
		s += "|" + strconv.Itoa(w.skip)
	}
	return s
}

func parseWindow(s string) (windowState, bool) {
	parts := strings.Split(s, "|")
	var w windowState
	var err error
	if w.start, err = time.Parse(time.RFC3339Nano, parts[0]); err != nil {
		return w, false
	}
	if len(parts) == 3 || len(parts) == 4 {
		if w.until, err = time.Parse(time.RFC3339Nano, parts[1]); err != nil {
			return windowState{start: w.start}, true
		}
		if w.next, err = time.Parse(time.RFC3339Nano, parts[2]); err != nil {
			return windowState{start: w.start}, true
		}
		if len(parts) == 4 {
			if w.skip, err = strconv.Atoi(parts[3]); err != nil || w.skip < 0 {
				w.skip = 0
			}
		}
	}
	return w, true
}

// scanWindow pages through one environment's stored lines in [start, end), newest first, and emits
// them. The first skip lines stamped end-1ns were read by an earlier run and are dropped. It reports
// the oldest line read, how many lines (dropped ones included) carry that timestamp, and whether it
// stopped at the line cap with lines left.
func (l storedLeakSource) scanWindow(ctx context.Context, store plugincaps.Capability, path, env string, start, end time.Time, skip int, emit func(leakscanc.Chunk) error) (time.Time, int, bool, error) {
	skipStamp := end.Add(-time.Nanosecond).UTC()
	atOldest := 0
	// The scanner's own principal: the run has no requester, and the store's key gate treats the
	// system user as the host itself, the same way a secret source sync does.
	system := &auth.User{ID: "system", Username: "system"}
	maxLines := l.maxLines
	if maxLines <= 0 {
		maxLines = storedLeakMaxLines
	}
	var oldest time.Time
	cursor, lines := "", 0
	for {
		if lines >= maxLines {
			return oldest, atOldest, true, nil
		}
		q := StoredQuery{Start: start, End: end, Mode: "contains", Limit: storedMaxLimit, Cursor: cursor}
		body, err := json.Marshal(q)
		if err != nil {
			return oldest, atOldest, false, fmt.Errorf("encoding the stored-log window: %w", err)
		}
		callCtx, cancel := context.WithTimeout(ctx, storedTimeout)
		var page StoredPage
		err = callPlugin(callCtx, l.stored.plugins, store.Plugin, system, http.MethodPost, path, env, nil, body, &page)
		cancel()
		if err != nil {
			return oldest, atOldest, false, fmt.Errorf("reading stored logs of %s: %w", env, err)
		}
		if len(page.Lines) == 0 {
			return oldest, atOldest, false, nil
		}
		var text strings.Builder
		emitted := 0
		for _, line := range page.Lines {
			stamp := line.Time.UTC()
			switch {
			case oldest.IsZero() || stamp.Before(oldest):
				oldest, atOldest = stamp, 1
			case stamp.Equal(oldest):
				atOldest++
			}
			if skip > 0 && stamp.Equal(skipStamp) {
				skip--
				continue
			}
			text.WriteString(stamp.Format(time.RFC3339Nano))
			text.WriteByte(' ')
			text.WriteString(line.Line)
			text.WriteByte('\n')
			emitted++
		}
		lines += emitted
		if emitted > 0 {
			if err := emit(leakscanc.Chunk{
				EnvironmentID: env, ResourceType: "stored_logs", ResourceID: env, ResourceName: store.Plugin,
				Location: "stored", History: true, Timestamps: true, Text: []byte(text.String()),
			}); err != nil {
				return oldest, atOldest, false, err
			}
		}
		if page.NextCursor == "" || page.NextCursor == cursor {
			return oldest, atOldest, false, nil
		}
		cursor = page.NextCursor
	}
}

// registerLeakSource gives the leak scan the stored-log source; it is opt-in per environment.
func registerLeakSource(db *sql.DB, stored *storedService) {
	leakscanc.Register(storedLeakSource{db: db, stored: stored, now: time.Now})
}

func (l storedLeakSource) environments(ctx context.Context) ([]string, error) {
	rows, err := l.db.QueryContext(ctx, "SELECT id FROM environments WHERE is_active = 1 ORDER BY id") // No LIMIT: an environment left out is never scanned
	if err != nil {
		return nil, fmt.Errorf("listing environments for the stored-log scan: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reading an environment for the stored-log scan: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing environments for the stored-log scan: %w", err)
	}
	return out, nil
}
