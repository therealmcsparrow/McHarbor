// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import (
	"bytes"
	"errors"
	"testing"
)

func rawKey(b byte) []byte { return bytes.Repeat([]byte{b}, keyLength) }

// TestV1ReadWithPreviousMaster guards the config-route master change: a v1 value sealed with the old
// raw master opens once ENCRYPTION_KEY_PREVIOUS names it, is reported as needing it, and a value
// sealed with the new master is not.
func TestV1ReadWithPreviousMaster(t *testing.T) {
	old := newTestService(t, 1)
	sealed, err := old.EncryptMaster("dsn-secret")
	if err != nil {
		t.Fatal(err)
	}
	cur := newTestService(t, 2)
	if _, err := cur.Decrypt(sealed); err == nil {
		t.Fatal("a v1 value of another master opened without the previous master")
	}
	if cur.NeedsPreviousMaster(sealed) {
		t.Fatal("NeedsPreviousMaster is true with no previous master configured")
	}
	if err := cur.SetPreviousMaster(rawKey(1)); err != nil {
		t.Fatalf("SetPreviousMaster: %v", err)
	}
	if !cur.HasPreviousMaster() {
		t.Fatal("HasPreviousMaster = false after SetPreviousMaster")
	}
	if got, err := cur.Decrypt(sealed); err != nil || got != "dsn-secret" {
		t.Fatalf("Decrypt with previous master = %q, %v", got, err)
	}
	if got, err := cur.DecryptWithAAD(sealed, "secret:x"); err != nil || got != "dsn-secret" {
		t.Fatalf("legacy vault v1 read with previous master = %q, %v", got, err)
	}
	if !cur.NeedsPreviousMaster(sealed) {
		t.Fatal("a value only the previous master opens must report NeedsPreviousMaster")
	}
	mine, err := cur.EncryptMaster("new")
	if err != nil {
		t.Fatal(err)
	}
	if cur.NeedsPreviousMaster(mine) || cur.NeedsPreviousMaster("plain") || cur.NeedsPreviousMaster("enc:v1:AAAA") {
		t.Fatal("NeedsPreviousMaster must be false for current-master, plaintext and unreadable values")
	}
}

// TestSetPreviousMasterValidates guards the env input: a wrong length is refused, and the current
// master named again as previous configures nothing.
func TestSetPreviousMasterValidates(t *testing.T) {
	cur := newTestService(t, 2)
	if err := cur.SetPreviousMaster([]byte("short")); err == nil {
		t.Fatal("a short previous master was accepted")
	}
	if err := cur.SetPreviousMaster(rawKey(2)); err != nil || cur.HasPreviousMaster() {
		t.Fatalf("the current master as previous: err %v, has %v; want nil, false", err, cur.HasPreviousMaster())
	}
	if cur.LegacyStableHashPrevious("v") != "" {
		t.Fatal("LegacyStableHashPrevious must be empty with no previous master")
	}
	old := newTestService(t, 1)
	if err := cur.SetPreviousMaster(rawKey(1)); err != nil {
		t.Fatal(err)
	}
	if got := cur.LegacyStableHashPrevious("v"); got != old.LegacyStableHash("v") || got == cur.LegacyStableHash("v") {
		t.Fatal("LegacyStableHashPrevious must be the old master's pre-ring digest")
	}
}

// TestRewrapFromPreviousMovesOnlyOldRows guards a ring that is part old, part new (another node
// already rewrapped or rotated): only rows the current KEK cannot open are re-wrapped, and a row
// neither master opens fails with ErrUnwrap.
func TestRewrapFromPreviousMovesOnlyOldRows(t *testing.T) {
	old := newTestService(t, 1)
	data, mac, _ := testRing(t, old)
	cur := newTestService(t, 2)
	if _, err := cur.RewrapFromPrevious([]WrappedKey{data, mac}); !errors.Is(err, ErrNoPreviousMaster) {
		t.Fatalf("RewrapFromPrevious without a previous master = %v, want ErrNoPreviousMaster", err)
	}
	if err := cur.LoadRing([]WrappedKey{data, mac}); !errors.Is(err, ErrUnwrap) {
		t.Fatalf("LoadRing of an old-master ring = %v, want ErrUnwrap", err)
	}
	if err := cur.SetPreviousMaster(rawKey(1)); err != nil {
		t.Fatal(err)
	}
	newer, _ := newWrapped(t, cur, KindData, StateRetiring)
	changed, err := cur.RewrapFromPrevious([]WrappedKey{data, mac, newer})
	if err != nil {
		t.Fatalf("RewrapFromPrevious: %v", err)
	}
	if len(changed) != 2 || changed[0].Kid != data.Kid || changed[1].Kid != mac.Kid || changed[0].Wrapped == data.Wrapped {
		t.Fatalf("changed %d rows, want the two old-master rows re-wrapped", len(changed))
	}
	if err := cur.LoadRing([]WrappedKey{changed[0], changed[1], newer}); err != nil {
		t.Fatalf("LoadRing after the rewrap: %v", err)
	}
	if cur.StableHash("x") != hmacHex(mustUnwrap(t, old, mac), "x") {
		t.Fatal("the rewrap changed the hmac key")
	}

	stranger := newTestService(t, 7)
	foreign, _ := newWrapped(t, stranger, KindData, StateRetired)
	if _, err := cur.RewrapFromPrevious([]WrappedKey{foreign}); !errors.Is(err, ErrUnwrap) {
		t.Fatalf("a row neither master opens = %v, want ErrUnwrap", err)
	}
}

// TestCurrentMasterProbes guards the two probes the status check builds on: a v1 value opens with
// the current master only when it was sealed with it, and ring rows wrapped by another master count.
func TestCurrentMasterProbes(t *testing.T) {
	old := newTestService(t, 1)
	cur := newTestService(t, 2)
	oldV1, err := old.EncryptMaster("x")
	if err != nil {
		t.Fatal(err)
	}
	curV1, err := cur.EncryptMaster("x")
	if err != nil {
		t.Fatal(err)
	}
	if cur.V1OpensWithCurrentMaster(oldV1) || !cur.V1OpensWithCurrentMaster(curV1) || cur.V1OpensWithCurrentMaster("enc:v1:!!") {
		t.Fatal("V1OpensWithCurrentMaster must be true only for a v1 value of the current master")
	}
	data, mac, _ := testRing(t, old)
	mine, _ := newWrapped(t, cur, KindData, StateRetiring)
	if n := cur.KeysNotOnCurrentMaster([]WrappedKey{data, mac, mine}); n != 2 {
		t.Fatalf("KeysNotOnCurrentMaster = %d, want 2", n)
	}
}

func mustUnwrap(t *testing.T, svc *Service, k WrappedKey) []byte {
	t.Helper()
	raw, err := unwrapKey(svc.state().m.kek, k.Kind, k.Kid, k.Wrapped)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
