// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// hostEncryption adapts the host's encryption service to the handle plugins receive, as the
// plugin runtime does (core/pluginruntime/loader.go encryptionAdapter).
type hostEncryption struct{ svc *encryption.Service }

func (h hostEncryption) EncryptString(plain string) (string, error) { return h.svc.Encrypt(plain) }
func (h hostEncryption) DecryptString(c string) (string, error)     { return h.svc.Decrypt(c) }

func newTestEncryption(t *testing.T) hostEncryption {
	t.Helper()
	svc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	return hostEncryption{svc}
}

func sealRoute(id, host, token string) Route {
	return Route{ID: id, EnvironmentID: "env1", Host: host, Target: "web", Port: 80, AllowIPs: []string{},
		CreatedAt: "2026-01-01", UpdatedAt: "2026-01-01", SleepProject: "shop",
		WakeURL: "http://mcharbor:8705/api/stack-wake", WakeToken: token}
}

func rawWakeToken(t *testing.T, st *store, id string) string {
	t.Helper()
	rows, err := st.db.Query(context.Background(), `SELECT wake_token FROM plugin_addon_ingress_routes WHERE id = ?`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer closeQuietly(rows)
	if !rows.Next() {
		t.Fatalf("route %s not found", id)
	}
	var v string
	if err := rows.Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestWakeTokenIsNotPlaintextInTheDatabase(t *testing.T) {
	st := &store{db: sqlDB{openTestDB(t)}, enc: newTestEncryption(t)}
	ctx := context.Background()
	if err := st.insertRoute(ctx, sealRoute("r1", "a.example.com", testWakeToken)); err != nil {
		t.Fatal(err)
	}
	if raw := rawWakeToken(t, st, "r1"); raw == testWakeToken || strings.Contains(raw, testWakeToken) || !strings.HasPrefix(raw, "enc:") {
		t.Fatalf("stored wake_token after insert = %q, want sealed", raw)
	}
	r := sealRoute("r1", "a.example.com", testWakeToken+"X")
	if err := st.updateRoute(ctx, r); err != nil {
		t.Fatal(err)
	}
	if raw := rawWakeToken(t, st, "r1"); strings.Contains(raw, testWakeToken) || !strings.HasPrefix(raw, "enc:") {
		t.Fatalf("stored wake_token after update = %q, want sealed", raw)
	}
}

func TestWakeTokenRoundTripsAsPlaintextInMemory(t *testing.T) {
	st := &store{db: sqlDB{openTestDB(t)}, enc: newTestEncryption(t)}
	ctx := context.Background()
	if err := st.insertRoute(ctx, sealRoute("r1", "a.example.com", testWakeToken)); err != nil {
		t.Fatal(err)
	}
	got, err := st.route(ctx, "env1", "r1")
	if err != nil || got.WakeToken != testWakeToken {
		t.Fatalf("route() = (%q, %v), want the plaintext token", got.WakeToken, err)
	}
	all, err := st.routes(ctx, "env1")
	if err != nil || len(all) != 1 || all[0].WakeToken != testWakeToken {
		t.Fatalf("routes() = (%v, %v), want the plaintext token", all, err)
	}
}

func TestEmptyWakeTokenStaysEmpty(t *testing.T) {
	st := &store{db: sqlDB{openTestDB(t)}, enc: newTestEncryption(t)}
	if err := st.insertRoute(context.Background(), sealRoute("r1", "a.example.com", "")); err != nil {
		t.Fatal(err)
	}
	if raw := rawWakeToken(t, st, "r1"); raw != "" {
		t.Fatalf("stored empty token = %q, want empty", raw)
	}
}

func TestPlaintextWakeTokenFromBeforeUpgradeStillWorksAndGetsSealed(t *testing.T) {
	db := openTestDB(t)
	st := &store{db: sqlDB{db}, enc: newTestEncryption(t)}
	ctx := context.Background()
	// A row written by the previous version: the token is stored as is.
	if _, err := db.Exec(`INSERT INTO plugin_addon_ingress_routes
(id, environment_id, host, target, port, created_at, updated_at, sleep_project, wake_url, wake_token)
VALUES ('old', 'env1', 'old.example.com', 'web', 80, '2026-01-01', '2026-01-01', 'shop', 'http://mcharbor:8705/api/stack-wake', ?)`, testWakeToken); err != nil {
		t.Fatal(err)
	}
	// Tolerant read: works before the backfill has run.
	got, err := st.route(ctx, "env1", "old")
	if err != nil || got.WakeToken != testWakeToken {
		t.Fatalf("legacy plaintext route() = (%q, %v)", got.WakeToken, err)
	}
	n, err := st.sealExistingWakeTokens(ctx)
	if err != nil || n != 1 {
		t.Fatalf("sealExistingWakeTokens() = (%d, %v), want (1, nil)", n, err)
	}
	if raw := rawWakeToken(t, st, "old"); strings.Contains(raw, testWakeToken) || !strings.HasPrefix(raw, "enc:") {
		t.Fatalf("stored wake_token after backfill = %q, want sealed", raw)
	}
	if got, err = st.route(ctx, "env1", "old"); err != nil || got.WakeToken != testWakeToken {
		t.Fatalf("route() after backfill = (%q, %v)", got.WakeToken, err)
	}
	if n, err = st.sealExistingWakeTokens(ctx); err != nil || n != 0 {
		t.Fatalf("second backfill = (%d, %v), want (0, nil)", n, err)
	}
}

func TestWakeTokenFailsSafelyOnWrongKeyOrCorruptValue(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	writer := &store{db: sqlDB{db}, enc: newTestEncryption(t)}
	if err := writer.insertRoute(ctx, sealRoute("r1", "a.example.com", testWakeToken)); err != nil {
		t.Fatal(err)
	}

	// A different master key cannot open the value: the route comes back, the token does not.
	other := &store{db: sqlDB{db}, enc: newTestEncryption(t)}
	got, err := other.route(ctx, "env1", "r1")
	if err != nil || got.WakeToken != "" || got.LastError == "" || strings.Contains(got.LastError, testWakeToken) {
		t.Fatalf("wrong key route() = (%q, %q, %v), want the route with a blank token and last_error set", got.WakeToken, got.LastError, err)
	}

	// A truncated ciphertext is never passed through as the token.
	raw := rawWakeToken(t, writer, "r1")
	if _, err := db.Exec(`UPDATE plugin_addon_ingress_routes SET wake_token = ? WHERE id = 'r1'`, raw[:len(raw)-6]); err != nil {
		t.Fatal(err)
	}
	got, err = writer.route(ctx, "env1", "r1")
	if err != nil || got.WakeToken != "" || got.LastError == "" {
		t.Fatalf("corrupt route() = (%q, %q, %v), want a blank token and last_error set", got.WakeToken, got.LastError, err)
	}

	// The backfill leaves an unreadable sealed value alone rather than sealing it twice.
	if n, err := writer.sealExistingWakeTokens(ctx); err != nil || n != 0 {
		t.Fatalf("backfill over a sealed value = (%d, %v), want (0, nil)", n, err)
	}
}

func TestWakeTokenIsRefusedWithoutEncryption(t *testing.T) {
	st := &store{db: sqlDB{openTestDB(t)}}
	ctx := context.Background()
	if err := st.insertRoute(ctx, sealRoute("r1", "a.example.com", testWakeToken)); !errors.Is(err, errWakeTokenSealUnavailable) {
		t.Fatalf("insert without encryption = %v, want errWakeTokenSealUnavailable", err)
	}
	if _, err := st.sealExistingWakeTokens(ctx); !errors.Is(err, errWakeTokenSealUnavailable) {
		t.Fatalf("backfill without encryption = %v, want errWakeTokenSealUnavailable", err)
	}
	if err := st.insertRoute(ctx, sealRoute("r2", "b.example.com", "")); err != nil {
		t.Fatalf("a route without a token needs no encryption: %v", err)
	}
}
