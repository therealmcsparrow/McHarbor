// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// seedClaimStale is how long a claimed upgrade seed may run before another node may take it over;
// a node that died mid-seed must not leave references unrecorded forever.
const seedClaimStale = 10 * time.Minute

// Background retries of a seed that did not finish start at seedRetryFirst and double up to
// seedRetryMax, so a seed another node holds, or one that failed, is picked up without hammering.
// Variables only so a test can shorten them.
var (
	seedRetryFirst = 30 * time.Second
	seedRetryMax   = 10 * time.Minute
)

// RunReferenceSeedOnce runs seed when table still holds its 'pending' marker row and this node
// claims it first, then deletes the row. A module's migration writes the row, so the seed runs once
// per installation however many nodes boot. A failed seed releases the claim for the next try.
func RunReferenceSeedOnce(ctx context.Context, db *sql.DB, table string, seed func(ctx context.Context) error) (bool, error) {
	now := time.Now().UTC()
	res, err := db.ExecContext(ctx, fmt.Sprintf( // SQL identifier: table is the calling module's compiled-in marker table constant
		"UPDATE %s SET claimed_at = ?, updated_at = ? WHERE id = 'pending' AND (claimed_at IS NULL OR claimed_at < ?)", table),
		now.Format(time.RFC3339), now.Format(time.RFC3339), now.Add(-seedClaimStale).Format(time.RFC3339))
	if err != nil {
		return false, fmt.Errorf("claiming the secret reference seed in %s: %w", table, err)
	}
	if coredb.RowsAffected(res) == 0 {
		return false, nil
	}
	if err := seed(ctx); err != nil {
		if _, rerr := db.ExecContext(context.WithoutCancel(ctx), fmt.Sprintf( // SQL identifier: table is the calling module's compiled-in marker table constant
			"UPDATE %s SET claimed_at = NULL WHERE id = 'pending'", table)); rerr != nil {
			slog.Warn("releasing the secret reference seed claim failed", "table", table, "error", rerr)
		}
		return false, err
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf( // SQL identifier: table is the calling module's compiled-in marker table constant
		"DELETE FROM %s WHERE id = 'pending'", table)); err != nil {
		return true, fmt.Errorf("finishing the secret reference seed in %s: %w", table, err)
	}
	return true, nil
}

// SeedGate is one module's upgrade seed: whether it has finished, which decides when resolution
// may insist on recorded references, and the retries that get it finished.
type SeedGate struct {
	db     *sql.DB
	table  string
	done   atomic.Bool
	marker atomic.Pointer[time.Time]
}

// seedStuckAfter is how many failed tries make an incomplete seed an admin-visible warning.
const seedStuckAfter = 5

// NewSeedGate watches table, the module's marker table. A nil gate counts as complete.
func NewSeedGate(db *sql.DB, table string) *SeedGate {
	if db == nil {
		return nil
	}
	return &SeedGate{db: db, table: table}
}

// Complete reports whether the seed has finished on any node. Until it has, a reference stored
// before the upgrade is not yet recorded, so resolution must not refuse it for that. A read error
// counts as complete, so a database fault never relaxes the check.
func (g *SeedGate) Complete(ctx context.Context) bool {
	if g == nil {
		return true
	}
	pending, err := g.pending(ctx)
	if err != nil {
		slog.Warn("reading the secret reference seed marker failed; enforcing recorded references", "table", g.table, "error", err)
		return true
	}
	return !pending
}

// Enforce reports whether a resolve for a resource last saved at savedAt must insist on recorded
// references. It must once the seed is complete; before that, it still must for a resource saved
// after the upgrade (the marker's created_at), because that save already checked its references.
// A savedAt that cannot be read counts as before the upgrade only while the seed is pending.
func (g *SeedGate) Enforce(ctx context.Context, savedAt string) bool {
	if g.Complete(ctx) {
		return true
	}
	upgraded, ok := g.upgradedAt(ctx)
	saved, sok := parseStoredTime(savedAt)
	return ok && sok && saved.After(upgraded)
}

// EnforceFor is Enforce for one resource that has no exact save time of its own (a run also moves
// its updated_at): savedAt is its creation time, and a reference row a checked save (or the seed)
// wrote for it after the upgrade counts as a save too, so such a resource is enforced at once.
func (g *SeedGate) EnforceFor(ctx context.Context, resourceType, resourceID, savedAt string) bool {
	if g.Enforce(ctx, savedAt) {
		return true
	}
	var latest sql.NullString
	if err := g.db.QueryRowContext(ctx,
		`SELECT MAX(created_at) FROM secret_references WHERE resource_type = ? AND resource_id = ?`,
		resourceType, resourceID).Scan(&latest); err != nil {
		slog.Warn("reading a resource's secret references failed; enforcing recorded references", "resource", resourceID, "error", err)
		return true
	}
	return g.Enforce(ctx, latest.String)
}

// upgradedAt is when the module's migration wrote the marker, read once.
func (g *SeedGate) upgradedAt(ctx context.Context) (time.Time, bool) {
	if v := g.marker.Load(); v != nil {
		return *v, true
	}
	var raw string
	if err := g.db.QueryRowContext(ctx, fmt.Sprintf( // SQL identifier: table is the calling module's compiled-in marker table constant
		"SELECT created_at FROM %s WHERE id = 'pending'", g.table)).Scan(&raw); err != nil {
		return time.Time{}, false
	}
	t, ok := parseStoredTime(raw)
	if ok {
		g.marker.Store(&t)
	}
	return t, ok
}

// storedTimeLayouts are the forms a timestamp column comes back in: Go's RFC3339 writes, and
// CURRENT_TIMESTAMP from SQLite and MySQL (UTC, no zone) and Postgres (with an offset).
var storedTimeLayouts = []string{
	time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05.999999999Z07", "2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05",
}

func parseStoredTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	for _, layout := range storedTimeLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

// pending reports whether the marker row is still there; once it is gone it never comes back.
func (g *SeedGate) pending(ctx context.Context) (bool, error) {
	if g.done.Load() {
		return false, nil
	}
	var n int
	if err := g.db.QueryRowContext(ctx, fmt.Sprintf( // SQL identifier: table is the calling module's compiled-in marker table constant
		"SELECT COUNT(*) FROM %s WHERE id = 'pending'", g.table)).Scan(&n); err != nil {
		return false, fmt.Errorf("reading the secret reference seed marker in %s: %w", g.table, err)
	}
	if n == 0 {
		g.done.Store(true)
		return false, nil
	}
	return true, nil
}

// Run tries the seed now and, while it is not complete, again in the background with a growing
// pause until it is or ctx ends. It returns after the first try; each skip is logged. After
// seedStuckAfter tries stuck is called once, so the module can make it visible to an admin.
func (g *SeedGate) Run(ctx context.Context, seed func(ctx context.Context) error, stuck func(ctx context.Context, tries int)) {
	if g == nil || g.attempt(ctx, seed) {
		return
	}
	wait, maxWait := seedRetryFirst, seedRetryMax
	go func() {
		for tries := 1; ; tries++ {
			if tries == seedStuckAfter {
				slog.Error("recording existing secret references is still incomplete; until it finishes, resources saved before the upgrade resolve references McHarbor never recorded",
					"table", g.table, "tries", tries)
				if stuck != nil {
					stuck(ctx, tries)
				}
			}
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			if g.attempt(ctx, seed) {
				return
			}
			wait = min(wait*2, maxWait)
		}
	}()
}

// attempt runs one seed try and reports whether the seed is now complete.
func (g *SeedGate) attempt(ctx context.Context, seed func(ctx context.Context) error) bool {
	ran, err := RunReferenceSeedOnce(ctx, g.db, g.table, seed)
	if err != nil {
		slog.Warn("recording existing secret references failed; retrying", "table", g.table, "error", err)
	}
	if ran {
		slog.Info("recorded the secret references stored before saves were checked", "table", g.table)
	}
	pending, perr := g.pending(ctx)
	if perr != nil {
		slog.Warn("recording existing secret references: the marker could not be read; retrying", "table", g.table, "error", perr)
		return false
	}
	if !pending {
		return true
	}
	if err == nil {
		slog.Info("recording existing secret references skipped: another node holds the claim; retrying", "table", g.table)
	}
	return false
}
