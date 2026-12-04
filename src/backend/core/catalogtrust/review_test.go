// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package catalogtrust

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

// TestIndexBytesMustMatchTheSnapshot refuses index.json bytes the snapshot does not name, both a
// different length and the same length with different contents, and never serves them.
func TestIndexBytesMustMatchTheSnapshot(t *testing.T) {
	for name, swap := range map[string][]byte{
		"same length, other bytes": indexBytes(13),
		"other length":             append(indexBytes(12), ' '),
	} {
		t.Run(name, func(t *testing.T) {
			baked, release, stamp := splitRoles(t)
			f, store := memFetcher{}, newMemStore()
			v := newVerifier(baked, 0, store)
			f.publish(t, 11, 110, 1, release, stamp)
			if _, err := v.Refresh(context.Background(), src, f); err != nil {
				t.Fatalf("setup: %v", err)
			}

			f.publish(t, 12, 120, 1, release, stamp)
			f["index.json"] = swap
			res, err := v.Refresh(context.Background(), src, f)
			if !errors.Is(err, ErrIndexMismatch) || bytes.Equal(res.Index, swap) {
				t.Fatalf("index bytes other than the snapshot names: want ErrIndexMismatch, got err=%v", err)
			}
			if got := store.states[src]; got.IndexVersion != 11 || !bytes.Equal(got.IndexJSON, indexBytes(11)) {
				t.Fatalf("a mismatching index changed the stored state: %+v", got)
			}
		})
	}
}

// TestOlderTimestampOverTheSameIndexIsRefused: a validly signed but older timestamp for the index
// already held must not roll the stored timestamp version back.
func TestOlderTimestampOverTheSameIndexIsRefused(t *testing.T) {
	baked, release, stamp := splitRoles(t)
	f, store := memFetcher{}, newMemStore()
	v := newVerifier(baked, 0, store)
	f.publish(t, 11, 110, 1, release, stamp)
	if _, err := v.Refresh(context.Background(), src, f); err != nil {
		t.Fatalf("setup: %v", err)
	}

	f["timestamp.json"] = tsDoc(t, 105, testNow.Add(TimestampLifetime+time.Hour), 1, 11, indexBytes(11), stamp)
	res, err := v.Refresh(context.Background(), src, f)
	if !errors.Is(err, ErrReplayed) || !res.FromStoredCopy {
		t.Fatalf("timestamp 105 after 110: want ErrReplayed with the stored copy, got err=%v res=%+v", err, res)
	}
	if got := store.states[src].TimestampVersion; got != 110 {
		t.Fatalf("an older timestamp moved the stored timestamp version to %d", got)
	}
}

// rootExpiring is rootDoc with an explicit expiry.
func rootExpiring(t *testing.T, version int64, expires time.Time, r roles, signers ...ed25519.PrivateKey) []byte {
	t.Helper()
	p := RootPayload{Type: "root", Version: version, Expires: expires.UTC().Format(time.RFC3339), Catalog: testCatalog,
		Keys: map[string]KeyDecl{}, Roles: map[string]RoleDecl{}}
	declare(&p, "root", pubs(r.root...))
	declare(&p, "release", r.release)
	declare(&p, "timestamp", r.timestamp)
	payload, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	env, err := SignEnvelope(RootPayloadType, payload, signers...)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// TestExpiredRootIsRefused: a root past its expiry is refused even when the timestamp it would
// verify is fresh, so a lapsed trust list cannot keep vouching for new metadata.
func TestExpiredRootIsRefused(t *testing.T) {
	r1, release, stamp := testKey("test-root-1"), testKey("release-a"), testKey("timestamp-1")
	baked := rootExpiring(t, 1, testNow.Add(-time.Minute), roles{root: []ed25519.PrivateKey{r1}, release: pubs(release), timestamp: pubs(stamp)}, r1)
	f, store := memFetcher{}, newMemStore()
	f.publish(t, 11, 110, 1, release, stamp)
	res, err := newVerifier(baked, 0, store).Refresh(context.Background(), src, f)
	if !errors.Is(err, ErrExpired) || res.Index != nil || store.saves != 0 {
		t.Fatalf("expired root with a fresh timestamp: want ErrExpired and nothing served, got err=%v index=%d bytes saves=%d", err, len(res.Index), store.saves)
	}
}

// TestSnapshotRootVersionIsChecked: a snapshot must name a root this host holds and no newer one
// than the timestamp vouching for it; otherwise it was not signed under the chain being verified.
func TestSnapshotRootVersionIsChecked(t *testing.T) {
	cases := map[string]struct {
		snapRoot, tsRoot int64
		root2            bool
	}{
		"names a root the host has not accepted": {snapRoot: 2, tsRoot: 1},
		"names a newer root than the timestamp":  {snapRoot: 2, tsRoot: 1, root2: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			r1, release, stamp := testKey("test-root-1"), testKey("release-a"), testKey("timestamp-1")
			rl := roles{root: []ed25519.PrivateKey{r1}, release: pubs(release), timestamp: pubs(stamp)}
			baked := rootDoc(t, 1, rl, r1)
			f, store := memFetcher{}, newMemStore()
			if c.root2 {
				f["root/2.json"] = rootDoc(t, 2, rl, r1)
			}
			index := indexBytes(11)
			f["index.json"] = index
			f["snapshot.json"] = snapshotDoc(t, 11, c.snapRoot, index, release)
			f["timestamp.json"] = tsDoc(t, 110, testNow.Add(TimestampLifetime), c.tsRoot, 11, index, stamp)
			res, err := newVerifier(baked, 0, store).Refresh(context.Background(), src, f)
			if !errors.Is(err, ErrIndexMismatch) || res.Index != nil || store.saves != 0 {
				t.Fatalf("snapshot root %d, timestamp root %d: want ErrIndexMismatch and nothing served, got err=%v", c.snapRoot, c.tsRoot, err)
			}
		})
	}

	t.Run("an older root than the timestamp is accepted", func(t *testing.T) {
		r1, release, stamp := testKey("test-root-1"), testKey("release-a"), testKey("timestamp-1")
		rl := roles{root: []ed25519.PrivateKey{r1}, release: pubs(release), timestamp: pubs(stamp)}
		f := memFetcher{"root/2.json": rootDoc(t, 2, rl, r1)}
		index := indexBytes(11)
		f["index.json"] = index
		f["snapshot.json"] = snapshotDoc(t, 11, 1, index, release)
		f["timestamp.json"] = tsDoc(t, 110, testNow.Add(TimestampLifetime), 2, 11, index, stamp)
		res, err := newVerifier(rootDoc(t, 1, rl, r1), 0, newMemStore()).Refresh(context.Background(), src, f)
		if err != nil || res.IndexVersion != 11 {
			t.Fatalf("snapshot from root 1 refreshed under root 2: want accepted, got err=%v", err)
		}
	})
}
