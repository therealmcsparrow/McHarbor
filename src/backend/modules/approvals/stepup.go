// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// stepUpReplayTTL bounds the replay token: the replay runs synchronously right after it is armed, so
// a token still unspent after this long was never going to be spent legitimately.
const stepUpReplayTTL = 2 * time.Minute

// ErrStepUpNotArmed means the replay token of a step-up park could not be armed: the request is not
// a claimed step-up park of this requester, or its one token was already armed.
var ErrStepUpNotArmed = errors.New("the step-up replay could not be armed")

// ParkStepUp stores a call whose caller cannot hold the step-up window its route needs as a pending
// request that one approver holding in.ApproverPermission must approve inside their own window for
// in.Scope, for the configured parked expiry (SettingStepUpParkExpiry). The caller's still-open park of
// the same call is handed back instead of a second one.
func (s *Service) ParkStepUp(ctx context.Context, in approvalsc.Parking) (*Request, bool, error) {
	if strings.TrimSpace(in.Scope) == "" || in.RequesterID == "" || in.Method == "" || in.Path == "" ||
		strings.TrimSpace(in.ApproverPermission) == "" || in.Category == "" {
		return nil, false, ErrInvalidRule
	}
	now := s.stamp()
	existing, err := scanRequest(s.db.QueryRowContext(ctx, `SELECT `+requestColumns+` FROM approval_requests
		WHERE requester_id = ? AND method = ? AND path = ? AND step_up_scope = ? AND status IN (?, ?) AND expires_at > ?
		ORDER BY created_at DESC LIMIT 1`, in.RequesterID, in.Method, in.Path, in.Scope, StatusPending, StatusApproved, now))
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, fmt.Errorf("checking open step-up parks: %w", err)
	}
	encrypted := ""
	if len(in.Body) > 0 {
		if s.enc == nil {
			return nil, false, ErrEncryptionUnavailable
		}
		if encrypted, err = s.enc.Encrypt(string(in.Body)); err != nil {
			return nil, false, fmt.Errorf("encrypting parked body: %w", err)
		}
	}
	var env, keyID any
	if in.EnvironmentID != "" {
		env = in.EnvironmentID
	}
	if in.APIKeyID != "" {
		keyID = in.APIKeyID
	}
	// The expiry is read now, when the call is parked: a later change of the setting does not move
	// the deadline of a request already waiting.
	lifetime, err := s.StepUpParkExpiry(ctx)
	if err != nil {
		return nil, false, err
	}
	id := xid.New().String()
	expires := s.now().UTC().Add(lifetime).Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO approval_requests (id, rule_id, category, requester_id, requester_name,
		environment_id, method, path, route_pattern, resource_name, body_redacted, body_encrypted, api_key_id, status,
		required_approvers, approvals_count, approver_permission, expires_at, created_at, updated_at, step_up_scope)
		VALUES (?, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 0, ?, ?, ?, ?, ?)`,
		id, in.Category, in.RequesterID, in.RequesterName, env, in.Method, in.Path, in.RoutePattern, in.ResourceName,
		redactBody(in.Body), encrypted, keyID, StatusPending, in.ApproverPermission, expires, now, now, in.Scope); err != nil {
		return nil, false, fmt.Errorf("parking step-up call: %w", err)
	}
	req, err := s.Get(ctx, id)
	return req, true, err
}

// hashToken is the stored form of a replay token; the token itself only ever lives in the replay's context.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ArmStepUpReplay mints the one replay token of a claimed step-up park for its requester. It arms
// once: a request whose token was ever armed is refused, so an execute cannot be repeated into a
// second accepted replay.
func (s *Service) ArmStepUpReplay(ctx context.Context, id, requesterID string) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("minting replay token: %w", err)
	}
	token := hex.EncodeToString(raw)
	now := s.now().UTC()
	res, err := s.db.ExecContext(ctx, `UPDATE approval_requests SET replay_token_hash = ?, replay_token_expires_at = ?, updated_at = ?
		WHERE id = ? AND requester_id = ? AND status = ? AND step_up_scope <> '' AND replay_token_hash = ''`,
		hashToken(token), now.Add(stepUpReplayTTL).Format(time.RFC3339), now.Format(time.RFC3339), id, requesterID, StatusExecuting)
	if err != nil {
		return "", fmt.Errorf("arming replay token: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return "", ErrStepUpNotArmed
	}
	return token, nil
}

// ConsumeStepUpReplay spends the replay marker on ctx for scope, method and path. It accepts only
// the replay of a claimed park of that exact call, by its requester through the same API key, with
// the token armed for it, unexpired and unspent; the update is atomic, so a second use finds it spent.
func (s *Service) ConsumeStepUpReplay(ctx context.Context, scope, method, path string) (bool, error) {
	marker, ok := approvalsc.StepUpReplayFrom(ctx)
	user := auth.UserFromContext(ctx)
	if !ok || user == nil || scope == "" {
		return false, nil
	}
	keyID := ""
	if key := rbac.APIKeyFromContext(ctx); key != nil {
		keyID = key.KeyID
	}
	now := s.stamp()
	res, err := s.db.ExecContext(ctx, `UPDATE approval_requests SET replay_token_used_at = ?, updated_at = ?
		WHERE id = ? AND requester_id = ? AND COALESCE(api_key_id, '') = ? AND status = ? AND step_up_scope = ?
		  AND method = ? AND path = ? AND replay_token_hash = ? AND replay_token_used_at = '' AND replay_token_expires_at > ?`,
		now, now, marker.ApprovalID, user.ID, keyID, StatusExecuting, scope, method, path, hashToken(marker.Token), now)
	if err != nil {
		return false, fmt.Errorf("spending replay token: %w", err)
	}
	return db.RowsAffected(res) == 1, nil
}

// stepUpParker is the approvals module's side of the StepUpParker contract.
type stepUpParker struct {
	svc    *Service
	notify func(*Request)
	// audit records a new park; nil records nothing (tests).
	audit func(ctx context.Context, req *Request)
}

// NewStepUpParker returns the StepUpParker the approvals module provides; notify tells approvers a
// park waits and audit records it.
func NewStepUpParker(svc *Service, notify func(*Request), audit func(context.Context, *Request)) approvalsc.StepUpParker {
	return &stepUpParker{svc: svc, notify: notify, audit: audit}
}

func (p *stepUpParker) Park(ctx context.Context, in approvalsc.Parking) (approvalsc.Parked, error) {
	req, made, err := p.svc.ParkStepUp(ctx, in)
	if err != nil {
		return approvalsc.Parked{}, err
	}
	if made {
		if p.audit != nil {
			p.audit(ctx, req)
		}
		if p.notify != nil {
			p.notify(req)
		}
	}
	expires, err := time.Parse(time.RFC3339, req.ExpiresAt)
	if err != nil {
		return approvalsc.Parked{}, fmt.Errorf("reading the expiry of approval %s: %w", req.ID, err)
	}
	return approvalsc.Parked{ID: req.ID, RequiredApprovers: req.RequiredApprovers, ExpiresAt: expires.UTC(), Created: made}, nil
}

func (p *stepUpParker) ConsumeStepUpReplay(ctx context.Context, scope, method, path string) (bool, error) {
	return p.svc.ConsumeStepUpReplay(ctx, scope, method, path)
}

// checkStepUpDecisionByID loads request id and runs checkStepUpDecision on it.
func (h *Handler) checkStepUpDecisionByID(r *http.Request, id string, onBehalf, approve bool) error {
	req, err := h.svc.Get(r.Context(), id)
	if err != nil {
		return err
	}
	return h.checkStepUpDecision(r, req, onBehalf, approve)
}

// checkStepUpDecision refuses an approval of a step-up park unless the approver decides for
// themselves inside a live window for the park's scope and holds its approver key globally: the
// approver's step-up stands in for the one the requester could not give. A deny needs none.
func (h *Handler) checkStepUpDecision(r *http.Request, req *Request, onBehalf, approve bool) error {
	if req.StepUpScope == "" || !approve {
		return nil
	}
	if onBehalf || rbac.APIKeyFromContext(r.Context()) != nil {
		return ErrSubjectSudoRequired
	}
	sudo := h.stepUpSudo
	if sudo == nil {
		sudo = h.sessionSudoFor
	}
	ok, err := sudo(r, req.StepUpScope)
	if err != nil {
		return err
	}
	if !ok {
		return ErrSubjectSudoRequired
	}
	// The parked route demands its key granted globally, so the approver standing in for the
	// requester's step-up must hold it globally too, not only at the request's environment.
	user := auth.UserFromContext(r.Context())
	if user == nil {
		return ErrApproverLacksPerm
	}
	if h.app.RBACService == nil || user.ID == "system" {
		return nil
	}
	global, err := h.app.RBACService.HasPermissionUnlessDenied(r.Context(), user.ID, "", rbac.Permission(req.ApproverPermission))
	if err != nil {
		return fmt.Errorf("checking the approver's global %s: %w", req.ApproverPermission, err)
	}
	if !global {
		return ErrApproverLacksPerm
	}
	return nil
}

// auditPark records a new step-up park as an approval request. It is written from the parking
// route's context, so the row names the requester even though no *http.Request reaches the contract.
func (h *Handler) auditPark(ctx context.Context, req *Request) {
	if h.app == nil || h.app.AuditLog == nil {
		return
	}
	env := ""
	if req.EnvironmentID != nil {
		env = *req.EnvironmentID
	}
	if err := h.app.AuditLog.RecordContext(ctx, req.RequesterID, req.RequesterName, audit.Entry{
		Action:        "approval.request",
		Severity:      "warning",
		EntityType:    "approval",
		EntityID:      req.ID,
		EntityName:    req.Category,
		Details:       fmt.Sprintf("parked %s %s resource=%s step_up_scope=%s required=%d", req.Method, req.RoutePattern, req.ResourceName, req.StepUpScope, req.RequiredApprovers),
		EnvironmentID: env,
	}); err != nil {
		h.app.Logger.Error("approvals: auditing a step-up park", "error", err, "approval", req.ID)
	}
}

// CheckStepUpExecutor refuses to execute a parked step-up call through anything but the API key that
// parked it (ErrNotRequester), so a wrong caller cannot spend the approval on a replay that would be
// refused. Any other request, or an unknown id, passes: Claim gives the authoritative answer.
func (s *Service) CheckStepUpExecutor(ctx context.Context, id string) error {
	req, err := s.Get(ctx, id)
	if err != nil || req.StepUpScope == "" {
		return nil //nolint:nilerr // Claim reports a missing or unreadable request itself
	}
	keyID := ""
	if key := rbac.APIKeyFromContext(ctx); key != nil {
		keyID = key.KeyID
	}
	if req.apiKeyID == "" || keyID != req.apiKeyID {
		return ErrNotRequester
	}
	return nil
}
