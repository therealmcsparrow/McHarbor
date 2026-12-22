// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestSealedNodeRecognisesKnownAgents guards the restart of a sealed install: agents it knew keep
// connecting, and a token that was replaced or cleared before the restart does not come back to life.
func TestSealedNodeRecognisesKnownAgents(t *testing.T) {
	database := openDB(t)
	enc := ringedEncryption(t, true)
	svc := NewService(database, enc, nil, t.TempDir())
	ctx := t.Context()
	seen, swept, rotated, cleared, fresh := agentToken("a1"), agentToken("b2"), agentToken("c3"), agentToken("d4"), agentToken("e5")
	for id, token := range map[string]string{"seen": seen, "swept": swept, "rotated": rotated, "cleared": cleared} {
		seedAgentEnv(t, database, enc, id, "agent", token, enc.StableHash(token))
	}
	if _, err := svc.ValidateAgentToken(ctx, seen); err != nil {
		t.Fatal(err)
	}
	if err := svc.FillVerifiers(ctx); err != nil {
		t.Fatal(err)
	}
	seedAgentEnv(t, database, enc, "fresh", "agent", fresh, enc.StableHash(fresh))
	if _, err := svc.RegenerateToken(ctx, "rotated"); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE environments SET agent_token = NULL, agent_token_hash = NULL WHERE id = 'cleared'`); err != nil {
		t.Fatal(err)
	}

	enc.Seal()
	for id, token := range map[string]string{"seen": seen, "swept": swept} {
		if got, err := svc.ValidateAgentToken(ctx, token); err != nil || got != id {
			t.Fatalf("sealed node, known agent %s: got %q, %v", id, got, err)
		}
	}
	for name, token := range map[string]string{"rotated": rotated, "cleared": cleared, "never verified": fresh, "unknown": agentToken("f6"), "typed by hand": "hunter2"} {
		if got, err := svc.ValidateAgentToken(ctx, token); !errors.Is(err, encryption.ErrVaultSealed) || got != "" {
			t.Fatalf("sealed node, %s token: got %q, %v; want the sealed refusal", name, got, err)
		}
	}
}

// TestNoVerifierForATypedToken guards a database copy: only 256-bit generated tokens get a plain digest.
func TestNoVerifierForATypedToken(t *testing.T) {
	database := openDB(t)
	enc := ringedEncryption(t, true)
	svc := NewService(database, enc, nil, t.TempDir())
	seedAgentEnv(t, database, enc, "typed", "agent", "my-own-token", enc.StableHash("my-own-token"))
	if _, err := svc.ValidateAgentToken(t.Context(), "my-own-token"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM agent_token_verifiers`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("verifiers stored for a typed token = %d, %v; want none", n, err)
	}
}
