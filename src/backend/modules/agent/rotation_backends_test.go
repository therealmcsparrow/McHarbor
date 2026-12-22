// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/rs/xid"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/internal/backendtest"
)

func freshAgentToken(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return "agt_" + hex.EncodeToString(raw)
}

// TestRotationOnEveryBackend guards the timestamp comparisons a rotation relies on: a server that rounds
// or reformats them could drop the token an agent has just stored, or keep one it never did.
func TestRotationOnEveryBackend(t *testing.T) {
	backendtest.Each(t, func(t *testing.T, database *sql.DB) {
		enc := ringedEncryption(t, true)
		svc, env, old := NewService(database, enc, nil, t.TempDir()), "env-"+xid.New().String(), freshAgentToken(t)
		seedAgentEnv(t, database, enc, env, "agent", old, enc.StableHash(old))
		works := func(name, token string, want bool) {
			t.Helper()
			id, err := svc.ValidateAgentToken(t.Context(), token)
			if got := err == nil && id == env; got != want {
				t.Fatalf("the %s token signs in = %v (%v), want %v", name, got, err, want)
			}
		}
		confirmed := &fakeRotator{reply: &coreagent.TokenRotatePayload{Success: true}}
		if err := svc.rotateToken(t.Context(), env, confirmed); err != nil {
			t.Fatal(err)
		}
		works("rotated", confirmed.token, true)
		works("old", old, false)

		lost := &fakeRotator{err: errors.New("lost")}
		if err := svc.rotateToken(t.Context(), env, lost); !errors.Is(err, errRotateUnconfirmed) {
			t.Fatal(err)
		}
		works("current, just after a lost answer", confirmed.token, true)
		time.Sleep(2 * time.Millisecond)
		newer := &fakeRotator{err: errors.New("lost")}
		if err := svc.rotateToken(t.Context(), env, newer); !errors.Is(err, errRotateUnconfirmed) {
			t.Fatal(err)
		}
		works("first pending", lost.token, true)
		works("second pending, after the first was used", newer.token, true)
		works("first pending, once passed", lost.token, false)

		abandoned := &fakeRotator{err: errors.New("lost")}
		if err := svc.rotateToken(t.Context(), env, abandoned); !errors.Is(err, errRotateUnconfirmed) {
			t.Fatal(err)
		}
		if _, err := database.Exec(`UPDATE agent_token_rotations SET created_at = ? WHERE environment_id = ?`, rotationStamp(time.Now().Add(-time.Hour)), env); err != nil {
			t.Fatal(err)
		}
		works("current", newer.token, true)
		works("abandoned", abandoned.token, false)
	})
}
