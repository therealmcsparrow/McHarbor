// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

const (
	stepScope = "data_root.move"
	stepPath  = "/api/data-root/env-1/moves?env=env-1"
	stepBody  = `{"toRoot":"/srv/new"}`
)

func parking() approvalsc.Parking {
	return approvalsc.Parking{
		Scope: stepScope, Category: "data_root.move", RequesterID: "req", RequesterName: "req", APIKeyID: "key-1",
		EnvironmentID: "env-1", Method: http.MethodPost, Path: stepPath, RoutePattern: "/api/data-root/{envId}/moves",
		ResourceName: "/srv/new", Body: []byte(stepBody), ApproverPermission: stepScope,
	}
}

// asKey is a context of user "req" calling through API key keyID.
func asKey(user, keyID string) context.Context {
	ctx := context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: user, Username: user})
	return rbac.WithAPIKey(ctx, &rbac.APIKeyPrincipal{KeyID: keyID})
}

// approvedClaimedPark parks the call, approves it and claims it for "req", as execute does.
func approvedClaimedPark(t *testing.T, f *fixture) string {
	t.Helper()
	req, made, err := f.svc.ParkStepUp(context.Background(), parking())
	if err != nil || !made || req.StepUpScope != stepScope || req.Status != StatusPending {
		t.Fatalf("park = %+v made=%v err=%v", req, made, err)
	}
	if _, err := f.svc.Decide(context.Background(), req.ID, "boss", "boss", DecideInput{Approve: true}, yes); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.Claim(context.Background(), req.ID, "req"); err != nil {
		t.Fatal(err)
	}
	return req.ID
}

func TestParkStepUpStoresTheExactCallAndReusesAnOpenOne(t *testing.T) {
	f := newFixture(t, allowAll{})
	ctx := context.Background()
	first, made, err := f.svc.ParkStepUp(ctx, parking())
	if err != nil || !made {
		t.Fatalf("park: %v made=%v", err, made)
	}
	if first.RequiredApprovers != 1 || first.ApproverPermission != stepScope || first.Path != stepPath || first.RuleID != "" {
		t.Fatalf("parked = %+v", first)
	}
	again, made, err := f.svc.ParkStepUp(ctx, parking())
	if err != nil || made || again.ID != first.ID {
		t.Fatalf("a second identical call queued a second approval: %s vs %s (%v)", again.ID, first.ID, err)
	}
	if _, _, body, err := claimBody(f, first.ID); err == nil || body != "" {
		t.Fatal("a pending park could be claimed")
	}
	if bad := parking(); true {
		bad.Scope = ""
		if _, _, err := f.svc.ParkStepUp(ctx, bad); !errors.Is(err, ErrInvalidRule) {
			t.Fatalf("park without a scope = %v", err)
		}
	}
}

func claimBody(f *fixture, id string) (*Request, bool, string, error) {
	req, body, err := f.svc.Claim(context.Background(), id, "req")
	return req, err == nil, string(body), err
}

func TestStepUpReplayTokenIsSingleUseAndBound(t *testing.T) {
	f := newFixture(t, allowAll{})
	id := approvedClaimedPark(t, f)
	token, err := f.svc.ArmStepUpReplay(context.Background(), id, "req")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ArmStepUpReplay(context.Background(), id, "req"); !errors.Is(err, ErrStepUpNotArmed) {
		t.Fatalf("second arm = %v, want ErrStepUpNotArmed", err)
	}
	good := approvalsc.StepUpReplay{ApprovalID: id, Token: token}
	spend := func(ctx context.Context, m approvalsc.StepUpReplay, scope, method, path string) bool {
		t.Helper()
		ok, err := f.svc.ConsumeStepUpReplay(approvalsc.WithStepUpReplay(ctx, m), scope, method, path)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	for name, try := range map[string]func() bool{
		"no marker": func() bool {
			ok, err := f.svc.ConsumeStepUpReplay(asKey("req", "key-1"), stepScope, http.MethodPost, stepPath)
			return ok || err != nil
		},
		"tampered token": func() bool {
			return spend(asKey("req", "key-1"), approvalsc.StepUpReplay{ApprovalID: id, Token: token + "0"}, stepScope, http.MethodPost, stepPath)
		},
		"another approval": func() bool {
			return spend(asKey("req", "key-1"), approvalsc.StepUpReplay{ApprovalID: "other", Token: token}, stepScope, http.MethodPost, stepPath)
		},
		"another user": func() bool { return spend(asKey("mallory", "key-1"), good, stepScope, http.MethodPost, stepPath) },
		"another key":  func() bool { return spend(asKey("req", "key-2"), good, stepScope, http.MethodPost, stepPath) },
		"a session":    func() bool { return spend(asUser("req"), good, stepScope, http.MethodPost, stepPath) },
		"another path": func() bool {
			return spend(asKey("req", "key-1"), good, stepScope, http.MethodPost, "/api/data-root/env-2/moves?env=env-2")
		},
		"another method":  func() bool { return spend(asKey("req", "key-1"), good, stepScope, http.MethodDelete, stepPath) },
		"another step-up": func() bool { return spend(asKey("req", "key-1"), good, "secrets.reveal", http.MethodPost, stepPath) },
	} {
		if try() {
			t.Fatalf("%s spent the replay marker", name)
		}
	}
	if !spend(asKey("req", "key-1"), good, stepScope, http.MethodPost, stepPath) {
		t.Fatal("the armed replay did not spend")
	}
	if spend(asKey("req", "key-1"), good, stepScope, http.MethodPost, stepPath) {
		t.Fatal("the replay marker spent twice")
	}
}

func asUser(id string) context.Context {
	return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: id, Username: id})
}

func TestStepUpReplayTokenExpires(t *testing.T) {
	f := newFixture(t, allowAll{})
	now := time.Now().UTC()
	f.svc.now = func() time.Time { return now }
	id := approvedClaimedPark(t, f)
	token, err := f.svc.ArmStepUpReplay(context.Background(), id, "req")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(stepUpReplayTTL + time.Second)
	ok, err := f.svc.ConsumeStepUpReplay(approvalsc.WithStepUpReplay(asKey("req", "key-1"), approvalsc.StepUpReplay{ApprovalID: id, Token: token}), stepScope, http.MethodPost, stepPath)
	if err != nil || ok {
		t.Fatalf("an expired replay token spent: %v %v", ok, err)
	}
}

func TestStepUpParkApprovalNeedsTheApproversOwnStepUp(t *testing.T) {
	f := newFixture(t, allowAll{})
	req, _, err := f.svc.ParkStepUp(context.Background(), parking())
	if err != nil {
		t.Fatal(err)
	}
	var asked string
	stepped := false
	h := &Handler{app: &router.AppDeps{}, svc: f.svc, stepUpSudo: func(_ *http.Request, scope string) (bool, error) {
		asked = scope
		return stepped, nil
	}}
	r := httptest.NewRequest(http.MethodPost, "/api/approvals/"+req.ID+"/decide", nil).WithContext(asUser("boss"))
	if err := h.checkStepUpDecisionByID(r, req.ID, false, true); !errors.Is(err, ErrSubjectSudoRequired) || asked != stepScope {
		t.Fatalf("approve without a window = %v (scope asked %q)", err, asked)
	}
	if err := h.checkStepUpDecisionByID(r, req.ID, false, false); err != nil {
		t.Fatalf("a deny needs no step-up: %v", err)
	}
	stepped = true
	if err := h.checkStepUpDecisionByID(r, req.ID, false, true); err != nil {
		t.Fatalf("approve inside a window = %v", err)
	}
	if err := h.checkStepUpDecisionByID(r, req.ID, true, true); !errors.Is(err, ErrSubjectSudoRequired) {
		t.Fatalf("an on-behalf approval = %v: a service principal has no session to step up", err)
	}
	keyed := r.WithContext(rbac.WithAPIKey(r.Context(), &rbac.APIKeyPrincipal{KeyID: "k"}))
	if err := h.checkStepUpDecisionByID(keyed, req.ID, false, true); !errors.Is(err, ErrSubjectSudoRequired) {
		t.Fatalf("an API-key approval = %v: a key has no session to step up", err)
	}
}

// TestExecuteReplaysAStepUpParkExactlyOnce runs the real execute handler over a route that accepts a
// call only when its replay marker spends, the way the data-root routes do.
func TestExecuteReplaysAStepUpParkExactlyOnce(t *testing.T) {
	f := newFixture(t, allowAll{})
	var runs, refusals atomic.Int32
	var gotBody atomic.Value
	routes := chi.NewRouter()
	routes.Post("/api/data-root/{envId}/moves", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path + "?" + r.URL.RawQuery
		ok, err := approvalsc.ConsumeStepUpReplay(r.Context(), NewStepUpParker(f.svc, nil, nil), stepScope, r.Method, path)
		if err != nil || !ok {
			refusals.Add(1)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		// A second spend inside the same replay must fail too: the marker is single use.
		if again, err := approvalsc.ConsumeStepUpReplay(r.Context(), NewStepUpParker(f.svc, nil, nil), stepScope, r.Method, path); err != nil || again {
			t.Errorf("a second spend inside one replay = %v, %v; want false", again, err)
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		gotBody.Store(string(raw))
		runs.Add(1)
		w.WriteHeader(http.StatusAccepted)
	})
	h := &Handler{app: &router.AppDeps{Root: routes, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), AuditLog: audit.NewLogger(f.db, "s")}, svc: f.svc}
	api := chi.NewRouter()
	api.Post("/api/approvals/{id}/execute", h.HandleExecute)
	executeAs := func(id string, ctx context.Context) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/approvals/"+id+"/execute", nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}
	execute := func(id string) *httptest.ResponseRecorder { return executeAs(id, asKey("req", "key-1")) }

	req, _, err := f.svc.ParkStepUp(context.Background(), parking())
	if err != nil {
		t.Fatal(err)
	}
	if rec := execute(req.ID); rec.Code == http.StatusOK || runs.Load() != 0 {
		t.Fatalf("a pending park executed: %d runs=%d", rec.Code, runs.Load())
	}
	if _, err := f.svc.Decide(context.Background(), req.ID, "boss", "boss", DecideInput{Approve: true}, yes); err != nil {
		t.Fatal(err)
	}
	for name, ctx := range map[string]context.Context{"another key": asKey("req", "key-2"), "the requester's session": asUser("req")} {
		if rec := executeAs(req.ID, ctx); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "not_requester") {
			t.Fatalf("execute through %s = %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if still, err := f.svc.Get(context.Background(), req.ID); err != nil || still.Status != StatusApproved {
		t.Fatalf("a refused executor spent the approval: %+v %v", still, err)
	}
	rec := execute(req.ID)
	var out struct {
		Data ExecuteResult `json:"data"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil || out.Data.ResultStatus != http.StatusAccepted {
		t.Fatalf("execute = %d %s", rec.Code, rec.Body.String())
	}
	if runs.Load() != 1 || gotBody.Load() != stepBody {
		t.Fatalf("runs=%d body=%v, want one replay of the exact body", runs.Load(), gotBody.Load())
	}
	if rec := execute(req.ID); rec.Code == http.StatusOK || runs.Load() != 1 || !strings.Contains(rec.Body.String(), "already_executed") {
		t.Fatalf("a second execute: %d runs=%d %s", rec.Code, runs.Load(), rec.Body.String())
	}
	var actions []string
	rows, err := f.db.Query(`SELECT action, details FROM audit_logs WHERE entity_id = ? LIMIT 10`, req.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // test teardown
	for rows.Next() {
		var a, d string
		if err := rows.Scan(&a, &d); err != nil {
			t.Fatal(err)
		}
		actions = append(actions, a+" "+d)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 || !strings.Contains(actions[0], "approval.execute") || !strings.Contains(actions[0], "step_up_scope="+stepScope) {
		t.Fatalf("audit = %v, want one approval.execute naming the step-up scope", actions)
	}
	if refusals.Load() != 0 {
		t.Fatalf("refusals = %d", refusals.Load())
	}
}

func TestStepUpParkerAuditsAndNotifiesOnlyANewPark(t *testing.T) {
	f := newFixture(t, allowAll{})
	var audited, notified int
	p := NewStepUpParker(f.svc, func(*Request) { notified++ }, func(context.Context, *Request) { audited++ })
	first, err := p.Park(context.Background(), parking())
	if err != nil || !first.Created || first.ID == "" || first.RequiredApprovers != 1 {
		t.Fatalf("park = %+v %v", first, err)
	}
	second, err := p.Park(context.Background(), parking())
	if err != nil || second.Created || second.ID != first.ID {
		t.Fatalf("repeat park = %+v %v", second, err)
	}
	if audited != 1 || notified != 1 {
		t.Fatalf("audited=%d notified=%d, want 1 each", audited, notified)
	}
}

func TestStepUpParkApproverNeedsTheKeyGlobally(t *testing.T) {
	f := newFixture(t, allowAll{})
	for _, q := range []string{
		`INSERT INTO roles (id, name, permissions) VALUES ('mover', 'mover', '["containers.delete"]')`,
		`INSERT INTO users (id, username, password_hash) VALUES ('scoped', 'scoped', 'x'), ('global', 'global', 'x')`,
		`INSERT INTO environments (id, name, connection_type) VALUES ('env-1', 'env-1', 'tcp')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-1', 'scoped', 'mover', 'env-1')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-2', 'global', 'mover', NULL)`,
	} {
		if _, err := f.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// An environment-scoped key stands in for the approver key, so a grant at env-1 alone would pass
	// an environment check and must still be refused here.
	in := parking()
	in.ApproverPermission = string(rbac.PermContainersDelete)
	req, _, err := f.svc.ParkStepUp(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	h := &Handler{app: &router.AppDeps{RBACService: rbac.NewService(f.db)}, svc: f.svc,
		stepUpSudo: func(*http.Request, string) (bool, error) { return true, nil }}
	decide := func(user string) error {
		r := httptest.NewRequest(http.MethodPost, "/api/approvals/"+req.ID+"/decide", nil).WithContext(asUser(user))
		return h.checkStepUpDecisionByID(r, req.ID, false, true)
	}
	if err := decide("scoped"); !errors.Is(err, ErrApproverLacksPerm) {
		t.Fatalf("an approver holding the key only at env-1 = %v, want ErrApproverLacksPerm", err)
	}
	if err := decide("global"); err != nil {
		t.Fatalf("an approver holding the key globally = %v", err)
	}
}
