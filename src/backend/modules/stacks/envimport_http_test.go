// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// importHarness serves the two import routes behind the same stack gate the real router uses.
type importHarness struct {
	svc *Service
	r   *chi.Mux
}

var registerSecretsUse sync.Once

func newImportHarness(t *testing.T) *importHarness {
	t.Helper()
	// The secrets module owns secrets.use and this package may not import it, so the test
	// registers the key the way that module does.
	registerSecretsUse.Do(func() {
		if err := rbac.ModulePermissions.RegisterModule("secrets-use-test", rbac.PermissionEntry{Key: permSecretsUse, Category: "secrets", Action: "use", Description: "Link a vault secret to a credential field", Scope: "environment"}); err != nil {
			t.Fatal(err)
		}
	})
	svc, _ := newImportService(t)
	if err := rbac.UpsertCatalog(svc.db); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('viewer', 'viewer', 'x'), ('ops', 'ops', 'x'), ('vaulter', 'vaulter', 'x'), ('half', 'half', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES
			('r-view', 'r-view', '["stacks.view"]'),
			('r-ops', 'r-ops', '["stacks.view","stacks.manage"]'),
			('r-vault', 'r-vault', '["stacks.view","stacks.manage","secrets.manage","secrets.use"]'),
			('r-half', 'r-half', '["stacks.view","stacks.manage","secrets.manage"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES
			('ur1', 'viewer', 'r-view', 'envAAA'), ('ur2', 'ops', 'r-ops', 'envAAA'),
			('ur3', 'vaulter', 'r-vault', 'envAAA'), ('ur4', 'half', 'r-half', 'envAAA')`,
	} {
		if _, err := svc.db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	h := &Handler{service: svc, app: &router.AppDeps{
		Config:      &config.Config{Secret: stackPinnedSecret},
		RBACService: rbac.NewService(svc.db),
		AuditLog:    audit.NewLogger(svc.db, ""),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}}
	// As NewHandler wires it: the vault asks the real RBAC service for secrets.use.
	svc.SetPermissionChecker(h.app.RBACService)
	r := chi.NewRouter()
	gate := rbac.RequireStackPermission(h.app.RBACService, rbac.PermStacksManage, "name")
	r.With(gate).Post("/stacks/{name}/env-vars/import/preview", h.HandlePreviewEnvImport)
	r.With(gate).Post("/stacks/{name}/env-vars/import", h.HandleImportEnv)
	r.With(gate).Post("/stacks/{name}/env-vars/vault", h.HandleVaultEnvRows)
	r.With(rbac.RequireStackPermission(h.app.RBACService, rbac.PermStacksView, "name")).Get("/stacks/{name}/env-vars/vault-nudges", h.HandleVaultNudges)
	r.With(gate).Post("/stacks/{name}/env-vars/vault-nudges/dismiss", h.HandleDismissVaultNudge)
	return &importHarness{svc: svc, r: r}
}

func (h *importHarness) post(t *testing.T, user, path, contentType string, body []byte) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/stacks/web/env-vars/import"+path+"?env=envAAA", bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req = req.WithContext(context.WithValue(response.WithDetail(req.Context()), auth.UserContextKey, &auth.User{ID: user, Username: user}))
	rec := httptest.NewRecorder()
	h.r.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func (h *importHarness) postJSON(t *testing.T, user, path string, v any) (int, []byte) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return h.post(t, user, path, "application/json", raw)
}

func TestImportRoutesNeedStacksManage(t *testing.T) {
	h := newImportHarness(t)
	for _, path := range []string{"", "/preview"} {
		if code, _ := h.postJSON(t, "viewer", path, EnvImportRequest{Text: "A=1"}); code != http.StatusForbidden {
			t.Fatalf("stacks.view on %q: HTTP %d, want 403", path, code)
		}
	}
	if code, _ := h.postJSON(t, "ops", "", EnvImportRequest{Text: "A=1"}); code != http.StatusOK {
		t.Fatalf("stacks.manage: HTTP %d, want 200", code)
	}
	if got := loadVars(context.Background(), t, h.svc); got["A"] != "1" {
		t.Fatalf("vars = %v", got)
	}
}

func TestImportVaultRowsNeedSecretsManageAndUse(t *testing.T) {
	h := newImportHarness(t)
	body := EnvImportRequest{Text: "DB_PASSWORD=" + importSecretValue, Vault: []EnvImportVaultRow{{Key: "DB_PASSWORD", Name: "WEB_DB_PASSWORD"}}}

	for _, user := range []string{"ops", "half"} {
		code, raw := h.postJSON(t, user, "", body)
		if code != http.StatusForbidden || strings.Contains(string(raw), importSecretValue) {
			t.Fatalf("%s: HTTP %d %s, want 403", user, code, raw)
		}
		if n := vaultNames(context.Background(), t, h.svc); len(n) != 0 {
			t.Fatalf("%s created secrets: %v", user, n)
		}
		if got := loadVars(context.Background(), t, h.svc); len(got) != 0 {
			t.Fatalf("%s changed the stack: %v", user, got)
		}
	}

	code, raw := h.postJSON(t, "ops", "/preview", EnvImportRequest{Text: body.Text})
	var pv struct {
		Data EnvImportPreview `json:"data"`
	}
	if err := json.Unmarshal(raw, &pv); err != nil || code != http.StatusOK || pv.Data.VaultAllowed {
		t.Fatalf("ops preview: HTTP %d allowed=%v err=%v", code, pv.Data.VaultAllowed, err)
	}
	_, raw = h.postJSON(t, "vaulter", "/preview", EnvImportRequest{Text: body.Text})
	if err := json.Unmarshal(raw, &pv); err != nil || !pv.Data.VaultAllowed {
		t.Fatalf("vaulter preview must allow the vault: %s", raw)
	}

	if code, raw := h.postJSON(t, "vaulter", "", body); code != http.StatusOK {
		t.Fatalf("vaulter: HTTP %d %s", code, raw)
	}
	if n := vaultNames(context.Background(), t, h.svc); len(n) != 1 || n[0] != "WEB_DB_PASSWORD" {
		t.Fatalf("secrets = %v", n)
	}
}

func TestImportAuditHasCountsAndNamesNoValues(t *testing.T) {
	h := newImportHarness(t)
	body := EnvImportRequest{Text: "DB_PASSWORD=" + importSecretValue + "\nPLAIN=plainvalue-91", Vault: []EnvImportVaultRow{{Key: "DB_PASSWORD", Name: "WEB_DB_PASSWORD"}}}
	if code, raw := h.postJSON(t, "vaulter", "", body); code != http.StatusOK {
		t.Fatalf("HTTP %d %s", code, raw)
	}
	var details string
	if err := h.svc.db.QueryRow(`SELECT details FROM audit_logs WHERE action = 'stack.env_import' AND entity_name = 'web'`).Scan(&details); err != nil {
		t.Fatalf("no stack.env_import audit row: %v", err)
	}
	var got EnvImportAudit
	if err := json.Unmarshal([]byte(details), &got); err != nil {
		t.Fatal(err)
	}
	if got.Added != 2 || got.Mode != "merge" || len(got.Vaulted) != 1 || got.Vaulted[0] != "WEB_DB_PASSWORD" {
		t.Fatalf("audit detail = %+v", got)
	}
	if strings.Contains(details, importSecretValue) || strings.Contains(details, "plainvalue-91") {
		t.Fatalf("audit detail carries a value: %s", details)
	}
}

func TestImportAcceptsAnUploadedFile(t *testing.T) {
	h := newImportHarness(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", ".env")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("UPLOADED=yes\n")); err != nil {
		t.Fatal(err)
	}
	if err := mw.WriteField("options", `{"mode":"replace"}`); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	if code, raw := h.post(t, "ops", "", mw.FormDataContentType(), buf.Bytes()); code != http.StatusOK {
		t.Fatalf("HTTP %d %s", code, raw)
	}
	if got := loadVars(context.Background(), t, h.svc); got["UPLOADED"] != "yes" {
		t.Fatalf("vars = %v", got)
	}
}

func TestImportRefusesBadTextWithTheLineNumber(t *testing.T) {
	h := newImportHarness(t)
	code, raw := h.postJSON(t, "ops", "", EnvImportRequest{Text: "A=1\n-bad=2"})
	if code != http.StatusBadRequest || !strings.Contains(string(raw), "line 2") {
		t.Fatalf("HTTP %d %s, want 400 naming line 2", code, raw)
	}
	code, _ = h.postJSON(t, "ops", "", EnvImportRequest{Text: strings.Repeat("#", EnvImportMaxBytes+1)})
	if code != http.StatusBadRequest {
		t.Fatalf("oversize: HTTP %d, want 400", code)
	}
}

func secretsCreate(name, envID string) secrets.CreateRequest {
	return secrets.CreateRequest{Name: name, Scope: secrets.ScopeEnvironment, EnvironmentID: &envID, Value: "original"}
}

func TestImportConflictIsA409(t *testing.T) {
	h := newImportHarness(t)
	envID := "envAAA"
	if _, _, err := h.svc.vault.Create(context.Background(), "u1", envID, secretsCreate("WEB_DB_PASSWORD", envID)); err != nil {
		t.Fatal(err)
	}
	body := EnvImportRequest{Text: "DB_PASSWORD=x", Vault: []EnvImportVaultRow{{Key: "DB_PASSWORD", Name: "WEB_DB_PASSWORD"}}}
	if code, raw := h.postJSON(t, "vaulter", "", body); code != http.StatusConflict {
		t.Fatalf("HTTP %d %s, want 409", code, raw)
	}
}
