// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/config"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// spendOnce is an approvals engine whose approvals are all granted and each spendable once.
type spendOnce struct {
	proposed  []approvalsc.Proposal
	spent     map[string]bool
	cancelled []approvalsc.Subject
	onRedeem  func()
}

func (s *spendOnce) Propose(_ context.Context, p approvalsc.Proposal) (approvalsc.Proposed, error) {
	s.proposed = append(s.proposed, p)
	return approvalsc.Proposed{ID: "appr" + string(rune('0'+len(s.proposed)))}, nil
}

func (s *spendOnce) Supersede(_ context.Context, _, _, _ string, subject approvalsc.Subject) error {
	s.cancelled = append(s.cancelled, subject)
	return nil
}

func (s *spendOnce) Redeem(_ context.Context, id, requesterID string, subject approvalsc.Subject) error {
	if s.spent == nil {
		s.spent = map[string]bool{}
	}
	if s.spent[id] || requesterID != "user1" || !strings.HasPrefix(subject.Kind, "secret.") {
		return approvalsc.ErrNotRedeemable
	}
	s.spent[id] = true
	if s.onRedeem != nil {
		s.onRedeem()
	}
	return nil
}

// TestRevealPolicyErrorAtReadKeepsItsCode: a policy that turns to never between the approval being
// spent and the value being read answers 403 reveal_never, not a 500 with the generic code.
func TestRevealPolicyErrorAtReadKeepsItsCode(t *testing.T) {
	engine := &spendOnce{}
	f := policyVault(t, engine)
	sec := f.secret(t, "ROOT_PW")
	f.grants[rbac.PermSecretsReveal] = true
	if rec, body := f.do(t, http.MethodPut, "/"+sec.ID+"/policy", `{"revealMode":"two_person"}`); rec.Code != http.StatusOK {
		t.Fatalf("setting two_person = %d %v", rec.Code, body)
	}
	engine.onRedeem = func() { setRevealMode(t, f.db, sec.ID, "never") }
	rec, body := f.do(t, http.MethodPost, "/"+sec.ID+"/reveal", `{"reason":"needed for the restore drill","approvalId":"appr9"}`)
	if rec.Code != http.StatusForbidden || body["code"] != string(ErrSecretRevealNever) {
		t.Fatalf("reveal after the policy turned never = %d %v, want 403 reveal_never", rec.Code, body)
	}
}

func (s *spendOnce) Cancel(_ context.Context, _, _ string, subject approvalsc.Subject) error {
	s.cancelled = append(s.cancelled, subject)
	return nil
}

func policyVault(t *testing.T, engine approvalsc.Proposer) *vaultFixture {
	t.Helper()
	f := newVaultFixture(t)
	f.h.approvals = newApprovalPort(engine)
	seedApprover(t, f.db)
	f.mux.Get("/{id}/policy", f.h.HandleGetPolicy)
	f.mux.Put("/{id}/policy", f.h.HandlePutPolicy)
	f.mux.Post("/{id}/policy/apply", f.h.HandleApplyPolicy)
	f.mux.Post("/{id}/reveal-requests", f.h.HandleCreateRevealRequest)
	f.mux.Delete("/{id}/reveal-requests/{approvalId}", f.h.HandleCancelRevealRequest)
	return f
}

func TestRevealNeverBeatsSoloReveal(t *testing.T) {
	f := policyVault(t, &spendOnce{})
	sec := f.secret(t, "ROOT_PW")
	f.grants[rbac.PermSecretsManageGlobal] = true
	if err := f.h.settings.SetSoloReveal(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	if rec, body := f.do(t, http.MethodPut, "/"+sec.ID+"/policy", `{"revealMode":"never"}`); rec.Code != http.StatusOK {
		t.Fatalf("setting never = %d %v", rec.Code, body)
	}
	rec, body := f.do(t, http.MethodPost, "/"+sec.ID+"/reveal", `{"reason":"a solo admin wants to look"}`)
	if rec.Code != http.StatusForbidden || body["code"] != string(ErrSecretRevealNever) {
		t.Fatalf("solo reveal of a never secret = %d %v, want 403 reveal_never", rec.Code, body)
	}
	if strings.Contains(rec.Body.String(), "s3cr3t-value") {
		t.Fatal("the refusal carries the value")
	}
	if len(f.audits(t, coresecrets.RevealAuditAction)) != 0 {
		t.Fatal("a refused reveal wrote a reveal audit row")
	}
	denied := f.audits(t, "reveal_secret_denied")
	if len(denied) != 1 || denied[0]["details"] != "reason=policy_never" {
		t.Fatalf("denial audit = %v", denied)
	}
}

func TestTwoPersonRevealFlow(t *testing.T) {
	engine := &spendOnce{}
	f := policyVault(t, engine)
	sec := f.secret(t, "ROOT_PW")
	f.grants[rbac.PermSecretsReveal] = true
	if rec, body := f.do(t, http.MethodPut, "/"+sec.ID+"/policy", `{"revealMode":"two_person","revealApprovers":1}`); rec.Code != http.StatusOK {
		t.Fatalf("setting two_person = %d %v", rec.Code, body)
	}
	rec, body := f.do(t, http.MethodPost, "/"+sec.ID+"/reveal", `{"reason":"needed for the restore drill"}`)
	if rec.Code != http.StatusForbidden || body["code"] != string(ErrSecretRevealApprovalRequired) {
		t.Fatalf("reveal without an approval = %d %v, want 403 approval_required", rec.Code, body)
	}
	rec, body = f.do(t, http.MethodPost, "/"+sec.ID+"/reveal-requests", `{"reason":"needed for the restore drill"}`)
	data, _ := body["data"].(map[string]any)
	if rec.Code != http.StatusAccepted || data["approvalId"] != "appr1" || data["expiresAt"] == "" {
		t.Fatalf("reveal request = %d %v, want 202 with the approval id", rec.Code, body)
	}
	p := engine.proposed[0]
	if p.Subject.Kind != coresecrets.SubjectSecretReveal || p.ApproverPermission != string(PermSecretsApproveReveal) || p.RequesterID != "user1" {
		t.Fatalf("proposal = %+v", p)
	}
	for _, v := range p.Summary {
		if strings.Contains(v, "s3cr3t-value") {
			t.Fatal("the approval summary carries the value")
		}
	}
	rec, body = f.do(t, http.MethodPost, "/"+sec.ID+"/reveal", `{"reason":"needed for the restore drill","approvalId":"appr1"}`)
	data, _ = body["data"].(map[string]any)
	if rec.Code != http.StatusOK || data["value"] != "s3cr3t-value" {
		t.Fatalf("reveal with the approval = %d %v", rec.Code, body)
	}
	rows := f.audits(t, coresecrets.RevealAuditAction)
	if len(rows) != 1 || !strings.Contains(rows[0]["details"], "approval=appr1") {
		t.Fatalf("reveal audit = %v, want approval=appr1", rows)
	}
	rec, body = f.do(t, http.MethodPost, "/"+sec.ID+"/reveal", `{"reason":"needed for the restore drill","approvalId":"appr1"}`)
	if rec.Code != http.StatusConflict || body["code"] != string(ErrSecretRevealApprovalInvalid) {
		t.Fatalf("second reveal with one approval = %d %v, want 409: one approval gives one reveal", rec.Code, body)
	}
	if p.Summary["name"] != "ROOT_PW" {
		t.Fatalf("summary %v, want the secret under \"name\" (the approvals redactor masks a \"secret\" key)", p.Summary)
	}
	if rec, body := f.do(t, http.MethodDelete, "/"+sec.ID+"/reveal-requests/appr1", ""); rec.Code != http.StatusOK {
		t.Fatalf("cancel = %d %v", rec.Code, body)
	}
	if len(engine.cancelled) != 1 || engine.cancelled[0].Kind != coresecrets.SubjectSecretReveal || engine.cancelled[0].ID != sec.ID {
		t.Fatalf("cancel withdrew %+v, want only this secret's reveal request", engine.cancelled)
	}
	f.grants[rbac.PermSecretsReveal] = false
	if rec, _ := f.do(t, http.MethodDelete, "/"+sec.ID+"/reveal-requests/appr1", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("cancel without reveal authority = %d, want 403 from the reveal gate", rec.Code)
	}
	if len(f.audits(t, "secret.reveal_requested")) != 1 || len(f.audits(t, "secret.reveal_request_cancelled")) != 1 {
		t.Fatal("the request and its cancel were not audited")
	}
}

func TestTwoPersonFailsClosedWithoutApprovals(t *testing.T) {
	f := policyVault(t, nil)
	sec := f.secret(t, "ROOT_PW")
	f.grants[rbac.PermSecretsReveal] = true
	rec, body := f.do(t, http.MethodPut, "/"+sec.ID+"/policy", `{"revealMode":"two_person"}`)
	if rec.Code != http.StatusServiceUnavailable || body["code"] != string(ErrSecretPolicyApprovalsUnavailable) {
		t.Fatalf("two_person with no approvals module = %d %v", rec.Code, body)
	}
	seedTwoPerson(t, f.db, sec.ID)
	rec, body = f.do(t, http.MethodPost, "/"+sec.ID+"/reveal", `{"reason":"needed for the restore drill","approvalId":"x"}`)
	if rec.Code != http.StatusServiceUnavailable || body["code"] != string(ErrSecretPolicyApprovalsUnavailable) {
		t.Fatalf("existing two_person reveal with no approvals module = %d %v, want it to fail closed", rec.Code, body)
	}
}

func TestPolicyLooseningAnswers202ThenApplies(t *testing.T) {
	engine := &spendOnce{}
	f := policyVault(t, engine)
	sec := f.secret(t, "ROOT_PW")
	if rec, body := f.do(t, http.MethodPut, "/"+sec.ID+"/policy", `{"revealMode":"never"}`); rec.Code != http.StatusOK {
		t.Fatalf("tighten = %d %v", rec.Code, body)
	}
	rec, body := f.do(t, http.MethodPut, "/"+sec.ID+"/policy", `{"revealMode":"default"}`)
	data, _ := body["data"].(map[string]any)
	if rec.Code != http.StatusAccepted || data["approvalId"] != "appr1" || data["applied"] != false {
		t.Fatalf("loosen = %d %v, want 202 held", rec.Code, body)
	}
	if _, body := f.do(t, http.MethodGet, "/"+sec.ID+"/policy", ""); body["data"].(map[string]any)["revealMode"] != "never" {
		t.Fatalf("policy while held = %v, want never still in force", body)
	}
	if rec, body := f.do(t, http.MethodPost, "/"+sec.ID+"/policy/apply", `{"approvalId":"appr1"}`); rec.Code != http.StatusOK {
		t.Fatalf("apply = %d %v", rec.Code, body)
	}
	if _, body := f.do(t, http.MethodGet, "/"+sec.ID+"/policy", ""); body["data"].(map[string]any)["revealMode"] != "default" {
		t.Fatalf("policy after apply = %v", body)
	}
	for _, action := range []string{"secret.policy_changed", "secret.policy_loosen_requested", "secret.policy_loosened"} {
		if len(f.audits(t, action)) == 0 {
			t.Errorf("%s was not audited", action)
		}
	}
}

func TestPolicyRoutesAreGated(t *testing.T) {
	app := &router.AppDeps{Config: &config.Config{}, Logger: slog.Default()}
	Mount(app, nil)
	mux := chi.NewRouter()
	mux.Route("/api", func(r chi.Router) { app.MountProtectedRoutes(r) })
	want := map[string][]string{
		"GET /api/secrets/{id}/policy":                          {"secrets.view"},
		"PUT /api/secrets/{id}/policy":                          {"secrets.manage_policy"},
		"POST /api/secrets/{id}/policy/apply":                   {"secrets.manage_policy"},
		"POST /api/secrets/{id}/reveal-requests":                {"secrets.reveal", "secrets.manage_global"},
		"DELETE /api/secrets/{id}/reveal-requests/{approvalId}": {"secrets.reveal", "secrets.manage_global"},
		"POST /api/secrets/{id}/reveal":                         {"secrets.reveal", "secrets.manage_global"},
	}
	seen := map[string]bool{}
	for _, op := range app.Spec.Operations() {
		key := op.Method + " " + op.Path
		perms, ok := want[key]
		if !ok {
			continue
		}
		seen[key] = true
		if keys := op.PermissionKeys(); !slices.Equal(keys, perms) {
			t.Errorf("%s requires %v, want %v", key, keys, perms)
		}
	}
	for key := range want {
		if !seen[key] {
			t.Errorf("%s is not mounted", key)
		}
	}
}

func TestPolicyKeysAreRegisteredByTheModule(t *testing.T) {
	for _, key := range []rbac.Permission{PermSecretsManagePolicy, PermSecretsApproveReveal} {
		if owner := rbac.ModulePermissions.Owner(key); owner != "secrets" {
			t.Errorf("%s owner = %q, want secrets", key, owner)
		}
		if !slices.Contains(rbac.AllPermissions(), key) {
			t.Errorf("%s is not in AllPermissions()", key)
		}
		found := false
		for _, e := range rbac.CatalogSeed() {
			if e.Key == key {
				found = true
				if e.Scope != "environment" {
					t.Errorf("%s scope = %q, want environment", key, e.Scope)
				}
			}
		}
		if !found {
			t.Errorf("%s has no CatalogSeed entry", key)
		}
	}
}

// TestPolicyKeysMatchCore pins the module's route keys to the names core/secrets checks with.
func TestPolicyKeysMatchCore(t *testing.T) {
	if PermSecretsManagePolicy != coresecrets.PermSecretsManagePolicy || PermSecretsApproveReveal != coresecrets.PermSecretsApproveReveal {
		t.Fatal("the module's policy keys drifted from the ones core/secrets checks")
	}
}

func TestApprovalErrorsMapToVaultRefusals(t *testing.T) {
	if newApprovalPort(nil) != nil {
		t.Fatal("a nil proposer must give a nil port, so two-person rules fail closed")
	}
	for _, err := range []error{approvalsc.ErrNotRedeemable, approvalsc.ErrNotFound, approvalsc.ErrNotRequester} {
		if !errors.Is(mapApprovalErr(err), coresecrets.ErrRevealApprovalInvalid) {
			t.Errorf("%v does not map to ErrRevealApprovalInvalid", err)
		}
	}
	if !errors.Is(mapApprovalErr(approvalsc.ErrUnavailable), coresecrets.ErrPolicyApprovalsUnavailable) {
		t.Error("ErrUnavailable does not map to ErrPolicyApprovalsUnavailable")
	}
}
