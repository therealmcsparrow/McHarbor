// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// StepUpProofPrefix marks a one-time proof of a passkey check, sent where a step-up takes a code. No TOTP or
// recovery code starts with it.
const StepUpProofPrefix = "pk_"

// stepUpProofTTL is how long a passkey check may wait for the action it was made for.
const stepUpProofTTL = 2 * time.Minute

// ErrNoSession means the session named does not belong to the user, was revoked, or is gone.
var ErrNoSession = errors.New("auth: no such session")

type sessionIDKey struct{}

// SessionIDFromContext returns the cookie value of the session that authenticated the request; empty for
// an API key or a signed-out request.
func SessionIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(sessionIDKey{}).(string)
	return id
}

// WithSessionID records the session that authenticated the request.
func WithSessionID(ctx context.Context, sessionID string) context.Context {
	return context.WithValue(ctx, sessionIDKey{}, sessionID)
}

// MarkStrongSession records that sessionID began with a check of possession and user verification in one,
// so a policy that requires a second factor is met for this session only, never for the account.
func (s *Service) MarkStrongSession(ctx context.Context, sessionID, method string) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO session_strong_auth (id, method, created_at) VALUES (?, ?, ?)`,
		SessionKey(sessionID), method, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("recording how the session signed in: %w", err)
	}
	return nil
}

// StrongSession reports whether MarkStrongSession was called for sessionID.
func (s *Service) StrongSession(ctx context.Context, sessionID string) (bool, error) {
	if sessionID == "" {
		return false, nil
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM session_strong_auth WHERE id = ?`, SessionKey(sessionID)).Scan(&n); err != nil {
		return false, fmt.Errorf("reading how the session signed in: %w", err)
	}
	return n > 0, nil
}

// MintStepUpProof returns a proof that userID passed a passkey check on sessionID. MintSudoWindow takes it
// once, within two minutes, from the same session; only its digest is stored.
func (s *Service) MintStepUpProof(ctx context.Context, userID, sessionID string) (string, error) {
	if ok, err := s.sessionBelongsTo(ctx, userID, sessionID); err != nil {
		return "", err
	} else if !ok {
		return "", ErrNoSession
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generating a step-up proof: %w", err)
	}
	proof, now := StepUpProofPrefix+base64.RawURLEncoding.EncodeToString(raw), time.Now().UTC()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM step_up_proofs WHERE expires_at < ?`, now.Format(time.RFC3339)); err != nil {
		return "", fmt.Errorf("pruning step-up proofs: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO step_up_proofs (id, session_id, user_id, expires_at, created_at) VALUES (?, ?, ?, ?, ?)`,
		SessionKey(proof), SessionKey(sessionID), userID, now.Add(stepUpProofTTL).Format(time.RFC3339), now.Format(time.RFC3339)); err != nil {
		return "", fmt.Errorf("storing a step-up proof: %w", err)
	}
	return proof, nil
}

// takeStepUpProof consumes proof. The delete is the check, so two requests cannot both spend it.
func (s *Service) takeStepUpProof(ctx context.Context, userID, sessionID, proof string) (bool, error) {
	if !strings.HasPrefix(proof, StepUpProofPrefix) {
		return false, nil
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM step_up_proofs WHERE id = ? AND session_id = ? AND user_id = ? AND expires_at > ?`,
		SessionKey(proof), SessionKey(sessionID), userID, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		return false, fmt.Errorf("taking a step-up proof: %w", err)
	}
	return coredb.RowsAffected(res) == 1, nil
}

func (s *Service) sessionBelongsTo(ctx context.Context, userID, sessionID string) (bool, error) {
	var owner string
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM sessions WHERE id = ? AND revoked_at IS NULL`, SessionKey(sessionID)).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the session: %w", err)
	}
	return userID != "" && owner == userID, nil
}
