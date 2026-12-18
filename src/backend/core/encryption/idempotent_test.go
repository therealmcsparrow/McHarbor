// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import "testing"

// TestPastedRingCiphertextNeverOpensAsAnotherValue: a user who pastes another column's v2 or v2a
// ciphertext into a credential field gets that ciphertext back on use, never the plaintext it holds,
// because host sealing re-seals sealed-looking input instead of storing it verbatim.
func TestPastedRingCiphertextNeverOpensAsAnotherValue(t *testing.T) {
	svc := newTestService(t, 21)
	loadTestRing(t, svc)
	v2, err := svc.Encrypt("registry-password-of-another-row")
	if err != nil {
		t.Fatal(err)
	}
	v2a, err := svc.EncryptWithAAD("vault-secret", "secret:abc")
	if err != nil {
		t.Fatal(err)
	}
	for _, pasted := range []string{v2, v2a} {
		stored, err := svc.Encrypt(pasted)
		if err != nil {
			t.Fatal(err)
		}
		if stored == pasted {
			t.Fatalf("Encrypt stored the pasted ciphertext %q verbatim", pasted)
		}
		got, err := svc.Decrypt(stored)
		if err != nil || got != pasted {
			t.Fatalf("Decrypt(stored) = %q, %v; want the pasted text itself", got, err)
		}
		storedAAD, err := svc.EncryptWithAAD(pasted, "secret:other")
		if err != nil {
			t.Fatal(err)
		}
		if storedAAD == pasted {
			t.Fatalf("EncryptWithAAD stored the pasted ciphertext %q verbatim", pasted)
		}
		if got, err := svc.DecryptWithAAD(storedAAD, "secret:other"); err != nil || got != pasted {
			t.Fatalf("DecryptWithAAD(stored) = %q, %v; want the pasted text itself", got, err)
		}
	}
	// A v1 value and a malformed ring prefix are plaintext to Encrypt, as before.
	v1, err := newTestService(t, 22).Encrypt("x")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Encrypt(v1); err != nil || got == v1 {
		t.Fatalf("v1 input = %q, %v; want it sealed again as before", got, err)
	}
	if got, err := svc.Encrypt("enc:v2:nokid"); err != nil || got == "enc:v2:nokid" {
		t.Fatalf("malformed ring prefix = %q, %v; want it sealed", got, err)
	}
}

// TestIsRingSealed names exactly the well-formed v2 and v2a values, which the plugin adapter leaves alone.
func TestIsRingSealed(t *testing.T) {
	svc := newTestService(t, 23)
	loadTestRing(t, svc)
	v2, err := svc.Encrypt("a")
	if err != nil {
		t.Fatal(err)
	}
	v2a, err := svc.EncryptWithAAD("a", "secret:x")
	if err != nil {
		t.Fatal(err)
	}
	v1, err := svc.EncryptMaster("a")
	if err != nil {
		t.Fatal(err)
	}
	for v, want := range map[string]bool{v2: true, v2a: true, v1: false, "enc:v2:nokid": false, "plain": false, "": false} {
		if got := IsRingSealed(v); got != want {
			t.Errorf("IsRingSealed(%q) = %v, want %v", v, got, want)
		}
	}
}
