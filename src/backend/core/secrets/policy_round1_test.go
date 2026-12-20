// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

var adminSpec = append(append([]rbac.Permission{}, everything...), PermSecretsManagePolicy)

// twoAdmins lets admin and boss both set policies, and user1 approve reveals.
var twoAdmins = roleAuthz{perms: map[string][]rbac.Permission{
	"admin": adminSpec, "boss": adminSpec,
	"user1": {rbac.PermSecretsView, permSecretsUse, PermSecretsApproveReveal, permApprovalsDecide},
}}

func heldLoosening(t *testing.T, svc *Service, sec *Secret, port *fakePort) *PolicyResult {
	t.Helper()
	ctx := context.Background()
	admin := Actor{ID: "admin", Name: "admin"}
	if res, err := svc.SetPolicy(ctx, port, admin, sec, PolicySpec{RevealMode: RevealModeTwoPerson}); err != nil || !res.Applied {
		t.Fatalf("tighten = %+v %v", res, err)
	}
	if _, err := svc.SetPolicy(ctx, port, admin, sec, PolicySpec{RevealMode: RevealModeTwoPerson,
		RevealPrincipals: []Principal{{Type: "user", ID: "user1"}}, UsePrincipals: nil}); err != nil {
		t.Fatal(err)
	}
	// From two-person with no reveal list to one narrowed to user1 is a tightening; loosen instead.
	res, err := svc.SetPolicy(ctx, port, admin, sec, PolicySpec{RevealMode: RevealModeDefault})
	if err != nil || res.Applied {
		t.Fatalf("loosen = %+v %v, want held", res, err)
	}
	return res
}

// TestPolicyApplyRefusesAnApprovalForAnotherChange: the stored held change must be the one the
// approval was given for; swapping it under the same approval id applies nothing.
func TestPolicyApplyRefusesAnApprovalForAnotherChange(t *testing.T) {
	svc, _, sec := policyFixture(t, twoAdmins)
	ctx := context.Background()
	port := &fakePort{}
	held := heldLoosening(t, svc, sec, port)
	current, _, err := svc.loadPolicy(ctx, sec.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The row now asks for something else under the same approval id.
	other := PolicySpec{RevealMode: RevealModeDefault, RevealApprovers: 1, OnExpiry: OnExpiryWarn,
		UsePrincipals: []Principal{{Type: "role", ID: "everyone"}}}
	if err := svc.writePolicy(ctx, sec.ID, "admin", current.Spec(), &other, held.ApprovalID, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ApplyPendingPolicy(ctx, port, Actor{ID: "admin"}, sec, held.ApprovalID); !errors.Is(err, ErrRevealApprovalInvalid) {
		t.Fatalf("apply of a swapped held change = %v, want the approval refused", err)
	}
	if p, err := svc.PolicyOf(ctx, sec.ID); err != nil || p.RevealMode != RevealModeTwoPerson {
		t.Fatalf("policy is now %+v (%v), want two-person kept", p, err)
	}
}

// TestPolicyApplyIsACompareAndSwap: a tightening that lands while the loosening is being applied
// wins, and the apply answers ErrPolicyChanged instead of overwriting it.
func TestPolicyApplyIsACompareAndSwap(t *testing.T) {
	svc, _, sec := policyFixture(t, twoAdmins)
	ctx := context.Background()
	port := &fakePort{}
	held := heldLoosening(t, svc, sec, port)
	port.onRedeem = func() {
		res, err := svc.SetPolicy(ctx, port, Actor{ID: "boss", Name: "boss"}, sec, PolicySpec{RevealMode: RevealModeNever,
			RevealPrincipals: []Principal{{Type: "user", ID: "user1"}}})
		if err != nil || !res.Applied {
			t.Errorf("concurrent tighten = %+v %v", res, err)
		}
	}
	if _, err := svc.ApplyPendingPolicy(ctx, port, Actor{ID: "admin"}, sec, held.ApprovalID); !errors.Is(err, ErrPolicyChanged) {
		t.Fatalf("apply over a concurrent change = %v, want ErrPolicyChanged", err)
	}
	if p, err := svc.PolicyOf(ctx, sec.ID); err != nil || p.RevealMode != RevealModeNever {
		t.Fatalf("policy is %+v (%v), want the concurrent never kept", p, err)
	}
}

// TestPolicySupersededApprovalIsWithdrawnByTheReplacer: when someone else replaces a held change,
// the old approval is recorded as cancelled by that person, not by the one who asked for it.
func TestPolicySupersededApprovalIsWithdrawnByTheReplacer(t *testing.T) {
	svc, _, sec := policyFixture(t, twoAdmins)
	port := &fakePort{}
	held := heldLoosening(t, svc, sec, port)
	if res, err := svc.SetPolicy(context.Background(), port, Actor{ID: "boss", Name: "boss"}, sec, PolicySpec{RevealMode: RevealModeNever,
		RevealPrincipals: []Principal{{Type: "user", ID: "user1"}}}); err != nil || !res.Applied {
		t.Fatalf("tighten = %+v %v", res, err)
	}
	want := held.ApprovalID + ":boss"
	if !slices.Contains(port.cancelled, want) || slices.Contains(port.cancelled, held.ApprovalID+":admin") {
		t.Fatalf("cancelled %v, want only %s", port.cancelled, want)
	}
}

// TestReusedRequestReportsTheApprovalsOwnExpiry: the engine hands back an open request when the
// same change is asked for again; the answer carries that request's expiry, not a fresh 24 h.
func TestReusedRequestReportsTheApprovalsOwnExpiry(t *testing.T) {
	svc, _, sec := policyFixture(t, twoAdmins)
	lapses := time.Now().UTC().Add(3 * time.Hour).Truncate(time.Second)
	port := &fakePort{expiresAt: lapses}
	held := heldLoosening(t, svc, sec, port)
	if held.ExpiresAt != lapses.Format(time.RFC3339) {
		t.Fatalf("held loosening expiresAt = %s, want the approval's own %s", held.ExpiresAt, lapses.Format(time.RFC3339))
	}
	ctx := context.Background()
	if _, err := svc.SetPolicy(ctx, port, Actor{ID: "admin", Name: "admin"}, sec, PolicySpec{RevealMode: RevealModeTwoPerson}); err != nil {
		t.Fatal(err)
	}
	res, err := svc.RequestReveal(ctx, port, Actor{ID: "user1", Name: "user1"}, sec, "restore drill")
	if err != nil {
		t.Fatal(err)
	}
	if res.ExpiresAt != lapses.Format(time.RFC3339) {
		t.Fatalf("reveal request expiresAt = %s, want the approval's own %s", res.ExpiresAt, lapses.Format(time.RFC3339))
	}
}

// TestPolicyLockoutCountsOnlyApproveRevealHolders: a person with approvals.decide but without
// secrets.approve_reveal cannot approve, so they do not count.
func TestPolicyLockoutCountsOnlyApproveRevealHolders(t *testing.T) {
	authz := roleAuthz{perms: map[string][]rbac.Permission{
		"admin": adminSpec,
		"user1": {rbac.PermSecretsView, permApprovalsDecide},
	}}
	svc, _, sec := policyFixture(t, authz)
	if _, err := svc.SetPolicy(context.Background(), &fakePort{}, Actor{ID: "admin"}, sec, PolicySpec{RevealMode: RevealModeTwoPerson}); !errors.Is(err, ErrPolicyNoApprover) {
		t.Fatalf("two-person with only an approvals.decide holder = %v, want ErrPolicyNoApprover", err)
	}
}

// TestPolicyExpiryBlockCoversLinkedCredentials: an expired, blocked secret also refuses a linked
// credential read (registry and git logins) and a config link (workflows, channels, AI providers),
// naming the secret.
func TestPolicyExpiryBlockCoversLinkedCredentials(t *testing.T) {
	svc, database, sec := policyFixture(t, adminAuthz)
	ctx := context.Background()
	if _, err := database.Exec("UPDATE secrets SET expires_at = ? WHERE id = ?", "2020-01-01T00:00:00Z", sec.ID); err != nil {
		t.Fatal(err)
	}
	read := func() error {
		_, err := svc.ReadCredential(ctx, LinkTarget{Table: "registries", Field: "password", RowID: "r1"},
			sql.NullString{String: sec.ID, Valid: true}, "")
		return err
	}
	cfg := map[string]string{}
	if err := setConfigLinks(cfg, map[string]string{"token": sec.ID}); err != nil {
		t.Fatal(err)
	}
	links := func() error {
		_, err := svc.ResolveConfigLinks(ctx, LinkTarget{Table: "communication_channels", RowID: "c1"}, cfg)
		return err
	}
	if err := read(); err != nil {
		t.Fatalf("an expired secret under warn = %v, want it readable", err)
	}
	if err := links(); err != nil {
		t.Fatalf("an expired config link under warn = %v, want it readable", err)
	}
	if err := svc.writePolicy(ctx, sec.ID, "admin", PolicySpec{RevealMode: RevealModeDefault, RevealApprovers: 1, OnExpiry: OnExpiryBlock}, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{"ReadCredential": read, "ResolveConfigLinks": links} {
		var expired *SecretExpiredError
		if err := call(); !errors.As(err, &expired) || expired.Name != "DB_ROOT" {
			t.Errorf("%s of an expired blocked secret = %v, want a SecretExpiredError naming DB_ROOT", name, err)
		}
	}
}

// TestPolicyTighteningVoidsOlderRevealApprovals: a reveal approval is bound to the policy in force
// when it was asked; narrowing who may reveal afterwards makes it unredeemable.
func TestPolicyTighteningVoidsOlderRevealApprovals(t *testing.T) {
	svc, _, sec := policyFixture(t, twoAdmins)
	ctx := context.Background()
	port := &fakePort{}
	admin := Actor{ID: "admin", Name: "admin"}
	if _, err := svc.SetPolicy(ctx, port, admin, sec, PolicySpec{RevealMode: RevealModeTwoPerson}); err != nil {
		t.Fatal(err)
	}
	req, err := svc.RequestReveal(ctx, port, admin, sec, "restore drill, ticket 12")
	if err != nil {
		t.Fatal(err)
	}
	if res, err := svc.SetPolicy(ctx, port, Actor{ID: "boss", Name: "boss"}, sec, PolicySpec{RevealMode: RevealModeTwoPerson,
		RevealPrincipals: []Principal{{Type: "user", ID: "user1"}}}); err != nil || !res.Applied {
		t.Fatalf("tighten = %+v %v", res, err)
	}
	if _, err := svc.AuthorizeReveal(ctx, port, "admin", sec, req.ApprovalID); !errors.Is(err, ErrRevealApprovalInvalid) {
		t.Fatalf("reveal with an approval from before the tightening = %v, want ErrRevealApprovalInvalid", err)
	}
	fresh, err := svc.RequestReveal(ctx, port, admin, sec, "restore drill, ticket 12")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthorizeReveal(ctx, port, "admin", sec, fresh.ApprovalID); err != nil {
		t.Fatalf("reveal with an approval under the current policy = %v", err)
	}
}

// TestPolicySummaryNamesThePrincipals: the approver sees which principals change, not just counts.
func TestPolicySummaryNamesThePrincipals(t *testing.T) {
	label := PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 1, OnExpiry: OnExpiryWarn,
		RevealPrincipals: []Principal{{Type: "role", ID: "r-ops"}}}.Label()
	if !strings.Contains(label, "role:r-ops") || !strings.Contains(label, "use_principals=any") {
		t.Fatalf("label %q does not name the principals", label)
	}
}
