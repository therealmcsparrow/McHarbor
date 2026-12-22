// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"net/http"
	"testing"
)

// unlimitedRule is rule with the one-vote-per-service-account limit switched off.
func (ob *onBehalfFixture) unlimitedRule(t *testing.T, approvers int) *Rule {
	t.Helper()
	off := false
	r, err := ob.svc.CreateRule(context.Background(), RuleInput{
		Category: CategoryContainerRemove, RequiredApprovers: approvers, ExpiryMinutes: 60, OneVotePerServiceAccount: &off,
	}, "admin")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

const (
	approveForBob   = `{"approve":true,"onBehalfOf":"bob"}`
	approveForCarol = `{"approve":true,"onBehalfOf":"carol"}`
)

// TestServiceAccountCarriesOneApprovalByDefault: a rule that says nothing about it is limited, the
// second approval through the account is refused and audited, and a person's own vote completes it.
func TestServiceAccountCarriesOneApprovalByDefault(t *testing.T) {
	ob := newOnBehalfFixture(t)
	if r := ob.rule(t, CategoryContainerRemove, 2); !r.OneVotePerServiceAccount {
		t.Fatal("a rule that leaves the setting out is not limited")
	}
	id := ob.held(t, "u-alice")
	if rec := ob.decideAs(t, "svc", id, approveForBob); rec.Code != http.StatusOK {
		t.Fatalf("first: %d %s", rec.Code, rec.Body.String())
	}
	rec := ob.decideAs(t, "svc", id, approveForCarol)
	if rec.Code != http.StatusConflict || reasonOf(t, rec) != "service_account_vote_limit" {
		t.Fatalf("second through one account: %d %s", rec.Code, rec.Body.String())
	}
	if req := ob.request(t, id); req.Status != StatusPending || req.ApprovalsCount != 1 || len(req.Decisions) != 1 {
		t.Fatalf("the refused vote left a trace: %+v", req)
	}
	ob.wantRefusalAudited(t, id, "service_account_vote_limit", "carol", "svc")
	if rec := ob.decideAs(t, "u-carol", id, `{"approve":true}`); rec.Code != http.StatusOK {
		t.Fatalf("carol for herself: %d %s", rec.Code, rec.Body.String())
	}
	if req := ob.request(t, id); req.Status != StatusApproved {
		t.Fatalf("status %s, want approved", req.Status)
	}
}

// TestServiceAccountOwnVoteCountsTowardsItsLimit: voting as itself and for a person is two seats
// for one key as well, in either order.
func TestServiceAccountOwnVoteCountsTowardsItsLimit(t *testing.T) {
	for _, order := range [][2]string{{`{"approve":true}`, approveForBob}, {approveForBob, `{"approve":true}`}} {
		ob := newOnBehalfFixture(t)
		ob.rule(t, CategoryContainerRemove, 2)
		id := ob.held(t, "u-alice")
		if rec := ob.decideAs(t, "svc", id, order[0]); rec.Code != http.StatusOK {
			t.Fatalf("first %s: %d %s", order[0], rec.Code, rec.Body.String())
		}
		if rec := ob.decideAs(t, "svc", id, order[1]); reasonOf(t, rec) != "service_account_vote_limit" {
			t.Fatalf("then %s: %d %s", order[1], rec.Code, rec.Body.String())
		}
	}
}

// TestServiceAccountMayAlwaysDeny: a deny only makes things safer, so the limit never blocks it.
func TestServiceAccountMayAlwaysDeny(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 2)
	id := ob.held(t, "u-alice")
	if rec := ob.decideAs(t, "svc", id, approveForBob); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	if rec := ob.decideAs(t, "svc", id, `{"approve":false,"onBehalfOf":"carol"}`); rec.Code != http.StatusOK {
		t.Fatalf("deny: %d %s", rec.Code, rec.Body.String())
	}
	if req := ob.request(t, id); req.Status != StatusDenied {
		t.Fatalf("status %s, want denied", req.Status)
	}
}

// TestHeldRequestKeepsItsVoteLimit: lifting the limit on the rule does not loosen a request that
// is already waiting, and an update that leaves the setting out puts it back on.
func TestHeldRequestKeepsItsVoteLimit(t *testing.T) {
	ob := newOnBehalfFixture(t)
	rule := ob.rule(t, CategoryContainerRemove, 2)
	id := ob.held(t, "u-alice")
	off := false
	in := RuleInput{Category: rule.Category, RequiredApprovers: 2, ExpiryMinutes: 60, OneVotePerServiceAccount: &off}
	if r, err := ob.svc.UpdateRule(context.Background(), rule.ID, in); err != nil || r.OneVotePerServiceAccount {
		t.Fatalf("lifting the limit: %+v (%v)", r, err)
	}
	if rec := ob.decideAs(t, "svc", id, approveForBob); rec.Code != http.StatusOK {
		t.Fatalf("first: %d %s", rec.Code, rec.Body.String())
	}
	if rec := ob.decideAs(t, "svc", id, approveForCarol); reasonOf(t, rec) != "service_account_vote_limit" {
		t.Fatalf("a held request was loosened: %d %s", rec.Code, rec.Body.String())
	}
	in.OneVotePerServiceAccount = nil
	if r, err := ob.svc.UpdateRule(context.Background(), rule.ID, in); err != nil || !r.OneVotePerServiceAccount {
		t.Fatalf("an update without the setting: %+v (%v), want the limit back", r, err)
	}
}
