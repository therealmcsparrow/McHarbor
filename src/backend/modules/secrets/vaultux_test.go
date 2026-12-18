// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// probeApplier reports the named resources gone and every other one present.
type probeApplier struct{ gone map[string]bool }

func (probeApplier) Apply(context.Context, coresecrets.ApplyTarget) error { return nil }

func (p probeApplier) Resolve(_ context.Context, t coresecrets.ApplyTarget) (string, bool, error) {
	return t.ResourceID, !p.gone[t.ResourceID], nil
}

type vaultFixture struct {
	db     *sql.DB
	svc    *coresecrets.Service
	h      *Handler
	mux    *chi.Mux
	grants map[rbac.Permission]bool
	stacks map[string]bool // stack-level stacks.view grants
	apiKey bool
	sudoOK bool
}

func newVaultFixture(t *testing.T) *vaultFixture {
	t.Helper()
	dir := t.TempDir()
	database, err := db.OpenSQLite(filepath.Join(dir, "vaultux.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("INSERT INTO users (id, username, password_hash) VALUES ('user1', 'user1', 'x')"); err != nil {
		t.Fatal(err)
	}
	f := &vaultFixture{db: database, svc: coresecrets.NewService(database, enc, allowAll{}), grants: map[rbac.Permission]bool{},
		stacks: map[string]bool{}, sudoOK: true}
	reg := coresecrets.NewApplierRegistry()
	reg.Register("stack", probeApplier{gone: map[string]bool{"old": true}})
	f.h = &Handler{
		app:      &router.AppDeps{AuditLog: audit.NewLogger(database, ""), SecretAppliers: reg, Logger: slog.Default()},
		service:  f.svc,
		settings: NewSettingsStore(database),
		allowedOn: func(_ *http.Request, _ string, perm rbac.Permission) (bool, error) {
			return f.grants[perm], nil
		},
		stackAllowed: func(_ *http.Request, _ string, stack string, perm rbac.Permission) (bool, error) {
			return perm == rbac.PermStacksView && f.stacks[stack], nil
		},
		sudo: func(*http.Request) error {
			if !f.sudoOK {
				return auth.ErrSudoRequired
			}
			return nil
		},
	}
	f.mux = chi.NewRouter()
	f.mux.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: "user1", Username: "user1"})
			if f.apiKey {
				ctx = rbac.WithAPIKey(ctx, &rbac.APIKeyPrincipal{})
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	f.mux.Delete("/{id}", f.h.HandleDelete)
	f.mux.Post("/{id}/reveal", f.h.HandleReveal)
	f.mux.Get("/settings", f.h.HandleGetSettings)
	f.mux.Put("/settings", f.h.HandlePutSettings)
	f.mux.Get("/usage", f.h.HandleUsage)
	return f
}

func (f *vaultFixture) secret(t *testing.T, name string) *coresecrets.Secret {
	t.Helper()
	sec, _, err := f.svc.Create(t.Context(), "user1", "", coresecrets.CreateRequest{Name: name, Scope: coresecrets.ScopeGlobal, Value: "s3cr3t-value"})
	if err != nil {
		t.Fatal(err)
	}
	return sec
}

func (f *vaultFixture) ref(t *testing.T, secretID, stack string) {
	t.Helper()
	name, field := stack, "DB_PASSWORD"
	if err := f.svc.TouchReference(t.Context(), coresecrets.SecretReference{SecretID: secretID, ResourceType: "stack",
		ResourceID: stack, ResourceName: &name, Field: &field, AppliedVersion: 1}); err != nil {
		t.Fatal(err)
	}
}

func (f *vaultFixture) do(t *testing.T, method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	out := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s %s: %v (%s)", method, path, err, rec.Body)
	}
	return rec, out
}

func (f *vaultFixture) audits(t *testing.T, action string) []map[string]string {
	t.Helper()
	rows, err := f.db.Query("SELECT COALESCE(severity, ''), COALESCE(details, '') FROM audit_logs WHERE action = ?", action)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("closing rows: %v", err)
		}
	}()
	var out []map[string]string
	for rows.Next() {
		var sev, details string
		if err := rows.Scan(&sev, &details); err != nil {
			t.Fatal(err)
		}
		out = append(out, map[string]string{"severity": sev, "details": details})
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestDeleteLiveReferenceBlocksEvenWithForce proves a non-administrator cannot force past a live
// reference, and that a normal delete's 409 names the live reference and whether force is offered.
func TestDeleteLiveReferenceBlocksEvenWithForce(t *testing.T) {
	f := newVaultFixture(t)
	sec := f.secret(t, "DB_PASSWORD")
	f.ref(t, sec.ID, "web")

	rec, body := f.do(t, http.MethodDelete, "/"+sec.ID, "")
	if rec.Code != http.StatusConflict || body["code"] != string(ErrSecretLiveInUse) {
		t.Fatalf("normal delete = %d %v, want 409 live_in_use", rec.Code, body)
	}
	data, _ := body["data"].(map[string]any)
	used, _ := data["usedBy"].([]any)
	if len(used) != 1 || data["canForce"] != false {
		t.Fatalf("409 data = %v, want one live reference and canForce=false", data)
	}

	rec, body = f.do(t, http.MethodDelete, "/"+sec.ID+"?force=true", "")
	if rec.Code != http.StatusForbidden || body["code"] != string(ErrSecretForceDenied) {
		t.Fatalf("forced delete without manage_global = %d %v, want 403 force_denied", rec.Code, body)
	}
	if _, err := f.svc.ByID(t.Context(), sec.ID); err != nil {
		t.Fatalf("secret deleted despite the refusal: %v", err)
	}
}

// TestDeleteForceByAdministratorIsAuditedAtWarning proves manage_global may force and that the
// audit row is a warning naming every live reference broken and the missing ones pruned.
func TestDeleteForceByAdministratorIsAuditedAtWarning(t *testing.T) {
	f := newVaultFixture(t)
	f.grants[rbac.PermSecretsManageGlobal] = true
	sec := f.secret(t, "DB_PASSWORD")
	f.ref(t, sec.ID, "web")
	f.ref(t, sec.ID, "old")

	_, body := f.do(t, http.MethodDelete, "/"+sec.ID, "")
	if data, _ := body["data"].(map[string]any); data["canForce"] != true {
		t.Fatalf("an administrator's 409 must offer force, got %v", body)
	}
	rec, body := f.do(t, http.MethodDelete, "/"+sec.ID+"?force=true", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("forced delete = %d %v", rec.Code, body)
	}
	rows := f.audits(t, "delete_secret")
	if len(rows) != 1 {
		t.Fatalf("delete_secret audit rows = %v", rows)
	}
	if rows[0]["severity"] != "warning" || !strings.Contains(rows[0]["details"], "broken=stack:web") ||
		!strings.Contains(rows[0]["details"], "pruned=1") || !strings.Contains(rows[0]["details"], "forced=true") {
		t.Fatalf("audit = %v, want a forced warning naming stack:web and pruned=1", rows[0])
	}
}

// TestDeleteMissingReferenceIsPruned proves a reference to a removed stack does not block.
func TestDeleteMissingReferenceIsPruned(t *testing.T) {
	f := newVaultFixture(t)
	sec := f.secret(t, "OLD_PASSWORD")
	f.ref(t, sec.ID, "old")
	// force=true from a caller without manage_global: nothing live, so the delete goes through,
	// and the audit must not claim a force was honoured.
	rec, body := f.do(t, http.MethodDelete, "/"+sec.ID+"?force=true", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete with only a missing reference = %d %v", rec.Code, body)
	}
	rows := f.audits(t, "delete_secret")
	if len(rows) != 1 || !strings.Contains(rows[0]["details"], "pruned=1") || rows[0]["severity"] == "warning" ||
		!strings.Contains(rows[0]["details"], "forced=false") {
		t.Fatalf("audit = %v, want pruned=1 at the normal severity", rows)
	}
}

// TestRevealGate is the solo-reveal matrix: elevation always, manage_global only with solo on
// and a sudo window, an API key never.
func TestRevealGate(t *testing.T) {
	const reason = `{"reason":"rotating the database password"}`
	f := newVaultFixture(t)
	sec := f.secret(t, "DB_PASSWORD")
	path := "/" + sec.ID + "/reveal"

	f.grants[rbac.PermSecretsManageGlobal] = true
	rec, body := f.do(t, http.MethodPost, path, reason)
	if rec.Code != http.StatusForbidden || body["code"] != string(ErrSecretSoloRevealOff) {
		t.Fatalf("solo off = %d %v, want 403 solo_reveal_off", rec.Code, body)
	}

	if err := f.h.settings.SetSoloReveal(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	f.sudoOK = false
	if rec, _ := f.do(t, http.MethodPost, path, reason); rec.Code != http.StatusForbidden {
		t.Fatalf("solo on without sudo = %d, want 403", rec.Code)
	}
	f.sudoOK = true
	f.apiKey = true
	if rec, _ := f.do(t, http.MethodPost, path, reason); rec.Code != http.StatusForbidden {
		t.Fatalf("solo on through an API key = %d, want 403", rec.Code)
	}
	f.apiKey = false
	rec, body = f.do(t, http.MethodPost, path, reason)
	if rec.Code != http.StatusOK {
		t.Fatalf("solo on with sudo = %d %v, want 200", rec.Code, body)
	}
	rows := f.audits(t, coresecrets.RevealAuditAction)
	if len(rows) != 1 || !strings.Contains(rows[0]["details"], "path=solo") {
		t.Fatalf("reveal audit = %v, want one row with path=solo", rows)
	}

	f.grants[rbac.PermSecretsReveal] = true
	if rec, _ := f.do(t, http.MethodPost, path, reason); rec.Code != http.StatusOK {
		t.Fatalf("elevation reveal = %d, want 200", rec.Code)
	}
	rows = f.audits(t, coresecrets.RevealAuditAction)
	if len(rows) != 2 || !strings.Contains(rows[0]["details"]+rows[1]["details"], "path=elevation") {
		t.Fatalf("reveal audit = %v, want a path=elevation row", rows)
	}
}

// TestSoloRevealSettingChange proves the switch needs a sudo window and is audited at warning.
func TestSoloRevealSettingChange(t *testing.T) {
	f := newVaultFixture(t)
	f.sudoOK = false
	if rec, _ := f.do(t, http.MethodPut, "/settings", `{"soloReveal":true}`); rec.Code != http.StatusForbidden {
		t.Fatalf("change without sudo = %d, want 403", rec.Code)
	}
	f.sudoOK = true
	if rec, body := f.do(t, http.MethodPut, "/settings", `{"soloReveal":true}`); rec.Code != http.StatusOK {
		t.Fatalf("change = %d %v", rec.Code, body)
	}
	_, body := f.do(t, http.MethodGet, "/settings", "")
	if data, _ := body["data"].(map[string]any); data["soloReveal"] != true {
		t.Fatalf("settings = %v, want soloReveal true", body)
	}
	rows := f.audits(t, "secrets.solo_reveal_changed")
	if len(rows) != 1 || rows[0]["severity"] != "warning" || !strings.Contains(rows[0]["details"], "solo_reveal=on") {
		t.Fatalf("audit = %v", rows)
	}
	// Turning it off only tightens the vault, so it works without a step-up (the CLI's path).
	f.sudoOK = false
	if rec, body := f.do(t, http.MethodPut, "/settings", `{"soloReveal":false}`); rec.Code != http.StatusOK {
		t.Fatalf("turning off without sudo = %d %v, want 200", rec.Code, body)
	}
	if rows := f.audits(t, "secrets.solo_reveal_changed"); len(rows) != 2 {
		t.Fatalf("turning off must be audited too, got %v", rows)
	}
}

// TestUsageRoute checks the allow-list and the per-resource view key.
func TestUsageRoute(t *testing.T) {
	f := newVaultFixture(t)
	sec := f.secret(t, "DB_PASSWORD")
	f.ref(t, sec.ID, "web")
	if rec, _ := f.do(t, http.MethodGet, "/usage?resourceType=secrets&resourceId=web", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown type = %d, want 400", rec.Code)
	}
	if rec, _ := f.do(t, http.MethodGet, "/usage?resourceType=stack&resourceId=web", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("without stacks.view = %d, want 403", rec.Code)
	}
	// A grant on one stack, not the environment, opens that stack's panel and no other.
	f.stacks["web"] = true
	if rec, _ := f.do(t, http.MethodGet, "/usage?resourceType=stack&resourceId=other", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("another stack = %d, want 403", rec.Code)
	}
	rec, body := f.do(t, http.MethodGet, "/usage?resourceType=stack&resourceId=web", "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "s3cr3t") {
		t.Fatalf("usage = %d %s", rec.Code, rec.Body)
	}
	if rows, _ := body["data"].([]any); len(rows) != 1 {
		t.Fatalf("usage rows = %v", body["data"])
	}
}
