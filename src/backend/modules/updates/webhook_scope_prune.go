// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"

	envc "github.com/therealmcsparrow/mcharbor/core/contracts/environments"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// scopeColumn names one of the two scope columns of update_webhooks.
type scopeColumn string

const (
	scopePolicies scopeColumn = "policy_ids"
	scopeEnvs     scopeColumn = "environment_ids"
)

// scopeExecer is the part of *sql.DB and *sql.Tx the scope rewrite needs.
type scopeExecer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// rewriteWebhookScope replaces id by replacement (or drops it when replacement is empty)
// in column of every webhook that lists it. A list that would end up empty keeps its dead
// id, because an empty list means no limit and pruning must never widen a webhook's reach.
func rewriteWebhookScope(ctx context.Context, q scopeExecer, column scopeColumn, id, replacement string, now time.Time) error {
	changes, err := scopeChanges(ctx, q, column, id, replacement)
	if err != nil {
		return err
	}
	for _, c := range changes { // bounded by the rows read above
		// SQL identifier: column is one of the two scopeColumn constants.
		if _, err := q.ExecContext(ctx, `UPDATE update_webhooks SET `+string(column)+` = ?, updated_at = ? WHERE id = ?`,
			c.raw, now.Format(time.RFC3339), c.id); err != nil {
			return fmt.Errorf("pruning update webhook scope: %w", err)
		}
	}
	return nil
}

// scopeChange is one webhook whose stored list must be rewritten to raw.
type scopeChange struct {
	id  string
	raw string
}

// scopeChanges reads every webhook scope and returns the rewrites for those listing id,
// before any UPDATE runs, so no cursor is open while the table is written.
func scopeChanges(ctx context.Context, q scopeExecer, column scopeColumn, id, replacement string) ([]scopeChange, error) {
	// SQL identifier: column is one of the two scopeColumn constants.
	rows, err := q.QueryContext(ctx, `SELECT id, `+string(column)+` FROM update_webhooks LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("reading update webhook scopes: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var changes []scopeChange
	for rows.Next() {
		var wid, raw string
		if err := rows.Scan(&wid, &raw); err != nil {
			return nil, fmt.Errorf("scanning update webhook scope: %w", err)
		}
		ids := decodeScopeIDs(raw)
		if !slices.Contains(ids, id) {
			continue
		}
		next := make([]string, 0, len(ids))
		for _, v := range ids {
			if v == id {
				v = replacement
			}
			if v != "" {
				next = append(next, v)
			}
		}
		if len(next) == 0 {
			continue
		}
		enc, _ := encodeScopeIDs(next)
		changes = append(changes, scopeChange{id: wid, raw: enc})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading update webhook scopes: %w", err)
	}
	return changes, nil
}

// SubscribeEnvironmentScope keeps update webhook scopes honest when an environment goes
// away: a deleted id is dropped and a merged-away id becomes the surviving one.
func SubscribeEnvironmentScope(bus *hooks.Bus, database *sql.DB, log func(msg string, err error)) error {
	now := func() time.Time { return time.Now().UTC() }
	if _, err := hooks.Subscribe(bus, envc.DeletedEvent, func(ctx context.Context, d envc.Deleted) {
		if err := rewriteWebhookScope(ctx, database, scopeEnvs, d.ID, "", now()); err != nil && log != nil {
			log("pruning update webhook scopes after environment delete", err)
		}
	}); err != nil {
		return fmt.Errorf("subscribing to %s: %w", envc.DeletedEvent.Name(), err)
	}
	if _, err := hooks.Subscribe(bus, envc.MergedEvent, func(ctx context.Context, m envc.Merged) {
		if err := rewriteWebhookScope(ctx, database, scopeEnvs, m.SourceID, m.TargetID, now()); err != nil && log != nil {
			log("rewriting update webhook scopes after environment merge", err)
		}
	}); err != nil {
		return fmt.Errorf("subscribing to %s: %w", envc.MergedEvent.Name(), err)
	}
	return nil
}
