// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestRegistryServiceWithoutAuthorizerRefusesLinks pins that a service built
// without an authorizer answers a link request with a refusal, not a nil
// dereference, and still reads and updates own values.
func TestRegistryServiceWithoutAuthorizerRefusesLinks(t *testing.T) {
	f := newLinkFixture(t)
	f.svc.vault = nil
	reg, err := f.svc.Create(f.context, "user1", CreateRegistryInput{Name: "plain", URL: "https://r.test", Password: "own"})
	if err != nil {
		t.Fatalf("own-value create without an authorizer: %v", err)
	}

	renamed := "renamed"
	if got, _, err := f.svc.Update(f.context, "user1", reg.ID, UpdateRegistryInput{Name: &renamed}); err != nil || got == nil || got.Name != renamed {
		t.Fatalf("own-value update without an authorizer = %v, %v", got, err)
	}
	if _, _, err := f.svc.Update(f.context, "user1", reg.ID, UpdateRegistryInput{PasswordSecretID: f.secret.ID}); !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("link update without an authorizer: err = %v", err)
	}
	if _, err := f.svc.Create(f.context, "user1", CreateRegistryInput{Name: "linked", URL: "https://r.test", PasswordSecretID: f.secret.ID}); !errors.Is(err, coresecrets.ErrLinkScopeDenied) {
		t.Fatalf("link create without an authorizer: err = %v", err)
	}
}

// TestRegistryUpdateAuditsLinkWhenALaterStepFails pins that a link committed
// before a failing column write still reaches the audit trail.
func TestRegistryUpdateAuditsLinkWhenALaterStepFails(t *testing.T) {
	f := newLinkFixture(t)
	plain, err := f.svc.Create(f.context, "user1", CreateRegistryInput{Name: "plain", URL: "https://r.test", Password: "own"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`CREATE TRIGGER no_url BEFORE UPDATE OF url ON registries
		BEGIN SELECT RAISE(ABORT, 'forced'); END`); err != nil {
		t.Fatal(err)
	}

	body := `{"passwordSecretId":"` + f.secret.ID + `","url":"https://other.test"}`
	r := httptest.NewRequest(http.MethodPut, "/api/registries/"+plain.ID, strings.NewReader(body))
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", plain.ID)
	ctx := context.WithValue(r.Context(), chi.RouteCtxKey, rc)
	ctx = context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: "user1", Username: "user1"})
	h := &Handler{
		app: &router.AppDeps{
			DB: f.db, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), AuditLog: audit.NewLogger(f.db, "k"),
		},
		service: f.svc,
	}
	w := httptest.NewRecorder()
	h.HandleUpdate(w, r.WithContext(ctx))

	if w.Code < 500 {
		t.Fatalf("status %d, want a server error from the failing step", w.Code)
	}
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'link_registry_password' AND entity_id = ?`, plain.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("link audit rows = %d, want 1 for a link that committed", n)
	}
}
