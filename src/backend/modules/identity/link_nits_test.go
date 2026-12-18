// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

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
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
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

// TestIdentityTypedConfigValueIsTrimmed pins that a client secret typed into the
// plugin form is stored without the whitespace around it.
func TestIdentityTypedConfigValueIsTrimmed(t *testing.T) {
	f, svc := newLinkFixture(t)
	p := f.linkedProvider(t)

	if _, _, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{Config: map[string]string{"client_secret": "  padded  "}}); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, err := f.sentSecret(t, p.ID)
	if err != nil || got != "padded" {
		t.Fatalf("stored client secret = %q (%v), want padded without its whitespace", got, err)
	}
}

// TestIdentityBrokenConfigLinkDetailCarriesNoErrorText pins that the connection
// test step names the broken field and secret id but never the raw error text.
func TestIdentityBrokenConfigLinkDetailCarriesNoErrorText(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)
	mustExec(t, svc.db, "PRAGMA foreign_keys = OFF")
	mustExec(t, svc.db, "DELETE FROM secrets WHERE id = ?", f.secret.ID)
	mustExec(t, svc.db, "UPDATE identity_providers SET enabled = 1 WHERE id = ?", p.ID)

	_, cfgErr := f.sentConfig(t, p.ID)
	if cfgErr == nil {
		t.Fatal("the broken link did not fail the config build")
	}
	result, err := svc.TestConnectionSteps(f.ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	var detail string
	for _, step := range result.Steps {
		if step.Name == "configuration" {
			detail = step.Detail
		}
	}
	if strings.Contains(detail, cfgErr.Error()) {
		t.Errorf("step detail carries the error text: %q", detail)
	}
	if !strings.Contains(detail, "bind_password") || !strings.Contains(detail, f.secret.ID) {
		t.Errorf("step detail %q should name the field and the secret id", detail)
	}
}

// TestIdentityMalformedConfigLinksShowOneBrokenField pins that a bad entry in the
// stored links marks that field broken without failing the provider view.
func TestIdentityMalformedConfigLinksShowOneBrokenField(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)
	raw, err := json.Marshal(map[string]string{
		"host":                     "ldap.test",
		coresecrets.ConfigLinksKey: `{"bind_password": "` + f.secret.ID + `", "api_token": 5}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, svc.db, "UPDATE identity_providers SET config = ? WHERE id = ?", string(raw), p.ID)

	got, err := svc.ByID(f.ctx, p.ID)
	if err != nil || got == nil {
		t.Fatalf("a malformed link entry failed the view: %v", err)
	}
	if bind := got.ConfigLinks["bind_password"]; bind.Missing || bind.SecretID != f.secret.ID {
		t.Errorf("the intact link = %+v", bind)
	}
	if token, ok := got.ConfigLinks["api_token"]; !ok || !token.Missing {
		t.Errorf("the malformed link = %+v (present %v), want Missing", token, ok)
	}
}

// TestIdentityUpdateRetriesWhenAConfigSaveLandsMidUpdate pins the retry path: a
// config save committed between the update's read and its write fails the first
// attempt as busy, and the retry merges over the newer config instead of
// overwriting it.
func TestIdentityUpdateRetriesWhenAConfigSaveLandsMidUpdate(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)
	calls := 0
	afterStoredConfigRead = func() {
		calls++
		if calls == 1 {
			raw, err := json.Marshal(map[string]string{"host": "ldap.test", "extra": "newer"})
			if err != nil {
				t.Error(err)
				return
			}
			if _, err := svc.db.Exec("UPDATE identity_providers SET config = ? WHERE id = ?", string(raw), p.ID); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(func() { afterStoredConfigRead = nil })

	if _, _, err := svc.Update(f.ctx, "user1", p.ID, UpdateProviderInput{Config: map[string]string{"host": "ldap2.test"}}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if calls != 2 {
		t.Errorf("read ran %d times, want 2 (busy, then the retry)", calls)
	}
	stored := f.storedConfig(t, p.ID)
	if stored["host"] != "ldap2.test" || stored["extra"] != "newer" {
		t.Errorf("stored config = %v, want the edit merged over the concurrent save", stored)
	}
}

// TestIdentityBrokenLinkLabelsAreReadable pins that a malformed link entry is
// named sensibly in the test report, never as "field ()".
func TestIdentityBrokenLinkLabelsAreReadable(t *testing.T) {
	f, svc := ldapFixture(t)
	p := f.ldapProvider(t, f.secret.ID)
	rt := func(links string) runtimeProvider {
		raw, err := json.Marshal(map[string]string{coresecrets.ConfigLinksKey: links})
		if err != nil {
			t.Fatal(err)
		}
		mustExec(t, svc.db, "UPDATE identity_providers SET config = ? WHERE id = ?", string(raw), p.ID)
		provider, err := svc.loadRuntimeProvider(f.ctx, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		return provider
	}

	got := strings.Join(svc.brokenConfigLinks(f.ctx, rt(`{"api_token": 5}`)), ",")
	if got != "api_token (unreadable link)" {
		t.Errorf("malformed entry label = %q", got)
	}
	got = strings.Join(svc.brokenConfigLinks(f.ctx, rt(`not json`)), ",")
	if strings.Contains(got, "()") || !strings.Contains(got, "unreadable") {
		t.Errorf("unparseable list label = %q", got)
	}
}

// TestIdentityUpdateAuditsWritesDoneBeforeALinkFails pins that an update whose
// column writes committed is audited even though its client-secret link failed.
func TestIdentityUpdateAuditsWritesDoneBeforeALinkFails(t *testing.T) {
	f, svc := newLinkFixture(t)
	p, err := svc.Create(f.ctx, "user1", CreateProviderInput{Name: "corp", ProviderType: "generic_oidc", ClientID: "cid", ClientSecret: "own"})
	if err != nil {
		t.Fatal(err)
	}
	// One check in the plan, then the Link is refused.
	svc.WithAuthorizer(&allowFirst{n: 1})

	body, err := json.Marshal(UpdateProviderInput{ClientSecretSecretID: f.secret.ID})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPut, "/api/identity/"+p.ID, strings.NewReader(string(body)))
	rc := chi.NewRouteContext()
	rc.URLParams.Add("id", p.ID)
	ctx := context.WithValue(r.Context(), chi.RouteCtxKey, rc)
	ctx = context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: "user1", Username: "user1"})
	h := &Handler{
		app: &router.AppDeps{
			DB: svc.db, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), AuditLog: audit.NewLogger(svc.db, "k"),
		},
		service: svc,
	}
	w := httptest.NewRecorder()
	h.HandleUpdate(w, r.WithContext(ctx))

	if w.Code != http.StatusForbidden {
		t.Fatalf("status %d (%s), want 403 from the refused link", w.Code, w.Body.String())
	}
	var n int
	if err := svc.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'update' AND entity_id = ?`, p.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("update audit rows = %d, want 1 for the committed writes", n)
	}
}
