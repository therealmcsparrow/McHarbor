// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"bytes"
	"encoding/base64"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

func adapterWithRing(t *testing.T) (encryptionAdapter, *encryption.Service) {
	t.Helper()
	svc, err := encryption.New(t.TempDir(), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	var keys []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := svc.WrapNewKey(kind)
		clear(raw)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := svc.LoadRing(keys); err != nil {
		t.Fatal(err)
	}
	return encryptionAdapter{service: svc}, svc
}

// TestPluginAdapterSealsCallerCiphertext closes the pass-through hole: a plugin hands the adapter
// user input, so a caller who pastes another column's v2 ciphertext as a credential must get that
// text sealed, and opening it must give back the pasted text, never the other column's secret.
func TestPluginAdapterSealsCallerCiphertext(t *testing.T) {
	adapter, _ := adapterWithRing(t)
	victim, err := adapter.EncryptString("another column's secret")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := adapter.EncryptString(victim)
	if err != nil {
		t.Fatal(err)
	}
	if stored == victim {
		t.Fatalf("EncryptString stored the caller's ciphertext verbatim: %q", stored)
	}
	got, err := adapter.DecryptString(stored)
	if err != nil {
		t.Fatal(err)
	}
	if got != victim {
		t.Fatalf("DecryptString = %q, want the pasted text %q back", got, victim)
	}
}

// TestPluginAdapterSealsEverything: plaintext, v1, v2, v2a and a malformed ring prefix all come
// back as a fresh ring value that opens to exactly what went in.
func TestPluginAdapterSealsEverything(t *testing.T) {
	adapter, svc := adapterWithRing(t)
	v1, err := svc.EncryptMaster("x")
	if err != nil {
		t.Fatal(err)
	}
	v2, err := svc.Encrypt("y")
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"plain", v1, v2, "enc:v2a:kid:QUJD", "enc:v2:nokid"} {
		out, err := adapter.EncryptString(in)
		if err != nil || out == in || !encryption.IsRingSealed(out) {
			t.Fatalf("EncryptString(%q) = %q, %v; want it sealed", in, out, err)
		}
		if back, err := adapter.DecryptString(out); err != nil || back != in {
			t.Fatalf("DecryptString(EncryptString(%q)) = %q, %v", in, back, err)
		}
	}
}
