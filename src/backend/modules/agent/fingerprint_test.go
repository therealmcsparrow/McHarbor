// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

const legacyFingerprintColumn = "environments.agent_token_hash"

// ringedEncryption returns a service with a loaded ring, so StableHash and LegacyStableHash differ
// the way they do on every node after the upgrade.
func ringedEncryption(t *testing.T, withRing bool) *encryption.Service {
	t.Helper()
	enc, err := encryption.New(t.TempDir(), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	if !withRing {
		return enc
	}
	var keys []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := enc.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := enc.LoadRing(keys); err != nil {
		t.Fatal(err)
	}
	return enc
}

// seedAgentEnv writes an agent environment whose fingerprint was made with fingerprint(token),
// storing sealedFor's ciphertext so a stale fingerprint can be paired with another token.
func seedAgentEnv(t *testing.T, database *sql.DB, enc *encryption.Service, id, connType, sealedFor, fingerprint string) {
	t.Helper()
	encrypted, err := enc.Encrypt(sealedFor)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := database.Exec(`INSERT INTO environments (id, name, connection_type, agent_token, agent_token_hash, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, id, connType, encrypted, fingerprint, now, now); err != nil {
		t.Fatal(err)
	}
}

func storedAgentFingerprint(t *testing.T, database *sql.DB, id string) string {
	t.Helper()
	var got string
	if err := database.QueryRow(`SELECT agent_token_hash FROM environments WHERE id = ?`, id).Scan(&got); err != nil {
		t.Fatal(err)
	}
	return got
}

func agentToken(b string) string { return "agt_" + strings.Repeat(b, 32) }

// TestLegacyAgentTokenAuthenticatesAndIsRehashed guards the upgrade: an agent enrolled before the
// ring still connects, its fingerprint moves to the ring key on that handshake, and the count drops.
func TestLegacyAgentTokenAuthenticatesAndIsRehashed(t *testing.T) {
	database := openDB(t)
	enc := ringedEncryption(t, true)
	svc := NewService(database, enc, nil, t.TempDir())
	ctx := t.Context()
	token := agentToken("a1")
	seedAgentEnv(t, database, enc, "env1", "agent", token, enc.LegacyStableHash(token))

	counts, err := svc.CountLegacyFingerprints(ctx)
	if err != nil || counts[legacyFingerprintColumn] != 1 {
		t.Fatalf("before use: counts %v, %v; want 1 legacy fingerprint", counts, err)
	}
	if envID, err := svc.ValidateAgentToken(ctx, token); err != nil || envID != "env1" {
		t.Fatalf("legacy token must authenticate, got %q %v", envID, err)
	}
	if got := storedAgentFingerprint(t, database, "env1"); got != enc.StableHash(token) {
		t.Fatal("the legacy fingerprint was not rewritten to the ring fingerprint")
	}
	counts, err = svc.CountLegacyFingerprints(ctx)
	if err != nil || counts[legacyFingerprintColumn] != 0 {
		t.Fatalf("after use: counts %v, %v; want 0", counts, err)
	}
	if envID, err := svc.ValidateAgentToken(ctx, token); err != nil || envID != "env1" {
		t.Fatalf("the rehashed token must keep authenticating, got %q %v", envID, err)
	}
}

// TestLegacyHitStillChecksRevocationAndExpiry guards that the fallback is not a side door: a legacy
// fingerprint on a non-agent environment, or one whose stored token is another, is still refused.
func TestLegacyHitStillChecksRevocationAndExpiry(t *testing.T) {
	database := openDB(t)
	enc := ringedEncryption(t, true)
	svc := NewService(database, enc, nil, t.TempDir())
	ctx := t.Context()

	revoked := agentToken("b2")
	seedAgentEnv(t, database, enc, "socket-env", "socket", revoked, enc.LegacyStableHash(revoked))
	if _, err := svc.ValidateAgentToken(ctx, revoked); err == nil {
		t.Fatal("a legacy token on a non-agent environment must be refused")
	}
	if got := storedAgentFingerprint(t, database, "socket-env"); got != enc.LegacyStableHash(revoked) {
		t.Fatal("a refused legacy hit must not be rehashed")
	}

	presented, stored := agentToken("c3"), agentToken("d4")
	seedAgentEnv(t, database, enc, "stale-env", "agent", stored, enc.LegacyStableHash(presented))
	if _, err := svc.ValidateAgentToken(ctx, presented); err == nil {
		t.Fatal("a legacy fingerprint whose stored token differs must be refused")
	}
	if got := storedAgentFingerprint(t, database, "stale-env"); got != enc.LegacyStableHash(presented) {
		t.Fatal("a failed comparison must not rehash")
	}
}

// TestWrongTokenStillRejected guards that an unknown token fails on both lookups and writes nothing.
func TestWrongTokenStillRejected(t *testing.T) {
	database := openDB(t)
	enc := ringedEncryption(t, true)
	svc := NewService(database, enc, nil, t.TempDir())
	token := agentToken("e5")
	seedAgentEnv(t, database, enc, "env1", "agent", token, enc.LegacyStableHash(token))
	if _, err := svc.ValidateAgentToken(t.Context(), agentToken("f6")); err == nil {
		t.Fatal("a wrong token must be refused")
	}
	if got := storedAgentFingerprint(t, database, "env1"); got != enc.LegacyStableHash(token) {
		t.Fatal("a wrong token must not touch any fingerprint")
	}
}

// TestRefingerprintLegacyCoversDisabledAndIdle guards that the start-up sweep moves fingerprints
// no handshake would reach: an agent that never reconnects, a non-agent environment, and a digest
// made under a previous master key, so the status count can reach zero.
func TestRefingerprintLegacyCoversDisabledAndIdle(t *testing.T) {
	database := openDB(t)
	enc := ringedEncryption(t, true)
	svc := NewService(database, enc, nil, t.TempDir())
	ctx := t.Context()
	previousMaster, err := encryption.New(t.TempDir(), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	idle, revoked, rotated, fresh := agentToken("21"), agentToken("22"), agentToken("23"), agentToken("24")
	seedAgentEnv(t, database, enc, "idle", "agent", idle, enc.LegacyStableHash(idle))
	seedAgentEnv(t, database, enc, "socket", "socket", revoked, enc.LegacyStableHash(revoked))
	seedAgentEnv(t, database, enc, "rotated", "agent", rotated, previousMaster.LegacyStableHash(rotated))
	seedAgentEnv(t, database, enc, "fresh", "agent", fresh, enc.StableHash(fresh))

	if counts, err := svc.CountLegacyFingerprints(ctx); err != nil || counts[legacyFingerprintColumn] != 3 {
		t.Fatalf("before the sweep: counts %v, %v; want 3", counts, err)
	}
	updated, err := svc.RefingerprintLegacy(ctx)
	if err != nil || updated != 3 {
		t.Fatalf("RefingerprintLegacy = %d, %v; want 3", updated, err)
	}
	if counts, err := svc.CountLegacyFingerprints(ctx); err != nil || counts[legacyFingerprintColumn] != 0 {
		t.Fatalf("after the sweep: counts %v, %v; want 0", counts, err)
	}
	for id, token := range map[string]string{"idle": idle, "socket": revoked, "rotated": rotated, "fresh": fresh} {
		if got := storedAgentFingerprint(t, database, id); got != enc.StableHash(token) {
			t.Fatalf("%s: fingerprint not on the ring key after the sweep", id)
		}
	}
	for _, token := range []string{idle, rotated} {
		if _, err := svc.ValidateAgentToken(ctx, token); err != nil {
			t.Fatalf("a swept token must still authenticate: %v", err)
		}
	}
	if _, err := svc.ValidateAgentToken(ctx, revoked); err == nil {
		t.Fatal("the sweep must not make a non-agent environment's token authenticate")
	}
	if again, err := svc.RefingerprintLegacy(ctx); err != nil || again != 0 {
		t.Fatalf("a second sweep must find nothing, got %d %v", again, err)
	}
}

// TestLegacyFingerprintUnderPreviousMasterRehashed guards a master change through
// ENCRYPTION_KEY_PREVIOUS: an agent enrolled before the ring under the old master, its token still
// v1 under that master, authenticates on the new master and is re-fingerprinted on that handshake,
// and the start-up sweep moves one that never reconnects.
func TestLegacyFingerprintUnderPreviousMasterRehashed(t *testing.T) {
	database := openDB(t)
	old, err := encryption.New(t.TempDir(), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	enc := ringedEncryption(t, true)
	svc := NewService(database, enc, nil, t.TempDir())
	ctx := t.Context()
	seedOld := func(id, token string) {
		sealed, err := old.EncryptMaster(token)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC().Format(time.RFC3339)
		if _, err := database.Exec(`INSERT INTO environments (id, name, connection_type, agent_token, agent_token_hash, created_at, updated_at)
			VALUES (?, ?, 'agent', ?, ?, ?, ?)`, id, id, sealed, old.LegacyStableHash(token), now, now); err != nil {
			t.Fatal(err)
		}
	}
	live, idle := agentToken("41"), agentToken("42")
	seedOld("live", live)
	seedOld("idle", idle)

	if err := enc.SetPreviousMaster(bytes.Repeat([]byte{3}, 32)); err != nil {
		t.Fatal(err)
	}
	if envID, err := svc.ValidateAgentToken(ctx, live); err != nil || envID != "live" {
		t.Fatalf("an old-master token must authenticate with the previous master set, got %q %v", envID, err)
	}
	if got := storedAgentFingerprint(t, database, "live"); got != enc.StableHash(live) {
		t.Fatal("the previous-master fingerprint was not rewritten on the handshake")
	}
	if moved, err := svc.RefingerprintLegacy(ctx); err != nil || moved != 1 {
		t.Fatalf("RefingerprintLegacy = %d, %v; want the idle agent moved", moved, err)
	}
	if got := storedAgentFingerprint(t, database, "idle"); got != enc.StableHash(idle) {
		t.Fatal("the sweep did not move the idle previous-master fingerprint")
	}
}

// TestRefingerprintSkipsUndecryptableRow guards that one unreadable token neither fails the sweep
// nor has its fingerprint rewritten, while the readable rows still move.
func TestRefingerprintSkipsUndecryptableRow(t *testing.T) {
	database := openDB(t)
	enc := ringedEncryption(t, true)
	svc := NewService(database, enc, nil, t.TempDir())
	ctx := t.Context()
	good := agentToken("31")
	seedAgentEnv(t, database, enc, "good", "agent", good, enc.LegacyStableHash(good))
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := database.Exec(`INSERT INTO environments (id, name, connection_type, agent_token, agent_token_hash, created_at, updated_at)
		VALUES ('broken', 'broken', 'agent', 'enc:v1:AAAA', 'stale-digest', ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	updated, err := svc.RefingerprintLegacy(ctx)
	if err != nil || updated != 1 {
		t.Fatalf("RefingerprintLegacy = %d, %v; want 1", updated, err)
	}
	if got := storedAgentFingerprint(t, database, "broken"); got != "stale-digest" {
		t.Fatal("an undecryptable row must be left as it is")
	}
	if got := storedAgentFingerprint(t, database, "good"); got != enc.StableHash(good) {
		t.Fatal("the readable row must still move")
	}
}

// TestNewFingerprintsUseRingKey guards that a regenerated token is fingerprinted with the ring key,
// and that without a ring there is nothing legacy to count.
func TestNewFingerprintsUseRingKey(t *testing.T) {
	database := openDB(t)
	enc := ringedEncryption(t, true)
	svc := NewService(database, enc, nil, t.TempDir())
	ctx := t.Context()
	seedAgentEnv(t, database, enc, "env1", "agent", agentToken("00"), "placeholder")
	token, err := svc.RegenerateToken(ctx, "env1")
	if err != nil {
		t.Fatal(err)
	}
	got := storedAgentFingerprint(t, database, "env1")
	if got != enc.StableHash(token) || got == enc.LegacyStableHash(token) {
		t.Fatal("a new fingerprint must use the ring HMAC key")
	}

	plain := openDB(t)
	noRing := ringedEncryption(t, false)
	legacyToken := agentToken("11")
	seedAgentEnv(t, plain, noRing, "env1", "agent", legacyToken, noRing.LegacyStableHash(legacyToken))
	plainSvc := NewService(plain, noRing, nil, t.TempDir())
	if counts, err := plainSvc.CountLegacyFingerprints(ctx); err != nil || counts[legacyFingerprintColumn] != 0 {
		t.Fatalf("without a ring nothing is legacy, got %v %v", counts, err)
	}
	if envID, err := plainSvc.ValidateAgentToken(ctx, legacyToken); err != nil || envID != "env1" {
		t.Fatalf("without a ring the token authenticates as before, got %q %v", envID, err)
	}
}
