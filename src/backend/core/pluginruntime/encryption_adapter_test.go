// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"bytes"
	"encoding/base64"
	"strings"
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

// TestPluginBackfillCannotDoubleSealV2 replays what addon-kubernetes' backfill does through the
// host adapter: select a value that is not enc:v1:, EncryptString it, write it back. The host no
// longer passes ring ciphertext through, so the adapter must, or the backfill nests it.
func TestPluginBackfillCannotDoubleSealV2(t *testing.T) {
	adapter, _ := adapterWithRing(t)
	stored, err := adapter.EncryptString("kubeconfig-body")
	if err != nil {
		t.Fatal(err)
	}
	for pass := 0; pass < 2; pass++ {
		rewritten := stored
		if !strings.HasPrefix(stored, "enc:v1:") {
			if rewritten, err = adapter.EncryptString(stored); err != nil {
				t.Fatal(err)
			}
		}
		if rewritten != stored {
			t.Fatalf("backfill pass %d rewrote %q to %q", pass, stored, rewritten)
		}
	}
	if got, err := adapter.DecryptString(stored); err != nil || got != "kubeconfig-body" {
		t.Fatalf("DecryptString = %q, %v", got, err)
	}
}

// TestPluginAdapterSealsEverythingElse keeps the adapter's pass-through to well-formed ring values:
// plaintext, v1 and a malformed ring prefix are still sealed.
func TestPluginAdapterSealsEverythingElse(t *testing.T) {
	adapter, svc := adapterWithRing(t)
	v1, err := svc.EncryptMaster("x")
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"plain", v1, "enc:v2:nokid"} {
		out, err := adapter.EncryptString(in)
		if err != nil || out == in || !encryption.IsRingSealed(out) {
			t.Fatalf("EncryptString(%q) = %q, %v; want it sealed", in, out, err)
		}
	}
}
