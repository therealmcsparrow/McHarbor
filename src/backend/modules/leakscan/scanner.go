// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/xid"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// RunBudget is the most text one run reads across every source. A run that reaches it stops and
// reports partial, naming the sources it did not finish.
const RunBudget int64 = 64 << 20

// heartbeatEvery is how often a running run marks itself alive, well inside staleRun.
const heartbeatEvery = 30 * time.Second

// Vault is the slice of the secrets service the scanner needs; *coresecrets.Service implements it.
type Vault interface {
	BackfillLeakPrints(ctx context.Context) (coresecrets.LeakBackfill, error)
	BackfillCopyLeakPrints(ctx context.Context) (coresecrets.LeakBackfill, error)
	LeakIndex(ctx context.Context) (*coresecrets.LeakIndex, error)
	DeliveredTo(ctx context.Context, secretID, envID, stack, container string) (bool, error)
	LeakSecrets(ctx context.Context, ids []string) (map[string]coresecrets.LeakSecret, error)
	ViewableLeakSecrets(ctx context.Context, userID string, ids []string) (map[string]coresecrets.LeakSecret, error)
	ViewableCopies(ctx context.Context, userID string, keys []coresecrets.CopyKey) (map[coresecrets.CopyKey]bool, error)
	LiveCopies(ctx context.Context, keys []coresecrets.CopyKey) (map[coresecrets.CopyKey]bool, error)
	WeakLeakSecrets(ctx context.Context) ([]coresecrets.LeakSecret, error)
	UnopenableLeakSecrets(ctx context.Context) ([]coresecrets.LeakSecret, error)
	NotScannableRefs(ctx context.Context, userID string) ([]coresecrets.NotScannableRef, error)
}

// Scanner runs scans over the registered sources. Runs execute on the leader only; any node may
// queue one, and a database claim keeps two runs from ever overlapping.
type Scanner struct {
	store   *Store
	vault   Vault
	sources func() []leakscanc.Source
	logger  *slog.Logger
	budget  int64
	// leader reports whether this node runs scans; nil means a single node that always does.
	leader func(context.Context) bool
	// node names this process in a claimed run, for the history.
	node string
	// beatEvery is the heartbeat period; a test shortens it.
	beatEvery time.Duration
	// onNew is told how many leak and old-value findings a run opened, for the in-app notice;
	// delivered findings never count. Nil does nothing.
	onNew func(ctx context.Context, leaks, oldValues int)

	drain sync.Mutex
}

// NewScanner builds a scanner over the registered sources.
func NewScanner(store *Store, vault Vault, logger *slog.Logger) *Scanner {
	if logger == nil {
		logger = slog.Default()
	}
	return &Scanner{store: store, vault: vault, sources: leakscanc.List, logger: logger, budget: RunBudget,
		node: xid.New().String(), beatEvery: heartbeatEvery}
}

// ErrRunning is a run asked for while another is in progress.
var ErrRunning = errors.New("a leak scan is already running")

// ErrNotLeader is a run asked of a node that does not run scans.
var ErrNotLeader = errors.New("this node does not run leak scans")

// IsLeader reports whether this node runs scans.
func (sc *Scanner) IsLeader(ctx context.Context) bool {
	return sc.leader == nil || sc.leader(ctx)
}

// Request queues a run for the leader and returns its id. A run already waiting is reused.
func (sc *Scanner) Request(ctx context.Context, trigger, userID string) (string, error) {
	return sc.store.QueueRun(ctx, trigger, userID)
}

// Drain runs every queued run, one after the other, on the leader only. A run that cannot be
// claimed because another is running stays queued for the next drain.
func (sc *Scanner) Drain(ctx context.Context) []Run {
	if !sc.IsLeader(ctx) {
		return nil
	}
	sc.drain.Lock()
	defer sc.drain.Unlock()
	// A run whose node died stops blocking (and reads as failed) as soon as the leader looks.
	if err := sc.store.AbandonRunning(ctx); err != nil {
		sc.logger.Warn("leakscan: closing abandoned runs failed", "error", err)
	}
	var out []Run
	for ctx.Err() == nil {
		id, ok, err := sc.store.NextQueued(ctx)
		if err != nil {
			sc.logger.Error("leakscan: reading the queue failed", "error", err)
			return out
		}
		if !ok {
			return out
		}
		claimed, err := sc.store.ClaimRun(ctx, id, sc.node)
		if err != nil {
			sc.logger.Error("leakscan: claiming a run failed", "error", err)
			return out
		}
		if !claimed {
			return out
		}
		out = append(out, sc.Execute(ctx, id, sc.store.now().UTC()))
	}
	return out
}

// heartbeat marks the run alive on a ticker, whatever its sources are doing, until the returned
// stop is called: a source quiet for minutes (inspects timing out over an agent) must not make a
// live run look abandoned to another node.
func (sc *Scanner) heartbeat(ctx context.Context, id string) func() {
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	// goroutine lifecycle: ends when the returned stop closes done (deferred by Execute) or ctx ends.
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(sc.beatEvery)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := sc.store.Heartbeat(ctx, id); err != nil {
					sc.logger.Warn("leakscan: heartbeat failed", "error", err)
				}
			}
		}
	}()
	return func() {
		close(done)
		wg.Wait()
	}
}

// RunNow queues, claims and runs one scan synchronously, on the leader only.
func (sc *Scanner) RunNow(ctx context.Context, trigger, userID string) (Run, error) {
	if !sc.IsLeader(ctx) {
		return Run{}, ErrNotLeader
	}
	sc.drain.Lock()
	defer sc.drain.Unlock()
	id, err := sc.Request(ctx, trigger, userID)
	if err != nil {
		return Run{}, err
	}
	claimed, err := sc.store.ClaimRun(ctx, id, sc.node)
	if err != nil {
		return Run{}, err
	}
	if !claimed {
		return Run{}, ErrRunning
	}
	return sc.Execute(ctx, id, sc.store.now().UTC()), nil
}

// Execute runs a claimed scan. A source that fails is logged and named in the run, and the run goes
// on with the next one.
func (sc *Scanner) Execute(ctx context.Context, id string, start time.Time) Run {
	run := Run{ID: id, Status: RunDone, Remainder: []string{}, Failed: []string{}}
	stopBeat := sc.heartbeat(ctx, id)
	defer stopBeat()
	if sc.IsLeader(ctx) {
		res, err := sc.vault.BackfillLeakPrints(ctx)
		switch {
		case err != nil:
			sc.logger.Error("leakscan: fingerprinting unprinted secret versions failed", "error", err)
			run.Failed = append(run.Failed, failedFingerprints)
		case res.Unopenable > 0:
			sc.logger.Warn("leakscan: secret values did not open; they are retried next run", "count", res.Unopenable)
			run.Failed = append(run.Failed, failedFingerprints)
		case res.Printed > 0:
			sc.logger.Info("leakscan: fingerprinted secret versions", "count", res.Printed)
		}
		sc.backfillCopiesOnce(ctx, &run)
	}
	idx, err := sc.vault.LeakIndex(ctx)
	if err != nil {
		sc.logger.Error("leakscan: loading the leak index failed", "error", err)
		run.Status = RunFailed
		run.Failed = append(run.Failed, "index")
		sc.finish(ctx, run)
		return run
	}
	settings, err := sc.store.Sources(ctx)
	if err != nil {
		sc.logger.Error("leakscan: reading source settings failed", "error", err)
		run.Status = RunFailed
		run.Failed = append(run.Failed, "settings")
		sc.finish(ctx, run)
		return run
	}
	runStart := start.Format(time.RFC3339)

	var (
		mu        sync.Mutex
		total     int64
		leaks     int
		oldValues int
		complete  []string
	)
	sources := sc.sources()
	for i, src := range sources {
		kind := src.Kind()
		if ctx.Err() != nil {
			for _, rest := range sources[i:] {
				run.Remainder = append(run.Remainder, rest.Kind())
			}
			run.Partial = true
			break
		}
		scope := leakscanc.Scope{
			Enabled:  enabledFunc(kind, settings),
			MaxBytes: maxBytesFor(kind, settings),
			Cursor: func(ctx context.Context, key string) string {
				return sc.store.Cursor(ctx, kind, key)
			},
			SetCursor: func(ctx context.Context, key, cursor string) error {
				return sc.store.SetCursor(ctx, kind, key, cursor)
			},
		}
		emit := func(c leakscanc.Chunk) error {
			mu.Lock()
			defer mu.Unlock()
			if total+int64(len(c.Text)) > sc.budget {
				return leakscanc.ErrBudget
			}
			total += int64(len(c.Text))
			l, o, err := sc.match(ctx, idx, kind, c)
			leaks += l
			oldValues += o
			return err
		}
		err := src.Scan(ctx, scope, emit)
		switch {
		case errors.Is(err, leakscanc.ErrBudget):
			for _, rest := range sources[i:] {
				run.Remainder = append(run.Remainder, rest.Kind())
			}
			run.Partial = true
		case err != nil:
			sc.logger.Error("leakscan: a source failed; the run goes on", "kind", kind, "error", err)
			run.Failed = append(run.Failed, kind)
			continue
		default:
			complete = append(complete, kind)
			continue
		}
		break
	}
	run.BytesScanned = total
	run.FindingsNew = leaks + oldValues
	// Resolution applies only where the kind was switched on: an environment a source did not read
	// did not see its literal go. Env and compose kinds do not depend on the agent flag.
	read := func(kind, envID string) bool { return enabledFunc(kind, settings)(envID, false) }
	if n, err := sc.store.ResolveUnseen(ctx, complete, read, runStart); err != nil {
		sc.logger.Error("leakscan: resolving findings no longer seen failed", "error", err)
	} else if n > 0 {
		sc.logger.Info("leakscan: resolved findings no longer seen", "count", n)
	}
	if n, err := sc.resolveGoneCopies(ctx); err != nil {
		sc.logger.Error("leakscan: resolving findings of dropped external copies failed", "error", err)
	} else if n > 0 {
		sc.logger.Info("leakscan: resolved findings of dropped external copies", "count", n)
	}
	sc.finish(ctx, run)
	if run.FindingsNew > 0 && sc.onNew != nil {
		sc.onNew(ctx, leaks, oldValues)
	}
	return run
}

// resolveGoneCopies resolves the findings of external copies that no longer exist (their source was
// deleted or reconfigured, which drops the copy and its prints): nothing is left to rotate, and an
// alert on one must not stay active forever. An acknowledged finding resolves too, keeping who
// accepted it and why, with a note that its source was removed.
func (sc *Scanner) resolveGoneCopies(ctx context.Context) (int, error) {
	open, err := sc.store.UnresolvedCopyFindings(ctx)
	if err != nil || len(open) == 0 {
		return 0, err
	}
	keys := make([]coresecrets.CopyKey, 0, len(open))
	for _, f := range open {
		keys = append(keys, coresecrets.CopyKey{SourceID: f.SourceID, Ref: f.Ref})
	}
	live, err := sc.vault.LiveCopies(ctx, keys)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range open {
		if live[coresecrets.CopyKey{SourceID: f.SourceID, Ref: f.Ref}] {
			continue
		}
		var err error
		if f.Acknowledged {
			err = sc.store.ResolveAcknowledged(ctx, f.ID, "source removed")
		} else {
			err = sc.store.Resolve(ctx, f.ID)
		}
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// copyBackfillKind and copyBackfillKey name the cursor row that marks the one-time fingerprinting
// of external copies stored before copies were printed at sync.
const (
	copyBackfillKind = "backfill"
	copyBackfillKey  = "external-copies"
)

// copyBackfillRetryPrefix starts the marker of a backfill that finished with copies it could not
// open: those are tried again once copyBackfillRetryAfter has passed, the rest are never revisited.
const (
	copyBackfillRetryPrefix = "retry:"
	copyBackfillRetryAfter  = 24 * time.Hour
)

// copyBackfillPending reports whether the backfill still has work: no marker yet, or a retry marker
// old enough that the copies it could not open are due again.
func (sc *Scanner) copyBackfillPending(ctx context.Context) bool {
	marker := sc.store.Cursor(ctx, copyBackfillKind, copyBackfillKey)
	if marker == "" {
		return true
	}
	stamp, ok := strings.CutPrefix(marker, copyBackfillRetryPrefix)
	if !ok {
		return false
	}
	at, err := time.Parse(time.RFC3339, stamp)
	return err != nil || sc.store.now().Sub(at) > copyBackfillRetryAfter
}

// backfillCopiesOnce fingerprints pre-existing external copies on the leader. A copy that does not
// open is marked and set aside, so one bad copy never keeps the walk going: the marker is written
// when every other copy is done, as a retry marker when some could not open.
func (sc *Scanner) backfillCopiesOnce(ctx context.Context, run *Run) {
	if !sc.copyBackfillPending(ctx) {
		return
	}
	res, err := sc.vault.BackfillCopyLeakPrints(ctx)
	if err != nil {
		sc.logger.Error("leakscan: fingerprinting existing external copies failed", "error", err)
		run.Failed = append(run.Failed, failedFingerprints)
		return
	}
	if res.Printed > 0 {
		sc.logger.Info("leakscan: fingerprinted existing external copies", "count", res.Printed)
	}
	marker := sc.store.now().UTC().Format(time.RFC3339)
	if res.Unopenable > 0 {
		sc.logger.Warn("leakscan: external copies did not open; they are tried again after a day", "count", res.Unopenable)
		run.Failed = append(run.Failed, failedFingerprints)
		marker = copyBackfillRetryPrefix + marker
	}
	if err := sc.store.SetCursor(ctx, copyBackfillKind, copyBackfillKey, marker); err != nil {
		sc.logger.Error("leakscan: recording the external copy backfill failed", "error", err)
	}
}

// failedFingerprints names, in a run's failed list, the fingerprint step: some values did not open.
const failedFingerprints = "fingerprints"

func (sc *Scanner) finish(ctx context.Context, run Run) {
	if err := sc.store.FinishRun(context.WithoutCancel(ctx), run); err != nil {
		sc.logger.Error("leakscan: recording the run outcome failed", "run", run.ID, "error", err)
	}
}

// match runs one chunk through the index and records each distinct hit; the text is never kept.
// It returns how many leak and old-value findings it opened; a delivered one is not counted.
func (sc *Scanner) match(ctx context.Context, idx *coresecrets.LeakIndex, kind string, c leakscanc.Chunk) (int, int, error) {
	type key struct {
		secret, source, ref string
		version             int
		variant             string
	}
	first := map[key]coresecrets.LeakHit{}
	var order []key
	idx.Scan(c.Text, func(h coresecrets.LeakHit) {
		k := key{h.SecretID, h.SourceID, h.Ref, h.Version, h.Variant}
		if _, seen := first[k]; !seen {
			first[k] = h
			order = append(order, k)
		}
	})
	leaks, oldValues := 0, 0
	for _, k := range order {
		h := first[k]
		f := Finding{
			SecretID: h.SecretID, SourceID: h.SourceID, ExternalRef: h.Ref,
			SecretVersion: h.Version, Variant: h.Variant, Kind: kind,
			EnvironmentID: c.EnvironmentID, ResourceType: c.ResourceType, ResourceID: c.ResourceID,
			ResourceName: c.ResourceName, History: c.History,
			Location: locate(c, h.Offset),
		}
		class, err := sc.classify(ctx, idx, kind, c, h)
		if err != nil {
			return leaks, oldValues, err
		}
		f.Class = class
		isNew, err := sc.store.UpsertFinding(ctx, dedupeKey(f, c), f)
		if err != nil {
			return leaks, oldValues, err
		}
		if !isNew {
			continue
		}
		switch class {
		case ClassLeak:
			leaks++
		case ClassOldValue:
			oldValues++
		}
	}
	return leaks, oldValues, nil
}

// classify names a hit: an older version is old_value; a container env value McHarbor injected
// through a recorded reference of the container or its stack is delivered; everything else, and
// every external copy, is a leak.
func (sc *Scanner) classify(ctx context.Context, idx *coresecrets.LeakIndex, kind string, c leakscanc.Chunk, h coresecrets.LeakHit) (string, error) {
	if h.SecretID == "" {
		return ClassLeak, nil
	}
	if cur, ok := idx.Current[h.SecretID]; ok && h.Version < cur {
		return ClassOldValue, nil
	}
	if kind == leakscanc.KindContainerEnv && h.Variant == coresecrets.LeakVariantRaw {
		ok, err := sc.vault.DeliveredTo(ctx, h.SecretID, c.EnvironmentID, c.Stack, c.ResourceName)
		if err != nil {
			return "", fmt.Errorf("classifying a container env hit: %w", err)
		}
		if ok {
			return ClassDelivered, nil
		}
	}
	return ClassLeak, nil
}

// locate turns an offset into a line number and, for timestamped logs, the line's time.
func locate(c leakscanc.Chunk, offset int) Location {
	loc := Location{Field: c.Field, Path: c.Location, Offset: offset}
	if offset > len(c.Text) {
		return loc
	}
	before := c.Text[:offset]
	loc.Line = bytes.Count(before, []byte{'\n'}) + 1
	if c.Timestamps {
		start := bytes.LastIndexByte(before, '\n') + 1
		line := c.Text[start:]
		if end := bytes.IndexByte(line, ' '); end > 0 {
			if ts, err := time.Parse(time.RFC3339Nano, string(line[:end])); err == nil {
				loc.Timestamp = ts.UTC().Format(time.RFC3339Nano)
			}
		}
	}
	return loc
}

// dedupeKey identifies a finding across runs: the same secret version (or external copy) and
// encoding at the same resource and place. A log's line moves every run, so it is not in the key.
func dedupeKey(f Finding, c leakscanc.Chunk) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		f.SecretID, f.SourceID, f.ExternalRef, strconv.Itoa(f.SecretVersion), f.Variant, f.Kind, f.EnvironmentID,
		f.ResourceType, f.ResourceID, c.Location, c.Field,
	}, "\x1f")))
	return hex.EncodeToString(sum[:])
}

// enabledFunc is the per-environment switch for kind. An environment row wins; then the kind row,
// except that only an environment row turns container logs on over an agent; then the defaults:
// stored logs off, container logs on for local and direct environments only, everything else on.
func enabledFunc(kind string, settings []SourceSetting) func(envID string, agent bool) bool {
	var kindRow *SourceSetting
	envRows := map[string]bool{}
	for i := range settings {
		r := settings[i]
		if r.Kind != kind {
			continue
		}
		if r.EnvironmentID == "" {
			kindRow = &settings[i]
			continue
		}
		envRows[r.EnvironmentID] = r.Enabled
	}
	return func(envID string, agent bool) bool {
		if on, ok := envRows[envID]; ok && envID != "" {
			return on
		}
		def := DefaultEnabled(kind, agent)
		if kindRow == nil {
			return def
		}
		if kind == leakscanc.KindContainerLogs && agent {
			return false
		}
		return kindRow.Enabled
	}
}

// DefaultEnabled is a kind's switch with no settings row: stored logs are opt-in, container logs
// over an agent are opt-in per environment, and every other source is on.
func DefaultEnabled(kind string, agent bool) bool {
	switch kind {
	case leakscanc.KindStoredLogs:
		return false
	case leakscanc.KindContainerLogs:
		return !agent
	default:
		return true
	}
}

// maxBytesFor is the kind row's byte limit, 0 (the source's default) when none is set.
func maxBytesFor(kind string, settings []SourceSetting) int64 {
	for _, r := range settings {
		if r.Kind == kind && r.EnvironmentID == "" {
			return r.MaxBytes
		}
	}
	return 0
}
