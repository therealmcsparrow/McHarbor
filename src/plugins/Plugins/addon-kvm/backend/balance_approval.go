// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/rs/xid"
)

// Proposal statuses. A proposal waits in the host's approvals queue as pending and ends as
// approved (its moves were started), failed (they could not be), or the host's own verdict.
const (
	balPropPending   = "pending"
	balPropApproved  = "approved"
	balPropDenied    = "denied"
	balPropExpired   = "expired"
	balPropCancelled = "cancelled"
	balPropFailed    = "failed"
)

// balProposalMinutes is how long the host keeps a proposal decidable.
const balProposalMinutes = 1440

// balProposal is a set of moves held for approval in the host's queue.
type balProposal struct {
	ID          string
	GroupID     string
	GroupName   string
	Trigger     string
	RequestedBy string
	Moves       []balMove
	Before      float64
	After       float64
}

// approvalItem is one entry of the pending route, in the shape the host's approvals module reads.
// The summary is data rather than prose, so the host shows it without a string to translate.
type approvalItem struct {
	Key               string         `json:"key"`
	Title             string         `json:"title"`
	Summary           map[string]any `json:"summary"`
	RequesterID       string         `json:"requesterId,omitempty"`
	RequiredApprovers int            `json:"requiredApprovers"`
	ExpiresInMinutes  int            `json:"expiresInMinutes"`
}

// insertProposal stores a proposal and returns its id, which is the key the host files it under.
func (s *Service) insertProposal(ctx context.Context, g BalanceGroup, trigger, requestedBy string, moves []balMove, before, after float64) (string, error) {
	raw, err := json.Marshal(moves)
	if err != nil {
		return "", fmt.Errorf("encoding the proposed moves: %w", err)
	}
	id, now := xid.New().String(), time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.Exec(ctx, `
		INSERT INTO plugin_addon_kvm_balance_proposals
			(id, group_id, group_name, status, triggered_by, requested_by, moves, score_before, score_after, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, g.ID, g.Name, balPropPending, trigger, requestedBy, string(raw), before, after, now, now); err != nil {
		return "", fmt.Errorf("saving the balancing proposal: %w", err)
	}
	s.recordAudit("plugin.kvm.balance.proposed", map[string]any{
		"groupId": g.ID, "name": g.Name, "proposalId": id, "moves": len(moves), "trigger": trigger,
	})
	return id, nil
}

// hasOpenProposal reports whether a group already has a proposal waiting, so a window that opens
// again does not queue the same plan twice.
func (s *Service) hasOpenProposal(ctx context.Context, groupID string) (bool, error) {
	rows, err := s.db.Query(ctx, `SELECT 1 FROM plugin_addon_kvm_balance_proposals WHERE group_id = ? AND status = ? LIMIT 1`,
		groupID, balPropPending)
	if err != nil {
		return false, fmt.Errorf("checking for an open proposal: %w", err)
	}
	defer func() { _ = rows.Close() }()
	open := rows.Next()
	return open, rows.Err()
}

// proposeApply holds a manual apply for approval after the same freshness check an immediate
// apply makes, so the queue never carries a move the plan no longer proposes.
func (s *Service) proposeApply(ctx context.Context, g BalanceGroup, userID string, approved []ApplyMoveRef, all bool) (BalanceApplyResult, error) {
	if g.Mode == balModeRecommend {
		return BalanceApplyResult{}, ErrBalanceRecommendOnly
	}
	if open, err := s.hasOpenProposal(ctx, g.ID); err != nil {
		return BalanceApplyResult{}, err
	} else if open {
		return BalanceApplyResult{}, ErrBalanceBusy
	}
	view, err := s.PlanBalance(ctx, g)
	if err != nil {
		return BalanceApplyResult{}, err
	}
	result := matchApproved(view, approved, all)
	if len(result.Accepted) == 0 {
		return result, nil
	}
	if result.ProposalID, err = s.insertProposal(ctx, g, balTriggerManual, userID, result.Accepted, view.Before, view.After); err != nil {
		return BalanceApplyResult{}, err
	}
	return result, nil
}

// proposeAutomatic queues what an automatic run would have moved, unless one is already waiting.
func (s *Service) proposeAutomatic(ctx context.Context, g BalanceGroup, view BalancePlanView) error {
	if len(view.Moves) == 0 {
		return nil
	}
	if open, err := s.hasOpenProposal(ctx, g.ID); err != nil || open {
		return err
	}
	_, err := s.insertProposal(ctx, g, balTriggerAutomatic, "", view.Moves, view.Before, view.After)
	return err
}

// pendingApprovals lists the proposals still waiting, for the host to file in its queue.
func (s *Service) pendingApprovals(ctx context.Context) ([]approvalItem, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, group_id, group_name, triggered_by, requested_by, moves, score_before, score_after
		  FROM plugin_addon_kvm_balance_proposals WHERE status = ? ORDER BY created_at LIMIT ?`, balPropPending, maxRows)
	if err != nil {
		return nil, fmt.Errorf("reading the pending proposals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := []approvalItem{}
	for rows.Next() {
		var id, groupID, name, trigger, requestedBy, raw string
		var before, after float64
		if err := rows.Scan(&id, &groupID, &name, &trigger, &requestedBy, &raw, &before, &after); err != nil {
			return nil, fmt.Errorf("reading a pending proposal: %w", err)
		}
		var moves []balMove
		if err := json.Unmarshal([]byte(raw), &moves); err != nil {
			continue
		}
		listed := make([]map[string]string, 0, len(moves))
		for _, m := range moves {
			listed = append(listed, map[string]string{"vmId": m.GuestID, "vmName": m.GuestName, "from": m.From, "to": m.To})
		}
		items = append(items, approvalItem{
			Key: id, Title: name, RequesterID: requestedBy, RequiredApprovers: 1, ExpiresInMinutes: balProposalMinutes,
			Summary: map[string]any{"groupId": groupID, "trigger": trigger, "moves": listed, "scoreBefore": before, "scoreAfter": after},
		})
	}
	return items, rows.Err()
}

// loadProposal reads one proposal; found is false for a key this plugin never issued.
func (s *Service) loadProposal(ctx context.Context, key string) (p balProposal, status string, found bool, err error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, group_id, group_name, status, triggered_by, requested_by, moves, score_before, score_after
		  FROM plugin_addon_kvm_balance_proposals WHERE id = ?`, key)
	if err != nil {
		return p, "", false, fmt.Errorf("reading the proposal: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return p, "", false, rows.Err()
	}
	var raw string
	if err := rows.Scan(&p.ID, &p.GroupID, &p.GroupName, &status, &p.Trigger, &p.RequestedBy, &raw, &p.Before, &p.After); err != nil {
		return p, "", false, fmt.Errorf("reading the proposal: %w", err)
	}
	if err := json.Unmarshal([]byte(raw), &p.Moves); err != nil {
		return p, status, true, fmt.Errorf("decoding the proposed moves: %w", err)
	}
	return p, status, true, nil
}

func (s *Service) setProposalStatus(ctx context.Context, key, status string) error {
	if _, err := s.db.Exec(ctx, `UPDATE plugin_addon_kvm_balance_proposals SET status = ?, updated_at = ? WHERE id = ?`,
		status, time.Now().UTC().Format(time.RFC3339), key); err != nil {
		return fmt.Errorf("updating the proposal: %w", err)
	}
	return nil
}

// ErrProposalUnknown means the host named a proposal this plugin never issued.
var ErrProposalUnknown = errors.New("no such balancing proposal")

// DecideProposal takes the host's verdict on a proposal. Approval re-plans and starts only the
// moves the plan still proposes, so an approval never carries out a plan that has gone stale; a
// verdict for a proposal already settled is accepted and changes nothing, since the host retries.
func (s *Service) DecideProposal(ctx context.Context, key, decision string) (string, error) {
	p, status, found, err := s.loadProposal(ctx, key)
	if err != nil {
		return "", err
	}
	if !found {
		return "", ErrProposalUnknown
	}
	if status != balPropPending {
		return status, nil
	}
	switch decision {
	case balPropDenied, balPropExpired, balPropCancelled:
		return decision, s.setProposalStatus(ctx, key, decision)
	case balPropApproved:
	default:
		return "", fmt.Errorf("%w: unknown verdict %q", ErrBalanceInvalid, decision)
	}
	g, err := s.BalanceGroup(ctx, p.GroupID)
	if err != nil {
		return balPropFailed, errors.Join(s.setProposalStatus(ctx, key, balPropFailed), err)
	}
	refs := make([]ApplyMoveRef, 0, len(p.Moves))
	for _, m := range p.Moves {
		refs = append(refs, ApplyMoveRef{VMID: m.GuestID, To: m.To})
	}
	result, err := s.applyBalance(ctx, g, p.RequestedBy, balTriggerApproved, refs, false)
	if err != nil || len(result.Accepted) == 0 {
		return balPropFailed, errors.Join(s.setProposalStatus(ctx, key, balPropFailed), err)
	}
	return balPropApproved, s.setProposalStatus(ctx, key, balPropApproved)
}

// HandleBalanceApprovalsPending serves GET /api/vm-balancing/approvals/pending: the proposals the
// host files in its approvals queue. The route is gated on approvals.view.
func (h *Handler) HandleBalanceApprovalsPending(w http.ResponseWriter, r *http.Request) {
	if _, authed := requireUser(r); !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	items, err := h.svc.pendingApprovals(r.Context())
	if err != nil {
		h.respondBalanceErr(w, r, "list balancing proposals", err)
		return
	}
	ok(w, map[string]any{"items": items})
}

// approvalVerdict is the body of POST /api/vm-balancing/approvals/decided.
type approvalVerdict struct {
	Key       string `json:"key"`
	RequestID string `json:"requestId"`
	Decision  string `json:"decision"`
}

// HandleBalanceApprovalDecided serves POST /api/vm-balancing/approvals/decided, which the host
// calls as the approver once a proposal is decided. The route is gated on approvals.decide.
func (h *Handler) HandleBalanceApprovalDecided(w http.ResponseWriter, r *http.Request) {
	userID, authed := requireUser(r)
	if !authed {
		fail(w, r, http.StatusUnauthorized, codeUnauthorized)
		return
	}
	var in approvalVerdict
	if err := decode(r, &in); err != nil || in.Key == "" {
		failErr(w, r, http.StatusBadRequest, codeBadRequest, err)
		return
	}
	status, err := h.svc.DecideProposal(r.Context(), in.Key, in.Decision)
	if errors.Is(err, ErrProposalUnknown) {
		fail(w, r, http.StatusNotFound, codeNotFound)
		return
	}
	if err != nil && status == "" {
		h.respondBalanceErr(w, r, "decide a balancing proposal", err)
		return
	}
	if err != nil {
		h.svc.logger.Warn("kvm: an approved balancing proposal could not run", "proposal", in.Key, "error", err)
	}
	h.emit(userID, "plugin.kvm.balance.approval_decided", map[string]any{
		"proposalId": in.Key, "requestId": in.RequestID, "decision": in.Decision, "status": status,
	})
	ok(w, map[string]any{"status": status})
}
