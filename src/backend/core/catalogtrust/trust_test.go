// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package catalogtrust

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"testing"
	"time"
)

// TestExpiry refuses an expired timestamp, and a clock past the stored copy's expiry serves nothing.
func TestExpiry(t *testing.T) {
	baked, release, stamp := splitRoles(t)
	f, store := memFetcher{}, newMemStore()
	v := newVerifier(baked, 0, store)
	f.publish(t, 11, 110, 1, release, stamp)
	if _, err := v.Refresh(context.Background(), src, f); err != nil {
		t.Fatalf("setup: %v", err)
	}

	f.publish(t, 12, 120, 1, release, stamp)
	f["timestamp.json"] = tsDoc(t, 120, testNow.Add(-time.Minute), 1, 12, indexBytes(12), stamp)
	res, err := v.Refresh(context.Background(), src, f)
	if !errors.Is(err, ErrExpired) || !bytes.Equal(res.Index, indexBytes(11)) {
		t.Fatalf("expired timestamp: want ErrExpired with the v11 copy, got err=%v", err)
	}

	v.Now = func() time.Time { return testNow.Add(TimestampLifetime + time.Hour) }
	f.publish(t, 11, 110, 1, release, stamp)
	res, err = v.Refresh(context.Background(), src, f)
	if !errors.Is(err, ErrExpired) || res.Index != nil {
		t.Fatalf("clock past every expiry: want ErrExpired and no index, got err=%v index=%d bytes", err, len(res.Index))
	}
}

// TestFastForwardResetOnRevocation: a stolen release key pushed a huge index version; once root v2
// drops it, the stored version falls back to the floor so the real publisher is accepted again.
func TestFastForwardResetOnRevocation(t *testing.T) {
	r1, stolen, fresh, stamp := testKey("test-root-1"), testKey("release-stolen"), testKey("release-fresh"), testKey("timestamp-1")
	baked := rootDoc(t, 1, roles{root: []ed25519.PrivateKey{r1}, release: pubs(stolen, fresh), timestamp: pubs(stamp)}, r1)
	f, store := memFetcher{}, newMemStore()
	v := newVerifier(baked, 0, store)
	f.publish(t, 999999999999, 202612041600, 1, stolen, stamp)
	if _, err := v.Refresh(context.Background(), src, f); err != nil {
		t.Fatalf("setup: %v", err)
	}

	f["root/2.json"] = rootDoc(t, 2, roles{root: []ed25519.PrivateKey{r1}, release: pubs(fresh), timestamp: pubs(stamp)}, r1)
	f.publish(t, 202612050000, 202612050001, 2, fresh, stamp)
	res, err := v.Refresh(context.Background(), src, f)
	if err != nil || res.IndexVersion != 202612050000 {
		t.Fatalf("after revoking the stolen key: want the fresh index accepted, got err=%v res=%+v", err, res)
	}
}

// TestRootChainWalk walks several versions, refuses a root the previous root did not sign, and
// stops at the step limit.
func TestRootChainWalk(t *testing.T) {
	r1, r2, rel, stamp := testKey("test-root-1"), testKey("test-root-2"), testKey("release-a"), testKey("timestamp-1")
	rr := func(k ...ed25519.PrivateKey) roles {
		return roles{root: k, release: pubs(rel), timestamp: pubs(stamp)}
	}
	baked := rootDoc(t, 1, rr(r1), r1)

	t.Run("rotates the root key", func(t *testing.T) {
		f := memFetcher{
			"root/2.json": rootDoc(t, 2, rr(r2), r1, r2),
			"root/3.json": rootDoc(t, 3, rr(r2), r2),
		}
		f.publish(t, 5, 50, 3, rel, stamp)
		res, err := newVerifier(baked, 0, newMemStore()).Refresh(context.Background(), src, f)
		if err != nil || res.RootVersion != 3 {
			t.Fatalf("want root v3, got err=%v res=%+v", err, res)
		}
	})

	t.Run("new root not signed by the old one", func(t *testing.T) {
		f := memFetcher{"root/2.json": rootDoc(t, 2, rr(r2), r2)}
		f.publish(t, 5, 50, 2, rel, stamp)
		_, err := newVerifier(baked, 0, newMemStore()).Refresh(context.Background(), src, f)
		if !errors.Is(err, ErrUntrustedKey) {
			t.Fatalf("want ErrUntrustedKey, got %v", err)
		}
	})

	t.Run("new root not signed by itself", func(t *testing.T) {
		f := memFetcher{"root/2.json": rootDoc(t, 2, rr(r2), r1)}
		f.publish(t, 5, 50, 2, rel, stamp)
		_, err := newVerifier(baked, 0, newMemStore()).Refresh(context.Background(), src, f)
		if !errors.Is(err, ErrUntrustedKey) {
			t.Fatalf("want ErrUntrustedKey, got %v", err)
		}
	})

	t.Run("step limit", func(t *testing.T) {
		f := memFetcher{}
		for n := int64(2); n <= MaxRootSteps+3; n++ {
			f[fmt.Sprintf("root/%d.json", n)] = rootDoc(t, n, rr(r1), r1)
		}
		f.publish(t, 5, 50, 1, rel, stamp)
		res, err := newVerifier(baked, 0, newMemStore()).Refresh(context.Background(), src, f)
		if err != nil || res.RootVersion != 1+MaxRootSteps {
			t.Fatalf("want root v%d after one refresh, got err=%v res=%+v", 1+MaxRootSteps, err, res)
		}
	})

	t.Run("baked root newer than stored wins", func(t *testing.T) {
		store := newMemStore()
		f := memFetcher{}
		f.publish(t, 5, 50, 1, rel, stamp)
		if _, err := newVerifier(baked, 0, store).Refresh(context.Background(), src, f); err != nil {
			t.Fatal(err)
		}
		newer := rootDoc(t, 2, rr(r2), r1, r2)
		res, err := newVerifier(newer, 0, store).Refresh(context.Background(), src, f)
		if err != nil || res.RootVersion != 2 {
			t.Fatalf("want the baked v2, got err=%v res=%+v", err, res)
		}
	})
}

// TestNoRootMeansUnverified: a dev build with no pinned root reads the index exactly as before.
func TestNoRootMeansUnverified(t *testing.T) {
	f := memFetcher{"index.json": indexBytes(1)}
	res, err := newVerifier(nil, 0, newMemStore()).Refresh(context.Background(), src, f)
	if err != nil || res.Verified || !bytes.Equal(res.Index, indexBytes(1)) {
		t.Fatalf("want the unverified index, got err=%v res=%+v", err, res)
	}
	if _, err := newVerifier(nil, 5, newMemStore()).Refresh(context.Background(), src, f); !errors.Is(err, ErrTrustUnreadable) {
		t.Fatalf("a floor without a root must fail closed, got %v", err)
	}
}
