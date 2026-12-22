// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	apikeysc "github.com/therealmcsparrow/mcharbor/core/contracts/apikeys"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// Refusals of an API-key caller acting on another key's signing or credentials.
var (
	// ErrSigningNeedsSession refuses changing the signing flag from any API key: only a signed-in
	// person may change a key's protection, so a leaked key cannot strip or reset it.
	ErrSigningNeedsSession = errors.New("changing signed requests needs a signed-in session")
	// ErrSigningNeedsSignedCaller refuses an unsigned key editing a key or rotating a
	// signed key, either of which would hand it a signing secret it should never see.
	ErrSigningNeedsSignedCaller = errors.New("only a signed key may edit a key or rotate a signed key")
	// ErrSigningStateChanged is a signing toggle whose conditional write found the flag
	// already changed by a concurrent request.
	ErrSigningStateChanged = errors.New("the key's signing flag changed concurrently")
)

// KeyRequiresSigning reports whether keyID, or the key it was exchanged from, requires signed
// requests, which for a request that reached a handler means the request was signed.
func (s *Service) KeyRequiresSigning(ctx context.Context, keyID string) (bool, error) {
	var own bool
	var parent sql.NullBool
	err := s.db.QueryRowContext(ctx,
		`SELECT ak.require_signed, p.require_signed FROM api_keys ak LEFT JOIN api_keys p ON p.id = ak.parent_id WHERE ak.id = ?`,
		keyID).Scan(&own, &parent)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the calling key's signing flag: %w", err)
	}
	return own || (parent.Valid && parent.Bool), nil
}

// editGate decides who may edit a key at all. A session needs a live api_keys.edit step-up
// window. An API key cannot step up, so it may edit only when it signs its own requests, and
// never the signing flag itself, in either direction: that stays a re-authenticated person's call.
func (h *Handler) editGate(r *http.Request, changesSigning bool) error {
	caller := rbac.APIKeyFromContext(r.Context())
	if caller == nil {
		if !h.hasEditWindow(r) {
			return auth.ErrSudoRequired
		}
		return nil
	}
	if changesSigning {
		return ErrSigningNeedsSession
	}
	return h.requireSignedCaller(r, caller.KeyID)
}

// hasEditWindow reports whether the session holds a live api_keys.edit window. Without an auth
// service or a session cookie there is none, so the edit fails closed.
func (h *Handler) hasEditWindow(r *http.Request) bool {
	if h.stepUp != nil {
		return h.stepUp(r)
	}
	if h.app.AuthService == nil {
		return false
	}
	cookie, err := r.Cookie(auth.SessionCookie)
	if err != nil || cookie.Value == "" {
		return false
	}
	ok, err := h.app.AuthService.HasSudoWindow(r.Context(), cookie.Value, apikeysc.SudoScopeEdit)
	if err != nil {
		h.app.Logger.Error("api_keys: checking the step-up window", "error", err)
		return false
	}
	return ok
}

// checkKeyCallerSigning refuses, for a request made with an API key, rotating a signed key
// unless the calling key signs too; a session request (no key principal) passes.
func (h *Handler) checkKeyCallerSigning(r *http.Request, rotatingSigned bool) error {
	caller := rbac.APIKeyFromContext(r.Context())
	if caller == nil || !rotatingSigned {
		return nil
	}
	return h.requireSignedCaller(r, caller.KeyID)
}

// requireSignedCaller refuses a calling key that does not itself require signed requests.
func (h *Handler) requireSignedCaller(r *http.Request, keyID string) error {
	signed, err := h.svc.KeyRequiresSigning(r.Context(), keyID)
	if err != nil {
		return err
	}
	if !signed {
		return ErrSigningNeedsSignedCaller
	}
	return nil
}

// withinCallerFence refuses a key whose environments reach past the calling key's fence: a
// fenced key may only touch keys fenced inside its own environments. Permissions are already
// intersected with the key in ValidateGrants, through the request context.
func withinCallerFence(r *http.Request, envIDs []string) error {
	caller := rbac.APIKeyFromContext(r.Context())
	if caller == nil || len(caller.EnvironmentIDs) == 0 {
		return nil
	}
	if len(envIDs) == 0 {
		return ErrGrantExceedsCaller
	}
	fence := make(map[string]bool, len(caller.EnvironmentIDs))
	for _, id := range caller.EnvironmentIDs {
		fence[id] = true
	}
	for _, id := range envIDs {
		if !fence[id] {
			return ErrGrantExceedsCaller
		}
	}
	return nil
}

// keyCallerMayRotate refuses, for a request made with an API key, a rotation of a key wider
// than the calling key, or of a signed key by an unsigned one. A session passes; it writes
// the refusal itself and returns false when the caller must stop.
func (h *Handler) keyCallerMayRotate(w http.ResponseWriter, r *http.Request, userID string, key *APIKey) bool {
	if rbac.APIKeyFromContext(r.Context()) == nil {
		return true
	}
	roleIDs := make([]string, 0, len(key.Roles))
	for _, role := range key.Roles {
		roleIDs = append(roleIDs, role.ID)
	}
	err := h.svc.ValidateGrants(r.Context(), userID, roleIDs, key.Scopes, key.EnvironmentIDs, false)
	if err == nil {
		err = withinCallerFence(r, key.EnvironmentIDs)
	}
	if err == nil {
		err = h.checkKeyCallerSigning(r, key.RequireSignedRequests)
	}
	if err == nil {
		return true
	}
	if !h.writeKeyError(w, r, err) {
		h.app.Logger.Error("api_keys: rotate caller check failed", "error", err, "id", key.ID)
		response.InternalErrorCause(w, r, ErrAPIKeyCreateFailed, err)
	}
	return false
}

// writeSigningFlag sets the flag to on with its sealed secret, conditional on the flag still
// being the opposite, so two concurrent toggles cannot both mint a secret and leave the one
// shown to the first caller unusable; the loser gets ErrSigningStateChanged.
func writeSigningFlag(ctx context.Context, tx *sql.Tx, id string, on bool, sealed string) error {
	flag := 0
	if on {
		flag = 1
	}
	res, err := tx.ExecContext(ctx, `UPDATE api_keys SET require_signed = ?, signing_secret = ? WHERE id = ? AND require_signed = ?`, flag, sealed, id, 1-flag)
	if err != nil {
		return fmt.Errorf("updating api key signing: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return ErrSigningStateChanged
	}
	return nil
}
