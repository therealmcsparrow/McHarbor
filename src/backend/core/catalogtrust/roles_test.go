// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package catalogtrust

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"testing"
	"time"
)

// splitRoles is a root whose release and timestamp roles hold different keys.
func splitRoles(t *testing.T) (baked []byte, release, stamp ed25519.PrivateKey) {
	r1 := testKey("test-root-1")
	release, stamp = testKey("release-a"), testKey("timestamp-1")
	return rootDoc(t, 1, roles{root: []ed25519.PrivateKey{r1}, release: pubs(release), timestamp: pubs(stamp)}, r1), release, stamp
}

// TestTimestampByReleaseKeyIsRefused: the release key alone cannot stand in for the timestamp role.
func TestTimestampByReleaseKeyIsRefused(t *testing.T) {
	baked, release, _ := splitRoles(t)
	f, store := memFetcher{}, newMemStore()
	f.publish(t, 11, 110, 1, release, release)
	res, err := newVerifier(baked, 0, store).Refresh(context.Background(), src, f)
	if !errors.Is(err, ErrUntrustedKey) || res.Index != nil || store.saves != 0 {
		t.Fatalf("timestamp signed by the release key: want ErrUntrustedKey and nothing served, got err=%v", err)
	}
}

// TestTimestampKeyCannotSignContents: a timestamp key holder who writes a new index and signs its
// snapshot with the timestamp key gets nothing accepted; the last release-signed copy serves.
func TestTimestampKeyCannotSignContents(t *testing.T) {
	baked, release, stamp := splitRoles(t)
	f, store := memFetcher{}, newMemStore()
	v := newVerifier(baked, 0, store)
	f.publish(t, 11, 110, 1, release, stamp)
	if _, err := v.Refresh(context.Background(), src, f); err != nil {
		t.Fatalf("setup: %v", err)
	}

	f.publish(t, 12, 120, 1, stamp, stamp)
	res, err := v.Refresh(context.Background(), src, f)
	if !errors.Is(err, ErrUntrustedKey) || !bytes.Equal(res.Index, indexBytes(11)) {
		t.Fatalf("snapshot signed by the timestamp key: want ErrUntrustedKey with the v11 copy, got err=%v", err)
	}

	// A timestamp naming an index the release key never signed, beside the genuine snapshot.
	f.publish(t, 11, 130, 1, release, stamp)
	forged := indexBytes(77)
	f["index.json"] = forged
	f["timestamp.json"] = tsDoc(t, 130, testNow.Add(TimestampLifetime), 1, 11, forged, stamp)
	res, err = v.Refresh(context.Background(), src, f)
	if !errors.Is(err, ErrIndexMismatch) || bytes.Equal(res.Index, forged) {
		t.Fatalf("timestamp over an unsigned index: want ErrIndexMismatch, got err=%v", err)
	}
	if store.states[src].IndexVersion != 11 || !bytes.Equal(store.states[src].IndexJSON, indexBytes(11)) {
		t.Fatalf("a forged timestamp changed the stored index")
	}
}

// TestTimestampCannotRollBackTheIndex: a fresh timestamp pointing at an older, genuinely signed index
// is refused, so the timestamp key can at most freeze a host on what it already has.
func TestTimestampCannotRollBackTheIndex(t *testing.T) {
	baked, release, stamp := splitRoles(t)
	f, store := memFetcher{}, newMemStore()
	v := newVerifier(baked, 0, store)
	f.publish(t, 10, 100, 1, release, stamp)
	old := memFetcher{"index.json": f["index.json"], "snapshot.json": f["snapshot.json"]}
	f.publish(t, 11, 110, 1, release, stamp)
	if _, err := v.Refresh(context.Background(), src, f); err != nil {
		t.Fatalf("setup: %v", err)
	}

	old["timestamp.json"] = tsDoc(t, 999, testNow.Add(TimestampLifetime), 1, 10, indexBytes(10), stamp)
	res, err := v.Refresh(context.Background(), src, old)
	if !errors.Is(err, ErrReplayed) || !bytes.Equal(res.Index, indexBytes(11)) {
		t.Fatalf("fresh timestamp over index v10: want ErrReplayed with the v11 copy, got err=%v", err)
	}
	if got := store.states[src]; got.IndexVersion != 11 || got.TimestampVersion != 110 {
		t.Fatalf("a rollback attempt moved the stored versions: %+v", got)
	}
}

// TestRefreshWithOnlyTheTimestampKey: re-signing timestamp.json alone extends the expiry of the
// same release-signed index.
func TestRefreshWithOnlyTheTimestampKey(t *testing.T) {
	baked, release, stamp := splitRoles(t)
	f, store := memFetcher{}, newMemStore()
	v := newVerifier(baked, 0, store)
	f.publish(t, 11, 110, 1, release, stamp)
	first, err := v.Refresh(context.Background(), src, f)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}

	later := testNow.Add(TimestampLifetime + 7*24*time.Hour)
	f["timestamp.json"] = tsDoc(t, 111, later, 1, 11, indexBytes(11), stamp)
	res, err := v.Refresh(context.Background(), src, f)
	if err != nil || res.IndexVersion != 11 || res.TimestampVersion != 111 || !res.Expires.After(first.Expires) {
		t.Fatalf("timestamp-only refresh: want accepted with a later expiry, got err=%v res=%+v", err, res)
	}
	if got := store.states[src]; got.TimestampVersion != 111 || !got.IndexExpires.Equal(res.Expires) {
		t.Fatalf("timestamp-only refresh was not saved: %+v", got)
	}
}
