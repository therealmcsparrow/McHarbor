// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// buildLogLeakMax bounds one build log the leak scan reads.
const buildLogLeakMax = 16 << 20

// buildLogCursorKey is the one cursor this source keeps: the finish time of the newest log read.
const buildLogCursorKey = "finished_at"

// buildLogLeakSource hands the leak scan each finished build's log once. A log is history, so its
// findings stay open until acknowledged and the log is not read again.
type buildLogLeakSource struct{ db *sql.DB }

// Kind implements leakscanc.Source.
func (buildLogLeakSource) Kind() string { return leakscanc.KindBuildLogs }

type buildLogRow struct {
	id, env, name, finished string
}

// Scan implements leakscanc.Source.
func (l buildLogLeakSource) Scan(ctx context.Context, scope leakscanc.Scope, emit func(leakscanc.Chunk) error) error {
	after := ""
	if scope.Cursor != nil {
		after = scope.Cursor(ctx, buildLogCursorKey)
	}
	limit := int64(buildLogLeakMax)
	if scope.MaxBytes > 0 {
		limit = scope.MaxBytes
	}
	runs, err := l.finishedAfter(ctx, after)
	if err != nil {
		return err
	}
	for _, r := range runs {
		if !scope.Reads(r.env, false) {
			continue
		}
		var log string
		if err := l.db.QueryRowContext(ctx, "SELECT substr(log, 1, ?) FROM build_runs WHERE id = ?", limit, r.id).Scan(&log); err != nil {
			return fmt.Errorf("reading build log %s: %w", r.id, err)
		}
		if err := emit(leakscanc.Chunk{
			EnvironmentID: r.env, ResourceType: "build_run", ResourceID: r.id, ResourceName: r.name,
			Location: "log", History: true, Text: []byte(log),
		}); err != nil {
			return err
		}
		if scope.SetCursor != nil {
			if err := scope.SetCursor(ctx, buildLogCursorKey, r.finished+"|"+r.id); err != nil {
				return err
			}
		}
	}
	return nil
}

// finishedAfter lists the builds after the cursor, oldest first. The cursor is "finished_at|id":
// finish times have second precision, so two builds finishing in one second are told apart by id.
func (l buildLogLeakSource) finishedAfter(ctx context.Context, cursor string) ([]buildLogRow, error) {
	after, afterID, _ := strings.Cut(cursor, "|")
	rows, err := l.db.QueryContext(ctx, `SELECT r.id, r.environment_id, d.name, r.finished_at FROM build_runs r
		JOIN build_definitions d ON d.id = r.definition_id
		WHERE r.finished_at IS NOT NULL AND (r.finished_at > ? OR (r.finished_at = ? AND r.id > ?))
		ORDER BY r.finished_at, r.id LIMIT 1000`, after, after, afterID)
	if err != nil {
		return nil, fmt.Errorf("listing build logs for the leak scan: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var runs []buildLogRow
	for rows.Next() {
		var r buildLogRow
		if err := rows.Scan(&r.id, &r.env, &r.name, &r.finished); err != nil {
			return nil, fmt.Errorf("reading a build run for the leak scan: %w", err)
		}
		runs = append(runs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing build logs for the leak scan: %w", err)
	}
	return runs, nil
}

// registerLeakSource gives the leak scan the build log source.
func registerLeakSource(db *sql.DB) { leakscanc.Register(buildLogLeakSource{db: db}) }
