// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func allowPerm(context.Context, string, string) (bool, error) { return true, nil }

func revealProposal(requester string) approvalsc.Proposal {
	return approvalsc.Proposal{
		Subject:            approvalsc.Subject{Kind: "secret.reveal", ID: "sec1", Name: "DB_ROOT", EnvironmentID: "env1"},
		RequesterID:        requester,
		RequesterName:      requester,
		Reason:             "rotate the replica by hand",
		RequiredApprovers:  1,
		ApproverPermission: "secrets.approve_reveal",
		RedeemWindow:       15 * time.Minute,
		Summary:            map[string]string{"secret": "DB_ROOT", "scope": "environment"},
	}
}

// approvedSubject proposes for alice and has bob approve it, returning the request id.
func approvedSubject(t *testing.T, svc *Service) string {
	t.Helper()
	ctx := context.Background()
	req, made, err := svc.Propose(ctx, revealProposal("alice"))
	if err != nil || !made {
		t.Fatalf("Propose = %v made=%v", err, made)
	}
	if req.Method != MethodSubject || req.Category != "secret.reveal" || req.Path != "subject:secret.reveal/sec1" {
		t.Fatalf("stored as %s %s %s", req.Method, req.Category, req.Path)
	}
	if _, err := svc.Decide(ctx, req.ID, "bob", "bob", DecideInput{Approve: true}, allowPerm); err != nil {
		t.Fatalf("Decide = %v", err)
	}
	return req.ID
}

func TestSubjectRedeemIsBoundToRequesterAndSubject(t *testing.T) {
	f := newFixture(t, allowAll{})
	ctx := context.Background()
	id := approvedSubject(t, f.svc)
	subject := approvalsc.Subject{Kind: "secret.reveal", ID: "sec1"}

	if err := f.svc.Redeem(ctx, id, "bob", subject); !errors.Is(err, approvalsc.ErrNotRedeemable) {
		t.Fatalf("Redeem by the approver = %v, want ErrNotRedeemable: an approval belongs to its requester", err)
	}
	if err := f.svc.Redeem(ctx, id, "alice", approvalsc.Subject{Kind: "secret.reveal", ID: "other"}); !errors.Is(err, approvalsc.ErrNotRedeemable) {
		t.Fatalf("Redeem for another secret = %v, want ErrNotRedeemable", err)
	}
	if err := f.svc.Redeem(ctx, id, "alice", approvalsc.Subject{Kind: "secret.policy", ID: "sec1"}); !errors.Is(err, approvalsc.ErrNotRedeemable) {
		t.Fatalf("Redeem as another kind = %v, want ErrNotRedeemable", err)
	}
	if err := f.svc.Redeem(ctx, id, "alice", subject); err != nil {
		t.Fatalf("Redeem by the requester = %v", err)
	}
	if err := f.svc.Redeem(ctx, id, "alice", subject); !errors.Is(err, approvalsc.ErrNotRedeemable) {
		t.Fatalf("second Redeem = %v, want ErrNotRedeemable: one approval gives one reveal", err)
	}
}

func TestSubjectRedeemExactlyOnceUnderRace(t *testing.T) {
	f := newFixture(t, allowAll{})
	// One connection: every redeem reads and writes in turn, so only the atomic UPDATE can stop a
	// second one, and no loser fails for a busy database instead of a refusal.
	f.db.SetMaxOpenConns(1)
	id := approvedSubject(t, f.svc)
	subject := approvalsc.Subject{Kind: "secret.reveal", ID: "sec1"}
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	var other []error
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := f.svc.Redeem(context.Background(), id, "alice", subject)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				wins++
			case !errors.Is(err, approvalsc.ErrNotRedeemable):
				other = append(other, err)
			}
		}()
	}
	wg.Wait()
	if wins != 1 || len(other) != 0 {
		t.Fatalf("%d concurrent redeems succeeded (want exactly 1); unexpected errors %v", wins, other)
	}
}

func TestSubjectRedeemWindowAndPending(t *testing.T) {
	f := newFixture(t, allowAll{})
	ctx := context.Background()
	subject := approvalsc.Subject{Kind: "secret.reveal", ID: "sec1"}

	pending, _, err := f.svc.Propose(ctx, revealProposal("carol"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Redeem(ctx, pending.ID, "carol", subject); !errors.Is(err, approvalsc.ErrNotRedeemable) {
		t.Fatalf("Redeem while pending = %v, want ErrNotRedeemable", err)
	}

	id := approvedSubject(t, f.svc)
	base := time.Now()
	f.svc.now = func() time.Time { return base.Add(16 * time.Minute) }
	if err := f.svc.Redeem(ctx, id, "alice", subject); !errors.Is(err, approvalsc.ErrNotRedeemable) {
		t.Fatalf("Redeem 16 minutes after approval = %v, want ErrNotRedeemable: the window is 15 minutes", err)
	}
}

func TestSubjectRequestIsNeverReplayed(t *testing.T) {
	f := newFixture(t, allowAll{})
	id := approvedSubject(t, f.svc)
	if _, _, err := f.svc.Claim(context.Background(), id, "alice"); !errors.Is(err, ErrSubjectRedeemOnly) {
		t.Fatalf("Claim of a subject request = %v, want ErrSubjectRedeemOnly: it has no route to replay", err)
	}
}

func TestSubjectApproverMustBeListed(t *testing.T) {
	f := newFixture(t, allowAll{})
	ctx := context.Background()
	f.svc.WithRoles(func(_ context.Context, userID, envID string) ([]string, error) {
		if userID == "dave" && envID == "env1" {
			return []string{"vault-keepers"}, nil
		}
		return nil, nil
	})
	p := revealProposal("alice")
	p.ApproverPrincipals = []string{"role:vault-keepers", "user:erin"}
	req, _, err := f.svc.Propose(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Decide(ctx, req.ID, "bob", "bob", DecideInput{Approve: true}, allowPerm); !errors.Is(err, ErrApproverNotListed) {
		t.Fatalf("Decide by an unlisted approver = %v, want ErrApproverNotListed", err)
	}
	if _, err := f.svc.Decide(ctx, req.ID, "dave", "dave", DecideInput{Approve: true}, allowPerm); err != nil {
		t.Fatalf("Decide by a listed role holder = %v", err)
	}
	if _, err := f.svc.Decide(ctx, req.ID, "alice", "alice", DecideInput{Approve: true}, allowPerm); !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("self-approval = %v, want ErrSelfApproval", err)
	}
}

func TestSecretSubjectDecisionNeedsStepUp(t *testing.T) {
	f := newFixture(t, allowAll{})
	req, _, err := f.svc.Propose(context.Background(), revealProposal("alice"))
	if err != nil {
		t.Fatal(err)
	}
	stepped := false
	h := &Handler{app: &router.AppDeps{}, svc: f.svc, sudo: func(*http.Request) (bool, error) { return stepped, nil }}
	r := httptest.NewRequest(http.MethodPost, "/api/approvals/"+req.ID+"/decide", nil)
	if err := h.checkSubjectDecision(r, req.ID, false); !errors.Is(err, ErrSubjectSudoRequired) {
		t.Fatalf("decision without a sudo window = %v, want ErrSubjectSudoRequired", err)
	}
	stepped = true
	if err := h.checkSubjectDecision(r, req.ID, false); err != nil {
		t.Fatalf("decision inside a sudo window = %v", err)
	}
	if err := h.checkSubjectDecision(r, req.ID, true); !errors.Is(err, ErrSubjectSudoRequired) {
		t.Fatalf("on-behalf decision of a secret request = %v, want ErrSubjectSudoRequired: a principal has no session", err)
	}
}

func TestSecretRevealIsNotAGuardedRoute(t *testing.T) {
	for _, g := range guardedRoutes {
		if strings.Contains(g.Pattern, "/secrets") && strings.Contains(g.Pattern, "reveal") {
			t.Fatalf("%s %s is a guarded route: a replayed reveal has no session for sudo and would hand the value to the executor", g.Method, g.Pattern)
		}
	}
	for _, path := range []string{"/secrets/x1/reveal", "/secrets/x1/reveal-requests", "/secrets/x1/policy", "/secrets/x1/policy/apply"} {
		if got, _ := matchRoute(http.MethodPost, path); got != nil {
			t.Fatalf("POST %s matched category %s; secret reveals and policies go through the subject Proposer only", path, got.Category)
		}
	}
}

func TestProposerAdapterMapsErrors(t *testing.T) {
	f := newFixture(t, allowAll{})
	var notified []string
	p := NewProposer(f.svc, func(r *Request) { notified = append(notified, r.ID) })
	ctx := context.Background()
	first, err := p.Propose(ctx, revealProposal("alice"))
	if err != nil {
		t.Fatal(err)
	}
	id := first.ID
	again, err := p.Propose(ctx, revealProposal("alice"))
	if err != nil || again.ID != id {
		t.Fatalf("repeat Propose = %q %v, want the open request %q", again.ID, err, id)
	}
	if len(notified) != 1 {
		t.Fatalf("approvers notified %d times, want once", len(notified))
	}
	subject := approvalsc.Subject{Kind: "secret.reveal", ID: "sec1"}
	if err := p.Cancel(ctx, id, "bob", subject); !errors.Is(err, approvalsc.ErrNotRequester) {
		t.Fatalf("Cancel by another user = %v, want ErrNotRequester", err)
	}
	if err := p.Cancel(ctx, "nope", "alice", subject); !errors.Is(err, approvalsc.ErrNotFound) {
		t.Fatalf("Cancel of an unknown id = %v, want ErrNotFound", err)
	}
	if err := p.Cancel(ctx, id, "alice", approvalsc.Subject{Kind: "secret.reveal", ID: "other"}); !errors.Is(err, approvalsc.ErrNotFound) {
		t.Fatalf("Cancel under another secret = %v, want ErrNotFound: a request is withdrawn only for its own subject", err)
	}
	if err := p.Cancel(ctx, id, "alice", subject); err != nil {
		t.Fatal(err)
	}
	if err := p.Redeem(ctx, id, "alice", approvalsc.Subject{Kind: "secret.reveal", ID: "sec1"}); !errors.Is(err, approvalsc.ErrNotRedeemable) {
		t.Fatalf("Redeem of a cancelled request = %v, want ErrNotRedeemable", err)
	}
}
