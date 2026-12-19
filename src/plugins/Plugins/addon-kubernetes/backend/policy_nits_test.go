// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// timeoutCluster spends the caller's context the moment applying failName starts, as a 30 s
// timeout would, and refuses every later call made with that spent context.
type timeoutCluster struct {
	*fakePolicyCluster
	failName string
	spend    context.CancelFunc
}

func (c *timeoutCluster) applyNetworkPolicy(ctx context.Context, ns, name string, body []byte, dryRun bool) ([]string, error) {
	if !dryRun && name == c.failName {
		c.spend()
		return nil, context.DeadlineExceeded
	}
	return c.fakePolicyCluster.applyNetworkPolicy(ctx, ns, name, body, dryRun)
}

func (c *timeoutCluster) deleteNetworkPolicy(ctx context.Context, ns, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return c.fakePolicyCluster.deleteNetworkPolicy(ctx, ns, name)
}

// TestPolicyRollbackSurvivesSpentContext: after the request's deadline passes mid-apply, the
// objects this attempt created are still deleted and the record is still marked failed.
func TestPolicyRollbackSurvivesSpentContext(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	h := newPolicyHarness(t, fake)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	tc := &timeoutCluster{fakePolicyCluster: fake, failName: packObjectName(packDenyEgress, 1), spend: cancel}
	h.svc.clients = func(context.Context, string) (policyCluster, string, string, error) { return tc, h.cluster, "", nil }
	req := denyReq("shop", packDenyEgress)
	req.PreviewToken = h.preview(t, req).Token
	if _, _, err := h.svc.Apply(ctx, h.cluster, "alice", req); err == nil {
		t.Fatal("apply with a spent context succeeded")
	}
	if len(fake.netpols) != 0 {
		t.Errorf("rollback left %d objects after the deadline passed", len(fake.netpols))
	}
	if a, _, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindNetpol); a.State != policyStateFailed {
		t.Errorf("record state = %q, want failed", a.State)
	}
}

// TestPolicyFailedReapplyKeepsLastGoodRecord: a re-apply that fails leaves the stored pack and
// templates as they were, notes the attempt separately, and a revert clears both.
func TestPolicyFailedReapplyKeepsLastGoodRecord(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	h := newPolicyHarness(t, fake)
	if rec, env := h.apply(t, denyReq("shop", packDenyEgress)); rec.Code != http.StatusOK {
		t.Fatalf("first apply = %d %q", rec.Code, env.Code)
	}
	fake.failApply = map[string]error{packObjectName(packDenyIngress, 1): errors.New("injected apply failure")}
	if rec, _ := h.apply(t, denyReq("shop", packDenyIngress)); rec.Code == http.StatusOK {
		t.Fatal("a failed re-apply answered 200")
	}
	a, found, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindNetpol)
	if !found || a.State != policyStateFailed {
		t.Fatalf("record = %+v found %v, want failed", a, found)
	}
	if a.Pack != packDenyEgress || len(a.Templates) != 1 || a.Templates[0].Pack != packDenyEgress {
		t.Errorf("last good record overwritten: pack %q templates %+v", a.Pack, a.Templates)
	}
	if a.Attempt == nil || !strings.Contains(a.Attempt.Pack, packDenyIngress) {
		t.Errorf("failed attempt not recorded: %+v", a.Attempt)
	}
	if rec, env := h.call(t, http.MethodPost, "/policies/revert", RevertRequest{Namespace: "shop", Kind: policyKindNetpol}); rec.Code != http.StatusOK {
		t.Fatalf("revert = %d %q", rec.Code, env.Code)
	}
	if len(fake.netpols) != 0 {
		t.Errorf("revert left %d objects", len(fake.netpols))
	}
}

// TestPolicyOverviewShowsStateNotDriftForFailedApply: a record whose apply failed is reported
// with its state and without drift, in the overview and in the alert's drift read.
func TestPolicyOverviewShowsStateNotDriftForFailedApply(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	fake.failApply = map[string]error{packObjectName(packDenyEgress, 1): errors.New("injected apply failure")}
	h := newPolicyHarness(t, fake)
	if rec, _ := h.apply(t, denyReq("shop", packDenyEgress)); rec.Code == http.StatusOK {
		t.Fatal("a failed apply answered 200")
	}
	h.svc.invalidate(h.cluster)
	o, err := h.svc.Overview(context.Background(), h.cluster, "")
	if err != nil {
		t.Fatal(err)
	}
	row := o.Namespaces[0]
	if row.State != policyStateFailed || len(row.Drift) != 0 {
		t.Errorf("row state %q drift %v, want failed and no drift", row.State, row.Drift)
	}
	drift, err := h.svc.Drift(context.Background(), h.cluster)
	if err != nil || len(drift["shop"]) != 0 {
		t.Errorf("drift read = %v %v, want none for a failed record", drift, err)
	}
}

// TestPolicyRevertAllDeletesDenyBeforeAllow: revert-all removes a deny object before the
// allow objects, whatever the names sort to.
func TestPolicyRevertAllDeletesDenyBeforeAllow(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	h := newPolicyHarness(t, fake)
	if rec, env := h.apply(t, PolicyRequest{Namespace: "shop", Pack: packSameNamespace}); rec.Code != http.StatusOK {
		t.Fatalf("apply same-namespace = %d %q", rec.Code, env.Code)
	}
	if rec, env := h.apply(t, denyReq("shop", packDenyIngress)); rec.Code != http.StatusOK {
		t.Fatalf("apply deny-ingress = %d %q", rec.Code, env.Code)
	}
	fake.deleted = nil
	if rec, env := h.call(t, http.MethodPost, "/policies/revert", RevertRequest{Namespace: "shop", Kind: policyKindNetpol}); rec.Code != http.StatusOK {
		t.Fatalf("revert = %d %q", rec.Code, env.Code)
	}
	if len(fake.deleted) < 2 {
		t.Fatalf("deleted %v", fake.deleted)
	}
	first := fake.deleted[0]
	if !strings.Contains(first, packDenyIngress) {
		t.Errorf("deleted order = %v, want the ingress deny first", fake.deleted)
	}
}

// TestPolicyNetpolBadParamsRefused: an apply whose parameters do not validate is refused
// before anything is recorded or written, rather than recorded with empty parameters.
func TestPolicyNetpolBadParamsRefused(t *testing.T) {
	fake := newFakePolicyCluster("shop")
	h := newPolicyHarness(t, fake)
	err := h.svc.applyNetpol(context.Background(), fake, h.cluster, "alice",
		PolicyRequest{Namespace: "shop", Pack: packFromNamespace, Params: map[string]string{"bogus": "x"}}, policyPlan{}, &PolicyApplied{})
	if err == nil {
		t.Fatal("bad params were accepted")
	}
	if _, found, _ := h.store.get(context.Background(), h.cluster, "shop", policyKindNetpol); found {
		t.Error("a record was written for refused params")
	}
}
