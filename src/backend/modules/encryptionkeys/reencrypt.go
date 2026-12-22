// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	coordc "github.com/therealmcsparrow/mcharbor/core/contracts/coordinator"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/quiesce"
)

const (
	// defaultBatch bounds one read and one write transaction, so no write lock is held long.
	defaultBatch = 200
	// defaultPause lets other writers in between batches.
	defaultPause = 50 * time.Millisecond
	// defaultTick is how often the leader looks for a run to resume or a follow-up sweep to start.
	defaultTick = time.Minute
	// retireWindow is the gap between the two clean sweeps a retiring key needs; it is far
	// longer than the 30 s ring reload, so a node still sealing under the old key is caught.
	retireWindow = 10 * time.Minute
	// leaderName is the lease the sweep runs under, so a cluster sweeps once.
	leaderName = "encryptionkeys.rekey"
	// ReasonRotation is a run RotateDataKey starts.
	ReasonRotation = "rotation"
	// ReasonManual is a run an operator asked for ("re-encrypt now").
	ReasonManual = "manual"
	// ReasonFollowUp is the sweep that confirms a retiring key holds no values any more.
	ReasonFollowUp = "follow_up"
	// ReasonMasterChange is the sweep a boot starts after re-wrapping the ring for a new master, so
	// v1 values sealed with the old master move under the ring.
	ReasonMasterChange = "master_change"
)

// Rekeyer re-encrypts every registered and discovered value under the active data key in the
// background, resumes after a crash from its saved progress, and retires keys nothing uses.
type Rekeyer struct {
	store  *Store
	db     *sql.DB
	enc    *encryption.Service
	logger *slog.Logger
	leader coordc.Leader
	// reload refreshes this node's ring before a run, so it seals under the newest key.
	reload func(ctx context.Context) error

	batch int
	pause time.Duration
	tick  time.Duration
	now   func() time.Time
	// keys reads the stored ring after a rotation; a seam so a test can fail it after the commit.
	keys func(ctx context.Context) ([]encryption.WrappedKey, error)
	// beforeWrite and afterBatch are test seams around each batch's write transaction.
	beforeWrite func(r Rule)
	afterBatch  func(r Rule)
	// onFinish receives every finished run; the module audits its result at warning severity.
	onFinish func(ctx context.Context, run *Run)
	// declared reads the loaded plugins' encrypted-columns declarations; a seam for tests.
	declared func() []plugincaps.Capability

	wake chan struct{}
	life sync.Mutex
	stop context.CancelFunc
	done chan struct{}
}

// NewRekeyer returns a Rekeyer over database; leader may be nil (single node) and reload may be
// nil (the ring is reloaded by the 30 s job anyway).
func NewRekeyer(store *Store, database *sql.DB, enc *encryption.Service, logger *slog.Logger, leader coordc.Leader, reload func(context.Context) error) *Rekeyer {
	if logger == nil {
		logger = slog.Default()
	}
	return &Rekeyer{
		store: store, db: database, enc: enc, logger: logger, leader: leader, reload: reload, keys: store.Keys,
		batch: defaultBatch, pause: defaultPause, tick: defaultTick, now: time.Now, declared: plugincaps.Default.EncryptedColumns,
		wake: make(chan struct{}, 1),
	}
}

// StartRun creates a re-encryption run and wakes the worker; it refuses with ErrRunActive while
// another run is in progress and with encryption.ErrNoRing before a ring exists.
func (w *Rekeyer) StartRun(ctx context.Context, reason string) (*Run, error) {
	if w.enc.ActiveKid() == "" {
		return nil, encryption.ErrNoRing
	}
	run, err := w.store.createRun(ctx, reason, w.now())
	if err != nil {
		return nil, err
	}
	w.Kick()
	return run, nil
}

// RotateDataKey makes a new data key active, moves the old one to retiring, loads the new ring and
// starts a run (one already running is left to finish; a follow-up covers the rest). A non-empty
// kid with an error means the rotation committed and only a later step failed: do not rotate again.
func (w *Rekeyer) RotateDataKey(ctx context.Context) (string, error) {
	kid, wrapped, raw, err := w.enc.WrapNewKey(encryption.KindData)
	clear(raw)
	if err != nil {
		return "", fmt.Errorf("making a new data key: %w", err)
	}
	if err := w.store.rotateData(ctx, encryption.WrappedKey{Kid: kid, Kind: encryption.KindData, Wrapped: wrapped, State: encryption.StateActive}, w.now()); err != nil {
		return "", err
	}
	// The rotation is committed from here on; the 30 s reload installs the ring if these fail.
	keys, err := w.keys(ctx)
	if err != nil {
		return kid, fmt.Errorf("%w: %w", ErrKeyRing, err)
	}
	if err := w.enc.LoadRing(keys); err != nil {
		return kid, fmt.Errorf("%w: %w", ErrKeyRing, err)
	}
	if _, err := w.StartRun(ctx, ReasonRotation); err != nil && !errors.Is(err, ErrRunActive) {
		return kid, err
	}
	return kid, nil
}

// Kick wakes the worker without waiting for its next tick.
func (w *Rekeyer) Kick() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Start begins the background worker; it resumes an unfinished run on its first pass. The boot
// context's values are kept but not its cancellation, since boot ends long before the worker.
func (w *Rekeyer) Start(ctx context.Context) error {
	w.life.Lock()
	defer w.life.Unlock()
	if w.stop != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	w.stop, w.done = cancel, make(chan struct{})
	done := w.done
	// goroutine lifecycle: ends when Stop cancels ctx; Stop waits on done.
	go func() {
		defer close(done)
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			case <-w.wake:
			}
			if err := w.Tick(ctx); err != nil && ctx.Err() == nil {
				w.logger.Warn("re-encryption pass failed; it resumes on the next tick", "error", err)
			}
			timer.Reset(w.tick)
		}
	}()
	return nil
}

// Stop cancels the worker mid-batch (the batch's transaction rolls back, its progress is kept)
// and waits for it, or for ctx.
func (w *Rekeyer) Stop(ctx context.Context) error {
	w.life.Lock()
	stop, done := w.stop, w.done
	w.stop, w.done = nil, nil
	w.life.Unlock()
	if stop == nil {
		return nil
	}
	stop()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Tick runs one worker pass on the leader: it finishes the running run, or starts a follow-up
// sweep when a retiring key is waiting and the last run ended at least retireWindow ago.
func (w *Rekeyer) Tick(ctx context.Context) error {
	if quiesce.Active() {
		return nil
	}
	if w.leader != nil && !w.leader.LeaderOf(ctx, leaderName) {
		return nil
	}
	if w.enc.ActiveKid() == "" {
		return nil
	}
	run, err := w.store.RunningRun(ctx)
	if err != nil {
		return err
	}
	if run == nil {
		due, err := w.followUpDue(ctx)
		if err != nil || !due {
			return err
		}
		run, err = w.store.createRun(ctx, ReasonFollowUp, w.now())
		if errors.Is(err, ErrRunActive) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	return w.process(ctx, run)
}

// followUpDue reports whether a retiring key waits for a sweep and the last run is old enough.
func (w *Rekeyer) followUpDue(ctx context.Context) (bool, error) {
	keys, err := w.store.retiringKeys(ctx)
	if err != nil || len(keys) == 0 {
		return false, err
	}
	last, err := w.store.LatestRun(ctx)
	if err != nil {
		return false, err
	}
	if last == nil || last.FinishedAt == nil {
		return true, nil
	}
	return !w.now().Before(last.FinishedAt.Add(retireWindow)), nil
}

// sweep holds one run's view of what it found, for the retire check.
type sweep struct {
	// found counts values seen under each non-active kid during this run.
	found map[string]int
	// complete is false when the run resumed after a crash or a column failed to read, since
	// then values seen before may be missing from found.
	complete bool
}

// process walks every column of run, column by column and batch by batch, then decides which
// retiring keys can move on and closes the run.
func (w *Rekeyer) process(ctx context.Context, run *Run) error {
	if w.reload != nil {
		if err := w.reload(ctx); err != nil {
			w.logger.Warn("reloading the key ring before re-encryption failed; using the loaded ring", "error", err)
		}
	}
	driver := driverOf()
	rules, err := existingRules(ctx, w.db, driver, Registry())
	if err != nil {
		return err
	}
	disc, err := DiscoverPluginRules(ctx, w.db, driver, Registry(), w.declared())
	if err != nil {
		return err
	}
	// bounded by the declared plugin columns
	for _, name := range disc.Undeclared {
		w.logger.Warn("a plugin declares an encrypted column its table does not have as text; the declaration is ignored for it", "column", name)
	}
	all := slices.Concat(rules, disc.Rules)
	saved, err := w.store.runProgress(ctx, run.ID)
	if err != nil {
		return err
	}
	sw := sweep{found: map[string]int{}, complete: len(saved) == 0}
	if len(saved) == 0 {
		if err := w.store.setRunTotals(ctx, run.ID, w.countCandidates(ctx, driver, all), w.countSkippedWithValues(ctx, driver, disc.Skipped), w.now()); err != nil {
			return err
		}
	}
	// bounded by the discovered plugin tables
	for _, u := range disc.Unreadable {
		w.logger.Warn("re-encryption passed over a plugin table it cannot describe; it is retried by the next run", "table", u.Table, "error", u.Err)
		if _, done := saved[progressKey(u.Table, unreadableColumn)]; done {
			continue
		}
		if err := w.store.recordUnreadable(ctx, run.ID, u.Table, w.now()); err != nil {
			return err
		}
	}
	// bounded by the registry and the discovered plugin columns
	for _, r := range all {
		p := saved[progressKey(r.Table, r.Value)]
		if p.finished {
			continue
		}
		if err := w.sweepRule(ctx, driver, run.ID, r, p.cursor, &sw); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if errors.Is(err, ErrRunGone) || errors.Is(err, errQuiesced) {
				// The database is being replaced or was: stop here, never write the next column.
				return err
			}
			sw.complete = false
			w.logger.Warn("re-encryption could not walk a column; it is retried by the next run", "table", r.Table, "column", r.Value, "error", err)
		}
	}
	if quiesce.Active() {
		return errQuiesced
	}
	if err := w.retire(ctx, driver, run, all, disc.Skipped, sw); err != nil {
		return err
	}
	if err := w.store.finishRun(ctx, run.ID, w.now()); err != nil {
		return err
	}
	if done, err := w.store.LatestRun(ctx); err == nil && done != nil {
		w.logger.Warn("re-encryption run finished", "run", done.ID, "reason", done.Reason, "done", done.Done,
			"failed", done.Failed, "plugin_unconverted", done.PluginUnconverted, "skipped_tables", done.SkippedTables)
		if w.onFinish != nil {
			w.onFinish(ctx, done)
		}
	}
	return nil
}

// driverOf is the open connection's driver, SQLite when none was recorded.
func driverOf() db.Driver {
	if d := db.DriverOf(); d != "" {
		return d
	}
	return db.DriverSQLite
}

// candidatePattern finds rows that may hold a sealed value; the cell logic decides.
const candidatePattern = "%enc:%"

// countCandidates estimates the run's workload for the status page; a column it cannot count
// adds nothing rather than failing the run.
func (w *Rekeyer) countCandidates(ctx context.Context, driver db.Driver, rules []Rule) int64 {
	var total int64
	// bounded by the registry and the discovered plugin columns
	for _, r := range rules {
		var n int64
		q := `SELECT COUNT(*) FROM ` + db.QuoteIdent(driver, r.Table) + ` WHERE ` + db.QuoteIdent(driver, r.Value) + ` LIKE ?`
		if err := w.db.QueryRowContext(ctx, q, candidatePattern).Scan(&n); err == nil {
			total += n
		}
	}
	return total
}

// countSkippedWithValues counts the plugin tables the sweep cannot walk that hold a sealed-looking
// cell; the host's own composite-key plugin_* tables hold none and so are not reported.
func (w *Rekeyer) countSkippedWithValues(ctx context.Context, driver db.Driver, skipped []SkippedTable) int {
	n := 0
	// bounded by the discovered plugin tables
	for _, s := range skipped {
		for _, c := range s.Columns {
			var hit int
			q := `SELECT COUNT(*) FROM ` + db.QuoteIdent(driver, s.Table) + ` WHERE ` + db.QuoteIdent(driver, c) + ` LIKE ?`
			if err := w.db.QueryRowContext(ctx, q, "%enc:v%").Scan(&hit); err == nil && hit > 0 {
				n++
				break
			}
		}
	}
	return n
}

// row is one candidate cell with its key values as the driver returned them.
type row struct {
	keys  []any
	value string
	aad   string
}

// sweepRule walks one column from cursor to its end.
func (w *Rekeyer) sweepRule(ctx context.Context, driver db.Driver, runID string, r Rule, cursor string, sw *sweep) error {
	if err := w.store.ensureProgress(ctx, runID, r, w.now()); err != nil {
		return err
	}
	after, err := decodeCursor(cursor, r)
	if err != nil {
		return err
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if quiesce.Active() {
			return errQuiesced
		}
		page, err := w.readPage(ctx, driver, r, after)
		if err != nil {
			return err
		}
		if len(page) == 0 {
			return w.store.finishProgress(ctx, runID, r, w.now())
		}
		last := page[len(page)-1].keys
		next, err := encodeCursor(last)
		if err != nil {
			return err
		}
		if err := w.writePage(ctx, driver, runID, r, page, next, sw); err != nil {
			return err
		}
		if w.afterBatch != nil {
			w.afterBatch(r)
		}
		after = last
		if len(page) < w.batch {
			return w.store.finishProgress(ctx, runID, r, w.now())
		}
		if err := sleepCtx(ctx, w.pause); err != nil {
			return err
		}
	}
}

// readPage reads the next batch of rows after the cursor that may hold a sealed value, and
// closes the cursor before returning so a single-connection database can write.
func (w *Rekeyer) readPage(ctx context.Context, driver db.Driver, r Rule, after []any) ([]row, error) {
	cols := make([]string, 0, len(r.Keys)+2)
	for _, k := range r.Keys {
		cols = append(cols, db.QuoteIdent(driver, k))
	}
	cols = append(cols, db.QuoteIdent(driver, r.Value))
	if r.AAD != "" {
		cols = append(cols, db.QuoteIdent(driver, r.AAD))
	}
	where, args := keyAfter(driver, r.Keys, after)
	args = append([]any{candidatePattern}, args...)
	args = append(args, w.batch)
	q := `SELECT ` + strings.Join(cols, ", ") + ` FROM ` + db.QuoteIdent(driver, r.Table) +
		` WHERE ` + db.QuoteIdent(driver, r.Value) + ` LIKE ?` + where +
		` ORDER BY ` + strings.Join(cols[:len(r.Keys)], ", ") + ` LIMIT ?`
	rows, err := w.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", r.Name(), err)
	}
	defer func() { db.CloseRows(rows) }()
	var out []row
	for rows.Next() {
		keys := make([]any, len(r.Keys))
		dest := make([]any, 0, len(cols))
		for i := range keys {
			dest = append(dest, &keys[i])
		}
		var value, aad sql.NullString
		dest = append(dest, &value)
		if r.AAD != "" {
			dest = append(dest, &aad)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, fmt.Errorf("reading %s: %w", r.Name(), err)
		}
		for i, k := range keys {
			if b, ok := k.([]byte); ok {
				keys[i] = string(b)
			}
		}
		out = append(out, row{keys: keys, value: value.String, aad: aad.String})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reading %s: %w", r.Name(), err)
	}
	return out, nil
}

// keyAfter builds "AND (k1 > ? OR (k1 = ? AND k2 > ?))" for the cursor; none before the first batch.
func keyAfter(driver db.Driver, keys []string, after []any) (string, []any) {
	if len(after) == 0 {
		return "", nil
	}
	var ors []string
	var args []any
	for i := range keys {
		var ands []string
		for j := 0; j < i; j++ {
			ands = append(ands, db.QuoteIdent(driver, keys[j])+" = ?")
			args = append(args, after[j])
		}
		ands = append(ands, db.QuoteIdent(driver, keys[i])+" > ?")
		args = append(args, after[i])
		ors = append(ors, "("+strings.Join(ands, " AND ")+")")
	}
	return " AND (" + strings.Join(ors, " OR ") + ")", args
}

// encodeCursor saves key values as a JSON array of strings.
func encodeCursor(keys []any) (string, error) {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprint(k)
	}
	raw, err := json.Marshal(parts)
	if err != nil {
		return "", fmt.Errorf("saving re-encryption cursor: %w", err)
	}
	return string(raw), nil
}

// decodeCursor reads a saved cursor back, as integers for an integer key.
func decodeCursor(cursor string, r Rule) ([]any, error) {
	if cursor == "" {
		return nil, nil
	}
	var parts []string
	if err := json.Unmarshal([]byte(cursor), &parts); err != nil || len(parts) != len(r.Keys) {
		return nil, fmt.Errorf("re-encryption cursor of %s is unreadable", r.Name())
	}
	out := make([]any, len(parts))
	for i, p := range parts {
		out[i] = p
		if i < len(r.IntKeys) && r.IntKeys[i] {
			n, err := strconv.ParseInt(p, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("re-encryption cursor of %s is unreadable", r.Name())
			}
			out[i] = n
		}
	}
	return out, nil
}

// rowLabel is the key of a row for logs; key values are ids, never credentials.
func rowLabel(keys []any) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprint(k)
	}
	return strings.Join(parts, "/")
}

// writePage re-seals a batch outside any transaction, then writes the changed cells and the
// batch's progress in one short transaction. Each write is conditional on the value read, so a
// concurrent writer keeps its value; that row is moved by the next run if it needs it.
func (w *Rekeyer) writePage(ctx context.Context, driver db.Driver, runID string, r Rule, page []row, cursor string, sw *sweep) error {
	rs := resealer{enc: w.enc, active: w.enc.ActiveKid()}
	type change struct {
		keys     []any
		old, new string
	}
	var changes []change
	var counts batchCounts
	for _, c := range page {
		var res result
		switch r.Kind {
		case RuleVault:
			res = rs.vault(c.value, c.aad) //nolint:contextcheck // encryption.Service takes no context; its unknown-kid reload bounds itself
		case RuleJSONMap:
			res = rs.jsonMap(c.value, r.V1Wrapped) //nolint:contextcheck // encryption.Service takes no context; its unknown-kid reload bounds itself
		case RulePlugin:
			res = rs.pluginCell(c.value) //nolint:contextcheck // encryption.Service takes no context; its unknown-kid reload bounds itself
		case RulePluginJSON:
			res = rs.pluginJSON(c.value, r.JSONPaths) //nolint:contextcheck // encryption.Service takes no context; its unknown-kid reload bounds itself
		default:
			res = rs.plain(c.value) //nolint:contextcheck // encryption.Service takes no context; its unknown-kid reload bounds itself
		}
		for _, kid := range res.kids {
			sw.found[kid]++
		}
		if res.unconverted {
			counts.unconverted++
		}
		if res.err != nil {
			counts.failed++
			w.logger.Warn("re-encryption skipped a value", "table", r.Table, "column", r.Value, "row", rowLabel(c.keys), "reason", failReason(res.err))
		}
		if res.changed {
			changes = append(changes, change{keys: c.keys, old: c.value, new: res.value})
		}
	}
	if w.beforeWrite != nil {
		w.beforeWrite(r)
	}
	conds := make([]string, 0, len(r.Keys)+1)
	for _, k := range r.Keys {
		conds = append(conds, db.QuoteIdent(driver, k)+" = ?")
	}
	conds = append(conds, db.QuoteIdent(driver, r.Value)+" = ?")
	update := `UPDATE ` + db.QuoteIdent(driver, r.Table) + ` SET ` + db.QuoteIdent(driver, r.Value) + ` = ? WHERE ` + strings.Join(conds, " AND ")
	var txErr error
	// The maintenance gate: a restore closes it and drains this batch before it writes, and a batch
	// that reaches here after the gate closed writes nothing.
	ran := quiesce.Run(func() {
		txErr = db.TxContext(ctx, w.db, func(tx *sql.Tx) error {
			applied := counts
			for _, ch := range changes {
				args := append(append([]any{ch.new}, ch.keys...), ch.old)
				res, err := tx.ExecContext(ctx, update, args...)
				if err != nil {
					return fmt.Errorf("writing %s: %w", r.Name(), err)
				}
				if db.RowsAffected(res) == 1 {
					applied.done++
				}
			}
			return saveBatch(ctx, tx, runID, r, cursor, applied, w.now())
		})
	})
	if !ran {
		return errQuiesced
	}
	return txErr
}

// errQuiesced stops a run while the maintenance gate is closed (a restore or a database copy); the
// run resumes from its saved position once the gate opens, or never if the database was replaced.
var errQuiesced = errors.New("encryptionkeys: paused for maintenance")

// retire runs the census for every retiring key and moves it along: a sweep that saw a value
// under the key (moved or left) closes its window, the first sweep that saw none opens it, and a
// second such sweep that began at least retireWindow later retires the key.
func (w *Rekeyer) retire(ctx context.Context, driver db.Driver, run *Run, rules []Rule, skipped []SkippedTable, sw sweep) error {
	keys, err := w.store.retiringKeys(ctx)
	if err != nil {
		return err
	}
	now := w.now()
	for _, k := range keys {
		left, err := w.census(ctx, driver, k.kid, rules, skipped)
		if err != nil {
			return err
		}
		switch {
		case left > 0 || sw.found[k.kid] > 0:
			// A sweep that saw a value under the key is not clean, even when it moved it.
			if k.cleanSince != nil {
				err = w.store.setCleanSince(ctx, k.kid, nil, now)
			}
		case !sw.complete:
			// A resumed run cannot vouch for the rows it walked before the crash.
		case k.cleanSince == nil:
			err = w.store.setCleanSince(ctx, k.kid, &now, now)
		case !run.StartedAt.Before(k.cleanSince.Add(retireWindow)):
			err = w.store.retireKey(ctx, k.kid, now)
			if err == nil {
				w.logger.Warn("data key retired: two sweeps ten minutes apart found no value under it", "kid", k.kid)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// census counts cells that still name kid anywhere in a swept or skipped column, embedded
// values included, so a key is never retired while a known value uses it.
func (w *Rekeyer) census(ctx context.Context, driver db.Driver, kid string, rules []Rule, skipped []SkippedTable) (int64, error) {
	cols := make([]Rule, 0, len(rules))
	cols = append(cols, rules...)
	for _, s := range skipped {
		for _, c := range s.Columns {
			cols = append(cols, Rule{Table: s.Table, Value: c})
		}
	}
	var total int64
	// bounded by the registry and the discovered plugin columns
	for _, r := range cols {
		col := db.QuoteIdent(driver, r.Value)
		q := `SELECT COUNT(*) FROM ` + db.QuoteIdent(driver, r.Table) + ` WHERE ` + col + ` LIKE ? OR ` + col + ` LIKE ?`
		var n int64
		if err := w.db.QueryRowContext(ctx, q, "%enc:v2:"+kid+":%", "%enc:v2a:"+kid+":%").Scan(&n); err != nil {
			if ctx.Err() != nil {
				return 0, ctx.Err()
			}
			// A column that cannot be counted may hold the key, so it holds the key; the run still ends.
			w.logger.Warn("could not count values under a retiring key; the key stays retiring", "table", r.Table, "column", r.Value, "error", err)
			n = 1
		}
		total += n
	}
	return total, nil
}
