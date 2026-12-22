// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// generatedToken matches a token McHarbor made (256 random bits). Only those get a verifier: a plain
// hash of a token an operator typed could be guessed from a database copy.
var generatedToken = regexp.MustCompile(`^agt_[0-9a-f]{64}$`)

func tokenVerifier(token string) string {
	sum := sha256.Sum256([]byte("mcharbor/agent-verifier/v1|" + token))
	return hex.EncodeToString(sum[:])
}

// saveVerifier stores the keyless digest a sealed node recognises the agent by. It is tied to the
// fingerprint the environment holds now, so replacing or clearing the token voids it in every writer
// without that writer knowing about it.
func (s *Service) saveVerifier(ctx context.Context, envID, fingerprint, token string) error {
	if !generatedToken.MatchString(token) {
		return nil
	}
	verifier, now := tokenVerifier(token), time.Now().UTC().Format(time.RFC3339)
	var stored, storedFor string
	err := s.db.QueryRowContext(ctx,
		`SELECT verifier, token_fingerprint FROM agent_token_verifiers WHERE environment_id = ?`, envID).Scan(&stored, &storedFor)
	if err == nil && stored == verifier && storedFor == fingerprint {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("reading agent token verifier: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO agent_token_verifiers (id, environment_id, token_fingerprint, verifier, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(environment_id) DO UPDATE SET token_fingerprint = excluded.token_fingerprint,
			verifier = excluded.verifier, updated_at = excluded.updated_at`,
		xid.New().String(), envID, fingerprint, verifier, now, now); err != nil {
		return fmt.Errorf("saving agent token verifier: %w", err)
	}
	return nil
}

// validateSealed recognises an agent on a sealed node, where its stored token cannot be read. The
// verifier is a digest of 256 random bits, so the indexed match leaks nothing a guess could use. A
// token without a current verifier is refused as sealed, not as invalid: the agent retries.
func (s *Service) validateSealed(ctx context.Context, token string) (string, error) {
	if !generatedToken.MatchString(token) {
		return "", encryption.ErrVaultSealed
	}
	var envID string
	err := s.db.QueryRowContext(ctx, `
		SELECT e.id FROM agent_token_verifiers v
		JOIN environments e ON e.id = v.environment_id AND e.agent_token_hash = v.token_fingerprint
		WHERE v.verifier = ? AND (e.connection_type = 'agent' OR e.pending_connection_type = 'agent')
		LIMIT 1`, tokenVerifier(token)).Scan(&envID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", encryption.ErrVaultSealed
	}
	if err != nil {
		return "", fmt.Errorf("querying agent token verifier: %w", err)
	}
	return envID, nil
}

// FillVerifiers stores a verifier for every agent token this node can read, so agents that have not
// reconnected since the upgrade are recognised too once the node starts sealed.
func (s *Service) FillVerifiers(ctx context.Context) error {
	if s.enc.Sealed() {
		return nil
	}
	all, err := s.agentFingerprints(ctx)
	if err != nil {
		return err
	}
	for _, f := range all {
		token, err := s.readAgentToken(ctx, f.secretID, f.encToken)
		if err != nil {
			slog.Warn("agent token unreadable, no verifier stored", "env_id", f.envID, "error", err)
			continue
		}
		if err := s.saveVerifier(ctx, f.envID, f.fingerprint, token); err != nil {
			return err
		}
	}
	return nil
}
