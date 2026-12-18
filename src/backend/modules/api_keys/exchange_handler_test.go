// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func exchangeHandler(database *sql.DB) *Handler {
	return NewHandler(&router.AppDeps{
		DB:          database,
		RBACService: rbac.NewService(database),
		AuditLog:    audit.NewLogger(database, "test-secret"),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
}

func exchangeRequest(body string, principal *rbac.APIKeyPrincipal) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/api-keys/exchange", strings.NewReader(body))
	ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "user-1", Username: "carlo"})
	if principal != nil {
		ctx = rbac.WithAPIKey(ctx, principal)
	}
	return req.WithContext(ctx)
}

// TestHandleExchangeNeedsAKeyAndNeverAuditsTheSecret guards the route: a cookie session is
// refused, each refusal reaches the client as its own code, and the audit row names the
// parent and lifetime but never carries the new secret.
func TestHandleExchangeNeedsAKeyAndNeverAuditsTheSecret(t *testing.T) {
	database, svc := exchangeFixture(t)
	h := exchangeHandler(database)
	parent := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}})
	principal := &rbac.APIKeyPrincipal{KeyID: parent.ID, Name: parent.Name}

	rec := httptest.NewRecorder()
	h.HandleExchange(rec, exchangeRequest(`{}`, nil))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(ErrAPIKeyExchangeNeedsKey)) {
		t.Fatalf("session caller: %d %s, want 403 %s", rec.Code, rec.Body.String(), ErrAPIKeyExchangeNeedsKey)
	}

	for body, code := range map[string]string{
		`{"ttlMinutes":61}`:                string(ErrAPIKeyExchangeTTL),
		`{"scopes":["volumes.manage"]}`:    string(ErrAPIKeyExchangeExceedsParent),
		`{"allowedCidrs":["10.0.0.0/33"]}`: string(ErrAPIKeyCIDRInvalid),
	} {
		rec = httptest.NewRecorder()
		h.HandleExchange(rec, exchangeRequest(body, principal))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), code) {
			t.Errorf("%s: %d %s, want 400 %s", body, rec.Code, rec.Body.String(), code)
		}
	}

	rec = httptest.NewRecorder()
	h.HandleExchange(rec, exchangeRequest(``, principal))
	if rec.Code != http.StatusCreated {
		t.Fatalf("empty body: %d %s, want 201", rec.Code, rec.Body.String())
	}
	var envelope struct {
		Data CreateAPIKeyResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil || !strings.HasPrefix(envelope.Data.Key, keyPrefix) {
		t.Fatalf("response %s does not carry the new key (%v)", rec.Body.String(), err)
	}

	var details, entityID string
	if err := database.QueryRow(`SELECT COALESCE(details, ''), COALESCE(entity_id, '') FROM audit_logs WHERE action = 'exchange'`).Scan(&details, &entityID); err != nil {
		t.Fatalf("no exchange audit row: %v", err)
	}
	if entityID != envelope.Data.ID || !strings.Contains(details, "parent="+parent.ID) || !strings.Contains(details, "ttl_minutes=15") {
		t.Fatalf("audit row = %q / %q", entityID, details)
	}
	var leaked int
	if err := database.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE details LIKE ? OR entity_name LIKE ?`,
		"%"+envelope.Data.Key+"%", "%"+envelope.Data.Key+"%").Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("the secret reached the audit log (%d rows, %v)", leaked, err)
	}

	// The audit row carries the lifetime actually granted, not the one asked for.
	soon := time.Now().UTC().Add(5*time.Minute + 10*time.Second).Format(time.RFC3339)
	short := mustCreate(t, svc, &CreateAPIKeyInput{Name: "short", Scopes: []string{"stacks.view"}, ExpiresAt: &soon})
	rec = httptest.NewRecorder()
	h.HandleExchange(rec, exchangeRequest(`{"ttlMinutes":30}`, &rbac.APIKeyPrincipal{KeyID: short.ID}))
	if rec.Code != http.StatusCreated {
		t.Fatalf("capped exchange: %d %s", rec.Code, rec.Body.String())
	}
	var capped string
	if err := database.QueryRow(`SELECT details FROM audit_logs WHERE action = 'exchange' AND details LIKE ?`, "parent="+short.ID+"%").Scan(&capped); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(capped, "ttl_minutes=5 ") || !strings.Contains(capped, "requested_ttl_minutes=30") || !strings.Contains(capped, "expires_at="+soon) {
		t.Fatalf("capped audit details = %q, want the effective 5 minutes, the requested 30 and the expiry", capped)
	}

	// The per-parent cap reaches the client as 429 with its own code.
	rec = httptest.NewRecorder()
	if !h.writeKeyError(rec, exchangeRequest(``, nil), ErrExchangeTooMany) || rec.Code != http.StatusTooManyRequests ||
		!strings.Contains(rec.Body.String(), string(ErrAPIKeyExchangeTooMany)) {
		t.Fatalf("too many children: %d %s, want 429 %s", rec.Code, rec.Body.String(), ErrAPIKeyExchangeTooMany)
	}

	// The child itself cannot exchange.
	child := &rbac.APIKeyPrincipal{KeyID: envelope.Data.ID}
	rec = httptest.NewRecorder()
	h.HandleExchange(rec, exchangeRequest(`{}`, child))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(ErrAPIKeyExchangeNotAllowed)) {
		t.Fatalf("child exchange: %d %s, want 403 %s", rec.Code, rec.Body.String(), ErrAPIKeyExchangeNotAllowed)
	}
}
