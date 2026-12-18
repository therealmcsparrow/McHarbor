// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
)

func pushRouter(t *testing.T) (*chi.Mux, *pushHarness) {
	t.Helper()
	ph := newPushHarness(t)
	h := NewHandler(testAppDeps(ph.db))
	h.service.Close()
	h.service = ph.svc
	r := chi.NewRouter()
	r.Post("/webhooks/gitops/push", h.HandlePushWebhook)
	r.Get("/gitops/repos/{repoId}/push-deliveries", h.HandleListPushDeliveries)
	r.Put("/gitops/stacks/{name}/source", h.HandleSetStackSource)
	r.Delete("/gitops/stacks/{name}/source", h.HandleDeleteStackSource)
	r.Post("/gitops/repos/{repoId}/webhook-secret", h.HandleGenerateWebhookSecret)
	r.Delete("/gitops/repos/{repoId}/webhook-secret", h.HandleClearWebhookSecret)
	return r, ph
}

func doPush(r http.Handler, repo string, header http.Header, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/gitops/push?repo="+repo, strings.NewReader(body))
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestPushWebhookRouteStatuses(t *testing.T) {
	r, ph := pushRouter(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml"))

	if rec := doPush(r, "repo-1", githubHeaders(body, "wrong", "x1"), body); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad signature: %d, want 401", rec.Code)
	}
	if rec := doPush(r, "", githubHeaders(body, "s3cret", "x1"), body); rec.Code != http.StatusBadRequest {
		t.Fatalf("no repo: %d, want 400", rec.Code)
	}
	rec := doPush(r, "repo-1", githubHeaders(body, "s3cret", "x1"), body)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("signed push: %d %s, want 202", rec.Code, rec.Body)
	}
	var env struct {
		Data PushOutcome `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || len(env.Data.Stacks) != 1 || env.Data.Stacks[0] != "web" {
		t.Fatalf("body = %s (%v)", rec.Body, err)
	}
	if rec := doPush(r, "repo-1", githubHeaders(body, "s3cret", "x1"), body); rec.Code != http.StatusConflict {
		t.Fatalf("replay: %d, want 409", rec.Code)
	}
	garbage := "not json"
	if rec := doPush(r, "repo-1", githubHeaders(garbage, "s3cret", "x2"), garbage); rec.Code != http.StatusBadRequest {
		t.Fatalf("unreadable payload: %d, want 400", rec.Code)
	}
	ping := http.Header{"X-Github-Event": {"ping"}, "X-Hub-Signature-256": {signBody("s3cret", "{}")}}
	if rec := doPush(r, "repo-1", ping, "{}"); rec.Code != http.StatusOK {
		t.Fatalf("ping: %d, want 200 so the forge's delivery log stays green", rec.Code)
	}
	ph.results(t)
}

func withUser(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "op"}))
}

func putSource(r http.Handler, body string) *httptest.ResponseRecorder {
	req := withUser(httptest.NewRequest(http.MethodPut, "/gitops/stacks/web/source", strings.NewReader(body)))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestRedeployOnPushToggleNeedsStacksManage(t *testing.T) {
	r, ph := pushRouter(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", false)
	ph.svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "id-web"})
	base := `{"repoId":"repo-1","branch":"main","composePath":"stacks/web/compose.yml"`

	// Without a stacks.manage answer the toggle fails closed.
	if rec := putSource(r, base+`,"redeployOnPush":true}`); rec.Code != http.StatusForbidden {
		t.Fatalf("toggle without stacks.manage: %d %s, want 403", rec.Code, rec.Body)
	}
	if rec := putSource(r, base+`,"watchPaths":["a/**"]}`); rec.Code != http.StatusForbidden {
		t.Fatalf("watch paths without stacks.manage: %d, want 403", rec.Code)
	}
	if n := countRows(t, ph.db, `SELECT COUNT(*) FROM gitops_stack_sources WHERE redeploy_on_push = 1`); n != 0 {
		t.Fatal("a refused toggle was stored")
	}
	// An edit that leaves push settings alone needs only the gitops key the route carries.
	if rec := putSource(r, base+`}`); rec.Code != http.StatusOK {
		t.Fatalf("plain edit: %d %s, want 200", rec.Code, rec.Body)
	}
	if rec := putSource(r, base+`,"redeployOnPush":false}`); rec.Code != http.StatusOK {
		t.Fatalf("re-sending the unchanged value: %d, want 200", rec.Code)
	}

	allowed := true
	var asked []string
	ph.svc.SetStackPermission(func(_ context.Context, userID, envID, stack string) (bool, error) {
		asked = append(asked, userID+"/"+envID+"/"+stack)
		return allowed, nil
	})
	if rec := putSource(r, base+`,"redeployOnPush":true}`); rec.Code != http.StatusOK {
		t.Fatalf("toggle with stacks.manage: %d %s, want 200", rec.Code, rec.Body)
	}
	if len(asked) != 1 || asked[0] != "u1/env-1/web" {
		t.Fatalf("permission asked for %v, want the caller on the stack's environment", asked)
	}
	allowed = false
	if rec := putSource(r, base+`,"redeployOnPush":false}`); rec.Code != http.StatusForbidden {
		t.Fatalf("switching off without stacks.manage: %d, want 403", rec.Code)
	}
}

func TestListPushDeliveriesRouteNeedsASession(t *testing.T) {
	r, ph := pushRouter(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	req := httptest.NewRequest(http.MethodGet, "/gitops/repos/repo-1/push-deliveries", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d, want 401", rec.Code)
	}
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, withUser(req))
	if rec.Code != http.StatusOK {
		t.Fatalf("session: %d, want 200", rec.Code)
	}
}

func TestAcceptedPushIsAudited(t *testing.T) {
	_, ph := pushRouter(t)
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	h := NewHandler(testAppDeps(ph.db))
	h.service.Close()
	h.service = ph.svc
	h.app.AuditLog = audit.NewLogger(ph.db, "test-secret")
	r := chi.NewRouter()
	r.Post("/webhooks/gitops/push", h.HandlePushWebhook)
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml"))

	if rec := doPush(r, "repo-1", githubHeaders(body, "wrong", "a1"), body); rec.Code != http.StatusUnauthorized {
		t.Fatalf("refused push: %d", rec.Code)
	}
	if n := countRows(t, ph.db, `SELECT COUNT(*) FROM audit_logs WHERE action = 'gitops.push_received'`); n != 0 {
		t.Fatalf("a refused push was audited as received (%d rows)", n)
	}
	if rec := doPush(r, "repo-1", githubHeaders(body, "s3cret", "a2"), body); rec.Code != http.StatusAccepted {
		t.Fatalf("accepted push: %d %s", rec.Code, rec.Body)
	}
	ph.results(t)
	if n := countRows(t, ph.db, `SELECT COUNT(*) FROM audit_logs WHERE action = 'gitops.push_received' AND entity_id = 'repo-1'`); n != 1 {
		t.Fatalf("%d gitops.push_received rows, want 1", n)
	}
}
