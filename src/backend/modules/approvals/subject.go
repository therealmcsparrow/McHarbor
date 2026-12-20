// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// MethodSubject marks a request held for a host subject rather than a route: it is never
// replayed, only redeemed once by its requester through the Proposer contract.
const MethodSubject = "SUBJECT"

// subjectCategoryPrefix marks the subject categories whose decision also needs the approver's own
// live sudo window: approving a secret disclosure is a step-up action, like the disclosure itself.
const subjectCategoryPrefix = "secret."

// Bounds on a subject proposal's windows; zero takes the default.
const (
	subjectDefaultExpiry = 24 * time.Hour
	subjectMinExpiry     = 5 * time.Minute
	subjectMaxExpiry     = 7 * 24 * time.Hour
	subjectDefaultRedeem = 15 * time.Minute
	subjectMaxRedeem     = 24 * time.Hour
	subjectMaxPrincipals = 100
)

var (
	// ErrSubjectRedeemOnly refuses an execute of a subject request: it has no stored route to replay.
	ErrSubjectRedeemOnly = errors.New("a subject request is redeemed by its owner, not replayed")
	// ErrApproverNotListed refuses an approver outside the principals a subject proposal named.
	ErrApproverNotListed = errors.New("approver is not among the principals this request names")
	// ErrSubjectSudoRequired refuses a decision on a secret subject without the approver's sudo window.
	ErrSubjectSudoRequired = errors.New("deciding a secret request needs a live step-up window")
)

// subjectPath is the path a subject request is stored and deduplicated under.
func subjectPath(s approvalsc.Subject) string { return "subject:" + s.Kind + "/" + s.ID }

// clampDuration returns d within [lo, hi], or def when d is zero.
func clampDuration(d, def, lo, hi time.Duration) time.Duration {
	switch {
	case d == 0:
		return def
	case d < lo:
		return lo
	case d > hi:
		return hi
	}
	return d
}

// validPrincipal reports whether one approver principal is "user:<id>" or "role:<id>" with no
// separator in the id, the only shapes approverListed can match.
func validPrincipal(p string) bool {
	kind, id, ok := strings.Cut(p, ":")
	return ok && (kind == "user" || kind == "role") && strings.TrimSpace(id) == id && id != "" &&
		!strings.ContainsAny(id, ", ")
}

// Propose stores a subject proposal as a pending request, or returns the requester's still-pending
// one for the same subject and fingerprint so a double click queues one approval. An approved,
// spent or lapsed request, or one for a different change, is never handed back.
func (s *Service) Propose(ctx context.Context, p approvalsc.Proposal) (*Request, bool, error) {
	kind, id := strings.TrimSpace(p.Subject.Kind), strings.TrimSpace(p.Subject.ID)
	if kind == "" || id == "" || p.RequesterID == "" || strings.TrimSpace(p.ApproverPermission) == "" ||
		len(p.ApproverPrincipals) > subjectMaxPrincipals {
		return nil, false, ErrInvalidRule
	}
	for _, principal := range p.ApproverPrincipals {
		if !validPrincipal(principal) {
			return nil, false, ErrInvalidRule
		}
	}
	p.Subject.Kind, p.Subject.ID = kind, id
	path := subjectPath(p.Subject)
	now := s.stamp()
	existing, err := scanRequest(s.db.QueryRowContext(ctx, `SELECT `+requestColumns+` FROM approval_requests
		WHERE requester_id = ? AND method = ? AND path = ? AND status = ? AND subject_fingerprint = ? AND expires_at > ?
		ORDER BY created_at DESC LIMIT 1`, p.RequesterID, MethodSubject, path, StatusPending, p.Subject.Fingerprint, now))
	if err == nil {
		return existing, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, fmt.Errorf("checking open subject approvals: %w", err)
	}
	required := p.RequiredApprovers
	if required < 1 || required > 5 {
		required = 1
	}
	expires := clampDuration(p.Expires, subjectDefaultExpiry, subjectMinExpiry, subjectMaxExpiry)
	redeem := clampDuration(p.RedeemWindow, subjectDefaultRedeem, time.Minute, subjectMaxRedeem)
	summary := map[string]string{}
	for k, v := range p.Summary {
		summary[k] = v
	}
	if p.Reason != "" {
		summary["reason"] = p.Reason
	}
	body, err := json.Marshal(summary)
	if err != nil {
		return nil, false, fmt.Errorf("encoding subject summary: %w", err)
	}
	var env any
	if p.Subject.EnvironmentID != "" {
		env = p.Subject.EnvironmentID
	}
	name := p.Subject.Name
	if name == "" {
		name = id
	}
	reqID := xid.New().String()
	expiresAt := s.now().UTC().Add(expires).Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO approval_requests (id, category, requester_id, requester_name,
		environment_id, method, path, route_pattern, resource_name, body_redacted, body_encrypted, status,
		required_approvers, approvals_count, approver_permission, expires_at, created_at, updated_at,
		redeem_window_seconds, approver_principals, subject_fingerprint)
		VALUES (?, ?, ?, ?, ?, ?, ?, '', ?, ?, '', ?, ?, 0, ?, ?, ?, ?, ?, ?, ?)`,
		reqID, kind, p.RequesterID, p.RequesterName, env, MethodSubject, path, name, redactBody(body), StatusPending,
		required, p.ApproverPermission, expiresAt, now, now, int(redeem/time.Second), strings.Join(p.ApproverPrincipals, ","),
		p.Subject.Fingerprint); err != nil {
		return nil, false, fmt.Errorf("holding subject proposal: %w", err)
	}
	req, err := s.Get(ctx, reqID)
	return req, true, err
}

// Redeem spends an approved subject request for its requester, atomically and once, within its
// redeem window after the approval that completed it, and only for the change (fingerprint) that
// was approved.
func (s *Service) Redeem(ctx context.Context, id, requesterID string, subject approvalsc.Subject) error {
	req, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if req.Method != MethodSubject || req.Path != subjectPath(subject) || req.RequesterID != requesterID || requesterID == "" ||
		req.subjectFingerprint != subject.Fingerprint {
		return approvalsc.ErrNotRedeemable
	}
	now := s.now().UTC()
	cutoff := now.Add(-time.Duration(req.redeemWindow) * time.Second).Format(time.RFC3339)
	stamp := now.Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx, `UPDATE approval_requests SET status = ?, executed_at = ?, result_code = 'redeemed', updated_at = ?
		WHERE id = ? AND requester_id = ? AND method = ? AND path = ? AND status = ? AND expires_at > ?
		  AND decided_at IS NOT NULL AND decided_at >= ? AND subject_fingerprint = ?`,
		StatusExecuted, stamp, stamp, id, requesterID, MethodSubject, req.Path, StatusApproved, stamp, cutoff, subject.Fingerprint)
	if err != nil {
		return fmt.Errorf("redeeming approval: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return approvalsc.ErrNotRedeemable
	}
	return nil
}

// approverListed reports whether approverID is among the request's approver principals, by user
// id or by a role held at the request's environment. A request naming none admits every approver.
func (s *Service) approverListed(ctx context.Context, req *Request, approverID, env string) (bool, error) {
	if req.approverPrincipals == "" {
		return true, nil
	}
	principals := strings.Split(req.approverPrincipals, ",")
	if slices.Contains(principals, "user:"+approverID) {
		return true, nil
	}
	if s.roles == nil {
		return false, nil
	}
	roles, err := s.roles(ctx, approverID, env)
	if err != nil {
		return false, fmt.Errorf("listing approver roles: %w", err)
	}
	for _, role := range roles {
		if slices.Contains(principals, "role:"+role) {
			return true, nil
		}
	}
	return false, nil
}

// WithRoles lets Decide match a subject request's role principals; without it only user entries match.
func (s *Service) WithRoles(roles func(ctx context.Context, userID, envID string) ([]string, error)) *Service {
	s.roles = roles
	return s
}

// subjectProposer is the approvals module's side of the Proposer contract.
type subjectProposer struct {
	svc    *Service
	notify func(*Request)
}

// NewProposer returns the Proposer the approvals module provides; notify tells approvers a request waits.
func NewProposer(svc *Service, notify func(*Request)) approvalsc.Proposer {
	return &subjectProposer{svc: svc, notify: notify}
}

func (p *subjectProposer) Propose(ctx context.Context, in approvalsc.Proposal) (approvalsc.Proposed, error) {
	req, made, err := p.svc.Propose(ctx, in)
	if err != nil {
		return approvalsc.Proposed{}, err
	}
	if made && p.notify != nil {
		p.notify(req)
	}
	expires, err := time.Parse(time.RFC3339, req.ExpiresAt)
	if err != nil {
		return approvalsc.Proposed{}, fmt.Errorf("reading the expiry of approval %s: %w", req.ID, err)
	}
	return approvalsc.Proposed{ID: req.ID, ExpiresAt: expires.UTC()}, nil
}

func (p *subjectProposer) Supersede(ctx context.Context, id, actorID, actorName string, subject approvalsc.Subject) error {
	err := p.svc.Supersede(ctx, id, actorID, actorName, subject)
	switch {
	case errors.Is(err, ErrNotFound):
		return approvalsc.ErrNotFound
	case errors.Is(err, ErrNotPending):
		return approvalsc.ErrNotRedeemable
	}
	return err
}

// Supersede cancels the open subject request id because actorID replaced the change it asks for.
// Unlike Cancel it does not need the requester: the request is recorded as cancelled by actorID.
func (s *Service) Supersede(ctx context.Context, id, actorID, actorName string, subject approvalsc.Subject) error {
	if strings.TrimSpace(actorID) == "" {
		return ErrNotRequester
	}
	req, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if req.Method != MethodSubject || req.Path != subjectPath(subject) {
		return ErrNotFound
	}
	now := s.stamp()
	res, err := s.db.ExecContext(ctx, `UPDATE approval_requests SET status = ?, updated_at = ?, cancelled_by = ?, cancelled_by_name = ?
		WHERE id = ? AND method = ? AND status IN (?, ?)`,
		StatusCancelled, now, actorID, actorName, id, MethodSubject, StatusPending, StatusApproved)
	if err != nil {
		return fmt.Errorf("superseding approval: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return ErrNotPending
	}
	return nil
}

func (p *subjectProposer) Redeem(ctx context.Context, id, requesterID string, subject approvalsc.Subject) error {
	err := p.svc.Redeem(ctx, id, requesterID, subject)
	if errors.Is(err, ErrNotFound) {
		return approvalsc.ErrNotFound
	}
	return err
}

func (p *subjectProposer) Cancel(ctx context.Context, id, requesterID string, subject approvalsc.Subject) error {
	req, err := p.svc.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return approvalsc.ErrNotFound
	}
	if err != nil {
		return err
	}
	if req.Method != MethodSubject || req.Path != subjectPath(subject) {
		return approvalsc.ErrNotFound
	}
	_, err = p.svc.Cancel(ctx, id, requesterID)
	switch {
	case errors.Is(err, ErrNotRequester):
		return approvalsc.ErrNotRequester
	case errors.Is(err, ErrNotPending):
		return approvalsc.ErrNotRedeemable
	}
	return err
}

// needsSubjectSudo reports whether deciding req needs the approver's own step-up window.
func needsSubjectSudo(req *Request) bool {
	return req.Method == MethodSubject && strings.HasPrefix(req.Category, subjectCategoryPrefix)
}

// sessionSudo checks the approver's own session for a live secrets step-up window. The session is
// the cookie, and it must be the approver's: a cookie that belongs to anyone else proves nothing
// about the person deciding.
func (h *Handler) sessionSudo(r *http.Request) (bool, error) {
	return h.sessionSudoFor(r, auth.SudoScopeSecretsReveal)
}

// sessionSudoFor checks the approver's own session for a live step-up window for scope.
func (h *Handler) sessionSudoFor(r *http.Request, scope string) (bool, error) {
	user := auth.UserFromContext(r.Context())
	if h.app.AuthService == nil || user == nil {
		return false, nil
	}
	cookie, err := r.Cookie(auth.SessionCookie)
	if errors.Is(err, http.ErrNoCookie) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the session cookie: %w", err)
	}
	if cookie.Value == "" {
		return false, nil
	}
	owner, err := h.app.AuthService.ValidateSessionContext(r.Context(), cookie.Value)
	if err != nil || owner == nil || owner.ID != user.ID {
		return false, nil //nolint:nilerr // an invalid or foreign session is a missing step-up, not a server fault
	}
	ok, err := h.app.AuthService.HasSudoWindow(r.Context(), cookie.Value, scope)
	if err != nil {
		return false, fmt.Errorf("checking the approver's step-up window: %w", err)
	}
	return ok, nil
}

// checkSubjectDecision refuses a decision on a secret subject request unless the caller decides
// for themselves inside a live sudo window. A service principal has no session to step up.
func (h *Handler) checkSubjectDecision(r *http.Request, id string, onBehalf bool) error {
	req, err := h.svc.Get(r.Context(), id)
	if err != nil {
		return err
	}
	if !needsSubjectSudo(req) {
		return nil
	}
	// A service principal deciding for someone, or any API-key caller, has no session of its own to
	// step up: the cookie sent beside a key could belong to anybody.
	if onBehalf || rbac.APIKeyFromContext(r.Context()) != nil {
		return ErrSubjectSudoRequired
	}
	sudo := h.sudo
	if sudo == nil {
		sudo = h.sessionSudo
	}
	ok, err := sudo(r)
	if err != nil {
		return err
	}
	if !ok {
		return ErrSubjectSudoRequired
	}
	return nil
}
