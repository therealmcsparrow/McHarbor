// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_providers

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// allowFirst grants the first n permission questions and refuses the rest, so a
// request can pass its checks and then fail in a later step.
type allowFirst struct {
	n     int64
	asked atomic.Int64
}

func (a *allowFirst) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return a.asked.Add(1) <= a.n, nil
}

// TestAIProviderUpdateAuditsStepsDoneBeforeALinkFails pins that the column
// writes and the links that did commit are audited when a later link step fails.
func TestAIProviderUpdateAuditsStepsDoneBeforeALinkFails(t *testing.T) {
	f := newLinkFixture(t)
	conn, err := f.svc.Create(f.ctx, "user1", CreateAIProviderInput{
		Name: "openai", ProviderType: "openai", APIKey: "own", AuthMethod: AuthMethodAPIKey,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Two checks in the plan, the first Link, then the second Link is refused.
	f.svc.WithAuthorizer(&allowFirst{n: 3})

	body, err := json.Marshal(UpdateAIProviderInput{
		APIKeySecretID: f.keySecret.ID,
		OAuth:          &AIProviderOAuthInput{ClientSecretSecretID: f.csSecret.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPut, "/api/ai-providers/"+conn.ID, strings.NewReader(string(body)))
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", conn.ID)
	ctx := context.WithValue(r.Context(), chi.RouteCtxKey, rc)
	ctx = context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: "user1", Username: "user1"})
	h := &Handler{
		app: &router.AppDeps{
			DB: f.db, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), AuditLog: audit.NewLogger(f.db, "k"),
		},
		svc: f.svc,
	}
	w := httptest.NewRecorder()
	h.HandleUpdate(w, r.WithContext(ctx))

	if w.Code != http.StatusForbidden {
		t.Fatalf("status %d (%s), want 403 from the refused second link", w.Code, w.Body.String())
	}
	count := func(action string) int {
		var n int
		if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = ? AND entity_id = ?`, action, conn.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count("ai_provider.credential_linked"); n != 1 {
		t.Errorf("credential_linked rows = %d, want 1 for the link that committed", n)
	}
	if n := count("ai_provider.updated"); n != 1 {
		t.Errorf("updated rows = %d, want 1 for the committed update", n)
	}
}
