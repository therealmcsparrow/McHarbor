// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/rs/xid"
)

// testKDF keeps the suite fast; DefaultKDF itself is exercised once in TestDefaultKDFRoundTrip.
var testKDF = KDFParams{Time: 1, MemoryKiB: 64, Threads: 1}

const testPassphrase = "correct horse battery staple"

func mustKey(t *testing.T) []byte {
	t.Helper()
	k, err := RandomKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestRandomKeyEnvelopesRoundTripPerKind(t *testing.T) {
	master := mustKey(t)
	sealID := xid.New().String()
	for _, kind := range []Kind{KindShamir, KindRecovery, KindAutoFile} {
		key := mustKey(t)
		env, err := SealEnvelope(sealID, xid.New().String(), kind, key, master)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if strings.Contains(env.Wrapped, base64.StdEncoding.EncodeToString(master)) {
			t.Fatalf("%s: envelope carries the master in the clear", kind)
		}
		got, err := OpenEnvelope(env, key)
		if err != nil || !bytes.Equal(got, master) {
			t.Fatalf("%s: OpenEnvelope = %v", kind, err)
		}
		if _, err := OpenEnvelope(env, mustKey(t)); !errors.Is(err, ErrEnvelopeOpen) {
			t.Fatalf("%s: wrong key = %v, want ErrEnvelopeOpen", kind, err)
		}
	}
	if _, err := SealEnvelope(sealID, "x1", KindPassphrase, mustKey(t), master); !errors.Is(err, ErrMalformedEnvelope) {
		t.Fatal("SealEnvelope must refuse the passphrase kind, which needs the KDF")
	}
	if _, err := SealEnvelope(sealID, "x1", KindPreviousMaster, mustKey(t), master); !errors.Is(err, ErrMalformedEnvelope) {
		t.Fatal("SealEnvelope must refuse the previous-master kind")
	}
}

// TestEnvelopeAADBindsKindIDAndSeal guards relabelling: a database writer who edits a row's kind,
// id or seal id, or swaps the ciphertext between rows, gets a row that does not open.
func TestEnvelopeAADBindsKindIDAndSeal(t *testing.T) {
	master, key := mustKey(t), mustKey(t)
	env, err := SealEnvelope("seal1", "env1", KindRecovery, key, master)
	if err != nil {
		t.Fatal(err)
	}
	other, err := SealEnvelope("seal1", "env2", KindRecovery, key, master)
	if err != nil {
		t.Fatal(err)
	}
	mutants := map[string]Envelope{
		"kind":    {ID: env.ID, SealID: env.SealID, Kind: KindAutoFile, Wrapped: env.Wrapped},
		"id":      {ID: "env9", SealID: env.SealID, Kind: env.Kind, Wrapped: env.Wrapped},
		"seal id": {ID: env.ID, SealID: "seal2", Kind: env.Kind, Wrapped: env.Wrapped},
		"swapped": {ID: env.ID, SealID: env.SealID, Kind: env.Kind, Wrapped: other.Wrapped},
	}
	for name, m := range mutants {
		if _, err := OpenEnvelope(m, key); !errors.Is(err, ErrEnvelopeOpen) {
			t.Errorf("%s changed: OpenEnvelope = %v, want ErrEnvelopeOpen", name, err)
		}
	}
	raw, err := base64.StdEncoding.DecodeString(env.Wrapped)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	tampered := env
	tampered.Wrapped = base64.StdEncoding.EncodeToString(raw)
	if _, err := OpenEnvelope(tampered, key); !errors.Is(err, ErrEnvelopeOpen) {
		t.Errorf("tampered ciphertext = %v, want ErrEnvelopeOpen", err)
	}
	for name, bad := range map[string]Envelope{
		"not base64": {ID: env.ID, SealID: env.SealID, Kind: env.Kind, Wrapped: "%%%"},
		"short":      {ID: env.ID, SealID: env.SealID, Kind: env.Kind, Wrapped: "AAAA"},
		"bad id":     {ID: "a|b", SealID: env.SealID, Kind: env.Kind, Wrapped: env.Wrapped},
	} {
		if _, err := OpenEnvelope(bad, key); !errors.Is(err, ErrMalformedEnvelope) {
			t.Errorf("%s: OpenEnvelope = %v, want ErrMalformedEnvelope", name, err)
		}
	}
}

func TestPassphraseEnvelopeRoundTripAndStoredParams(t *testing.T) {
	master := mustKey(t)
	env, err := newPassphraseEnvelope("seal1", "env1", testPassphrase, master, testKDF)
	if err != nil {
		t.Fatal(err)
	}
	if env.KDF != "argon2id$v=19$t=1,m=64,p=1" || env.Kind != KindPassphrase {
		t.Fatalf("stored KDF = %q, kind %q", env.KDF, env.Kind)
	}
	got, err := OpenPassphraseEnvelope(env, testPassphrase)
	if err != nil || !bytes.Equal(got, master) {
		t.Fatalf("OpenPassphraseEnvelope = %v", err)
	}
	if _, err := OpenPassphraseEnvelope(env, testPassphrase+"!"); !errors.Is(err, ErrEnvelopeOpen) {
		t.Fatalf("wrong passphrase = %v, want ErrEnvelopeOpen", err)
	}
	// The stored parameters, not DefaultKDF, are what opening uses: changing them breaks the open.
	changed := env
	changed.KDF = KDFParams{Time: 2, MemoryKiB: 64, Threads: 1}.String()
	if _, err := OpenPassphraseEnvelope(changed, testPassphrase); !errors.Is(err, ErrEnvelopeOpen) {
		t.Fatalf("edited KDF params = %v, want ErrEnvelopeOpen", err)
	}
	changed = env
	changed.Salt = base64.StdEncoding.EncodeToString(make([]byte, saltLength))
	if _, err := OpenPassphraseEnvelope(changed, testPassphrase); !errors.Is(err, ErrEnvelopeOpen) {
		t.Fatalf("edited salt = %v, want ErrEnvelopeOpen", err)
	}
	if _, err := OpenEnvelope(env, mustKey(t)); !errors.Is(err, ErrMalformedEnvelope) {
		t.Fatal("OpenEnvelope must refuse a passphrase envelope")
	}
}

// TestPassphraseKDFCapsRefuseDoS guards the unseal route: a database writer cannot raise an
// envelope's costs to make one attempt take unbounded memory or time.
func TestPassphraseKDFCapsRefuseDoS(t *testing.T) {
	env, err := newPassphraseEnvelope("seal1", "env1", testPassphrase, mustKey(t), testKDF)
	if err != nil {
		t.Fatal(err)
	}
	for _, kdf := range []string{
		"argon2id$v=19$t=1,m=4194304,p=1",
		"argon2id$v=19$t=1000,m=64,p=1",
		"argon2id$v=19$t=1,m=64,p=64",
		"argon2id$v=19$t=0,m=64,p=1",
		"argon2id$v=19$t=1,m=4,p=1",
		"argon2id$v=16$t=1,m=64,p=1",
		"argon2i$v=19$t=1,m=64,p=1",
		"argon2id$v=19$t=01,m=64,p=1",
		"argon2id$v=19$t=1,m=64,p=1 ",
		"",
	} {
		bad := env
		bad.KDF = kdf
		if _, err := OpenPassphraseEnvelope(bad, testPassphrase); !errors.Is(err, ErrBadKDFParams) {
			t.Errorf("KDF %q: %v, want ErrBadKDFParams", kdf, err)
		}
	}
	p, err := ParseKDF(DefaultKDF.String())
	if err != nil || p != DefaultKDF {
		t.Fatalf("ParseKDF(DefaultKDF) = %+v, %v", p, err)
	}
	if DefaultKDF != (KDFParams{Time: 4, MemoryKiB: 131072, Threads: 4}) {
		t.Fatalf("DefaultKDF = %+v, want the design's t=4, m=128 MiB, p=4", DefaultKDF)
	}
}

// TestPassphraseAADBindsKDFAndSalt guards a downgrade: with the right derived key in hand, an envelope
// whose stored KDF or salt was edited still refuses to open, so a re-wrap can trust the stored costs.
func TestPassphraseAADBindsKDFAndSalt(t *testing.T) {
	master := mustKey(t)
	env, err := newPassphraseEnvelope("seal1", "env1", testPassphrase, master, testKDF)
	if err != nil {
		t.Fatal(err)
	}
	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil {
		t.Fatal(err)
	}
	pass, err := NormalizePassphrase(testPassphrase, false)
	if err != nil {
		t.Fatal(err)
	}
	key := deriveKey(pass, salt, testKDF)
	if got, err := unwrap(env, key); err != nil || !bytes.Equal(got, master) {
		t.Fatalf("unwrap with the derived key = %v", err)
	}
	edited := env
	edited.KDF = KDFParams{Time: 1, MemoryKiB: 8, Threads: 1}.String()
	if _, err := unwrap(edited, key); !errors.Is(err, ErrEnvelopeOpen) {
		t.Fatalf("edited KDF with the right key = %v, want ErrEnvelopeOpen", err)
	}
	edited = env
	edited.Salt = base64.StdEncoding.EncodeToString(make([]byte, saltLength))
	if _, err := unwrap(edited, key); !errors.Is(err, ErrEnvelopeOpen) {
		t.Fatalf("edited salt with the right key = %v, want ErrEnvelopeOpen", err)
	}
}

func TestDefaultKDFRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("128 MiB Argon2id")
	}
	master := mustKey(t)
	env, err := NewPassphraseEnvelope("seal1", "env1", testPassphrase, master)
	if err != nil {
		t.Fatal(err)
	}
	if env.KDF != "argon2id$v=19$t=4,m=131072,p=4" {
		t.Fatalf("NewPassphraseEnvelope KDF = %q", env.KDF)
	}
	got, err := OpenPassphraseEnvelope(env, testPassphrase)
	if err != nil || !bytes.Equal(got, master) {
		t.Fatalf("open = %v", err)
	}
}

// TestPassphraseNormalisation guards NFC and the length rules: a composed and a decomposed é open
// the same envelope, the minimum applies to new passphrases only, and the maximum always.
func TestPassphraseNormalisation(t *testing.T) {
	composed := "café au lait, s'il vous plait"
	decomposed := "café au lait, s'il vous plait"
	master := mustKey(t)
	env, err := newPassphraseEnvelope("seal1", "env1", composed, master, testKDF)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := OpenPassphraseEnvelope(env, decomposed); err != nil || !bytes.Equal(got, master) {
		t.Fatalf("decomposed form = %v, want it to open the composed envelope", err)
	}

	if _, err := newPassphraseEnvelope("seal1", "env2", strings.Repeat("a", MinPassphraseRunes-1), master, testKDF); !errors.Is(err, ErrPassphraseTooShort) {
		t.Fatalf("14 runes = %v, want ErrPassphraseTooShort", err)
	}
	// Fifteen runes that are more than fifteen bytes count as fifteen.
	if _, err := newPassphraseEnvelope("seal1", "env3", strings.Repeat("é", MinPassphraseRunes), master, testKDF); err != nil {
		t.Fatalf("15 two-byte runes = %v, want accepted", err)
	}
	// Ten decomposed é are twenty runes before NFC and ten after: too short.
	if _, err := NormalizePassphrase(strings.Repeat("é", 10), true); !errors.Is(err, ErrPassphraseTooShort) {
		t.Fatalf("10 runes after NFC = %v, want ErrPassphraseTooShort", err)
	}
	if _, err := NormalizePassphrase("short", false); err != nil {
		t.Fatalf("opening must not apply the minimum: %v", err)
	}
	if _, err := NormalizePassphrase(strings.Repeat("a", MaxPassphraseBytes+1), false); !errors.Is(err, ErrPassphraseTooLong) {
		t.Fatalf("1025 bytes = %v, want ErrPassphraseTooLong", err)
	}
	if _, err := NormalizePassphrase(strings.Repeat("a", MaxPassphraseBytes), true); err != nil {
		t.Fatalf("1024 bytes = %v, want accepted", err)
	}
	if _, err := NormalizePassphrase("valid prefix \xff\xfe and more", true); !errors.Is(err, ErrPassphraseInvalid) {
		t.Fatalf("invalid UTF-8 = %v, want ErrPassphraseInvalid", err)
	}
}

func TestPreviousMasterEnvelope(t *testing.T) {
	master, previous := mustKey(t), mustKey(t)
	env, err := SealPreviousMaster("seal1", "prev1", master, previous)
	if err != nil {
		t.Fatal(err)
	}
	got, err := OpenPreviousMaster(env, master)
	if err != nil || !bytes.Equal(got, previous) {
		t.Fatalf("OpenPreviousMaster = %v", err)
	}
	if _, err := OpenPreviousMaster(env, previous); !errors.Is(err, ErrEnvelopeOpen) {
		t.Fatalf("opened with the wrong master = %v", err)
	}
	// The previous master is wrapped under a derived key, never under the master itself.
	direct := env
	direct.Kind = KindRecovery
	if _, err := OpenEnvelope(direct, master); !errors.Is(err, ErrEnvelopeOpen) {
		t.Fatal("the previous-master envelope must not open with the raw master")
	}
}

func TestMasterCheck(t *testing.T) {
	master := mustKey(t)
	check, err := MasterCheck(master, "seal1")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyMasterCheck(master, "seal1", check) {
		t.Fatal("the right master must verify")
	}
	if VerifyMasterCheck(mustKey(t), "seal1", check) || VerifyMasterCheck(master, "seal2", check) {
		t.Fatal("another master or seal id must not verify")
	}
	if VerifyMasterCheck(master, "seal1", "zz") || VerifyMasterCheck(master, "seal1", "") {
		t.Fatal("a malformed check must not verify")
	}
	if strings.Contains(check, base64.StdEncoding.EncodeToString(master)) || len(check) != 64 {
		t.Fatalf("check = %q, want 64 hex characters", check)
	}
}
