// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

func signedInCtx(id string) context.Context {
	return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: id, Username: id})
}

// refHarness serves the three stack save routes behind the gates the real router uses. "ops" holds
// stacks.manage only; "vaulter" also holds secrets.use, both on envAAA. TEAM_DB is an envAAA secret.
type refHarness struct {
	*importHarness
	secretID string
}

func newRefHarness(t *testing.T) *refHarness {
	t.Helper()
	ih := newImportHarness(t)
	h := &Handler{service: ih.svc, app: &router.AppDeps{
		Config:      &config.Config{Secret: stackPinnedSecret},
		RBACService: rbac.NewService(ih.svc.db),
		AuditLog:    audit.NewLogger(ih.svc.db, ""),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}}
	ih.r.With(rbac.RequirePermission(h.app.RBACService, rbac.PermStacksManage)).Post("/stacks", h.HandleCreate)
	gate := rbac.RequireStackPermission(h.app.RBACService, rbac.PermStacksManage, "name")
	ih.r.With(gate).Put("/stacks/{name}", h.HandleUpdate)
	ih.r.With(gate).Put("/stacks/{name}/env-vars", h.HandleUpdateEnvVars)

	env := "envAAA"
	vault := secrets.NewService(ih.svc.db, ih.svc.enc, allowAll{})
	sec, _, err := vault.Create(context.Background(), "u1", env, secrets.CreateRequest{Name: "TEAM_DB", Scope: secrets.ScopeEnvironment, EnvironmentID: &env, Value: "pw"})
	if err != nil {
		t.Fatal(err)
	}
	return &refHarness{importHarness: ih, secretID: sec.ID}
}

func (h *refHarness) send(t *testing.T, user, method, path string, body any) (int, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(response.WithDetail(req.Context()), auth.UserContextKey, &auth.User{ID: user, Username: user}))
	rec := httptest.NewRecorder()
	h.r.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: decoding %q: %v", method, path, rec.Body.String(), err)
	}
	return rec.Code, out
}

// linked reads the recorded links of a stack.
func (h *refHarness) linked(t *testing.T, stackID string) map[string][]string {
	t.Helper()
	got, err := secrets.NewService(h.svc.db, h.svc.enc, nil).LinkedNames(context.Background(), "stack", stackID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// assertDenied checks the refusal names the variable and the secret, in the message and the data.
func assertDenied(t *testing.T, what string, code int, body map[string]any, variable string) {
	t.Helper()
	msg, _ := body["error"].(string)
	if code != http.StatusForbidden || body["code"] != string(ErrStackSecretReferenceDenied) ||
		!strings.Contains(msg, variable) || !strings.Contains(msg, "TEAM_DB") {
		t.Fatalf("%s: HTTP %d %v, want 403 %s naming %s and TEAM_DB", what, code, body, ErrStackSecretReferenceDenied, variable)
	}
}

func TestPostStacksRefusesAnUnusableReference(t *testing.T) {
	h := newRefHarness(t)
	body := map[string]any{"name": "api", "compose": "services:\n  a:\n    image: busybox\n", "envVars": map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}}
	code, out := h.send(t, "ops", http.MethodPost, "/stacks?env=envAAA", body)
	assertDenied(t, "ops", code, out, "DB_PASSWORD")
	if st, err := h.svc.ByName(context.Background(), "api"); err != nil || st != nil {
		t.Fatalf("a refused create left a stack behind (%v)", err)
	}

	code, out = h.send(t, "vaulter", http.MethodPost, "/stacks?env=envAAA", body)
	if code != http.StatusCreated {
		t.Fatalf("vaulter: HTTP %d %v", code, out)
	}
	st, err := h.svc.ByName(context.Background(), "api")
	if err != nil || st == nil {
		t.Fatalf("stack not created: %v", err)
	}
	if got := h.linked(t, st.ID); len(got["DB_PASSWORD"]) != 1 {
		t.Fatalf("the create recorded %v, want DB_PASSWORD=TEAM_DB", got)
	}
	var details string
	if err := h.svc.db.QueryRow(`SELECT details FROM audit_logs WHERE action = 'create' AND entity_type = 'stack'`).Scan(&details); err != nil || !strings.Contains(details, "secrets_linked=DB_PASSWORD=TEAM_DB") {
		t.Fatalf("audit details = %q (%v), want the recorded link", details, err)
	}
}

func TestPutStackRefusesAnUnusableReference(t *testing.T) {
	h := newRefHarness(t)
	body := map[string]any{"envVars": map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}}
	code, out := h.send(t, "ops", http.MethodPut, "/stacks/web?env=envAAA", body)
	assertDenied(t, "ops", code, out, "DB_PASSWORD")
	if got := loadVars(context.Background(), t, h.svc); len(got) != 0 {
		t.Fatalf("a refused update stored %v", got)
	}
	if code, out = h.send(t, "vaulter", http.MethodPut, "/stacks/web?env=envAAA", body); code != http.StatusOK {
		t.Fatalf("vaulter: HTTP %d %v", code, out)
	}
	if got := h.linked(t, "s1"); len(got["DB_PASSWORD"]) != 1 {
		t.Fatalf("the update recorded %v", got)
	}
}

func TestPutEnvVarsRefusesAnUnusableReferenceAndKeepsStoredOnes(t *testing.T) {
	h := newRefHarness(t)
	body := map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}
	code, out := h.send(t, "ops", http.MethodPut, "/stacks/web/env-vars?env=envAAA", body)
	assertDenied(t, "ops", code, out, "DB_PASSWORD")
	if code, out = h.send(t, "vaulter", http.MethodPut, "/stacks/web/env-vars?env=envAAA", body); code != http.StatusOK {
		t.Fatalf("vaulter: HTTP %d %v", code, out)
	}
	// ops may now save the stack again with the reference unchanged: it is recorded.
	body["OTHER"] = "1"
	if code, out = h.send(t, "ops", http.MethodPut, "/stacks/web/env-vars?env=envAAA", body); code != http.StatusOK {
		t.Fatalf("ops re-saving a recorded reference: HTTP %d %v", code, out)
	}
	// ...but not move it into another variable.
	code, out = h.send(t, "ops", http.MethodPut, "/stacks/web/env-vars?env=envAAA", map[string]string{"NEW_PW": "${secret:TEAM_DB}"})
	assertDenied(t, "ops moving the reference", code, out, "NEW_PW")
}

// TestUnchangedUnrecordedValueDoesNotBlockASave covers the upgrade case: a value stored before saves
// were checked, whose secret did not exist at upgrade, does not stop ops saving other variables.
func TestUnchangedUnrecordedValueDoesNotBlockASave(t *testing.T) {
	h := newRefHarness(t)
	if err := h.svc.writeEnvVarRows(context.Background(), "s1", map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}); err != nil {
		t.Fatal(err)
	}
	code, out := h.send(t, "ops", http.MethodPut, "/stacks/web/env-vars?env=envAAA", map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}", "X": "1"})
	if code != http.StatusOK {
		t.Fatalf("an unchanged stored value blocked the save: HTTP %d %v", code, out)
	}
	if got := h.linked(t, "s1"); len(got) != 0 {
		t.Fatalf("ops recorded %v without secrets.use", got)
	}
}

func TestDeployResolvesOnlyRecordedReferences(t *testing.T) {
	h := newRefHarness(t)
	vars := map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}
	// Before the upgrade seed has finished, a stored reference is not refused for lacking a record.
	// (That resolve records OTHER, as every resolve records its use, so the check below uses another field.)
	if _, _, err := h.svc.resolveSecrets(context.Background(), "/data/web", map[string]string{"OTHER": "${secret:TEAM_DB}"}, "envAAA"); err != nil {
		t.Fatalf("a deploy before the seed finished: %v", err)
	}
	if ran, err := h.svc.SeedSecretReferences(context.Background(), nil); err != nil || !ran {
		t.Fatalf("seed = %v, %v", ran, err)
	}
	_, _, err := h.svc.resolveSecrets(context.Background(), "/data/web", vars, "envAAA")
	var denied *secrets.ReferenceDeniedError
	if !errors.As(err, &denied) || !strings.Contains(composeSecretError(err), "TEAM_DB") {
		t.Fatalf("an unrecorded reference resolved or was not named: %v", err)
	}
	if err := h.svc.UpdateEnvVars(signedInCtx("vaulter"), "web", vars); err != nil {
		t.Fatal(err)
	}
	resolved, _, err := h.svc.resolveSecrets(context.Background(), "/data/web", vars, "envAAA")
	if err != nil || resolved["DB_PASSWORD"] != "pw" {
		t.Fatalf("a recorded reference = %v, %v", resolved, err)
	}
}

// TestAppInstallNeedsSecretsUseForACatalogDefault: the App Store hands its merged map, catalog
// defaults included, to the stacks create, so a default naming a vault secret needs the installer's
// secrets.use like a typed value.
func TestAppInstallNeedsSecretsUseForACatalogDefault(t *testing.T) {
	h := newRefHarness(t)
	env := "envAAA"
	in := stacksc.AppInstallInput{Name: "app", Compose: "services:\n  a:\n    image: busybox\n", EnvironmentID: &env,
		EnvVars: map[string]string{"ADMIN_PASSWORD": "${secret:TEAM_DB}"}}
	_, err := NewAppInstaller(h.svc).CreateInstalledStack(signedInCtx("ops"), in)
	var denied *secrets.ReferenceDeniedError
	if !errors.As(err, &denied) || denied.Field != "ADMIN_PASSWORD" {
		t.Fatalf("ops installed with a catalog default it may not use: %v", err)
	}
	if _, err := NewAppInstaller(h.svc).CreateInstalledStack(signedInCtx("vaulter"), in); err != nil {
		t.Fatalf("vaulter: %v", err)
	}
}

// TestWithPermissionCheckerLetsSecretsUseHoldersSave: a service built outside the handler (the AI
// tools, the App Store installer) asks RBAC once WithPermissionChecker wires it, and refuses
// everyone without it.
func TestWithPermissionCheckerLetsSecretsUseHoldersSave(t *testing.T) {
	h := newRefHarness(t)
	vars := map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}
	bare := NewService(h.svc.db, nil, t.TempDir(), h.svc.enc)
	var denied *secrets.ReferenceDeniedError
	if err := bare.UpdateEnvVars(signedInCtx("vaulter"), "web", vars); !errors.As(err, &denied) {
		t.Fatalf("an unwired service let a save through: %v", err)
	}
	wired := NewService(h.svc.db, nil, t.TempDir(), h.svc.enc, WithPermissionChecker(rbac.NewService(h.svc.db)))
	if err := wired.UpdateEnvVars(signedInCtx("vaulter"), "web", vars); err != nil {
		t.Fatalf("a secrets.use holder through a wired service: %v", err)
	}
	if err := wired.UpdateEnvVars(signedInCtx("ops"), "web", map[string]string{"NEW": "${secret:TEAM_DB}"}); !errors.As(err, &denied) {
		t.Fatalf("ops without secrets.use through a wired service: %v", err)
	}
}

// TestPushRecordsOnlyAllowListedReferences is the GitOps push's save: no person is behind it, so a
// reference is recorded only when the stack's allow-list names it, and it then resolves.
func TestPushRecordsOnlyAllowListedReferences(t *testing.T) {
	h := newRefHarness(t)
	ctx := context.Background()
	vars := map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}
	var denied *secrets.ReferenceDeniedError
	if _, err := h.svc.Update(ctx, "web", UpdateRequest{EnvVars: vars}); !errors.As(err, &denied) {
		t.Fatalf("a push with no allow-list saved a reference: %v", err)
	}
	if _, err := h.svc.Update(ctx, "web", UpdateRequest{EnvVars: vars, AllowedSecrets: []string{"OTHER"}}); !errors.As(err, &denied) {
		t.Fatalf("a push saved a reference its allow-list does not name: %v", err)
	}
	if got := h.linked(t, "s1"); len(got) != 0 {
		t.Fatalf("a refused push recorded %v", got)
	}
	linkCtx, links := secrets.CollectLinks(ctx)
	if _, err := h.svc.Update(linkCtx, "web", UpdateRequest{EnvVars: vars, AllowedSecrets: []string{"TEAM_DB"}}); err != nil {
		t.Fatalf("an allow-listed push: %v", err)
	}
	if links.String() != "secrets_linked=DB_PASSWORD=TEAM_DB" {
		t.Fatalf("collected %q", links.String())
	}
	resolved, _, err := h.svc.resolveSecrets(ctx, "/data/web", vars, "envAAA")
	if err != nil || resolved["DB_PASSWORD"] != "pw" {
		t.Fatalf("the pushed reference = %v, %v", resolved, err)
	}
}

// setUpgradeTime moves the seed marker's created_at, which stands for the moment of the upgrade.
func setUpgradeTime(t *testing.T, h *refHarness, at string) {
	t.Helper()
	if _, err := h.svc.db.Exec(`UPDATE stacks_secret_reference_seed SET created_at = ?`, at); err != nil {
		t.Fatal(err)
	}
}

// TestSeedSkipsAnUnreadableStackAndFinishes: one stack whose variables cannot be decrypted is
// skipped and audited, the seed still completes, and that stack is fail-closed afterwards.
func TestSeedSkipsAnUnreadableStackAndFinishes(t *testing.T) {
	h := newRefHarness(t)
	ctx := context.Background()
	seedStack(t, h.svc, "s2", "broken", false)
	if _, err := h.svc.db.Exec(`INSERT INTO stack_environment_variables (id, stack_id, key, value, is_secret, value_encrypted, created_at, updated_at)
		VALUES ('bad', 's2', 'DB_PASSWORD', 'enc:v1:not-a-ciphertext', 0, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := h.svc.writeEnvVarRows(ctx, "s1", map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}); err != nil {
		t.Fatal(err)
	}
	ran, err := h.svc.SeedSecretReferences(ctx, audit.NewLogger(h.svc.db, ""))
	if err != nil || !ran {
		t.Fatalf("one unreadable stack stopped the seed: %v, %v", ran, err)
	}
	if !h.svc.refSeed.Complete(ctx) {
		t.Fatal("the seed is not complete")
	}
	if got := h.linked(t, "s1"); len(got["DB_PASSWORD"]) != 1 {
		t.Fatalf("the readable stack was not seeded: %v", got)
	}
	var details string
	if err := h.svc.db.QueryRow(`SELECT details FROM audit_logs WHERE action = 'stack.secret_references_seed_skipped' AND entity_id = 's2'`).Scan(&details); err != nil ||
		!strings.Contains(details, "could not be read") || strings.Contains(details, "not-a-ciphertext") {
		t.Fatalf("skip audit = %q (%v), want the reason and no stored value", details, err)
	}
	var denied *secrets.ReferenceDeniedError
	if _, _, err := h.svc.resolveSecrets(ctx, "/data/broken", map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}, "envAAA"); !errors.As(err, &denied) {
		t.Fatalf("the skipped stack resolved an unrecorded reference: %v", err)
	}
}

// TestPostUpgradeSaveIsEnforcedBeforeTheSeedFinishes: while the seed is still pending, a stack whose
// variables were saved after the upgrade only resolves what its saves recorded.
func TestPostUpgradeSaveIsEnforcedBeforeTheSeedFinishes(t *testing.T) {
	h := newRefHarness(t)
	ctx := context.Background()
	setUpgradeTime(t, h, "2026-01-01 00:00:00")
	if err := h.svc.UpdateEnvVars(signedInCtx("vaulter"), "web", map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}); err != nil {
		t.Fatal(err)
	}
	if h.svc.refSeed.Complete(ctx) {
		t.Fatal("the seed should still be pending")
	}
	if _, _, err := h.svc.resolveSecrets(ctx, "/data/web", map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}, "envAAA"); err != nil {
		t.Fatalf("a recorded reference: %v", err)
	}
	var denied *secrets.ReferenceDeniedError
	if _, _, err := h.svc.resolveSecrets(ctx, "/data/web", map[string]string{"SNUCK_IN": "${secret:TEAM_DB}"}, "envAAA"); !errors.As(err, &denied) {
		t.Fatalf("an unrecorded reference on a stack saved after the upgrade resolved: %v", err)
	}
}

// TestOpenSeedResolveCreatesNoLink: a stack saved before the upgrade still resolves while the seed
// is pending, but that use never records a link.
func TestOpenSeedResolveCreatesNoLink(t *testing.T) {
	h := newRefHarness(t)
	ctx := context.Background()
	setUpgradeTime(t, h, "2999-01-01 00:00:00")
	if err := h.svc.writeEnvVarRows(ctx, "s1", map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.svc.resolveSecrets(ctx, "/data/web", map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}, "envAAA"); err != nil {
		t.Fatalf("a pre-upgrade stack while the seed is open: %v", err)
	}
	if got := h.linked(t, "s1"); len(got) != 0 {
		t.Fatalf("an unchecked use became a link: %v", got)
	}
}

func TestSeedRecordsExistingReferencesOnce(t *testing.T) {
	h := newRefHarness(t)
	ctx := context.Background()
	if err := h.svc.writeEnvVarRows(ctx, "s1", map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}", "GONE": "${secret:NOT_YET}"}); err != nil {
		t.Fatal(err)
	}
	logger := audit.NewLogger(h.svc.db, "")
	ran, err := h.svc.SeedSecretReferences(ctx, logger)
	if err != nil || !ran {
		t.Fatalf("seed = %v, %v", ran, err)
	}
	got := h.linked(t, "s1")
	if len(got) != 1 || len(got["DB_PASSWORD"]) != 1 {
		t.Fatalf("seeded %v, want only DB_PASSWORD (NOT_YET does not exist)", got)
	}
	var n int
	if err := h.svc.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'stack.secret_references_seeded' AND username = 'mcharbor-upgrade'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("seed audit rows = %d (%v), want 1", n, err)
	}
	if ran, err := h.svc.SeedSecretReferences(ctx, logger); err != nil || ran {
		t.Fatalf("a second seed ran: %v, %v", ran, err)
	}
	if _, _, err := h.svc.resolveSecrets(ctx, "/data/web", map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}, "envAAA"); err != nil {
		t.Fatalf("a seeded reference does not resolve: %v", err)
	}
}
