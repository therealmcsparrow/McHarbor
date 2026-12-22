// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/keyring"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/router"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
)

func handlerFor(f *fixture, stepUp bool) *Handler {
	app := &router.AppDeps{Logger: slog.Default(), AuditLog: audit.NewLogger(f.db, "test-secret")}
	h := NewHandler(app, f.svc)
	h.stepUp = func(*http.Request) bool { return stepUp }
	return h
}

func post(h http.HandlerFunc, body string, user bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/seal/x", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if user {
		r = r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "admin"}))
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

type envelopeBody struct {
	Success bool            `json:"success"`
	Code    string          `json:"code"`
	Data    json.RawMessage `json:"data"`
}

func decode(t *testing.T, w *httptest.ResponseRecorder) envelopeBody {
	t.Helper()
	var b envelopeBody
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
	return b
}

// TestUnsealRouteAuditsWithoutSecrets guards the pre-auth route: a wrong passphrase is a coded 400
// audited as seal.unseal_failed, the right one unseals and is audited, and no audit row ever carries
// the passphrase.
func TestUnsealRouteAuditsWithoutSecrets(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.boot(t, encryption.NewSealed())
	h := handlerFor(f, false)

	w := post(h.HandleUnseal, `{"passphrase":"`+pass2+`"}`, false)
	if w.Code != http.StatusBadRequest || decode(t, w).Code != string(core.ErrBadCredential) {
		t.Fatalf("wrong passphrase = %d %s", w.Code, w.Body.String())
	}
	w = post(h.HandleUnseal, `{"passphrase":"`+pass1+`"}`, false)
	if w.Code != http.StatusOK {
		t.Fatalf("right passphrase = %d %s", w.Code, w.Body.String())
	}
	w = post(h.HandleUnseal, `{"passphrase":"anything at all here"}`, false)
	if w.Code != http.StatusConflict || decode(t, w).Code != string(core.ErrAlreadyUnsealed) {
		t.Fatalf("unseal when unsealed = %d %s", w.Code, w.Body.String())
	}
	text := auditText(t, f)
	for _, action := range []string{core.ActionUnsealFailed, core.ActionUnsealed} {
		if !strings.Contains(text, action) {
			t.Errorf("audit has no %s row:\n%s", action, text)
		}
	}
	for _, secret := range []string{pass1, pass2, "horse", "MHR1-"} {
		if strings.Contains(text, secret) {
			t.Fatalf("an audit row carries secret material %q", secret)
		}
	}
}

// TestUnsealRouteLockoutAnswers429 guards the lockout's shape: 429 err.seal.locked with Retry-After
// and the time the next attempt is allowed.
func TestUnsealRouteLockoutAnswers429(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.boot(t, encryption.NewSealed())
	h := handlerFor(f, false)
	for range 10 {
		post(h.HandleUnseal, `{"passphrase":"`+pass2+`"}`, false)
	}
	w := post(h.HandleUnseal, `{"passphrase":"`+pass1+`"}`, false)
	if w.Code != http.StatusTooManyRequests || decode(t, w).Code != string(core.ErrLocked) || w.Header().Get("Retry-After") == "" {
		t.Fatalf("during the lockout = %d %q %s", w.Code, w.Header().Get("Retry-After"), w.Body.String())
	}
	var data lockData
	if err := json.Unmarshal(decode(t, w).Data, &data); err != nil {
		t.Fatal(err)
	}
	until, err := time.Parse(time.RFC3339, data.LockedUntil)
	if err != nil || !until.After(time.Now()) {
		t.Fatalf("lockedUntil = %q", data.LockedUntil)
	}
	if !strings.Contains(auditText(t, f), core.ActionLocked) {
		t.Fatal("the start of the lockout must be audited")
	}
}

// TestManageRoutesNeedStepUp guards every seal change: without a step-up window for seal.manage the
// change is refused with err.auth.sudo_required and nothing happens.
func TestManageRoutesNeedStepUp(t *testing.T) {
	f := newFixture(t)
	h := handlerFor(f, false)
	routes := map[string]http.HandlerFunc{
		"enable": h.HandleEnable, "disable": h.HandleDisable, "passphrase": h.HandlePassphrase,
		"seal": h.HandleSealNow, "reset": h.HandleReset, "settings": h.HandleSettings,
	}
	for name, route := range routes {
		w := post(route, `{"passphrase":"`+pass1+`"}`, true)
		if w.Code != http.StatusForbidden || decode(t, w).Code != string(i18n.ErrSudoRequired) {
			t.Errorf("%s without step-up = %d %s", name, w.Code, w.Body.String())
		}
	}
	if f.config(t).Enabled() {
		t.Fatal("a refused enable must change nothing")
	}
	w := post(handlerFor(f, true).HandleEnable, `{"passphrase":"`+pass1+`"}`, true)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "MHR1-") || w.Header().Get("Cache-Control") == "" {
		t.Fatalf("enable with step-up = %d %s", w.Code, w.Body.String())
	}
	if text := auditText(t, f); !strings.Contains(text, core.ActionEnabled) || strings.Contains(text, "MHR1-") || strings.Contains(text, pass1) {
		t.Fatalf("enable audit row missing or carrying secrets:\n%s", text)
	}
}

func TestStatusRouteIsPublicAndCarriesNoIDs(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	h := handlerFor(f, false)
	w := httptest.NewRecorder()
	h.HandleStatus(w, httptest.NewRequest(http.MethodGet, "/api/seal/status", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	cfg := f.config(t)
	if strings.Contains(w.Body.String(), cfg.SealID) || strings.Contains(w.Body.String(), f.dataDir) {
		t.Fatalf("the public status leaks the seal id or a path: %s", w.Body.String())
	}
}

// TestAdminUnsealRoutePassesTheLockoutAndAuditsTheUser guards I3 at the route: a signed-in user
// unseals during an anonymous lockout, and the row names the user and the envelope.
func TestAdminUnsealRoutePassesTheLockoutAndAuditsTheUser(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.boot(t, encryption.NewSealed())
	h := handlerFor(f, false)
	for range 10 {
		post(h.HandleUnseal, `{"passphrase":"`+pass2+`"}`, false)
	}
	if w := post(h.HandleUnseal, `{"passphrase":"`+pass1+`"}`, false); w.Code != http.StatusTooManyRequests {
		t.Fatalf("anonymous unseal during the lockout = %d", w.Code)
	}
	if w := post(h.HandleAdminUnseal, `{"passphrase":"`+pass1+`"}`, false); w.Code != http.StatusUnauthorized {
		t.Fatalf("the admin route without a user = %d", w.Code)
	}
	w := post(h.HandleAdminUnseal, `{"passphrase":"`+pass1+`"}`, true)
	if w.Code != http.StatusOK {
		t.Fatalf("admin unseal during the lockout = %d %s", w.Code, w.Body.String())
	}
	text := auditText(t, f)
	if !strings.Contains(text, core.ActionUnsealedByAdmin+" unsealed by admin") || !strings.Contains(text, "envelope ") {
		t.Fatalf("audit lacks the admin unseal row:\n%s", text)
	}
	if strings.Contains(text, pass1) {
		t.Fatal("an audit row carries the passphrase")
	}
}

func TestUserKeyIsPerUser(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	if userKey(r) != "" {
		t.Fatal("no user, no key")
	}
	r = r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: "u1"}))
	if userKey(r) != "user:u1" {
		t.Fatalf("userKey = %q", userKey(r))
	}
}

// TestDisableRefusalCarriesTheReport guards C1's answer: 409 err.seal.previous_master_needed with the
// reasons and the blocking column, so the panel can say where.
func TestDisableRefusalCarriesTheReport(t *testing.T) {
	f := newFixture(t)
	f.enable(t)
	f.ring.report = keyring.PreviousReport{Needed: true, Reasons: []string{"v1_values"}, BlockingColumn: "registries.password"}
	w := post(handlerFor(f, true).HandleDisable, `{"passphrase":"`+pass1+`","confirm":"DISABLE"}`, true)
	body := decode(t, w)
	if w.Code != http.StatusConflict || body.Code != string(core.ErrPreviousNeeded) || !strings.Contains(string(body.Data), "registries.password") {
		t.Fatalf("disable refusal = %d %s", w.Code, w.Body.String())
	}
}
