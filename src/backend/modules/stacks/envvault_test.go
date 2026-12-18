// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

const vaultMoveValue = "moved-value-that-must-stay-server-side"

func (h *importHarness) call(t *testing.T, user, method, path string, v any) (int, []byte) {
	t.Helper()
	var body []byte
	if v != nil {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		body = raw
	}
	req := httptest.NewRequest(method, path+"?env=envAAA", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(response.WithDetail(req.Context()), auth.UserContextKey, &auth.User{ID: user, Username: user}))
	rec := httptest.NewRecorder()
	h.r.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func seedStackVars(t *testing.T, svc *Service, text string) {
	t.Helper()
	if _, err := svc.ImportEnv(signedInCtx("u1"), "u1", "web", EnvImportRequest{Text: text}, importAllowed()); err != nil {
		t.Fatalf("seeding stack vars: %v", err)
	}
}

// TestVaultEnvRowsNeverReturnsAValue moves a stored row and checks the response, the audit row
// and the stack: names only on the wire, a reference in the stack, the value in the vault.
func TestVaultEnvRowsNeverReturnsAValue(t *testing.T) {
	h := newImportHarness(t)
	seedStackVars(t, h.svc, "DB_PASSWORD="+vaultMoveValue+"\nAPP=wordpress")

	code, raw := h.call(t, "vaulter", http.MethodPost, "/stacks/web/env-vars/vault", EnvVaultRequest{Rows: []EnvVaultRow{{Key: "DB_PASSWORD"}}})
	if code != http.StatusOK {
		t.Fatalf("move: HTTP %d %s", code, raw)
	}
	if strings.Contains(string(raw), vaultMoveValue) {
		t.Fatalf("the response carried the value: %s", raw)
	}
	vars := loadVars(context.Background(), t, h.svc)
	if vars["DB_PASSWORD"] != "${secret:WEB_DB_PASSWORD}" || vars["APP"] != "wordpress" {
		t.Fatalf("stack vars after the move = %v", vars)
	}
	list := listVault(context.Background(), t, h.svc)
	if len(list) != 1 || list[0].Name != "WEB_DB_PASSWORD" || revealSecret(context.Background(), t, h.svc, list[0].ID) != vaultMoveValue {
		t.Fatalf("vault after the move = %+v", list)
	}
	var details string
	if err := h.svc.db.QueryRow("SELECT details FROM audit_logs WHERE action = 'stack.env_vaulted'").Scan(&details); err != nil {
		t.Fatalf("audit row: %v", err)
	}
	if strings.Contains(details, vaultMoveValue) || !strings.Contains(details, "WEB_DB_PASSWORD") {
		t.Fatalf("audit details = %s", details)
	}
}

// TestVaultEnvRowsNeedsSecretsUse proves the move is refused without secrets.use (and without the
// vault keys at all), and that a refusal changes nothing.
func TestVaultEnvRowsNeedsSecretsUse(t *testing.T) {
	h := newImportHarness(t)
	seedStackVars(t, h.svc, "DB_PASSWORD="+vaultMoveValue)
	for _, user := range []string{"ops", "half"} {
		code, raw := h.call(t, user, http.MethodPost, "/stacks/web/env-vars/vault", EnvVaultRequest{Rows: []EnvVaultRow{{Key: "DB_PASSWORD"}}})
		if code != http.StatusForbidden || strings.Contains(string(raw), vaultMoveValue) {
			t.Fatalf("%s: HTTP %d %s, want 403", user, code, raw)
		}
	}
	if code, _ := h.call(t, "viewer", http.MethodPost, "/stacks/web/env-vars/vault", EnvVaultRequest{Rows: []EnvVaultRow{{Key: "DB_PASSWORD"}}}); code != http.StatusForbidden {
		t.Fatalf("stacks.view only: HTTP %d, want 403", code)
	}
	if n := vaultNames(context.Background(), t, h.svc); len(n) != 0 {
		t.Fatalf("secrets created: %v", n)
	}
	if got := loadVars(context.Background(), t, h.svc); got["DB_PASSWORD"] != vaultMoveValue {
		t.Fatalf("stack changed: %v", got)
	}
}

// TestVaultEnvRowsRollsBackWhenTheSaveFails proves all-or-nothing: a failed stack save removes the
// secrets the move created and leaves the stored value in place.
func TestVaultEnvRowsRollsBackWhenTheSaveFails(t *testing.T) {
	svc, _ := newImportService(t)
	seedStackVars(t, svc, "DB_PASSWORD="+vaultMoveValue+"\nAPI_TOKEN=tok-value-123")
	if _, err := svc.db.Exec("CREATE TRIGGER refuse_env_insert BEFORE INSERT ON stack_environment_variables BEGIN SELECT RAISE(ABORT, 'refused'); END"); err != nil {
		t.Fatal(err)
	}
	ctx := signedInCtx("u1")
	_, err := svc.VaultEnvRows(ctx, "u1", "web", EnvVaultRequest{Rows: []EnvVaultRow{{Key: "DB_PASSWORD"}, {Key: "API_TOKEN"}}}, importAllowed())
	if err == nil {
		t.Fatal("expected the move to fail")
	}
	if n := vaultNames(ctx, t, svc); len(n) != 0 {
		t.Fatalf("secrets left behind: %v", n)
	}
	if got := loadVars(ctx, t, svc); got["DB_PASSWORD"] != vaultMoveValue {
		t.Fatalf("stored value lost: %v", got)
	}
}

// TestVaultEnvRowsLinkRefusesADifferentValue proves linking never silently swaps the stack's value
// for the secret's: a different value is refused naming the key and secret (no values), and goes
// through only with acceptDifferent; an equal value links without it.
func TestVaultEnvRowsLinkRefusesADifferentValue(t *testing.T) {
	h := newImportHarness(t)
	seedStackVars(t, h.svc, "DB_PASSWORD=stack-side-value\nAPI_TOKEN=same-value-123")
	env := "envAAA"
	for name, value := range map[string]string{"WEB_DB_PASSWORD": "vault-side-value", "WEB_API_TOKEN": "same-value-123"} {
		req := secrets.CreateRequest{Name: name, Scope: secrets.ScopeEnvironment, EnvironmentID: &env, Value: value}
		if _, _, err := h.svc.vault.Create(context.Background(), "u1", env, req); err != nil {
			t.Fatal(err)
		}
	}

	code, raw := h.call(t, "vaulter", http.MethodPost, "/stacks/web/env-vars/vault", EnvVaultRequest{Rows: []EnvVaultRow{{Key: "DB_PASSWORD", Link: true}}})
	if code != http.StatusConflict || !strings.Contains(string(raw), string(ErrStackEnvVaultDiffers)) {
		t.Fatalf("different value: HTTP %d %s, want 409 vault_differs", code, raw)
	}
	if strings.Contains(string(raw), "stack-side-value") || strings.Contains(string(raw), "vault-side-value") ||
		!strings.Contains(string(raw), "DB_PASSWORD") {
		t.Fatalf("refusal must name the key and carry no value: %s", raw)
	}
	if got := loadVars(context.Background(), t, h.svc); got["DB_PASSWORD"] != "stack-side-value" {
		t.Fatalf("stack changed by a refused link: %v", got)
	}

	if code, raw := h.call(t, "vaulter", http.MethodPost, "/stacks/web/env-vars/vault", EnvVaultRequest{Rows: []EnvVaultRow{{Key: "API_TOKEN", Link: true}}}); code != http.StatusOK {
		t.Fatalf("equal value: HTTP %d %s", code, raw)
	}
	if code, raw := h.call(t, "vaulter", http.MethodPost, "/stacks/web/env-vars/vault", EnvVaultRequest{Rows: []EnvVaultRow{{Key: "DB_PASSWORD", Link: true, AcceptDifferent: true}}}); code != http.StatusOK {
		t.Fatalf("acceptDifferent: HTTP %d %s", code, raw)
	}
	if got := loadVars(context.Background(), t, h.svc); got["DB_PASSWORD"] != "${secret:WEB_DB_PASSWORD}" || got["API_TOKEN"] != "${secret:WEB_API_TOKEN}" {
		t.Fatalf("stack vars after the links = %v", got)
	}
}

// TestVaultEnvRowsRefusesAnUnknownKey keeps the route to rows the stack actually stores.
func TestVaultEnvRowsRefusesAnUnknownKey(t *testing.T) {
	h := newImportHarness(t)
	seedStackVars(t, h.svc, "APP=wordpress")
	if code, raw := h.call(t, "vaulter", http.MethodPost, "/stacks/web/env-vars/vault", EnvVaultRequest{Rows: []EnvVaultRow{{Key: "NOPE"}}}); code != http.StatusBadRequest {
		t.Fatalf("unknown key: HTTP %d %s, want 400", code, raw)
	}
}

// TestVaultNudgesAndDismissal proves the nudge list, that "not a secret" hides a key, and that a
// new value brings it back.
func TestVaultNudgesAndDismissal(t *testing.T) {
	h := newImportHarness(t)
	seedStackVars(t, h.svc, "DB_PASSWORD=hunter2hunter\nAPP=wordpress\nREF=${OTHER_TOKEN}")
	nudges := func() []string {
		code, raw := h.call(t, "viewer", http.MethodGet, "/stacks/web/env-vars/vault-nudges", nil)
		if code != http.StatusOK {
			t.Fatalf("nudges: HTTP %d %s", code, raw)
		}
		var out struct {
			Data VaultNudges `json:"data"`
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "hunter2") {
			t.Fatalf("nudges carried a value: %s", raw)
		}
		return out.Data.Keys
	}
	if got := nudges(); len(got) != 1 || got[0] != "DB_PASSWORD" {
		t.Fatalf("nudges = %v, want [DB_PASSWORD]", got)
	}
	if code, _ := h.call(t, "viewer", http.MethodPost, "/stacks/web/env-vars/vault-nudges/dismiss", DismissNudgeRequest{Key: "DB_PASSWORD"}); code != http.StatusForbidden {
		t.Fatalf("dismiss with stacks.view: HTTP %d, want 403", code)
	}
	if code, raw := h.call(t, "ops", http.MethodPost, "/stacks/web/env-vars/vault-nudges/dismiss", DismissNudgeRequest{Key: "DB_PASSWORD"}); code != http.StatusOK {
		t.Fatalf("dismiss: HTTP %d %s", code, raw)
	}
	if got := nudges(); len(got) != 0 {
		t.Fatalf("nudges after dismissal = %v, want none", got)
	}
	seedStackVars(t, h.svc, "DB_PASSWORD=a-new-value-entirely")
	if got := nudges(); len(got) != 1 {
		t.Fatalf("a changed value must bring the nudge back, got %v", got)
	}
}
