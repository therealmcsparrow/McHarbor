// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import (
	"bytes"
	"crypto/cipher"
	"testing"
)

// TestLoadRingClearsHMACKeyOnLaterError: a ring that fails after the active HMAC key was unwrapped
// (here a second active data key) leaves no copy of that key in memory.
func TestLoadRingClearsHMACKeyOnLaterError(t *testing.T) {
	svc := newTestService(t, 31)
	mac, _ := newWrapped(t, svc, KindHMAC, StateActive)
	d1, _ := newWrapped(t, svc, KindData, StateActive)
	d2, _ := newWrapped(t, svc, KindData, StateActive)

	var unwrapped [][]byte
	orig := unwrapRingKey
	t.Cleanup(func() { unwrapRingKey = orig })
	unwrapRingKey = func(kek cipher.AEAD, kind KeyKind, kid, wrapped string) ([]byte, error) {
		raw, err := orig(kek, kind, kid, wrapped)
		if kind == KindHMAC {
			unwrapped = append(unwrapped, raw)
		}
		return raw, err
	}
	if err := svc.LoadRing([]WrappedKey{mac, d1, d2}); err == nil {
		t.Fatal("a ring with two active data keys loaded")
	}
	if len(unwrapped) != 1 {
		t.Fatalf("unwrapped %d hmac keys", len(unwrapped))
	}
	if !bytes.Equal(unwrapped[0], make([]byte, len(unwrapped[0]))) {
		t.Fatal("the unwrapped HMAC key was left in memory after LoadRing failed")
	}
}
