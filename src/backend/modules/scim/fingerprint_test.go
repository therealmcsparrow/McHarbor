// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scim

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"errors"
	"path/filepath"
	"testing"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

const legacyFingerprintColumn = "scim_endpoints.token_hash"

// newRingedSCIM returns a migrated database and a service whose encryption has a loaded ring, so
// StableHash and LegacyStableHash differ the way they do after the upgrade.
func newRingedSCIM(t *testing.T, withRing bool) (*Service, *sql.DB, *encryption.Service) {
	t.Helper()
	dir := t.TempDir()
	database, err := coredb.OpenSQLite(filepath.Join(dir, "scim_fp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(dir, base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{5}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	if withRing {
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
	}
	seedUser(t, database, "u-admin", "root", "")
	return NewService(database, enc), database, enc
}

// legacyEndpoint creates a bearer endpoint, then rewrites its fingerprint to the pre-ring digest of
// fingerprintOf, the shape every endpoint made before this release has.
func legacyEndpoint(t *testing.T, svc *Service, database *sql.DB, enc *encryption.Service, name, token, fingerprintOf string, enabled bool) string {
	t.Helper()
	ep, _, err := svc.CreateEndpoint(t.Context(), EndpointInput{Name: name, BaseURL: "http://127.0.0.1:1", AuthType: "bearer", BearerToken: token, Enabled: enabled}, "u-admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE scim_endpoints SET token_hash = ? WHERE id = ?`, enc.LegacyStableHash(fingerprintOf), ep.ID); err != nil {
		t.Fatal(err)
	}
	return ep.ID
}

func storedSCIMFingerprint(t *testing.T, database *sql.DB, id string) string {
	t.Helper()
	var got string
	if err := database.QueryRow(`SELECT token_hash FROM scim_endpoints WHERE id = ?`, id).Scan(&got); err != nil {
		t.Fatal(err)
	}
	return got
}

// TestLegacyFingerprintUnderPreviousMasterRehashed guards a master change through
// ENCRYPTION_KEY_PREVIOUS: a bearer sealed and fingerprinted under the old raw master authenticates on
// the new master, is re-fingerprinted on that request, and the sweep moves an idle one.
func TestLegacyFingerprintUnderPreviousMasterRehashed(t *testing.T) {
	svc, database, enc := newRingedSCIM(t, true)
	old, err := encryption.New(t.TempDir(), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	asOld := func(name, token string) string {
		ep, _, err := svc.CreateEndpoint(t.Context(), EndpointInput{Name: name, BaseURL: "http://127.0.0.1:1", AuthType: "bearer", BearerToken: token, Enabled: true}, "u-admin")
		if err != nil {
			t.Fatal(err)
		}
		sealed, err := old.EncryptMaster(token)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := database.Exec(`UPDATE scim_endpoints SET encrypted_token = ?, token_hash = ? WHERE id = ?`, sealed, old.LegacyStableHash(token), ep.ID); err != nil {
			t.Fatal(err)
		}
		return ep.ID
	}
	live, idle := asOld("live", "scim_prev_live"), asOld("idle", "scim_prev_idle")
	if err := enc.SetPreviousMaster(bytes.Repeat([]byte{3}, 32)); err != nil {
		t.Fatal(err)
	}
	ep, err := svc.LookupByBearerToken(t.Context(), "scim_prev_live")
	if err != nil || ep.ID != live {
		t.Fatalf("an old-master bearer must authenticate with the previous master set: %v", err)
	}
	if got := storedSCIMFingerprint(t, database, live); got != enc.StableHash("scim_prev_live") {
		t.Fatal("the previous-master fingerprint was not rewritten on use")
	}
	if moved, err := svc.RefingerprintLegacy(t.Context()); err != nil || moved != 1 {
		t.Fatalf("RefingerprintLegacy = %d, %v; want the idle endpoint moved", moved, err)
	}
	if got := storedSCIMFingerprint(t, database, idle); got != enc.StableHash("scim_prev_idle") {
		t.Fatal("the sweep did not move the idle previous-master fingerprint")
	}
}

// TestLegacySCIMBearerAuthenticatesAndIsRehashed guards the upgrade: an IdP holding a bearer issued
// before the ring still authenticates, the fingerprint moves to the ring key, and the count drops.
func TestLegacySCIMBearerAuthenticatesAndIsRehashed(t *testing.T) {
	svc, database, enc := newRingedSCIM(t, true)
	ctx := t.Context()
	id := legacyEndpoint(t, svc, database, enc, "idp", "scim_legacy", "scim_legacy", true)

	counts, err := svc.CountLegacyFingerprints(ctx)
	if err != nil || counts[legacyFingerprintColumn] != 1 {
		t.Fatalf("before use: counts %v, %v; want 1", counts, err)
	}
	if ep, err := svc.LookupByBearerToken(ctx, "scim_legacy"); err != nil || ep.ID != id {
		t.Fatalf("legacy bearer must authenticate, got %v %v", ep, err)
	}
	if got := storedSCIMFingerprint(t, database, id); got != enc.StableHash("scim_legacy") {
		t.Fatal("the legacy fingerprint was not rewritten to the ring fingerprint")
	}
	counts, err = svc.CountLegacyFingerprints(ctx)
	if err != nil || counts[legacyFingerprintColumn] != 0 {
		t.Fatalf("after use: counts %v, %v; want 0", counts, err)
	}
	if ep, err := svc.LookupByBearerToken(ctx, "scim_legacy"); err != nil || ep.ID != id {
		t.Fatalf("the rehashed bearer must keep authenticating, got %v %v", ep, err)
	}
}

// TestLegacyHitStillChecksRevocationAndExpiry guards that a disabled endpoint, or a legacy
// fingerprint whose stored token is another, is still refused and left untouched.
func TestLegacyHitStillChecksRevocationAndExpiry(t *testing.T) {
	svc, database, enc := newRingedSCIM(t, true)
	ctx := t.Context()
	disabled := legacyEndpoint(t, svc, database, enc, "off", "scim_off", "scim_off", false)
	if _, err := svc.LookupByBearerToken(ctx, "scim_off"); !errors.Is(err, ErrEndpointNotFound) {
		t.Fatalf("a disabled endpoint must be refused, got %v", err)
	}
	if got := storedSCIMFingerprint(t, database, disabled); got != enc.LegacyStableHash("scim_off") {
		t.Fatal("a refused legacy hit must not be rehashed")
	}

	stale := legacyEndpoint(t, svc, database, enc, "stale", "scim_stored", "scim_presented", true)
	if _, err := svc.LookupByBearerToken(ctx, "scim_presented"); !errors.Is(err, ErrEndpointNotFound) {
		t.Fatalf("a legacy fingerprint whose stored token differs must be refused, got %v", err)
	}
	if got := storedSCIMFingerprint(t, database, stale); got != enc.LegacyStableHash("scim_presented") {
		t.Fatal("a failed comparison must not rehash")
	}
}

// TestWrongTokenStillRejected guards that an unknown bearer fails on both lookups and writes nothing.
func TestWrongTokenStillRejected(t *testing.T) {
	svc, database, enc := newRingedSCIM(t, true)
	id := legacyEndpoint(t, svc, database, enc, "idp", "scim_right", "scim_right", true)
	if _, err := svc.LookupByBearerToken(t.Context(), "scim_wrong"); !errors.Is(err, ErrEndpointNotFound) {
		t.Fatalf("a wrong bearer must be refused, got %v", err)
	}
	if got := storedSCIMFingerprint(t, database, id); got != enc.LegacyStableHash("scim_right") {
		t.Fatal("a wrong bearer must not touch any fingerprint")
	}
}

// TestRefingerprintLegacyCoversDisabledAndIdle guards that the start-up sweep moves fingerprints no
// request would reach: a disabled endpoint, an idle one, and a digest made under a previous master.
func TestRefingerprintLegacyCoversDisabledAndIdle(t *testing.T) {
	svc, database, enc := newRingedSCIM(t, true)
	ctx := t.Context()
	previousMaster, err := encryption.New(t.TempDir(), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	disabled := legacyEndpoint(t, svc, database, enc, "off", "scim_off", "scim_off", false)
	idle := legacyEndpoint(t, svc, database, enc, "idle", "scim_idle", "scim_idle", true)
	rotated := legacyEndpoint(t, svc, database, enc, "rotated", "scim_rotated", "scim_rotated", true)
	if _, err := database.Exec(`UPDATE scim_endpoints SET token_hash = ? WHERE id = ?`, previousMaster.LegacyStableHash("scim_rotated"), rotated); err != nil {
		t.Fatal(err)
	}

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
	if _, err := svc.LookupByBearerToken(ctx, "scim_off"); !errors.Is(err, ErrEndpointNotFound) {
		t.Fatalf("the sweep must not enable a disabled endpoint, got %v", err)
	}
	if _, err := database.Exec(`UPDATE scim_endpoints SET enabled = 1 WHERE id = ?`, disabled); err != nil {
		t.Fatal(err)
	}
	for id, bearer := range map[string]string{disabled: "scim_off", idle: "scim_idle", rotated: "scim_rotated"} {
		if got := storedSCIMFingerprint(t, database, id); got != enc.StableHash(bearer) {
			t.Fatalf("%s: fingerprint not on the ring key after the sweep", bearer)
		}
		if ep, err := svc.LookupByBearerToken(ctx, bearer); err != nil || ep.ID != id {
			t.Fatalf("%s must authenticate after the sweep, got %v %v", bearer, ep, err)
		}
	}
	if again, err := svc.RefingerprintLegacy(ctx); err != nil || again != 0 {
		t.Fatalf("a second sweep must find nothing, got %d %v", again, err)
	}
}

// TestRefingerprintSkipsUndecryptableRow guards that one unreadable token neither fails the sweep
// nor has its fingerprint rewritten, while the readable rows still move.
func TestRefingerprintSkipsUndecryptableRow(t *testing.T) {
	svc, database, enc := newRingedSCIM(t, true)
	ctx := t.Context()
	good := legacyEndpoint(t, svc, database, enc, "good", "scim_good", "scim_good", true)
	broken := legacyEndpoint(t, svc, database, enc, "broken", "scim_broken", "scim_broken", true)
	if _, err := database.Exec(`UPDATE scim_endpoints SET encrypted_token = 'enc:v1:AAAA', token_hash = 'stale-digest' WHERE id = ?`, broken); err != nil {
		t.Fatal(err)
	}
	updated, err := svc.RefingerprintLegacy(ctx)
	if err != nil || updated != 1 {
		t.Fatalf("RefingerprintLegacy = %d, %v; want 1", updated, err)
	}
	if got := storedSCIMFingerprint(t, database, broken); got != "stale-digest" {
		t.Fatal("an undecryptable row must be left as it is")
	}
	if got := storedSCIMFingerprint(t, database, good); got != enc.StableHash("scim_good") {
		t.Fatal("the readable row must still move")
	}
}

// TestNewFingerprintsUseRingKey guards that issued, supplied and rotated bearers are fingerprinted
// with the ring key, and that without a ring nothing counts as legacy.
func TestNewFingerprintsUseRingKey(t *testing.T) {
	svc, database, enc := newRingedSCIM(t, true)
	ctx := t.Context()
	ep, issued, err := svc.CreateEndpoint(ctx, EndpointInput{Name: "gen", BaseURL: "http://127.0.0.1:1", AuthType: "bearer", Enabled: true}, "u-admin")
	if err != nil {
		t.Fatal(err)
	}
	if got := storedSCIMFingerprint(t, database, ep.ID); got != enc.StableHash(issued) || got == enc.LegacyStableHash(issued) {
		t.Fatal("an issued bearer must be fingerprinted with the ring key")
	}
	rotated, _, err := svc.RotateToken(ctx, ep.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := storedSCIMFingerprint(t, database, ep.ID); got != enc.StableHash(rotated) {
		t.Fatal("a rotated bearer must be fingerprinted with the ring key")
	}
	if _, err := svc.UpdateEndpoint(ctx, ep.ID, EndpointInput{BaseURL: "http://127.0.0.1:1", AuthType: "bearer", BearerToken: "scim_supplied", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if got := storedSCIMFingerprint(t, database, ep.ID); got != enc.StableHash("scim_supplied") {
		t.Fatal("a supplied bearer must be fingerprinted with the ring key")
	}

	plainSvc, plainDB, plainEnc := newRingedSCIM(t, false)
	plainID := legacyEndpoint(t, plainSvc, plainDB, plainEnc, "idp", "scim_plain", "scim_plain", true)
	if counts, err := plainSvc.CountLegacyFingerprints(ctx); err != nil || counts[legacyFingerprintColumn] != 0 {
		t.Fatalf("without a ring nothing is legacy, got %v %v", counts, err)
	}
	if found, err := plainSvc.LookupByBearerToken(ctx, "scim_plain"); err != nil || found.ID != plainID {
		t.Fatalf("without a ring the bearer authenticates as before, got %v %v", found, err)
	}
}
