// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func policyProposal(requester, fingerprint string) approvalsc.Proposal {
	p := revealProposal(requester)
	p.Subject.Kind = "secret.policy"
	p.Subject.Fingerprint = fingerprint
	p.ApproverPermission = "secrets.manage_policy"
	return p
}

// TestSubjectProposeNeverReusesApprovedOrOtherChange: an open request is reused only while
// pending and only for the same change; an approved one, or one for another change, never is.
func TestSubjectProposeNeverReusesApprovedOrOtherChange(t *testing.T) {
	f := newFixture(t, allowAll{})
	ctx := context.Background()
	first, _, err := f.svc.Propose(ctx, policyProposal("alice", "fp-L1"))
	if err != nil {
		t.Fatal(err)
	}
	other, made, err := f.svc.Propose(ctx, policyProposal("alice", "fp-L2"))
	if err != nil || !made || other.ID == first.ID {
		t.Fatalf("a proposal for a different change reused %s (made=%v, %v)", first.ID, made, err)
	}
	if _, err := f.svc.Decide(ctx, first.ID, "bob", "bob", DecideInput{Approve: true}, allowPerm); err != nil {
		t.Fatal(err)
	}
	again, made, err := f.svc.Propose(ctx, policyProposal("alice", "fp-L1"))
	if err != nil || !made || again.ID == first.ID || again.Status != StatusPending {
		t.Fatalf("re-proposing after approval returned %s %s (made=%v, %v), want a new pending request", again.ID, again.Status, made, err)
	}
	subject := approvalsc.Subject{Kind: "secret.policy", ID: "sec1", Fingerprint: "fp-L2"}
	if err := f.svc.Redeem(ctx, first.ID, "alice", subject); !errors.Is(err, approvalsc.ErrNotRedeemable) {
		t.Fatalf("Redeem of the L1 approval for change L2 = %v, want ErrNotRedeemable", err)
	}
	subject.Fingerprint = "fp-L1"
	if err := f.svc.Redeem(ctx, first.ID, "alice", subject); err != nil {
		t.Fatalf("Redeem for the approved change = %v", err)
	}
}

// TestSubjectLapsedApprovalDoesNotBlockANewRequest: once the redeem window has passed, asking again
// queues a fresh request instead of handing back the dead approval.
func TestSubjectLapsedApprovalDoesNotBlockANewRequest(t *testing.T) {
	f := newFixture(t, allowAll{})
	ctx := context.Background()
	id := approvedSubject(t, f.svc)
	base := time.Now()
	f.svc.now = func() time.Time { return base.Add(20 * time.Minute) }
	fresh, made, err := f.svc.Propose(ctx, revealProposal("alice"))
	if err != nil || !made || fresh.ID == id || fresh.Status != StatusPending {
		t.Fatalf("asking again after a lapsed approval = %+v made=%v %v, want a new pending request", fresh, made, err)
	}
}

func TestSubjectProposeRejectsMalformedPrincipals(t *testing.T) {
	f := newFixture(t, allowAll{})
	for _, bad := range []string{"user:a,b", "group:x", "role:", "user: a", "nope"} {
		p := revealProposal("alice")
		p.ApproverPrincipals = []string{bad}
		if _, _, err := f.svc.Propose(context.Background(), p); !errors.Is(err, ErrInvalidRule) {
			t.Errorf("principal %q accepted: %v", bad, err)
		}
	}
}

// TestSecretDecisionRefusesAPIKeyCaller: a Bearer key cannot borrow a cookie's step-up.
func TestSecretDecisionRefusesAPIKeyCaller(t *testing.T) {
	f := newFixture(t, allowAll{})
	req, _, err := f.svc.Propose(context.Background(), revealProposal("alice"))
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{app: &router.AppDeps{}, svc: f.svc, sudo: func(*http.Request) (bool, error) { return true, nil }}
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	r = r.WithContext(rbac.WithAPIKey(r.Context(), &rbac.APIKeyPrincipal{}))
	if err := h.checkSubjectDecision(r, req.ID, false); !errors.Is(err, ErrSubjectSudoRequired) {
		t.Fatalf("decision through an API key = %v, want ErrSubjectSudoRequired", err)
	}
}

// TestSessionSudoNeedsTheApproversOwnSession: a step-up on someone else's session does not count.
func TestSessionSudoNeedsTheApproversOwnSession(t *testing.T) {
	f := newFixture(t, allowAll{})
	ctx := context.Background()
	for _, u := range []string{"alice", "bob"} {
		if _, err := f.db.Exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, u, u); err != nil {
			t.Fatal(err)
		}
	}
	authSvc := auth.NewService(f.db)
	aliceSession, err := authSvc.CreateSessionContext(ctx, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO sudo_windows (id, session_id, user_id, scope, method, expires_at, created_at)
		VALUES ('w1', ?, 'alice', ?, 'password', ?, ?)`, auth.SessionKey(aliceSession), auth.SudoScopeSecretsReveal,
		time.Now().Add(5*time.Minute).UTC().Format(time.RFC3339), time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	h := &Handler{app: &router.AppDeps{AuthService: authSvc}, svc: f.svc}
	call := func(as string) bool {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: aliceSession})
		r = r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: as, Username: as}))
		ok, err := h.sessionSudo(r)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !call("alice") {
		t.Fatal("alice's own stepped-up session was not accepted")
	}
	if call("bob") {
		t.Fatal("bob was credited with alice's step-up: the window must belong to the approver's own session")
	}
}

// TestDecideHandlerEnforcesStepUp drives HandleDecide itself: without a step-up the vote is refused
// and nothing is recorded.
func TestDecideHandlerEnforcesStepUp(t *testing.T) {
	f := newFixture(t, allowAll{})
	req, _, err := f.svc.Propose(context.Background(), revealProposal("alice"))
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{app: &router.AppDeps{AuditLog: audit.NewLogger(f.db, "s")}, svc: f.svc,
		sudo: func(*http.Request) (bool, error) { return false, nil }}
	mux := chi.NewRouter()
	mux.Post("/{id}/decide", h.HandleDecide)
	r := httptest.NewRequest(http.MethodPost, "/"+req.ID+"/decide", bytes.NewBufferString(`{"approve":true}`))
	r = r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: "system", Username: "system"}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("decide without a step-up = %d %s, want 403", rec.Code, rec.Body)
	}
	after, err := f.svc.Get(context.Background(), req.ID)
	if err != nil || after.Status != StatusPending || len(after.Decisions) != 0 {
		t.Fatalf("a refused decision changed the request: %+v (%v)", after, err)
	}
}
