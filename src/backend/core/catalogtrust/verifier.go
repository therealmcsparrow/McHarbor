// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package catalogtrust

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// TimestampLifetime is how long a signed timestamp.json stays valid (CEO decision D1); someone must
// run `catalog.sh refresh` (or the catalog-refresh workflow) before it lapses.
const TimestampLifetime = 30 * 24 * time.Hour

// RootLifetime is how long a signed root stays valid; only the newest root's expiry is checked.
const RootLifetime = 365 * 24 * time.Hour

// MaxIndexBytes caps index.json, matching the remote catalog reader's own cap.
const MaxIndexBytes = 16 << 20

// MaxRootSteps bounds how many root versions one refresh walks.
const MaxRootSteps = 16

// Refusal reasons. Each maps to one operator message in the plugins module.
var (
	ErrNotFound        = errors.New("catalogtrust: not found")
	ErrExpired         = errors.New("catalogtrust: signed metadata expired")
	ErrReplayed        = errors.New("catalogtrust: older catalog than one already accepted")
	ErrUntrustedKey    = errors.New("catalogtrust: not signed by a trusted key")
	ErrTrustUnreadable = errors.New("catalogtrust: trust list unreadable")
	ErrMetadataMissing = errors.New("catalogtrust: signed metadata missing")
	ErrIndexMismatch   = errors.New("catalogtrust: index does not match its signature")
)

// Fetcher reads one catalog file relative to the catalog root; a 404 is ErrNotFound.
type Fetcher interface {
	Fetch(ctx context.Context, path string) ([]byte, error)
}

// State is what a host keeps per verified source: the newest accepted root and the last accepted
// snapshot and timestamp with the index bytes they cover, so a refusal can serve that copy.
type State struct {
	RootJSON         []byte
	RootVersion      int64
	TimestampVersion int64
	TimestampJSON    []byte
	IndexVersion     int64
	SnapshotJSON     []byte
	IndexExpires     time.Time
	IndexSHA256      string
	IndexJSON        []byte
	AcceptedAt       time.Time
}

// Store persists State. Load reports false when the source was never accepted.
type Store interface {
	Load(ctx context.Context, source string) (State, bool, error)
	Save(ctx context.Context, source string, s State) error
}

// Pins are what the host build carries: a published root envelope (empty on a dev build) and the
// index version floor `catalog.sh pin` recorded. A non-zero floor makes signed metadata mandatory.
type Pins struct {
	Root  []byte
	Floor int64
}

// Catalog returns the catalog URL the pinned root names, or "" when no root is pinned.
func (p Pins) Catalog() (string, error) {
	if len(p.Root) == 0 {
		return "", nil
	}
	r, err := SelfVerifiedRoot(p.Root)
	if err != nil {
		return "", err
	}
	return r.Catalog, nil
}

// Verifier refreshes one source at a time. Now is injected so tests own the clock.
type Verifier struct {
	Pins  Pins
	Store Store
	Now   func() time.Time
}

// Result is the index a caller may use. Index is nil when nothing is usable; FromStoredCopy marks
// the last accepted copy served because the fresh one was refused.
type Result struct {
	Index            []byte
	Verified         bool
	FromStoredCopy   bool
	RootVersion      int64
	IndexVersion     int64
	TimestampVersion int64
	Expires          time.Time
	AcceptedAt       time.Time
	ReleaseKeys      []ed25519.PublicKey
}

// prior is the stored state re-judged under the current root: a version whose signing key has
// since been revoked counts as never accepted (fast-forward recovery after a key theft).
type prior struct {
	indexVersion int64
	tsVersion    int64
	tsExpires    time.Time
	usable       bool
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// Refresh walks the root chain, verifies timestamp.json (timestamp role) and snapshot.json
// (release role) and the index they both name, and persists the result. A refusal returns its
// sentinel together with the stored copy when that copy is still valid under the current root.
func (v *Verifier) Refresh(ctx context.Context, source string, f Fetcher) (Result, error) {
	now := v.Now()
	st, have, err := v.Store.Load(ctx, source)
	if err != nil {
		return Result{}, fmt.Errorf("%w: loading stored state: %w", ErrTrustUnreadable, err)
	}
	trusted, err := v.trustedRoot(st, have)
	if err != nil {
		return Result{}, err
	}
	if trusted == nil {
		if v.Pins.Floor > 0 {
			return Result{}, fmt.Errorf("%w: a floor is pinned but no root is", ErrTrustUnreadable)
		}
		return unverified(ctx, f, 0)
	}
	trusted, err = walkRoots(ctx, trusted, f)
	if err != nil {
		if errors.Is(err, ErrTrustUnreadable) {
			return Result{RootVersion: trusted.Version}, err
		}
		return v.refuse(st, have, trusted, now, err)
	}
	if !now.Before(trusted.Expires) {
		return Result{RootVersion: trusted.Version}, fmt.Errorf("%w: root %d expired %s", ErrExpired, trusted.Version, trusted.Expires.Format(time.RFC3339))
	}
	p := judge(st, have, trusted, now)

	tsRaw, err := f.Fetch(ctx, "timestamp.json")
	if errors.Is(err, ErrNotFound) {
		if v.Pins.Floor > 0 || (have && st.IndexVersion > 0) {
			return v.refuse(st, have, trusted, now, fmt.Errorf("%w: timestamp.json", ErrMetadataMissing))
		}
		return unverified(ctx, f, trusted.Version)
	}
	if err != nil {
		return v.refuse(st, have, trusted, now, fmt.Errorf("fetching timestamp.json: %w", err))
	}
	ts, err := trusted.openTimestamp(tsRaw)
	if err != nil {
		return v.refuse(st, have, trusted, now, err)
	}
	if ts.RootVersion > trusted.Version {
		return v.refuse(st, have, trusted, now, fmt.Errorf("%w: timestamp names root %d, newest is %d", ErrIndexMismatch, ts.RootVersion, trusted.Version))
	}
	if ts.Version < p.tsVersion {
		return v.refuse(st, have, trusted, now, fmt.Errorf("%w: timestamp %d, accepted %d", ErrReplayed, ts.Version, p.tsVersion))
	}
	if ts.Version == p.tsVersion {
		identical := bytes.Equal(tsRaw, st.TimestampJSON)
		if !identical {
			return v.refuse(st, have, trusted, now, fmt.Errorf("%w: timestamp %d re-signed over other contents", ErrReplayed, ts.Version))
		}
		if !now.Before(ts.ExpiresAt) {
			return v.refuse(st, have, trusted, now, fmt.Errorf("%w: timestamp %d expired %s", ErrExpired, ts.Version, ts.ExpiresAt.Format(time.RFC3339)))
		}
		if p.usable {
			return storedResult(st, trusted, false), nil
		}
	}
	if floor := max(p.indexVersion, v.Pins.Floor); ts.Index.Version < floor {
		return v.refuse(st, have, trusted, now, fmt.Errorf("%w: index %d, last accepted %d", ErrReplayed, ts.Index.Version, floor))
	}
	if !now.Before(ts.ExpiresAt) {
		return v.refuse(st, have, trusted, now, fmt.Errorf("%w: timestamp %d expired %s", ErrExpired, ts.Version, ts.ExpiresAt.Format(time.RFC3339)))
	}

	snapRaw, err := f.Fetch(ctx, "snapshot.json")
	if errors.Is(err, ErrNotFound) {
		return v.refuse(st, have, trusted, now, fmt.Errorf("%w: snapshot.json", ErrMetadataMissing))
	}
	if err != nil {
		return v.refuse(st, have, trusted, now, fmt.Errorf("fetching snapshot.json: %w", err))
	}
	snap, err := trusted.openSnapshot(snapRaw)
	if err != nil {
		return v.refuse(st, have, trusted, now, err)
	}
	// The snapshot is signed before the timestamp that names it, so it cannot have been signed under
	// a newer root than that timestamp, nor under a root this host has not walked to.
	if snap.RootVersion > trusted.Version || snap.RootVersion > ts.RootVersion {
		return v.refuse(st, have, trusted, now, fmt.Errorf("%w: snapshot names root %d, timestamp %d, newest %d", ErrIndexMismatch, snap.RootVersion, ts.RootVersion, trusted.Version))
	}
	if snap.Version != ts.Index.Version || snap.Index.SHA256 != ts.Index.SHA256 || snap.Index.Length != ts.Index.Length {
		return v.refuse(st, have, trusted, now, fmt.Errorf("%w: timestamp names index %d, snapshot is %d", ErrIndexMismatch, ts.Index.Version, snap.Version))
	}
	if snap.Version == p.indexVersion && snap.Index.SHA256 != st.IndexSHA256 {
		return v.refuse(st, have, trusted, now, fmt.Errorf("%w: index %d re-signed over other contents", ErrReplayed, snap.Version))
	}

	var index []byte
	if p.indexVersion > 0 && snap.Version == p.indexVersion {
		index = st.IndexJSON
	} else {
		index, err = f.Fetch(ctx, "index.json")
		if errors.Is(err, ErrNotFound) {
			return v.refuse(st, have, trusted, now, fmt.Errorf("%w: index.json missing", ErrIndexMismatch))
		}
		if err != nil {
			return v.refuse(st, have, trusted, now, fmt.Errorf("fetching index.json: %w", err))
		}
	}
	if int64(len(index)) != snap.Index.Length || sha256Hex(index) != snap.Index.SHA256 {
		return v.refuse(st, have, trusted, now, fmt.Errorf("%w: index.json length or sha256 differs", ErrIndexMismatch))
	}

	next := State{
		RootJSON: trusted.Raw, RootVersion: trusted.Version,
		TimestampVersion: ts.Version, TimestampJSON: tsRaw,
		IndexVersion: snap.Version, SnapshotJSON: snapRaw,
		IndexExpires: ts.ExpiresAt, IndexSHA256: snap.Index.SHA256, IndexJSON: index,
		AcceptedAt: now,
	}
	res := storedResult(next, trusted, false)
	if err := v.Store.Save(ctx, source, next); err != nil {
		return res, fmt.Errorf("saving catalog trust state: %w", err)
	}
	return res, nil
}

// trustedRoot picks the baked root when its version is at least the stored one. A stored root that
// does not read is refused rather than silently replaced.
func (v *Verifier) trustedRoot(st State, have bool) (*Root, error) {
	var baked, stored *Root
	var err error
	if len(v.Pins.Root) > 0 {
		if baked, err = SelfVerifiedRoot(v.Pins.Root); err != nil {
			return nil, fmt.Errorf("baked root: %w", err)
		}
	}
	if have && len(st.RootJSON) > 0 {
		if stored, err = SelfVerifiedRoot(st.RootJSON); err != nil {
			return nil, fmt.Errorf("stored root: %w", err)
		}
	}
	switch {
	case stored == nil:
		return baked, nil
	case baked == nil:
		return stored, nil
	case baked.Version >= stored.Version:
		return baked, nil
	default:
		return stored, nil
	}
}

// walkRoots follows root/<n+1>.json until a 404, returning the newest root it could accept.
func walkRoots(ctx context.Context, trusted *Root, f Fetcher) (*Root, error) {
	for range MaxRootSteps {
		raw, err := f.Fetch(ctx, fmt.Sprintf("root/%d.json", trusted.Version+1))
		if errors.Is(err, ErrNotFound) {
			return trusted, nil
		}
		if err != nil {
			return trusted, fmt.Errorf("fetching root %d: %w", trusted.Version+1, err)
		}
		next, err := NextRoot(trusted, raw)
		if err != nil {
			return trusted, err
		}
		trusted = next
	}
	return trusted, nil
}

// judge re-verifies the stored snapshot and timestamp under the current root. Each version counts
// only while a key the current root lists still verifies it.
func judge(st State, have bool, r *Root, now time.Time) prior {
	var p prior
	if !have {
		return p
	}
	snapOK := false
	if snap, err := r.openSnapshot(st.SnapshotJSON); err == nil && snap.Version == st.IndexVersion &&
		snap.Index.SHA256 == st.IndexSHA256 && sha256Hex(st.IndexJSON) == st.IndexSHA256 {
		p.indexVersion, snapOK = snap.Version, true
	}
	if ts, err := r.openTimestamp(st.TimestampJSON); err == nil && ts.Version == st.TimestampVersion {
		p.tsVersion, p.tsExpires = ts.Version, ts.ExpiresAt
		p.usable = snapOK && ts.Index.Version == st.IndexVersion && ts.Index.SHA256 == st.IndexSHA256 && now.Before(ts.ExpiresAt)
	}
	return p
}

// refuse returns err with the stored copy when it is still valid under r.
func (v *Verifier) refuse(st State, have bool, r *Root, now time.Time, err error) (Result, error) {
	if judge(st, have, r, now).usable {
		return storedResult(st, r, true), err
	}
	return Result{RootVersion: r.Version}, err
}

func storedResult(st State, r *Root, fromCopy bool) Result {
	return Result{
		Index: st.IndexJSON, Verified: true, FromStoredCopy: fromCopy,
		RootVersion: r.Version, IndexVersion: st.IndexVersion, TimestampVersion: st.TimestampVersion,
		Expires: st.IndexExpires, AcceptedAt: st.AcceptedAt, ReleaseKeys: r.RoleKeys(RoleRelease),
	}
}

// unverified reads index.json with no signature check: a dev build with no pinned root, or a
// floor-0 host before its first signed copy.
func unverified(ctx context.Context, f Fetcher, rootVersion int64) (Result, error) {
	index, err := f.Fetch(ctx, "index.json")
	if err != nil {
		return Result{RootVersion: rootVersion}, fmt.Errorf("fetching index.json: %w", err)
	}
	if len(index) > MaxIndexBytes {
		return Result{RootVersion: rootVersion}, fmt.Errorf("index.json exceeds %d bytes", MaxIndexBytes)
	}
	return Result{Index: index, RootVersion: rootVersion}, nil
}
