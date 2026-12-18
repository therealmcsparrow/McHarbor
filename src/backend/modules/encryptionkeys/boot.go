// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// ErrKeyRing means the stored ring could not be read, unwrapped with this node's master key, or
// created; the caller refuses to start, since values under the ring would be unreadable.
var ErrKeyRing = errors.New("encryptionkeys: key ring unavailable")

// ReasonKeyCheckFailed is the RingState reason when boot left the ring uncreated because the
// cluster key check refused this node's master key.
const ReasonKeyCheckFailed = "key_check_failed"

// ReasonPendingSwitch is the RingState reason when boot found an install that holds data and no ring:
// nothing moves to the new format until an administrator chooses the switch (with or without a backup).
const ReasonPendingSwitch = "pending_switch"

// RingState is what the status page reports about this node's ring.
type RingState struct {
	Loaded bool
	Reason string
}

// createAttempts bounds how often a first ring insert is retried when it fails and no other
// node's ring has appeared yet (a busy database rather than a lost race).
const createAttempts = 3

// Boot loads the stored ring, runs check (the cluster key check), and only when check passed, no
// ring exists and the database is a fresh install's creates the first one, then checks again so the
// digest moves to the ring HMAC key; an install that holds data waits in ReasonPendingSwitch.
// check's allowReset is false until the node either holds a ring or has just seen that none exists,
// so MCHARBOR_RESET_KEY_CHECK never writes a raw-master digest over another node's ring digest.
// check's own error is returned unwrapped; every ring failure wraps ErrKeyRing.
func (r *Reloader) Boot(ctx context.Context, check func(ctx context.Context, allowReset bool) error) error {
	r.stateMu.Lock()
	r.check = check
	r.stateMu.Unlock()
	loaded, err := r.loadStored(ctx)
	if err != nil {
		return err
	}
	if loaded {
		return check(ctx, true)
	}
	// The check runs before a first ring exists, so a node whose master key the database refuses
	// never wraps a ring with the wrong key.
	if err := check(ctx, false); err != nil {
		// Another node may have created the ring and migrated the digest since our read.
		if loaded, lerr := r.loadStored(ctx); lerr != nil || loaded {
			return errors.Join(lerr, r.checkLoaded(ctx, loaded, check))
		}
		if err := check(ctx, true); err != nil {
			r.skip(err)
			return err
		}
		// The reset rewrote a raw-master digest; if a ring appeared meanwhile, move it to the ring digest.
		if loaded, lerr := r.loadStored(ctx); lerr != nil || loaded {
			return errors.Join(lerr, r.checkLoaded(ctx, loaded, check))
		}
	}
	used, err := r.store.HoldsData(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrKeyRing, err)
	}
	if used {
		r.stateMu.Lock()
		r.reason = ReasonPendingSwitch
		r.stateMu.Unlock()
		r.logger.Warn("key ring not created: this install holds data, so it stays on the current key format until an administrator switches")
		return nil
	}
	if _, err := r.CreateFirstRing(ctx); err != nil {
		return err
	}
	return check(ctx, true)
}

// CreateFirstRing creates and loads the first ring and reports whether this call's ring won; every
// path that creates one (a fresh boot, the operator's switch) goes through it, so a master change that
// lands with it is never missed. When this call won and a previous master is configured, the old
// master's v1 values must move: it records a pending master change for afterMasterChange.
func (r *Reloader) CreateFirstRing(ctx context.Context) (bool, error) {
	created, err := createFirstRing(ctx, r.store, r.enc)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrKeyRing, err)
	}
	if created && r.enc.HasPreviousMaster() {
		r.stateMu.Lock()
		r.pending.FirstRing = true
		r.stateMu.Unlock()
		r.logger.Warn("first encryption key ring created while ENCRYPTION_KEY_PREVIOUS is set; values sealed with the previous master key will be re-encrypted")
	}
	return created, nil
}

// PendingSwitch reports whether this node waits for the operator's switch to the key ring; rotation
// and re-encryption refuse while it does, since there is no ring to rotate.
func (r *Reloader) PendingSwitch() bool {
	s := r.State()
	return !s.Loaded && s.Reason == ReasonPendingSwitch
}

// recheck runs the boot's key check again once the switch created the ring, so the stored raw-master
// digest moves to the ring digest now rather than at the next restart; a failure is only logged.
func (r *Reloader) recheck(ctx context.Context) {
	r.stateMu.Lock()
	check := r.check
	r.stateMu.Unlock()
	if check == nil {
		return
	}
	if err := check(ctx, false); err != nil {
		r.logger.Warn("key check after the switch to the key ring failed; it is retried at the next start", "error", err)
	}
}

// loadStored reads the ring rows and loads them when there are any, reporting whether it did.
func (r *Reloader) loadStored(ctx context.Context) (bool, error) {
	keys, err := r.store.Keys(ctx)
	if err != nil {
		return false, fmt.Errorf("%w: %w", ErrKeyRing, err)
	}
	if len(keys) == 0 {
		return false, nil
	}
	if err := r.enc.LoadRing(keys); err != nil {
		if !errors.Is(err, encryption.ErrUnwrap) {
			return false, fmt.Errorf("%w: %w", ErrKeyRing, err)
		}
		// A ring this master cannot unwrap is either a master change (ENCRYPTION_KEY_PREVIOUS opens
		// it) or a wrong master, which rewrapFromPrevious refuses without writing anything.
		if err := r.rewrapFromPrevious(ctx, keys); err != nil {
			return false, err
		}
	}
	return true, nil
}

// checkLoaded runs check once a ring was found late; with no ring (the read failed) it does nothing.
func (r *Reloader) checkLoaded(ctx context.Context, loaded bool, check func(context.Context, bool) error) error {
	if !loaded {
		return nil
	}
	return check(ctx, true)
}

// skip records that boot left the ring uncreated and logs it apart from the key check's own line.
func (r *Reloader) skip(err error) {
	r.stateMu.Lock()
	r.reason = ReasonKeyCheckFailed
	r.stateMu.Unlock()
	r.logger.Warn("key ring not created: key check failed; values stay on the master key until the check passes", "error", err)
}

// State reports whether this node holds a ring and, when it does not, why boot left it out.
func (r *Reloader) State() RingState {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	if r.enc.ActiveKid() != "" {
		return RingState{Loaded: true}
	}
	return RingState{Reason: r.reason}
}

// createFirstRing stores one active data key and one active hmac key and loads whichever ring won:
// ours (created true), or another node's that committed first. Values are not re-encrypted here.
func createFirstRing(ctx context.Context, store *Store, enc *encryption.Service) (bool, error) {
	var insertErr error
	for attempt := range createAttempts {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
			}
		}
		keys, err := newRing(enc)
		if err != nil {
			return false, err
		}
		insertErr = store.InsertKeys(ctx, keys)
		stored, err := store.Keys(ctx)
		if err != nil {
			return false, err
		}
		if len(stored) > 0 {
			return insertErr == nil, enc.LoadRing(stored)
		}
	}
	return false, fmt.Errorf("creating the first key ring: %w", insertErr)
}

// newRing makes the two active keys a first ring needs; the raw keys are cleared at once because
// LoadRing unwraps the stored copies.
func newRing(enc *encryption.Service) ([]encryption.WrappedKey, error) {
	keys := make([]encryption.WrappedKey, 0, 2)
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := enc.WrapNewKey(kind)
		clear(raw)
		if err != nil {
			return nil, fmt.Errorf("making the first %s key: %w", kind, err)
		}
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	return keys, nil
}
