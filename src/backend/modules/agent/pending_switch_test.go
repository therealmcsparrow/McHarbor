// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestPendingNodeAcceptsTokenIssuedAfterAnotherNodeSwitched: node A switched and enrolled an agent
// under the ring HMAC key; node B (same master, still pending_switch) loads the stored ring on the
// fingerprint miss, so the agent connects there too instead of failing until B's 30 s reload.
func TestPendingNodeAcceptsTokenIssuedAfterAnotherNodeSwitched(t *testing.T) {
	database := openDB(t)
	master := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	encA, err := encryption.New(t.TempDir(), master)
	if err != nil {
		t.Fatal(err)
	}
	var keys []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := encA.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := encA.LoadRing(keys); err != nil {
		t.Fatal(err)
	}
	token := agentToken("c3")
	seedAgentEnv(t, database, encA, "env1", "agent", token, encA.StableHash(token))

	encB, err := encryption.New(t.TempDir(), master)
	if err != nil {
		t.Fatal(err)
	}
	reloads := 0
	encB.SetReloader(func(context.Context) error {
		reloads++
		return encB.LoadRing(keys)
	})
	envID, err := NewService(database, encB, nil, t.TempDir()).ValidateAgentToken(t.Context(), token)
	if err != nil || envID != "env1" {
		t.Fatalf("pending node = %q, %v; want env1", envID, err)
	}
	if reloads != 1 {
		t.Fatalf("ring reads %d, want 1", reloads)
	}
}
