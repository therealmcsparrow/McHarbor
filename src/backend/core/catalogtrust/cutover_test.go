// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package catalogtrust

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"testing"
)

// TestCutoverEitherKey is the two-key rotation: while release lists A and B either verifies an
// index, and once root v3 drops A an index from A is refused while the last copy B signed serves.
func TestCutoverEitherKey(t *testing.T) {
	r1, a, b, ts := testKey("test-root-1"), testKey("release-a"), testKey("release-b"), testKey("timestamp-1")
	baked := rootDoc(t, 1, roles{root: []ed25519.PrivateKey{r1}, release: pubs(a), timestamp: pubs(ts)}, r1)
	f := memFetcher{"root/2.json": rootDoc(t, 2, roles{root: []ed25519.PrivateKey{r1}, release: pubs(a, b), timestamp: pubs(ts)}, r1)}
	store := newMemStore()
	v := newVerifier(baked, 0, store)

	f.publish(t, 10, 100, 2, a, ts)
	res, err := v.Refresh(context.Background(), src, f)
	if err != nil || !res.Verified || res.IndexVersion != 10 || res.RootVersion != 2 {
		t.Fatalf("v10 by A: err=%v res=%+v", err, res)
	}

	f.publish(t, 11, 110, 2, b, ts)
	res, err = v.Refresh(context.Background(), src, f)
	if err != nil || res.IndexVersion != 11 || !bytes.Equal(res.Index, indexBytes(11)) {
		t.Fatalf("v11 by B: err=%v res=%+v", err, res)
	}
	before, saves := store.states[src], store.saves

	f["root/3.json"] = rootDoc(t, 3, roles{root: []ed25519.PrivateKey{r1}, release: pubs(b), timestamp: pubs(ts)}, r1)
	f.publish(t, 12, 120, 3, a, ts)
	res, err = v.Refresh(context.Background(), src, f)
	if !errors.Is(err, ErrUntrustedKey) {
		t.Fatalf("v12 by revoked A: want ErrUntrustedKey, got %v", err)
	}
	if !res.FromStoredCopy || !bytes.Equal(res.Index, indexBytes(11)) {
		t.Fatalf("v12 refusal must serve the v11 copy, got %+v", res)
	}
	after := store.states[src]
	if store.saves != saves || after.IndexVersion != before.IndexVersion || !bytes.Equal(after.IndexJSON, before.IndexJSON) {
		t.Fatalf("a refusal changed the stored state: %+v", after)
	}
}

// TestCutoverReplay refuses an older or a re-hashed index and treats an identical copy as a no-op.
func TestCutoverReplay(t *testing.T) {
	r1, a, ts := testKey("test-root-1"), testKey("release-a"), testKey("timestamp-1")
	baked := rootDoc(t, 1, roles{root: []ed25519.PrivateKey{r1}, release: pubs(a), timestamp: pubs(ts)}, r1)
	f, store := memFetcher{}, newMemStore()
	v := newVerifier(baked, 0, store)

	f.publish(t, 11, 110, 1, a, ts)
	if _, err := v.Refresh(context.Background(), src, f); err != nil {
		t.Fatalf("v11: %v", err)
	}
	accepted := memFetcher{"index.json": f["index.json"], "snapshot.json": f["snapshot.json"], "timestamp.json": f["timestamp.json"]}

	f.publish(t, 10, 100, 1, a, ts)
	res, err := v.Refresh(context.Background(), src, f)
	if !errors.Is(err, ErrReplayed) || !bytes.Equal(res.Index, indexBytes(11)) || !res.FromStoredCopy {
		t.Fatalf("v10 after v11: want ErrReplayed with the v11 copy, got err=%v res=%+v", err, res)
	}

	saves := store.saves
	res, err = v.Refresh(context.Background(), src, accepted)
	if err != nil || !bytes.Equal(res.Index, indexBytes(11)) || store.saves != saves {
		t.Fatalf("identical v11: want a no-op, got err=%v saves %d->%d", err, saves, store.saves)
	}

	other := indexBytes(99)
	f["index.json"] = other
	f["snapshot.json"] = snapshotDoc(t, 11, 1, other, a)
	f["timestamp.json"] = tsDoc(t, 111, testNow.Add(TimestampLifetime), 1, 11, other, ts)
	res, err = v.Refresh(context.Background(), src, f)
	if !errors.Is(err, ErrReplayed) || !bytes.Equal(res.Index, indexBytes(11)) {
		t.Fatalf("v11 over another index: want ErrReplayed, got err=%v", err)
	}
}

// TestCutoverUnreadableTrustList fails closed on every unreadable trust list, returning no index
// and leaving the store untouched.
func TestCutoverUnreadableTrustList(t *testing.T) {
	r1, a, ts := testKey("test-root-1"), testKey("release-a"), testKey("timestamp-1")
	baked := rootDoc(t, 1, roles{root: []ed25519.PrivateKey{r1}, release: pubs(a), timestamp: pubs(ts)}, r1)

	accept := func(t *testing.T) (*Verifier, memFetcher, *memStore) {
		f, store := memFetcher{}, newMemStore()
		v := newVerifier(baked, 0, store)
		f.publish(t, 11, 110, 1, a, ts)
		if _, err := v.Refresh(context.Background(), src, f); err != nil {
			t.Fatalf("setup: %v", err)
		}
		return v, f, store
	}

	cases := map[string]func(t *testing.T) (*Verifier, memFetcher, *memStore){
		"corrupt stored root": func(t *testing.T) (*Verifier, memFetcher, *memStore) {
			v, f, store := accept(t)
			s := store.states[src]
			s.RootJSON = []byte(`{"payloadType":"garbage"`)
			store.states[src] = s
			return v, f, store
		},
		"unparseable baked root": func(t *testing.T) (*Verifier, memFetcher, *memStore) {
			f, store := memFetcher{}, newMemStore()
			f.publish(t, 11, 110, 1, a, ts)
			return newVerifier([]byte("not a root"), 0, store), f, store
		},
		"garbage at root/2.json": func(t *testing.T) (*Verifier, memFetcher, *memStore) {
			v, f, store := accept(t)
			f["root/2.json"] = []byte("<html>garbage</html>")
			return v, f, store
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			v, f, store := setup(t)
			saves := store.saves
			res, err := v.Refresh(context.Background(), src, f)
			if !errors.Is(err, ErrTrustUnreadable) {
				t.Fatalf("want ErrTrustUnreadable, got %v", err)
			}
			if res.Index != nil {
				t.Fatalf("an unreadable trust list returned an index")
			}
			if store.saves != saves {
				t.Fatalf("an unreadable trust list wrote the store")
			}
		})
	}
}

// TestCutoverFirstBoot uses the baked floor as the last accepted index version on an empty store,
// and ratchets a floor-0 host from unsigned to signed-forever.
func TestCutoverFirstBoot(t *testing.T) {
	r1, a, ts := testKey("test-root-1"), testKey("release-a"), testKey("timestamp-1")
	baked := rootDoc(t, 1, roles{root: []ed25519.PrivateKey{r1}, release: pubs(a), timestamp: pubs(ts)}, r1)
	const floor = int64(202612041530)

	t.Run("floor", func(t *testing.T) {
		f, store := memFetcher{}, newMemStore()
		v := newVerifier(baked, floor, store)
		f.publish(t, floor-1, floor, 1, a, ts)
		res, err := v.Refresh(context.Background(), src, f)
		if !errors.Is(err, ErrReplayed) || res.Index != nil {
			t.Fatalf("below the floor: want ErrReplayed and no index, got err=%v index=%d bytes", err, len(res.Index))
		}
		f.publish(t, floor, floor+1, 1, a, ts)
		res, err = v.Refresh(context.Background(), src, f)
		if err != nil || !res.Verified || store.states[src].IndexVersion != floor {
			t.Fatalf("at the floor: want accepted and saved, got err=%v state=%+v", err, store.states[src])
		}
	})

	t.Run("floor without timestamp", func(t *testing.T) {
		f, store := memFetcher{"index.json": indexBytes(1)}, newMemStore()
		res, err := newVerifier(baked, floor, store).Refresh(context.Background(), src, f)
		if !errors.Is(err, ErrMetadataMissing) || res.Index != nil {
			t.Fatalf("pinned floor, no timestamp: want ErrMetadataMissing and no index, got err=%v", err)
		}
	})

	t.Run("ratchet", func(t *testing.T) {
		f, store := memFetcher{"index.json": indexBytes(1)}, newMemStore()
		v := newVerifier(baked, 0, store)
		res, err := v.Refresh(context.Background(), src, f)
		if err != nil || res.Verified || !bytes.Equal(res.Index, indexBytes(1)) {
			t.Fatalf("floor 0, no timestamp: want the unverified index, got err=%v res=%+v", err, res)
		}
		f.publish(t, 5, 50, 1, a, ts)
		if _, err := v.Refresh(context.Background(), src, f); err != nil {
			t.Fatalf("first signed copy: %v", err)
		}
		delete(f, "timestamp.json")
		f["index.json"] = indexBytes(6)
		res, err = v.Refresh(context.Background(), src, f)
		if !errors.Is(err, ErrMetadataMissing) || !res.FromStoredCopy || !bytes.Equal(res.Index, indexBytes(5)) {
			t.Fatalf("missing timestamp after acceptance: want ErrMetadataMissing with the stored copy, got err=%v res=%+v", err, res)
		}
	})
}
