// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// applyPolicySchema runs the secrets module's migrations 183 and 184 from their files.
func applyPolicySchema(t *testing.T, database *sql.DB) {
	t.Helper()
	applySecretsModuleSchema(t, database)
	raw, err := os.ReadFile(filepath.Join("..", "..", "modules", "secrets", "migrations", "184_secret_policies.sql"))
	if err != nil {
		t.Fatalf("reading migration 184: %v", err)
	}
	var lines []string
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "--") {
			lines = append(lines, line)
		}
	}
	if _, err := database.Exec(strings.Join(lines, "\n")); err != nil {
		t.Fatalf("applying migration 184: %v", err)
	}
}

// fakePort records proposals and answers Redeem with redeemErr. onRedeem runs after a successful
// redeem, to stand in for a write another admin makes in the same moment.
type fakePort struct {
	proposed  []ApprovalRequest
	redeemed  []string
	cancelled []string
	redeemErr error
	onRedeem  func()
	// expiresAt is the expiry the engine reports for every proposal; zero reports none.
	expiresAt time.Time
}

func (f *fakePort) Propose(_ context.Context, req ApprovalRequest) (ProposedApproval, error) {
	f.proposed = append(f.proposed, req)
	if len(f.proposed) == 1 {
		return ProposedApproval{ID: "appr-" + req.Kind, ExpiresAt: f.expiresAt}, nil
	}
	return ProposedApproval{ID: fmt.Sprintf("appr-%s-%d", req.Kind, len(f.proposed)), ExpiresAt: f.expiresAt}, nil
}

func (f *fakePort) Supersede(_ context.Context, id string, actor Actor, _ ApprovalSubject) error {
	f.cancelled = append(f.cancelled, id+":"+actor.ID)
	return nil
}

func (f *fakePort) Redeem(_ context.Context, id, requesterID string, s ApprovalSubject) error {
	if f.redeemErr != nil {
		return f.redeemErr
	}
	// Like the engine: an approval is spent only for the fingerprint it was proposed with.
	for i, p := range f.proposed {
		pid := "appr-" + p.Kind
		if i > 0 {
			pid = fmt.Sprintf("appr-%s-%d", p.Kind, i+1)
		}
		if pid == id && p.Fingerprint != s.Fingerprint {
			return ErrRevealApprovalInvalid
		}
	}
	if f.onRedeem != nil {
		defer f.onRedeem()
	}
	f.redeemed = append(f.redeemed, id+":"+requesterID+":"+s.Kind+"/"+s.ID)
	return nil
}

func (f *fakePort) Cancel(_ context.Context, id, requesterID string, _ ApprovalSubject) error {
	f.cancelled = append(f.cancelled, id+":"+requesterID)
	return nil
}

func policyFixture(t *testing.T, authz roleAuthz) (*Service, *sql.DB, *Secret) {
	t.Helper()
	svc, database := newTestService(t, authz)
	applyPolicySchema(t, database)
	return svc, database, createAs(t, svc, "DB_ROOT")
}

// createAs creates a global secret as admin, who holds secrets.manage_global in every fixture.
func createAs(t *testing.T, svc *Service, name string) *Secret {
	t.Helper()
	sec, _, err := svc.Create(context.Background(), "admin", "", CreateRequest{Name: name, Scope: ScopeGlobal, Value: "hunter2"})
	if err != nil {
		t.Fatalf("creating secret %s: %v", name, err)
	}
	return sec
}

var adminAuthz = roleAuthz{
	perms: map[string][]rbac.Permission{
		"admin": append(append([]rbac.Permission{}, everything...), PermSecretsManagePolicy),
		"user1": {rbac.PermSecretsView, permSecretsUse, rbac.PermSecretsReveal, PermSecretsApproveReveal, permApprovalsDecide},
		"user2": {rbac.PermSecretsView},
	},
	roles: map[string][]string{"user1": {"r-ops"}},
}

func TestPolicyOnlyNarrowsUse(t *testing.T) {
	svc, _, sec := policyFixture(t, adminAuthz)
	ctx := context.Background()
	if err := svc.writePolicy(ctx, sec.ID, "admin", PolicySpec{RevealMode: RevealModeDefault, RevealApprovers: 1, OnExpiry: OnExpiryWarn,
		UsePrincipals: []Principal{{Type: "user", ID: "user2"}, {Type: "role", ID: "r-ops"}}}, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.Authorize(ctx, AccessRequest{UserID: "user2", Secret: sec, Action: ActionUse}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("a listed principal without secrets.use = %v, want ErrAccessDenied: a policy never widens RBAC", err)
	}
	if err := svc.Authorize(ctx, AccessRequest{UserID: "user1", Secret: sec, Action: ActionUse}); err != nil {
		t.Fatalf("a role principal with secrets.use = %v, want allowed", err)
	}
	if err := svc.Authorize(ctx, AccessRequest{UserID: "admin", Secret: sec, Action: ActionUse}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("a secrets.use holder outside use_principals = %v, want ErrAccessDenied", err)
	}
}

func TestPolicyUseRefusalLooksLikeMissing(t *testing.T) {
	svc, _, sec := policyFixture(t, adminAuthz)
	ctx := signedIn(context.Background(), "admin")
	if err := svc.writePolicy(ctx, sec.ID, "admin", PolicySpec{RevealMode: RevealModeDefault, RevealApprovers: 1, OnExpiry: OnExpiryWarn,
		UsePrincipals: []Principal{{Type: "user", ID: "user1"}}}, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	err := svc.ApproveReferences(ctx, stackTarget, map[string]string{"K": "${secret:DB_ROOT}"}, nil)
	var denied *ReferenceDeniedError
	if !errors.As(err, &denied) || denied.Error() != (&ReferenceDeniedError{Field: "K", Name: "DB_ROOT"}).Error() {
		t.Fatalf("policy refusal = %v, want the same denial a missing secret gives", err)
	}
	missing := svc.ApproveReferences(ctx, stackTarget, map[string]string{"K": "${secret:NO_SUCH}"}, nil)
	if !errors.As(missing, &denied) || strings.ReplaceAll(err.Error(), "DB_ROOT", "NO_SUCH") != missing.Error() {
		t.Fatalf("missing = %v vs policy = %v: a probe must not tell them apart", missing, err)
	}
}

func TestPolicyGrandfatheredReferencesKeepResolving(t *testing.T) {
	svc, _, sec := policyFixture(t, adminAuthz)
	ctx := signedIn(context.Background(), "admin")
	fields := map[string]string{"PASSWORD": "${secret:DB_ROOT}"}
	if err := svc.ApproveReferences(ctx, stackTarget, fields, nil); err != nil {
		t.Fatalf("recording before the policy = %v", err)
	}
	if err := svc.writePolicy(ctx, sec.ID, "admin", PolicySpec{RevealMode: RevealModeDefault, RevealApprovers: 1, OnExpiry: OnExpiryWarn,
		UsePrincipals: []Principal{{Type: "user", ID: "user1"}}}, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.ApproveReferences(ctx, stackTarget, fields, fields); err != nil {
		t.Fatalf("re-saving the recorded reference = %v, want it kept", err)
	}
	got, err := svc.ResolveValue(context.Background(), "${secret:DB_ROOT}", ResolveScope{EnvironmentID: "envAAA", StackName: "web", ResourceType: "stack", ResourceID: "stk1"}, "PASSWORD")
	if err != nil || got != "hunter2" {
		t.Fatalf("resolving a grandfathered reference = %q, %v", got, err)
	}
}

func TestPolicyRevealNeverBeatsSolo(t *testing.T) {
	svc, _, sec := policyFixture(t, adminAuthz)
	ctx := context.Background()
	if err := svc.writePolicy(ctx, sec.ID, "admin", PolicySpec{RevealMode: RevealModeNever, RevealApprovers: 1, OnExpiry: OnExpiryWarn}, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthorizeReveal(ctx, &fakePort{}, "admin", sec, "appr"); !errors.Is(err, ErrRevealNever) {
		t.Fatalf("AuthorizeReveal of a never secret = %v, want ErrRevealNever", err)
	}
	if _, err := svc.Reveal(ctx, sec.ID); !errors.Is(err, ErrRevealNever) {
		t.Fatalf("Reveal of a never secret = %v, want ErrRevealNever: no path reads it", err)
	}
}

func TestPolicyTwoPersonRevealSpendsTheApproval(t *testing.T) {
	svc, _, sec := policyFixture(t, adminAuthz)
	ctx := context.Background()
	if err := svc.writePolicy(ctx, sec.ID, "admin", PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 1, OnExpiry: OnExpiryWarn}, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reveal(ctx, sec.ID); !errors.Is(err, ErrRevealApprovalRequired) {
		t.Fatalf("Reveal without a redeemed approval = %v, want ErrRevealApprovalRequired", err)
	}
	if _, err := svc.AuthorizeReveal(ctx, &fakePort{}, "admin", sec, ""); !errors.Is(err, ErrRevealApprovalRequired) {
		t.Fatalf("AuthorizeReveal with no approval id = %v", err)
	}
	if _, err := svc.AuthorizeReveal(ctx, nil, "admin", sec, "appr"); !errors.Is(err, ErrPolicyApprovalsUnavailable) {
		t.Fatalf("AuthorizeReveal with no approvals engine = %v, want it to fail closed", err)
	}
	if _, err := svc.AuthorizeReveal(ctx, &fakePort{redeemErr: ErrRevealApprovalInvalid}, "admin", sec, "appr"); !errors.Is(err, ErrRevealApprovalInvalid) {
		t.Fatalf("AuthorizeReveal with a spent approval = %v", err)
	}
	port := &fakePort{}
	rctx, err := svc.AuthorizeReveal(ctx, port, "admin", sec, "appr")
	if err != nil {
		t.Fatal(err)
	}
	if len(port.redeemed) != 1 || port.redeemed[0] != "appr:admin:secret.reveal/"+sec.ID {
		t.Fatalf("redeemed %v, want the approval bound to the requester and this secret", port.redeemed)
	}
	value, err := svc.Reveal(rctx, sec.ID)
	if err != nil || value != "hunter2" {
		t.Fatalf("Reveal after redeeming = %q, %v", value, err)
	}
	other := createAs(t, svc, "OTHER")
	if err := svc.writePolicy(ctx, other.ID, "admin", PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 1, OnExpiry: OnExpiryWarn}, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Reveal(rctx, other.ID); !errors.Is(err, ErrRevealApprovalRequired) {
		t.Fatalf("a redemption for one secret revealed another: %v", err)
	}
}

func TestPolicyRevealPrincipalsNarrowReveal(t *testing.T) {
	svc, _, sec := policyFixture(t, adminAuthz)
	ctx := context.Background()
	if err := svc.writePolicy(ctx, sec.ID, "admin", PolicySpec{RevealMode: RevealModeDefault, RevealApprovers: 1, OnExpiry: OnExpiryWarn,
		RevealPrincipals: []Principal{{Type: "user", ID: "user1"}}}, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.Authorize(ctx, AccessRequest{UserID: "admin", Secret: sec, Action: ActionReveal, RoleChecked: true}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("reveal outside reveal_principals = %v, want ErrAccessDenied", err)
	}
	if err := svc.Authorize(ctx, AccessRequest{UserID: "user1", Secret: sec, Action: ActionReveal, RoleChecked: true}); err != nil {
		t.Fatalf("reveal by a listed principal = %v", err)
	}
}

func TestPolicyExpiryBlockRefusesResolution(t *testing.T) {
	svc, database, sec := policyFixture(t, adminAuthz)
	ctx := signedIn(context.Background(), "admin")
	fields := map[string]string{"PASSWORD": "${secret:DB_ROOT}"}
	if err := svc.ApproveReferences(ctx, stackTarget, fields, nil); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if _, err := database.Exec("UPDATE secrets SET expires_at = ? WHERE id = ?", past, sec.ID); err != nil {
		t.Fatal(err)
	}
	scope := ResolveScope{EnvironmentID: "envAAA", StackName: "web", ResourceType: "stack", ResourceID: "stk1"}
	if _, err := svc.ResolveValue(ctx, "${secret:DB_ROOT}", scope, "PASSWORD"); err != nil {
		t.Fatalf("an expired secret under warn = %v, want it to resolve (warn only alerts)", err)
	}
	if err := svc.writePolicy(ctx, sec.ID, "admin", PolicySpec{RevealMode: RevealModeDefault, RevealApprovers: 1, OnExpiry: OnExpiryBlock}, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	_, err := svc.ResolveValue(ctx, "${secret:DB_ROOT}", scope, "PASSWORD")
	var expired *SecretExpiredError
	if !errors.As(err, &expired) || expired.Name != "DB_ROOT" || !strings.Contains(err.Error(), "DB_ROOT") {
		t.Fatalf("resolving an expired blocked secret = %v, want a SecretExpiredError naming it", err)
	}
	if err := svc.Authorize(ctx, AccessRequest{UserID: "admin", Secret: sec, Action: ActionUse}); !errors.Is(err, ErrAccessDenied) {
		t.Fatalf("a new reference to an expired blocked secret = %v, want refused", err)
	}
	refs, err := svc.LinkReferences(ctx, sec.ID)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM secret_references WHERE secret_id = ?", sec.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("references after expiry = %d (%v) %v; running workloads must be left alone", count, err, refs)
	}
}

func TestPolicyLooseningIsHeldForASecondPerson(t *testing.T) {
	svc, _, sec := policyFixture(t, adminAuthz)
	ctx := context.Background()
	port := &fakePort{}
	admin := Actor{ID: "admin", Name: "admin"}

	res, err := svc.SetPolicy(ctx, port, admin, sec, PolicySpec{RevealMode: RevealModeTwoPerson})
	if err != nil || !res.Applied {
		t.Fatalf("tightening to two-person = %+v, %v; want applied at once", res, err)
	}
	res, err = svc.SetPolicy(ctx, port, admin, sec, PolicySpec{RevealMode: RevealModeDefault})
	if err != nil || res.Applied || res.ApprovalID == "" {
		t.Fatalf("loosening = %+v, %v; want held with an approval id", res, err)
	}
	if len(port.proposed) != 1 || port.proposed[0].Kind != SubjectSecretPolicy || port.proposed[0].RequesterID != "admin" {
		t.Fatalf("proposed %+v, want one secret.policy approval", port.proposed)
	}
	for _, v := range port.proposed[0].Summary {
		if strings.Contains(v, "hunter2") {
			t.Fatal("an approval summary carries the secret's value")
		}
	}
	p, err := svc.PolicyOf(ctx, sec.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.RevealMode != RevealModeTwoPerson || p.Pending == nil || p.Pending.RevealMode != RevealModeDefault {
		t.Fatalf("policy while held = %+v, want two-person in force and default pending", p)
	}
	if _, err := svc.ApplyPendingPolicy(ctx, port, admin, sec, "wrong"); !errors.Is(err, ErrPolicyNotPending) {
		t.Fatalf("apply with another approval id = %v, want ErrPolicyNotPending", err)
	}
	if _, err := svc.ApplyPendingPolicy(ctx, &fakePort{redeemErr: ErrRevealApprovalInvalid}, admin, sec, res.ApprovalID); !errors.Is(err, ErrRevealApprovalInvalid) {
		t.Fatalf("apply with an unapproved id = %v, want refused", err)
	}
	if p, err := svc.PolicyOf(ctx, sec.ID); err != nil || p.RevealMode != RevealModeTwoPerson {
		t.Fatalf("a refused apply left the policy %+v (%v), want two-person", p, err)
	}
	applied, err := svc.ApplyPendingPolicy(ctx, port, admin, sec, res.ApprovalID)
	if err != nil || applied.RevealMode != RevealModeDefault || applied.Pending != nil {
		t.Fatalf("apply with the approved id = %+v, %v", applied, err)
	}
	if len(port.redeemed) != 1 || port.redeemed[0] != res.ApprovalID+":admin:secret.policy/"+sec.ID {
		t.Fatalf("redeemed %v", port.redeemed)
	}
}

func TestPolicyTwoPersonNeedsAnApproverAndAnEngine(t *testing.T) {
	lonely := roleAuthz{perms: map[string][]rbac.Permission{"admin": append(append([]rbac.Permission{}, everything...), PermSecretsManagePolicy)}}
	svc, _, sec := policyFixture(t, lonely)
	ctx := context.Background()
	admin := Actor{ID: "admin", Name: "admin"}
	if _, err := svc.SetPolicy(ctx, &fakePort{}, admin, sec, PolicySpec{RevealMode: RevealModeTwoPerson}); !errors.Is(err, ErrPolicyNoApprover) {
		t.Fatalf("two-person with nobody else to approve = %v, want ErrPolicyNoApprover", err)
	}
	if _, err := svc.SetPolicy(ctx, nil, admin, sec, PolicySpec{RevealMode: RevealModeTwoPerson}); !errors.Is(err, ErrPolicyApprovalsUnavailable) {
		t.Fatalf("two-person with no approvals engine = %v, want ErrPolicyApprovalsUnavailable", err)
	}
	svc2, _, sec2 := policyFixture(t, adminAuthz)
	if _, err := svc2.SetPolicy(ctx, &fakePort{}, admin, sec2, PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 2}); !errors.Is(err, ErrPolicyNoApprover) {
		t.Fatalf("two approvers with one candidate = %v, want ErrPolicyNoApprover", err)
	}
}

func TestLoosens(t *testing.T) {
	norm := func(s PolicySpec) PolicySpec {
		out, err := NormalizePolicy(s)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	two := norm(PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 2, UsePrincipals: []Principal{{Type: "role", ID: "a"}}, OnExpiry: OnExpiryBlock})
	for name, tc := range map[string]struct {
		next PolicySpec
		want bool
	}{
		"same":            {two, false},
		"never":           {norm(PolicySpec{RevealMode: RevealModeNever, UsePrincipals: two.UsePrincipals, OnExpiry: OnExpiryBlock}), false},
		"default":         {norm(PolicySpec{RevealMode: RevealModeDefault, UsePrincipals: two.UsePrincipals, OnExpiry: OnExpiryBlock}), true},
		"fewer approvers": {norm(PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 1, UsePrincipals: two.UsePrincipals, OnExpiry: OnExpiryBlock}), true},
		"more approvers":  {norm(PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 3, UsePrincipals: two.UsePrincipals, OnExpiry: OnExpiryBlock}), false},
		"drop use list":   {norm(PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 2, OnExpiry: OnExpiryBlock}), true},
		"add use entry":   {norm(PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 2, UsePrincipals: []Principal{{Type: "role", ID: "a"}, {Type: "user", ID: "b"}}, OnExpiry: OnExpiryBlock}), true},
		"warn":            {norm(PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 2, UsePrincipals: two.UsePrincipals, OnExpiry: OnExpiryWarn}), true},
		"narrow reveal":   {norm(PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 2, UsePrincipals: two.UsePrincipals, RevealPrincipals: []Principal{{Type: "user", ID: "x"}}, OnExpiry: OnExpiryBlock}), false},
	} {
		if got := Loosens(two, tc.next); got != tc.want {
			t.Errorf("%s: Loosens = %v, want %v", name, got, tc.want)
		}
	}
	for _, bad := range []PolicySpec{{RevealMode: "sometimes"}, {RevealMode: RevealModeTwoPerson, RevealApprovers: 4}, {OnExpiry: "panic"},
		{UsePrincipals: []Principal{{Type: "group", ID: "x"}}}, {UsePrincipals: []Principal{{Type: "user", ID: "a,b"}}}} {
		if _, err := NormalizePolicy(bad); !errors.Is(err, ErrPolicyInvalid) {
			t.Errorf("NormalizePolicy(%+v) = %v, want ErrPolicyInvalid", bad, err)
		}
	}
}

func TestPolicySummaryOnList(t *testing.T) {
	svc, _, sec := policyFixture(t, adminAuthz)
	ctx := context.Background()
	if err := svc.writePolicy(ctx, sec.ID, "admin", PolicySpec{RevealMode: RevealModeTwoPerson, RevealApprovers: 2, OnExpiry: OnExpiryWarn,
		RevealPrincipals: []Principal{{Type: "role", ID: "r-ops"}}}, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	items, _, err := svc.List(ctx, ListFilter{Lifecycle: true}, 1, 25)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Policy == nil || items[0].Policy.RevealMode != RevealModeTwoPerson ||
		items[0].Policy.RevealApprovers != 2 || items[0].Policy.RevealPrincipals != 1 {
		t.Fatalf("list row policy = %+v", items[0].Policy)
	}
}
