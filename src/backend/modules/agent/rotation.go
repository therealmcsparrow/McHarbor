// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/rs/xid"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/db"
)

const (
	// rotateAnswerTimeout is longer than the agent's own bound on storing a token.
	rotateAnswerTimeout = 40 * time.Second
	// rotateAbandonedAfter is how old a pending token must be before a sign-in with the current token
	// proves the agent never stored it; until then the two may cross.
	rotateAbandonedAfter = 2 * time.Minute
	// rotatePendingMax bounds unanswered rotations of one environment. None may be dropped to make room,
	// because the agent could hold any of them.
	rotatePendingMax = 5
)

// Refusals of a rotation. After errRotateUnconfirmed the agent may hold either token, and both work.
var (
	errRotateOffline       = errors.New("the agent is not connected")
	errRotateBusy          = errors.New("a rotation is already running or too many are unconfirmed")
	errRotateNotPersistent = errors.New("the agent has nowhere lasting to store a token")
	errRotateUnconfirmed   = errors.New("the agent did not confirm the new token")
)

// tokenRotator is the connected agent, narrowed to what a rotation needs.
type tokenRotator interface {
	RotateToken(ctx context.Context, token string) (*coreagent.TokenRotatePayload, error)
}

// RotateToken replaces the token of a connected agent without anyone handling it. The new token is stored
// as pending and accepted beside the current one before it is sent; the current one stops working only
// once the agent has confirmed, or has signed in with the new one.
func (s *Service) RotateToken(ctx context.Context, envID string) error {
	transport := s.agentPool.Transport(envID)
	if transport == nil {
		return errRotateOffline
	}
	return s.rotateToken(ctx, envID, transport)
}

func (s *Service) rotateToken(ctx context.Context, envID string, agent tokenRotator) error {
	if _, running := s.rotating.LoadOrStore(envID, true); running {
		return errRotateBusy
	}
	defer s.rotating.Delete(envID)
	token, err := s.GenerateAgentToken()
	if err != nil {
		return err
	}
	if err := s.addPendingToken(ctx, envID, token); err != nil {
		return err
	}
	// The browser going away must not leave a rotation half done.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rotateAnswerTimeout)
	defer cancel()
	reply, err := agent.RotateToken(ctx, token)
	switch {
	case errors.Is(err, coreagent.ErrTokenRotateUnsupported):
		return errors.Join(err, s.dropPendingToken(ctx, token))
	case err != nil:
		return fmt.Errorf("%w: %w", errRotateUnconfirmed, err)
	case reply.Success:
		_, _, err := s.promotePendingToken(ctx, token)
		return err
	case reply.ErrorCode == coreagent.TokenRotateErrNotPersistent:
		return errors.Join(errRotateNotPersistent, s.dropPendingToken(ctx, token))
	case reply.ErrorCode == coreagent.TokenRotateErrUnsupported:
		return errors.Join(coreagent.ErrTokenRotateUnsupported, s.dropPendingToken(ctx, token))
	}
	return fmt.Errorf("%w: %s", errRotateUnconfirmed, reply.Error)
}

func (s *Service) addPendingToken(ctx context.Context, envID, token string) error {
	encrypted, err := s.enc.Encrypt(token)
	if err != nil {
		return fmt.Errorf("encrypting the new agent token: %w", err)
	}
	fingerprint, err := s.enc.StableHashChecked(token)
	if err != nil {
		return fmt.Errorf("fingerprinting the new agent token: %w", err)
	}
	var pending int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_token_rotations WHERE environment_id = ?`, envID).Scan(&pending); err != nil {
		return fmt.Errorf("counting pending agent tokens: %w", err)
	}
	if pending >= rotatePendingMax {
		return errRotateBusy
	}
	now := rotationStamp(time.Now())
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO agent_token_rotations (id, environment_id, token_enc, token_fingerprint, verifier, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		xid.New().String(), envID, encrypted, fingerprint, tokenVerifier(token), now, now); err != nil {
		return fmt.Errorf("storing the pending agent token: %w", err)
	}
	return nil
}

// dropPendingToken forgets a token the agent has said it did not store.
func (s *Service) dropPendingToken(ctx context.Context, token string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM agent_token_rotations WHERE verifier = ?`, tokenVerifier(token)); err != nil {
		return fmt.Errorf("dropping the pending agent token: %w", err)
	}
	return nil
}

// promotePendingToken makes a pending token its environment's token and ends the older one; ok is false
// when token is not pending. Knowing the token is the proof that the agent has it: the verifier is a
// digest of 256 random bits. Only the stored ciphertext moves, so this works while the vault is sealed.
func (s *Service) promotePendingToken(ctx context.Context, token string) (envID string, ok bool, err error) {
	if !generatedToken.MatchString(token) {
		return "", false, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, fmt.Errorf("starting the token change: %w", err)
	}
	defer func() {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			slog.Warn("rolling back an agent token change failed", "error", rbErr)
		}
	}()
	var encrypted, fingerprint, created string
	err = tx.QueryRowContext(ctx, `
		SELECT environment_id, token_enc, token_fingerprint, created_at FROM agent_token_rotations WHERE verifier = ? LIMIT 1`,
		tokenVerifier(token)).Scan(&envID, &encrypted, &fingerprint, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading the pending agent token: %w", err)
	}
	if !s.enc.Sealed() {
		fingerprint = s.enc.StableHash(token) // the digest key may have changed since the token was made
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE environments SET agent_token = ?, agent_token_hash = ?, agent_token_secret_id = NULL, updated_at = ?
		 WHERE id = ? AND (connection_type = 'agent' OR pending_connection_type = 'agent')`,
		encrypted, fingerprint, time.Now().UTC().Format(time.RFC3339), envID)
	if err != nil {
		return "", false, fmt.Errorf("replacing the agent token: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return "", false, nil // the environment no longer uses an agent
	}
	// A newer pending token stays: the agent may already have moved on to it.
	if _, err := tx.ExecContext(ctx, `DELETE FROM agent_token_rotations WHERE environment_id = ? AND created_at <= ?`, envID, created); err != nil {
		return "", false, fmt.Errorf("clearing pending agent tokens: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", false, fmt.Errorf("committing the token change: %w", err)
	}
	if err := s.saveVerifier(ctx, envID, fingerprint, token); err != nil {
		slog.Warn("storing an agent token verifier failed; this agent waits for the unseal after a sealed start", "env_id", envID, "error", err)
	}
	return envID, true, nil
}

// dropAbandonedTokens forgets pending tokens of an agent that signed in with its current one: it did not
// store them. A failure only keeps an unused token acceptable for longer.
func (s *Service) dropAbandonedTokens(ctx context.Context, envID string) {
	before := rotationStamp(time.Now().Add(-rotateAbandonedAfter))
	if _, err := s.db.ExecContext(ctx, `DELETE FROM agent_token_rotations WHERE environment_id = ? AND created_at < ?`, envID, before); err != nil {
		slog.Warn("dropping abandoned agent tokens failed", "env_id", envID, "error", err)
	}
}

// rotationStamp has a fixed width, so timestamps compare as text in every database.
func rotationStamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000000Z") }
