// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// LegacyFingerprintColumn names the fingerprint this module owns in CountLegacyFingerprints' result.
const LegacyFingerprintColumn = "environments.agent_token_hash"

// errFingerprintNotFound means no candidate row carries the fingerprint, as opposed to a row that
// carries it but holds another token, which is a refusal and never falls through.
var errFingerprintNotFound = errors.New("agent token fingerprint not found")

// ringLoaded reports whether StableHash has moved off the raw master key; before the ring loads the
// two digests are equal, so a legacy lookup would only repeat the first one.
func (s *Service) ringLoaded() bool {
	return s.enc.StableHash("") != s.enc.LegacyStableHash("")
}

// agentByFingerprint verifies token against the environment whose fingerprint is fingerprint, with
// the same connection-type condition and constant-time comparison for a ring and a legacy digest.
func (s *Service) agentByFingerprint(ctx context.Context, token, fingerprint string) (string, error) {
	var envID, encToken string
	var tokenSecretID sql.NullString
	err := s.db.QueryRowContext(ctx,
		// A socket environment mid-migration is matched too. Its row still
		// reads as `socket` on purpose — it keeps working until the agent
		// arrives — so gating on connection_type alone would refuse the very
		// handshake the migration is waiting for.
		`SELECT id, agent_token, agent_token_secret_id
		 FROM environments
		 WHERE (connection_type = 'agent' OR pending_connection_type = 'agent')
		   AND agent_token_hash = ?
		 LIMIT 1`,
		fingerprint,
	).Scan(&envID, &encToken, &tokenSecretID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errFingerprintNotFound
	}
	if err != nil {
		return "", fmt.Errorf("querying agent token: %w", err)
	}
	decrypted, err := s.readAgentToken(ctx, tokenSecretID, encToken)
	if err != nil {
		return "", fmt.Errorf("decrypting agent token: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(decrypted), []byte(token)) != 1 {
		return "", fmt.Errorf("invalid agent token")
	}
	return envID, nil
}

// refingerprintAgent moves a verified legacy fingerprint to the ring key. The compare-and-swap on
// the old digest makes a concurrent rehash or token regeneration win; a failure only delays the move.
func (s *Service) refingerprintAgent(ctx context.Context, envID, legacy, current string) {
	moved, err := s.swapAgentFingerprint(ctx, envID, legacy, current)
	if err != nil {
		slog.Warn("re-fingerprinting agent token failed", "env_id", envID, "error", err)
		return
	}
	if moved {
		slog.Info("agent token re-fingerprinted with the key ring", "env_id", envID)
	}
}

// swapAgentFingerprint replaces old with current only while the row still holds old.
func (s *Service) swapAgentFingerprint(ctx context.Context, envID, old, current string) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE environments SET agent_token_hash = ? WHERE id = ? AND agent_token_hash = ?`,
		current, envID, old)
	if err != nil {
		return false, fmt.Errorf("updating agent token fingerprint: %w", err)
	}
	return db.RowsAffected(res) > 0, nil
}

// agentFingerprint is one stored token and its fingerprint, read before any decryption so no
// result set is held open while the vault or an update needs the connection.
type agentFingerprint struct {
	envID, encToken, fingerprint string
	secretID                     sql.NullString
}

func (s *Service) agentFingerprints(ctx context.Context) ([]agentFingerprint, error) {
	rows, err := s.db.QueryContext(ctx,
		// No LIMIT: the sweep and the status count must see every token, or an upgrade reads finished early.
		`SELECT id, agent_token, agent_token_secret_id, agent_token_hash
		 FROM environments
		 WHERE agent_token IS NOT NULL AND agent_token != '' AND agent_token_hash IS NOT NULL AND agent_token_hash != ''`)
	if err != nil {
		return nil, fmt.Errorf("listing agent token fingerprints: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []agentFingerprint
	for rows.Next() {
		var f agentFingerprint
		if err := rows.Scan(&f.envID, &f.encToken, &f.secretID, &f.fingerprint); err != nil {
			return nil, fmt.Errorf("scanning agent token fingerprint: %w", err)
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating agent token fingerprints: %w", err)
	}
	return out, nil
}

// staleAgentFingerprints returns the rows whose fingerprint is not the ring digest of their own
// token, with that digest; a digest under the current or a previous master both qualify.
func (s *Service) staleAgentFingerprints(ctx context.Context) ([]agentFingerprint, []string, error) {
	if !s.ringLoaded() {
		return nil, nil, nil
	}
	all, err := s.agentFingerprints(ctx)
	if err != nil {
		return nil, nil, err
	}
	var stale []agentFingerprint
	var digests []string
	for _, f := range all {
		token, err := s.readAgentToken(ctx, f.secretID, f.encToken)
		if err != nil {
			slog.Warn("agent token unreadable, fingerprint left as it is", "env_id", f.envID, "error", err)
			continue
		}
		if digest := s.enc.StableHash(token); f.fingerprint != digest {
			stale = append(stale, f)
			digests = append(digests, digest)
		}
	}
	return stale, digests, nil
}

// CountLegacyFingerprints counts agent tokens not yet fingerprinted with the ring key, keyed by
// LegacyFingerprintColumn; unreadable tokens are logged and not counted, since nothing can move them.
func (s *Service) CountLegacyFingerprints(ctx context.Context) (map[string]int, error) {
	stale, _, err := s.staleAgentFingerprints(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]int{LegacyFingerprintColumn: len(stale)}, nil
}

// RefingerprintLegacy moves every stale agent-token fingerprint to the ring key, including agents
// that never reconnect, and returns how many rows it changed; each update is a compare-and-swap.
func (s *Service) RefingerprintLegacy(ctx context.Context) (int, error) {
	stale, digests, err := s.staleAgentFingerprints(ctx)
	if err != nil {
		return 0, err
	}
	moved := 0
	// bounded by the environments table, read in full above.
	for i, f := range stale {
		ok, err := s.swapAgentFingerprint(ctx, f.envID, f.fingerprint, digests[i])
		if err != nil {
			return moved, err
		}
		if ok {
			moved++
		}
	}
	return moved, nil
}
