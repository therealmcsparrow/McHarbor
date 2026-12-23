// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/quiesce"
)

// reloadInterval is how often every node re-reads the ring; a retiring key waits at least ten
// minutes after its last sighting before it is retired, far longer than this.
const reloadInterval = 30 * time.Second

// triggerGap limits reloads triggered by an unknown kid, so a burst of foreign values (or a
// corrupt one) costs at most one ring read per second.
const triggerGap = time.Second

// reloadTimeout bounds one ring read; a Decrypt waits on it.
const reloadTimeout = 5 * time.Second

// Reloader owns this node's ring: it boots it, keeps it in step with the database on a 30 s ticker
// as a module job and on demand when Decrypt meets a kid another node just rotated to, and reports
// its state.
type Reloader struct {
	store    *Store
	enc      *encryption.Service
	logger   *slog.Logger
	interval time.Duration
	now      func() time.Time
	sleep    func(ctx context.Context, d time.Duration) error

	stateMu sync.Mutex
	reason  string
	// rewrapped counts ring keys this boot re-wrapped from the previous master.
	rewrapped int
	// pending is the master change not yet audited and swept; TakeMasterChange clears it.
	pending MasterChange
	// check is the cluster key check Boot ran; the operator's switch runs it again after creating the
	// ring, so the stored digest moves to the ring HMAC key without a restart.
	check func(ctx context.Context, allowReset bool) error

	// mu serialises reloads, so concurrent triggers wait for one read and a slow read can never
	// install an older ring over a newer one.
	mu      sync.Mutex
	last    time.Time
	reloads int

	life sync.Mutex
	stop chan struct{}
	done chan struct{}
}

// NewReloader returns a Reloader for enc reading store; the caller installs Trigger with
// enc.SetReloader and hands the Reloader to the module host as a job.
func NewReloader(store *Store, enc *encryption.Service, logger *slog.Logger) *Reloader {
	return &Reloader{store: store, enc: enc, logger: logger, interval: reloadInterval, now: time.Now, sleep: sleepCtx}
}

// sleepCtx waits d or until ctx ends, whichever is first.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Reload reads the ring and installs it; with no rows yet (a boot that skipped creation) it
// leaves the service as it is.
func (r *Reloader) Reload(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reloadLocked(ctx)
}

// AdoptMaster loads the ring after a new master and its previous one were installed in this process,
// re-wrapping the stored keys the way a boot on the new master does.
func (r *Reloader) AdoptMaster(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, err := r.loadStored(ctx)
	return err
}

// Trigger is the reload Decrypt runs on an unknown kid. A reload that finished after the call began
// already serves it; otherwise it waits out the rest of the one-second gap and reloads, all within
// reloadTimeout, so a value under a kid rotated twice in a second still opens on first try.
func (r *Reloader) Trigger(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, reloadTimeout)
	defer cancel()
	asked := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last.After(asked) {
		return nil
	}
	if !r.last.IsZero() {
		if wait := triggerGap - r.now().Sub(r.last); wait > 0 {
			if err := r.sleep(ctx, wait); err != nil {
				return err
			}
		}
	}
	return r.reloadLocked(ctx)
}

func (r *Reloader) reloadLocked(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, reloadTimeout)
	defer cancel()
	r.last = r.now()
	r.reloads++
	// A sealed vault has no master to unwrap with; the unseal sequence loads the ring itself.
	if r.enc.Sealed() {
		return nil
	}
	keys, err := r.store.Keys(ctx)
	if err != nil {
		return err
	}
	if len(keys) == 0 {
		return nil
	}
	return r.enc.LoadRing(keys)
}

// Start begins the periodic reload under ctx's values but not its cancellation, since the host's
// boot context ends long before the job does; a second Start while running does nothing.
func (r *Reloader) Start(ctx context.Context) error {
	ctx = context.WithoutCancel(ctx)
	r.life.Lock()
	defer r.life.Unlock()
	if r.stop != nil {
		return nil
	}
	r.stop, r.done = make(chan struct{}), make(chan struct{})
	stop, done := r.stop, r.done
	// goroutine lifecycle: ends when Stop closes stop; Stop waits on done.
	go func() {
		defer close(done)
		ticker := time.NewTicker(r.interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				// Skipped while the maintenance gate is closed: a restore may have half-replaced the
				// ring rows, and the restart that follows it loads them whole.
				quiesce.Run(func() {
					if err := r.Reload(ctx); err != nil {
						r.logger.Warn("encryption key ring reload failed", "error", err)
					}
				})
			}
		}
	}()
	return nil
}

// Stop ends the periodic reload and waits for it, or for ctx; stopping a stopped Reloader is a no-op.
func (r *Reloader) Stop(ctx context.Context) error {
	r.life.Lock()
	stop, done := r.stop, r.done
	r.stop, r.done = nil, nil
	r.life.Unlock()
	if stop == nil {
		return nil
	}
	close(stop)
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
