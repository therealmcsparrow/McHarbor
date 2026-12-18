// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestBuildWebhookSecretV2 proves a secret sealed under a ring key (enc:v2:) is decrypted and
// verified, not compared as the plaintext secret.
func TestBuildWebhookSecretV2(t *testing.T) {
	svc, _ := newTestService(t)
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	var keys []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, _, err := enc.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := enc.LoadRing(keys); err != nil {
		t.Fatal(err)
	}
	svc.enc = enc
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	d, err := svc.Create(ctx, validInput(), "u-admin", "admin")
	if err != nil {
		t.Fatal(err)
	}
	secret, err := svc.GenerateWebhookSecret(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := svc.store.definition(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.webhookSecret, "enc:v2:") {
		t.Fatalf("stored secret = %q, want a v2 value", stored.webhookSecret)
	}
	body := []byte(`{"zen":"v2"}`)
	if _, err := svc.VerifyWebhook(ctx, d.ID, body, WebhookHeaders{HubSignature: sign(secret, body)}); err != nil {
		t.Fatalf("a delivery signed with the plaintext secret was refused: %v", err)
	}
	if _, err := svc.VerifyWebhook(ctx, d.ID, body, WebhookHeaders{HubSignature: sign(stored.webhookSecret, body)}); err == nil {
		t.Fatal("a delivery signed with the stored ciphertext was accepted")
	}
}
