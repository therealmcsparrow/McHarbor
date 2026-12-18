// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scim

import (
	"context"
	"crypto/subtle"
	"fmt"
	"log/slog"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// LegacyFingerprintColumn names the fingerprint this module owns in CountLegacyFingerprints' result.
const LegacyFingerprintColumn = "scim_endpoints.token_hash"

// ringLoaded reports whether StableHash has moved off the raw master key; before the ring loads the
// two digests are equal, so a legacy lookup would only repeat the first one.
func (s *Service) ringLoaded() bool {
	return s.enc.StableHash("") != s.enc.LegacyStableHash("")
}

// endpointByFingerprint returns the id of the enabled endpoint whose fingerprint is fingerprint and
// whose decrypted token equals bearer in constant time, or ErrEndpointNotFound.
func (s *Service) endpointByFingerprint(ctx context.Context, bearer, fingerprint string) (string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, encrypted_token FROM scim_endpoints
		 WHERE token_hash = ? AND enabled = 1`, fingerprint)
	if err != nil {
		return "", fmt.Errorf("looking up scim endpoint: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	for rows.Next() {
		var id, enc string
		if err := rows.Scan(&id, &enc); err != nil {
			return "", err
		}
		dec, err := s.enc.Decrypt(enc) //nolint:contextcheck // encryption.Service.Decrypt has no context parameter; this read was moved unchanged from LookupByBearerToken
		if err != nil {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(dec), []byte(bearer)) != 1 {
			continue
		}
		return id, nil
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	return "", ErrEndpointNotFound
}

// refingerprintEndpoint moves a verified legacy fingerprint to the ring key. The compare-and-swap
// on the old digest lets a concurrent rehash or rotation win; a failure only delays the move.
func (s *Service) refingerprintEndpoint(ctx context.Context, id, legacy, current string) {
	moved, err := s.swapEndpointFingerprint(ctx, id, legacy, current)
	if err != nil {
		slog.Warn("re-fingerprinting scim bearer failed", "endpoint", id, "error", err)
		return
	}
	if moved {
		slog.Info("scim bearer re-fingerprinted with the key ring", "endpoint", id)
	}
}

// swapEndpointFingerprint replaces old with current only while the row still holds old.
func (s *Service) swapEndpointFingerprint(ctx context.Context, id, old, current string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE scim_endpoints SET token_hash = ? WHERE id = ? AND token_hash = ?`,
		current, id, old)
	if err != nil {
		return false, fmt.Errorf("updating scim fingerprint: %w", err)
	}
	return db.RowsAffected(res) > 0, nil
}

// endpointFingerprint is one stored token and its fingerprint, read in full before any update so no
// result set is held open while the connection is written to.
type endpointFingerprint struct {
	id, encToken, fingerprint string
}

func (s *Service) endpointFingerprints(ctx context.Context) ([]endpointFingerprint, error) {
	rows, err := s.db.QueryContext(ctx,
		// No LIMIT: the sweep and the status count must see every endpoint, or an upgrade reads finished early.
		`SELECT id, encrypted_token, token_hash FROM scim_endpoints
		 WHERE token_hash != '' AND encrypted_token != ''`)
	if err != nil {
		return nil, fmt.Errorf("listing scim fingerprints: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []endpointFingerprint
	for rows.Next() {
		var f endpointFingerprint
		if err := rows.Scan(&f.id, &f.encToken, &f.fingerprint); err != nil {
			return nil, fmt.Errorf("scanning scim fingerprint: %w", err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating scim fingerprints: %w", err)
	}
	return out, nil
}

// staleEndpointFingerprints returns the endpoints, enabled or not, whose fingerprint is not the ring
// digest of their own token, with that digest; a current- or previous-master digest both qualify.
func (s *Service) staleEndpointFingerprints(ctx context.Context) ([]endpointFingerprint, []string, error) {
	if !s.ringLoaded() {
		return nil, nil, nil
	}
	all, err := s.endpointFingerprints(ctx)
	if err != nil {
		return nil, nil, err
	}
	var stale []endpointFingerprint
	var digests []string
	for _, f := range all {
		token, err := s.enc.Decrypt(f.encToken) //nolint:contextcheck // encryption.Service.Decrypt has no context parameter
		if err != nil {
			slog.Warn("scim bearer unreadable, fingerprint left as it is", "endpoint", f.id, "error", err)
			continue
		}
		if digest := s.enc.StableHash(token); f.fingerprint != digest {
			stale = append(stale, f)
			digests = append(digests, digest)
		}
	}
	return stale, digests, nil
}

// CountLegacyFingerprints counts SCIM bearers not yet fingerprinted with the ring key, keyed by
// LegacyFingerprintColumn; unreadable tokens are logged and not counted, since nothing can move them.
func (s *Service) CountLegacyFingerprints(ctx context.Context) (map[string]int, error) {
	stale, _, err := s.staleEndpointFingerprints(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]int{LegacyFingerprintColumn: len(stale)}, nil
}

// RefingerprintLegacy moves every stale SCIM fingerprint to the ring key, disabled endpoints
// included, and returns how many rows it changed; each update is a compare-and-swap.
func (s *Service) RefingerprintLegacy(ctx context.Context) (int, error) {
	stale, digests, err := s.staleEndpointFingerprints(ctx)
	if err != nil {
		return 0, err
	}
	moved := 0
	// bounded by the scim_endpoints table, read in full above.
	for i, f := range stale {
		ok, err := s.swapEndpointFingerprint(ctx, f.id, f.fingerprint, digests[i])
		if err != nil {
			return moved, err
		}
		if ok {
			moved++
		}
	}
	return moved, nil
}
