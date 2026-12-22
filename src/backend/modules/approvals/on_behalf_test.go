// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// onBehalfFixture wires the real HandleDecide and the real RBAC service over the gate
// fixture. Users are "u-<name>" with username "<name>": u-alice files requests, u-bob and
// u-carol are approvers, u-mallory holds nothing, svc is a service principal.
type onBehalfFixture struct {
	*fixture
	h    *Handler
	mux  http.Handler
	rbac *rbac.Service
}

func newOnBehalfFixture(t *testing.T) *onBehalfFixture {
	t.Helper()
	f := newFixture(t, allowAll{allowed: map[string]bool{"u-alice": true, "svc": true, "u-bob": true}})
	for _, u := range []struct{ id, name, kind string }{
		{"u-alice", "alice", "user"}, {"u-bob", "bob", "user"}, {"u-carol", "carol", "user"},
		{"u-mallory", "mallory", "user"}, {"svc", "svc", "service"}, {"svc2", "svc2", "service"},
	} {
		if _, err := f.db.Exec(`INSERT INTO users (id, username, password_hash, principal_kind) VALUES (?, ?, 'x', ?)`, u.id, u.name, u.kind); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range []string{"e1", "e2"} {
		if _, err := f.db.Exec(`INSERT INTO environments (id, name, connection_type, created_at, updated_at) VALUES (?, ?, 'agent', 'now', 'now')`, e, e); err != nil {
			t.Fatal(err)
		}
	}
	ob := &onBehalfFixture{fixture: f, rbac: rbac.NewService(f.db)}
	// svc holds the wildcard, so a test that refuses a named user proves the principal's own rights never stand in for the user's.
	ob.grant(t, "svc", `["*"]`, "")
	for _, u := range []string{"u-bob", "u-carol"} {
		ob.grant(t, u, `["approvals.decide","containers.manage"]`, "")
	}

	h := &Handler{
		app: &router.AppDeps{DB: f.db, Logger: slog.Default(), AuditLog: audit.NewLogger(f.db, "s"), Root: f.root, RBACService: ob.rbac},
		svc: f.svc, issuers: fakeIssuers{},
	}
	mux := chi.NewRouter()
	mux.Post("/api/approvals/{id}/decide", h.HandleDecide)
	ob.h, ob.mux = h, mux
	return ob
}

var roleSeq int

// grant gives user a role holding perms JSON, globally or on one environment.
func (ob *onBehalfFixture) grant(t *testing.T, user, perms, env string) {
	t.Helper()
	roleSeq++
	role := fmt.Sprintf("role-%s-%d", user, roleSeq)
	if _, err := ob.db.Exec(`INSERT INTO roles (id, name, permissions) VALUES (?, ?, ?)`, role, role, perms); err != nil {
		t.Fatal(err)
	}
	var e any
	if env != "" {
		e = env
	}
	if _, err := ob.db.Exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES (?, ?, ?, ?)`, "ur-"+role, user, role, e); err != nil {
		t.Fatal(err)
	}
	ob.rbac.InvalidateCache(user) // permissions are cached per user
}

// decideAs posts a decision as the user with id caller (username is the id without "u-").
func (ob *onBehalfFixture) decideAs(t *testing.T, caller, approvalID, body string) *httptest.ResponseRecorder {
	t.Helper()
	return ob.decideWithKey(t, caller, approvalID, body, nil)
}

func (ob *onBehalfFixture) decideWithKey(t *testing.T, caller, approvalID, body string, key *rbac.APIKeyPrincipal) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/approvals/"+approvalID+"/decide", strings.NewReader(body))
	ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: caller, Username: strings.TrimPrefix(caller, "u-")})
	if key != nil {
		ctx = rbac.WithAPIKey(ctx, key)
	}
	rec := httptest.NewRecorder()
	ob.mux.ServeHTTP(rec, req.WithContext(ctx))
	return rec
}

// held files a container removal as filer and returns the approval id.
func (ob *onBehalfFixture) held(t *testing.T, filer string) string {
	t.Helper()
	return heldID(t, ob.do(t, "DELETE", "/api/containers/c1?env=e1", filer, ""))
}

func reasonOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Data struct {
			Reason string `json:"reason"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("body %s: %v", rec.Body.String(), err)
	}
	return env.Data.Reason
}

func (ob *onBehalfFixture) request(t *testing.T, id string) *Request {
	t.Helper()
	req, err := ob.svc.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func (ob *onBehalfFixture) wantRefused(t *testing.T, rec *httptest.ResponseRecorder, id string, status int, reason string) {
	t.Helper()
	if rec.Code != status || reasonOf(t, rec) != reason {
		t.Fatalf("status %d reason %q, want %d %q: %s", rec.Code, reasonOf(t, rec), status, reason, rec.Body.String())
	}
	if req := ob.request(t, id); len(req.Decisions) != 0 || req.Status != StatusPending {
		t.Fatalf("a refused decision left a trace: %+v", req)
	}
}

func TestOnBehalfRefusedForPerson(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 1)
	id := ob.held(t, "u-alice")

	// bob holds every approver right himself, and still may not decide as carol.
	rec := ob.decideAs(t, "u-bob", id, `{"approve":true,"onBehalfOf":"carol"}`)
	ob.wantRefused(t, rec, id, http.StatusForbidden, "on_behalf_service_only")
}

func TestOnBehalfRequesterBlocked(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 1)
	id := ob.held(t, "u-alice")
	ob.grant(t, "u-alice", `["approvals.decide"]`, "")

	rec := ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"alice"}`)
	ob.wantRefused(t, rec, id, http.StatusForbidden, "separation_of_duties")
}

func TestOnBehalfNeedsUserPermission(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 1)
	id := ob.held(t, "u-alice")

	// No role at all.
	ob.wantRefused(t, ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"mallory"}`), id, http.StatusForbidden, "approver_permission")

	// The route needs approvals.decide too: holding only the rule's permission is not enough.
	ob.grant(t, "u-mallory", `["containers.manage"]`, "")
	ob.wantRefused(t, ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"mallory"}`), id, http.StatusForbidden, "approver_permission")
}

// The decide route needs approvals.decide whatever the rule's approver permission is, so a user
// holding only the rule's permission gets no vote through a principal either.
func TestOnBehalfNeedsApprovalsDecideAsWell(t *testing.T) {
	ob := newOnBehalfFixture(t)
	if _, err := ob.svc.CreateRule(context.Background(), RuleInput{Category: CategoryContainerRemove, RequiredApprovers: 1, ApproverPermission: "containers.manage", ExpiryMinutes: 60}, "admin"); err != nil {
		t.Fatal(err)
	}
	id := ob.held(t, "u-alice")
	ob.grant(t, "u-mallory", `["containers.manage"]`, "")
	ob.wantRefused(t, ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"mallory"}`), id, http.StatusForbidden, "approver_permission")
}

func TestOnBehalfNeedsApproverPermissionInRequestEnvironment(t *testing.T) {
	ob := newOnBehalfFixture(t)
	if _, err := ob.svc.CreateRule(context.Background(), RuleInput{Category: CategoryContainerRemove, RequiredApprovers: 1, ApproverPermission: "containers.manage", ExpiryMinutes: 60}, "admin"); err != nil {
		t.Fatal(err)
	}
	id := ob.held(t, "u-alice") // environment e1

	// mallory may decide approvals, and holds containers.manage only on e2.
	ob.grant(t, "u-mallory", `["approvals.decide"]`, "")
	ob.grant(t, "u-mallory", `["containers.manage"]`, "e2")
	ob.wantRefused(t, ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"mallory"}`), id, http.StatusForbidden, "approver_permission")

	ob.grant(t, "u-mallory", `["containers.manage"]`, "e1")
	if rec := ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"mallory"}`); rec.Code != http.StatusOK {
		t.Fatalf("with the permission on e1: %d %s", rec.Code, rec.Body.String())
	}
}

// The principal's key scopes still bound the decision: a key without the rule's approver
// permission cannot reach it through a user who holds it.
func TestOnBehalfStaysInsideKeyScopes(t *testing.T) {
	ob := newOnBehalfFixture(t)
	if _, err := ob.svc.CreateRule(context.Background(), RuleInput{Category: CategoryContainerRemove, RequiredApprovers: 1, ApproverPermission: "containers.manage", ExpiryMinutes: 60}, "admin"); err != nil {
		t.Fatal(err)
	}
	id := ob.held(t, "u-alice")

	narrow := &rbac.APIKeyPrincipal{KeyID: "k1", Scopes: []rbac.Permission{PermApprovalsDecide}}
	ob.wantRefused(t, ob.decideWithKey(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`, narrow), id, http.StatusForbidden, "approver_permission")

	wide := &rbac.APIKeyPrincipal{KeyID: "k2", Scopes: []rbac.Permission{PermApprovalsDecide, "containers.manage"}}
	if rec := ob.decideWithKey(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`, wide); rec.Code != http.StatusOK {
		t.Fatalf("key covering both: %d %s", rec.Code, rec.Body.String())
	}
}

// With the per-account limit lifted on the rule, two people may both vote through one principal.
func TestOnBehalfCountsAsDistinctApprover(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.unlimitedRule(t, 2)
	id := ob.held(t, "u-alice")

	rec := ob.decideAs(t, "svc", id, `{"approve":true,"note":"ok","onBehalfOf":"BOB"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("first: %d %s", rec.Code, rec.Body.String())
	}
	if req := ob.request(t, id); req.Status != StatusPending || req.ApprovalsCount != 1 {
		t.Fatalf("one approver of two: %+v", req)
	}
	if rec := ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"carol"}`); rec.Code != http.StatusOK {
		t.Fatalf("second: %d %s", rec.Code, rec.Body.String())
	}

	req := ob.request(t, id)
	if req.Status != StatusApproved || req.ApprovalsCount != 2 || len(req.Decisions) != 2 {
		t.Fatalf("two users through one principal: %+v", req)
	}
	got := map[string]Decision{}
	for _, d := range req.Decisions {
		got[d.ApproverID] = d
	}
	bob, carol := got["u-bob"], got["u-carol"]
	if bob.ApproverName != "bob" || bob.Via != "svc" || bob.ViaID != "svc" || carol.ApproverName != "carol" || carol.Via != "svc" {
		t.Fatalf("decidedBy and via: %+v %+v", bob, carol)
	}
	if bob.Note != "ok" {
		t.Fatalf("note lost: %+v", bob)
	}
}

func TestOnBehalfSameUserTwiceRefused(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 2)
	id := ob.held(t, "u-alice")

	if rec := ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`); rec.Code != http.StatusOK {
		t.Fatalf("first: %d %s", rec.Code, rec.Body.String())
	}
	rec := ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`)
	if rec.Code != http.StatusConflict || reasonOf(t, rec) != "already_decided" {
		t.Fatalf("same user again: %d %s", rec.Code, rec.Body.String())
	}
	// bob deciding for himself afterwards is the same vote.
	rec = ob.decideAs(t, "u-bob", id, `{"approve":true}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("bob directly after his proxied vote: %d %s", rec.Code, rec.Body.String())
	}
	if req := ob.request(t, id); req.ApprovalsCount != 1 || len(req.Decisions) != 1 {
		t.Fatalf("a repeat vote was counted: %+v", req)
	}
}

func TestOnBehalfUnknownUser(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 1)
	id := ob.held(t, "u-alice")

	for _, name := range []string{"nobody", "   ", "u-bob"} { // "u-bob" is an id, not a username
		body, err := json.Marshal(map[string]any{"approve": true, "onBehalfOf": name})
		if err != nil {
			t.Fatal(err)
		}
		ob.wantRefused(t, ob.decideAs(t, "svc", id, string(body)), id, http.StatusForbidden, "on_behalf_rejected")
	}
	// Another service principal is not a person to decide as, and neither is the caller itself.
	ob.wantRefused(t, ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"svc2"}`), id, http.StatusForbidden, "on_behalf_rejected")
	ob.wantRefused(t, ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"svc"}`), id, http.StatusForbidden, "on_behalf_rejected")
}

// A caller must not be able to tell which usernames exist, so every refusal to name a user answers
// alike; the reason that sets them apart is in the audit row, where a reviewer reads it.
func TestOnBehalfRejectionAnswersAlikeAndAuditsTheReason(t *testing.T) {
	cases := []struct {
		name, user, update, reason string
	}{
		{"unknown", "nobody", ``, "unknown_user"},
		{"not a person", "svc2", ``, "on_behalf_not_person"},
		{"inactive", "bob", `UPDATE users SET is_active = 0 WHERE id = 'u-bob'`, "on_behalf_user_unavailable"},
		{"disabled", "bob", `UPDATE users SET disabled_at = '2020-01-01T00:00:00Z' WHERE id = 'u-bob'`, "on_behalf_user_unavailable"},
		{"locked", "bob", `UPDATE users SET password_locked_until = '2999-01-01T00:00:00Z' WHERE id = 'u-bob'`, "on_behalf_user_unavailable"},
	}
	var first string
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ob := newOnBehalfFixture(t)
			ob.rule(t, CategoryContainerRemove, 1)
			id := ob.held(t, "u-alice")
			if c.update != "" {
				if _, err := ob.db.Exec(c.update); err != nil {
					t.Fatal(err)
				}
			}
			rec := ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"`+c.user+`"}`)
			ob.wantRefused(t, rec, id, http.StatusForbidden, "on_behalf_rejected")
			body := rec.Body.String()
			for _, leak := range []string{"unknown", "not_person", "unavailable", "inactive", "disabled", "locked"} {
				if strings.Contains(body, leak) {
					t.Errorf("the response says %q: %s", leak, body)
				}
			}
			var shape struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &shape); err != nil {
				t.Fatal(err)
			}
			if first == "" {
				first = shape.Code
			} else if shape.Code != first {
				t.Errorf("error code %q differs from the others (%q)", shape.Code, first)
			}
			got := ob.refusalDetails(t, id)
			if len(got) != 1 || !strings.Contains(got[0], "reason="+c.reason) {
				t.Fatalf("audit = %q, want the reason %q", got, c.reason)
			}
		})
	}
}

// How McHarbor marks an account that must not act: is_active = 0 (an admin or a SCIM sync
// disabled it), disabled_at set, or password_locked_until in the future (too many failed
// sign-ins). A lock that has run out no longer counts.
func TestOnBehalfRefusesUnavailableUsers(t *testing.T) {
	future := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	cases := []struct {
		name   string
		update string
		args   []any
		allow  bool
	}{
		{"inactive", `UPDATE users SET is_active = 0 WHERE id = 'u-bob'`, nil, false},
		{"disabled", `UPDATE users SET disabled_at = ? WHERE id = 'u-bob'`, []any{past}, false},
		{"locked", `UPDATE users SET password_locked_until = ? WHERE id = 'u-bob'`, []any{future}, false},
		{"unreadable lock", `UPDATE users SET password_locked_until = 'garbage' WHERE id = 'u-bob'`, nil, false},
		{"lock expired", `UPDATE users SET password_locked_until = ? WHERE id = 'u-bob'`, []any{past}, true},
		{"healthy", `UPDATE users SET is_active = 1 WHERE id = 'u-bob'`, nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ob := newOnBehalfFixture(t)
			ob.rule(t, CategoryContainerRemove, 1)
			id := ob.held(t, "u-alice")
			if _, err := ob.db.Exec(c.update, c.args...); err != nil {
				t.Fatal(err)
			}
			rec := ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`)
			if c.allow {
				if rec.Code != http.StatusOK {
					t.Fatalf("%s: %d %s, want 200", c.name, rec.Code, rec.Body.String())
				}
				return
			}
			ob.wantRefused(t, rec, id, http.StatusForbidden, "on_behalf_rejected")
		})
	}
}

// A service principal that names nobody decides as itself, exactly as before.
func TestServicePrincipalWithoutOnBehalfBehavesAsToday(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 1)

	// It cannot approve what it filed itself.
	own := ob.held(t, "svc")
	ob.wantRefused(t, ob.decideAs(t, "svc", own, `{"approve":true}`), own, http.StatusForbidden, "separation_of_duties")

	// It can decide someone else's request, recorded as itself with no via.
	other := ob.held(t, "u-alice")
	if rec := ob.decideAs(t, "svc", other, `{"approve":true}`); rec.Code != http.StatusOK {
		t.Fatalf("service principal deciding another's request: %d %s", rec.Code, rec.Body.String())
	}
	req := ob.request(t, other)
	if len(req.Decisions) != 1 || req.Decisions[0].ApproverID != "svc" || req.Decisions[0].Via != "" || req.Decisions[0].ViaID != "" {
		t.Fatalf("decision = %+v, want decided by svc with no via", req.Decisions)
	}
}

// A principal that raised a request cannot approve it by naming someone else: it would be both
// the requester and the hand that carries the approval.
func TestOnBehalfPrincipalCannotApproveOwnRequest(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 1)
	own := ob.held(t, "svc")

	ob.wantRefused(t, ob.decideAs(t, "svc", own, `{"approve":true,"onBehalfOf":"bob"}`), own, http.StatusForbidden, "separation_of_duties")
	ob.wantRefused(t, ob.decideAs(t, "svc", own, `{"approve":false,"onBehalfOf":"carol"}`), own, http.StatusForbidden, "separation_of_duties")
}

// The principal's own rights bound a decision it carries: key ∩ principal ∩ named user.
func TestOnBehalfPrincipalMustHoldApproverPermission(t *testing.T) {
	ob := newOnBehalfFixture(t)
	if _, err := ob.svc.CreateRule(context.Background(), RuleInput{Category: CategoryContainerRemove, RequiredApprovers: 1, ApproverPermission: "containers.manage", ExpiryMinutes: 60}, "admin"); err != nil {
		t.Fatal(err)
	}
	id := ob.held(t, "u-alice") // environment e1

	// The key scope and the named user both allow it; only the principal has lost its role.
	if _, err := ob.db.Exec(`DELETE FROM user_roles WHERE user_id = 'svc'`); err != nil {
		t.Fatal(err)
	}
	ob.rbac.InvalidateCache("svc")
	wide := &rbac.APIKeyPrincipal{KeyID: "k-wide", Scopes: []rbac.Permission{PermApprovalsDecide, "containers.manage"}}
	ob.wantRefused(t, ob.decideWithKey(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`, wide), id, http.StatusForbidden, "approver_permission")
	ob.wantRefused(t, ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`), id, http.StatusForbidden, "approver_permission")

	// Holding the permission on another environment is not holding it on the request's.
	ob.grant(t, "svc", `["containers.manage"]`, "e2")
	ob.wantRefused(t, ob.decideWithKey(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`, wide), id, http.StatusForbidden, "approver_permission")

	ob.grant(t, "svc", `["containers.manage"]`, "e1")
	if rec := ob.decideWithKey(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`, wide); rec.Code != http.StatusOK {
		t.Fatalf("principal holding the permission on e1: %d %s", rec.Code, rec.Body.String())
	}
}

// refusalDetails returns the details of every on-behalf refusal audited for the approval.
func (ob *onBehalfFixture) refusalDetails(t *testing.T, id string) []string {
	t.Helper()
	rows, err := ob.db.Query(`SELECT COALESCE(details, '') FROM audit_logs WHERE action = 'approval.on_behalf_refused' AND entity_id = ?`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Log(err)
		}
	}()
	var out []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (ob *onBehalfFixture) wantRefusalAudited(t *testing.T, id, reason, decidedBy, via string) {
	t.Helper()
	got := ob.refusalDetails(t, id)
	if len(got) != 1 {
		t.Fatalf("refusal audit rows = %d (%q), want 1", len(got), got)
	}
	for _, want := range []string{"reason=" + reason, fmt.Sprintf("decided_by=%q", decidedBy), fmt.Sprintf("via=%q", via)} {
		if !strings.Contains(got[0], want) {
			t.Fatalf("details %q lack %q", got[0], want)
		}
	}
}

// A refusal on the on-behalf path leaves a row naming both identities, so a reviewer can see who tried to vote as whom.
func TestOnBehalfDecisionRefusalsAreAudited(t *testing.T) {
	t.Run("requester is the named user", func(t *testing.T) {
		ob := newOnBehalfFixture(t)
		ob.rule(t, CategoryContainerRemove, 1)
		id := ob.held(t, "u-alice")
		ob.wantRefused(t, ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"alice"}`), id, http.StatusForbidden, "separation_of_duties")
		ob.wantRefusalAudited(t, id, "separation_of_duties", "alice", "svc")
	})
	t.Run("principal is the requester", func(t *testing.T) {
		ob := newOnBehalfFixture(t)
		ob.rule(t, CategoryContainerRemove, 1)
		id := ob.held(t, "svc")
		ob.wantRefused(t, ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`), id, http.StatusForbidden, "separation_of_duties")
		ob.wantRefusalAudited(t, id, "separation_of_duties", "bob", "svc")
	})
	t.Run("named user lacks the permission", func(t *testing.T) {
		ob := newOnBehalfFixture(t)
		ob.rule(t, CategoryContainerRemove, 1)
		id := ob.held(t, "u-alice")
		ob.wantRefused(t, ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"mallory"}`), id, http.StatusForbidden, "approver_permission")
		ob.wantRefusalAudited(t, id, "approver_permission", "mallory", "svc")
	})
	t.Run("already decided", func(t *testing.T) {
		ob := newOnBehalfFixture(t)
		ob.rule(t, CategoryContainerRemove, 2)
		id := ob.held(t, "u-alice")
		if rec := ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`); rec.Code != http.StatusOK {
			t.Fatalf("first: %d %s", rec.Code, rec.Body.String())
		}
		rec := ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`)
		if rec.Code != http.StatusConflict || reasonOf(t, rec) != "already_decided" {
			t.Fatalf("same user again: %d %s", rec.Code, rec.Body.String())
		}
		ob.wantRefusalAudited(t, id, "already_decided", "bob", "svc")
	})
	t.Run("a plain refusal is not an on-behalf refusal", func(t *testing.T) {
		ob := newOnBehalfFixture(t)
		ob.rule(t, CategoryContainerRemove, 1)
		id := ob.held(t, "u-alice")
		ob.wantRefused(t, ob.decideAs(t, "u-mallory", id, `{"approve":true}`), id, http.StatusForbidden, "approver_permission")
		if got := ob.refusalDetails(t, id); len(got) != 0 {
			t.Fatalf("a direct refusal was audited as on-behalf: %q", got)
		}
	})
}

// The audit detail is a record a reviewer reads field by field, so a free-text note cannot be allowed to pose as one.
func TestOnBehalfAuditNoteCannotSpoofFields(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.unlimitedRule(t, 2)
	id := ob.held(t, "u-alice")
	if rec := ob.decideAs(t, "svc", id, `{"approve":true,"note":"x via=evil decided_by=carol","onBehalfOf":"bob"}`); rec.Code != http.StatusOK {
		t.Fatalf("decide: %d %s", rec.Code, rec.Body.String())
	}
	if rec := ob.decideAs(t, "svc", id, `{"approve":true,"note":"line\nvia=evil","onBehalfOf":"carol"}`); rec.Code != http.StatusOK {
		t.Fatalf("decide: %d %s", rec.Code, rec.Body.String())
	}
	rows, err := ob.db.Query(`SELECT COALESCE(details, '') FROM audit_logs WHERE action = 'approval.approve' AND entity_id = ?`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Log(err)
		}
	}()
	n := 0
	for rows.Next() {
		var details string
		if err := rows.Scan(&details); err != nil {
			t.Fatal(err)
		}
		n++
		if strings.Contains(details, "\n") {
			t.Errorf("a newline in the note broke the audit line: %q", details)
		}
		if i := strings.Index(details, "via="); i < 0 || !strings.HasPrefix(details[i:], "via=svc") {
			t.Errorf("the first via= is not the principal's: %q", details)
		}
		if i := strings.Index(details, "decided_by="); i < 0 || (!strings.HasPrefix(details[i:], "decided_by=bob") && !strings.HasPrefix(details[i:], "decided_by=carol")) {
			t.Errorf("the first decided_by= is not an approver's: %q", details)
		}
		if strings.Contains(details, "note=x") || strings.Contains(details, "note=line") {
			t.Errorf("the note is not quoted: %q", details)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("approve audit rows = %d, want 2", n)
	}
}

// The double-vote check reads the decisions before the insert, so two concurrent votes both pass it;
// the table's UNIQUE (request_id, approver_id) is the last line and must read as a conflict, not a 500.
func TestDecideLosingTheDoubleVoteRaceIsAlreadyDecided(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 2)
	id := ob.held(t, "u-alice")
	raced := func(ctx context.Context, _, _ string) (bool, error) {
		_, err := ob.db.Exec(`INSERT INTO approval_decisions (id, request_id, approver_id, approver_name, decision, note)
			VALUES ('rival', ?, 'u-bob', 'bob', 'approve', '')`, id)
		return err == nil, err
	}
	_, err := ob.svc.Decide(context.Background(), id, "u-bob", "bob", DecideInput{Approve: true}, raced)
	if !errors.Is(err, ErrAlreadyDecided) {
		t.Fatalf("err = %v, want ErrAlreadyDecided", err)
	}
}

func TestOnBehalfDenyIsStoredWithVia(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 2)
	id := ob.held(t, "u-alice")
	if rec := ob.decideAs(t, "svc", id, `{"approve":false,"note":"no","onBehalfOf":"carol"}`); rec.Code != http.StatusOK {
		t.Fatalf("deny: %d %s", rec.Code, rec.Body.String())
	}
	req := ob.request(t, id)
	if req.Status != StatusDenied || len(req.Decisions) != 1 || req.Decisions[0].ApproverID != "u-carol" || req.Decisions[0].Via != "svc" || req.Decisions[0].Decision != "deny" {
		t.Fatalf("denied on behalf: %+v", req)
	}
}

func TestOnBehalfAuditNamesBothIdentities(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 1)
	id := ob.held(t, "u-alice")
	if rec := ob.decideAs(t, "svc", id, `{"approve":true,"onBehalfOf":"bob"}`); rec.Code != http.StatusOK {
		t.Fatalf("decide: %d %s", rec.Code, rec.Body.String())
	}
	var actor, details string
	err := ob.db.QueryRow(`SELECT COALESCE(user_id, ''), COALESCE(details, '') FROM audit_logs WHERE action = 'approval.approve' AND entity_id = ?`, id).Scan(&actor, &details)
	if err != nil {
		t.Fatalf("no approval.approve row: %v", err)
	}
	if actor != "svc" || !strings.Contains(details, "decided_by=bob") || !strings.Contains(details, "via=svc") {
		t.Fatalf("audit actor=%q details=%q, want the principal as actor and both names in the details", actor, details)
	}
}

func TestOnBehalfRefusalIsAudited(t *testing.T) {
	ob := newOnBehalfFixture(t)
	ob.rule(t, CategoryContainerRemove, 1)
	id := ob.held(t, "u-alice")
	ob.decideAs(t, "u-bob", id, `{"approve":true,"onBehalfOf":"carol"}`)
	var severity, details string
	err := ob.db.QueryRow(`SELECT severity, COALESCE(details, '') FROM audit_logs WHERE action = 'approval.on_behalf_refused' AND user_id = 'u-bob'`).Scan(&severity, &details)
	if err != nil {
		t.Fatalf("no approval.on_behalf_refused row: %v", err)
	}
	if severity != "warning" || !strings.Contains(details, "on_behalf_service_only") {
		t.Fatalf("severity %q details %q", severity, details)
	}
}
