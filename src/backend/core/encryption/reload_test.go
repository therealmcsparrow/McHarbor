// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import (
	"context"
	"errors"
	"testing"
)

// rotatedPair returns node A after a rotation and a value sealed under A's new kid, plus node B
// which still holds the ring from before the rotation and the rows A rotated to.
func rotatedPair(t *testing.T) (a, b *Service, sealed string, rotated []WrappedKey) {
	t.Helper()
	a = newTestService(t, 9)
	b = newTestService(t, 9)
	oldData, mac, _ := loadTestRing(t, a)
	if err := b.LoadRing([]WrappedKey{oldData, mac}); err != nil {
		t.Fatalf("B LoadRing: %v", err)
	}
	newData, _ := newWrapped(t, a, KindData, StateActive)
	oldData.State = StateRetiring
	rotated = []WrappedKey{oldData, newData, mac}
	if err := a.LoadRing(rotated); err != nil {
		t.Fatalf("A LoadRing after rotation: %v", err)
	}
	sealed, err := a.Encrypt("rotated value")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	return a, b, sealed, rotated
}

// TestDecryptReloadsOnceOnUnknownKid guards ring sync across nodes: a value sealed under a kid
// another node just rotated to opens after exactly one reload, through Decrypt and DecryptWithAAD.
func TestDecryptReloadsOnceOnUnknownKid(t *testing.T) {
	_, b, sealed, rotated := rotatedPair(t)
	if _, err := b.Decrypt(sealed); !errors.Is(err, ErrUnknownKid) {
		t.Fatalf("without a reloader Decrypt = %v, want ErrUnknownKid", err)
	}
	calls := 0
	b.SetReloader(func(context.Context) error {
		calls++
		return b.LoadRing(rotated)
	})
	got, err := b.Decrypt(sealed)
	if err != nil || got != "rotated value" {
		t.Fatalf("Decrypt after reload = %q, %v", got, err)
	}
	if calls != 1 {
		t.Fatalf("reloader called %d times, want 1", calls)
	}
	if _, err := b.Decrypt(sealed); err != nil || calls != 1 {
		t.Fatalf("a known kid must not reload again: calls=%d err=%v", calls, err)
	}
}

// TestDecryptWithAADReloadsOnUnknownKid guards the vault path: v2a values go through the same
// reload-once-then-retry as v2.
func TestDecryptWithAADReloadsOnUnknownKid(t *testing.T) {
	a, b, _, rotated := rotatedPair(t)
	sealed, err := a.EncryptWithAAD("vault value", "secret:s1")
	if err != nil {
		t.Fatalf("EncryptWithAAD: %v", err)
	}
	calls := 0
	b.SetReloader(func(context.Context) error {
		calls++
		return b.LoadRing(rotated)
	})
	got, err := b.DecryptWithAAD(sealed, "secret:s1")
	if err != nil || got != "vault value" || calls != 1 {
		t.Fatalf("DecryptWithAAD after reload = %q, %v (calls %d)", got, err, calls)
	}
}

// TestReloaderFailureStillUnknownKid guards against a retry loop: a failed or useless reload is
// tried once, and the caller still gets ErrUnknownKid.
func TestReloaderFailureStillUnknownKid(t *testing.T) {
	_, b, sealed, _ := rotatedPair(t)
	calls := 0
	b.SetReloader(func(context.Context) error {
		calls++
		return errors.New("database unavailable")
	})
	if _, err := b.Decrypt(sealed); !errors.Is(err, ErrUnknownKid) || calls != 1 {
		t.Fatalf("failing reloader: err=%v calls=%d, want ErrUnknownKid after 1 call", err, calls)
	}
	calls = 0
	b.SetReloader(func(context.Context) error {
		calls++
		return nil
	})
	if _, err := b.Decrypt(sealed); !errors.Is(err, ErrUnknownKid) || calls != 1 {
		t.Fatalf("no-op reloader: err=%v calls=%d, want ErrUnknownKid after 1 call", err, calls)
	}
}
