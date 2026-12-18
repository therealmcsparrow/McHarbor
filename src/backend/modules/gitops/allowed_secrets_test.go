// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// listSecrets stores the allow-list of the harness stack called name.
func listSecrets(t *testing.T, database *sql.DB, name string, names ...string) {
	t.Helper()
	mustExec(t, database, `UPDATE gitops_stack_sources SET allowed_secrets = ? WHERE stack_id = ?`, encodeStringList(names), "id-"+name)
}

func pushResult(t *testing.T, h *pushHarness) (string, string) {
	t.Helper()
	h.results(t)
	var status, msg string
	if err := h.db.QueryRow(`SELECT status, message FROM gitops_push_results`).Scan(&status, &msg); err != nil {
		t.Fatal(err)
	}
	return status, msg
}

func pushWebFiles(t *testing.T, h *pushHarness, compose, envFile string) {
	t.Helper()
	h.svc.setComposeFetcher(func(_ context.Context, req composeRequest) (string, error) {
		if req.ComposePath == "stacks/web/.env" {
			return envFile, nil
		}
		return compose, nil
	})
	body := pushPayload(t, "refs/heads/main", shaA, shaB, nil, modified("stacks/web/compose.yml", "stacks/web/.env"))
	if _, err := h.receive(t, githubHeaders(body, "s3cret", ""), body); err != nil {
		t.Fatal(err)
	}
}

func assertRefusal(t *testing.T, status, msg, stack, secret string) {
	t.Helper()
	if status != resultFailed {
		t.Fatalf("status = %s, want failed", status)
	}
	for _, want := range []string{string(ErrGitopsSecretNotAllowed), stack, secret} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message %q lacks %q", msg, want)
		}
	}
}

func TestPushRefusesAComposeReferenceOffTheList(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	listSecrets(t, h.db, "web", "DB_PASSWORD")
	pushWebFiles(t, h, "services:\n  a:\n    environment:\n      X: ${secret:PROD_ROOT}\n", "A=1\n")
	status, msg := pushResult(t, h)
	assertRefusal(t, status, msg, "web", "PROD_ROOT")
	if got := h.red.called(); len(got) != 0 {
		t.Fatalf("a refused push deployed: %v", got)
	}
	var last string
	if err := h.db.QueryRow(`SELECT last_commit FROM gitops_stack_sources`).Scan(&last); err != nil || last != shaA {
		t.Fatalf("a refused push moved the recorded commit to %q", last)
	}
}

func TestPushRefusesAnEnvFileReferenceOffTheList(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	h.red.stored = map[string]string{"X": "plain"}
	pushWebFiles(t, h, "services: {}\n", "X=${secret:PROD_ROOT}\n")
	status, msg := pushResult(t, h)
	assertRefusal(t, status, msg, "web", "PROD_ROOT")
	if got := h.red.called(); len(got) != 0 {
		t.Fatalf("a refused push deployed: %v", got)
	}
}

// TestPushKeepsAnEnvValueEqualToTheSavedLink: a vault link the operator made in McHarbor and wrote
// back to Git comes back unchanged; that is not the repository choosing a secret.
func TestPushKeepsAnEnvValueEqualToTheSavedLink(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	h.red.stored = map[string]string{"X": "${secret:LINKED}"}
	pushWebFiles(t, h, "services: {}\n", "X=${secret:LINKED}\nA=1\n")
	if status, msg := pushResult(t, h); status != resultOK {
		t.Fatalf("status=%s message=%q, want the saved link accepted", status, msg)
	}
}

func TestMovingTheSourceToAnotherRepositoryClearsTheList(t *testing.T) {
	bare, _ := bareRemote(t)
	svc, _, database := newWritebackService(t, bare, WritebackOff)
	now := time.Now().UTC().Format(time.RFC3339)
	mustExec(t, database, `INSERT INTO git_repos (id, name, url, branch, auth_type, created_at, updated_at) VALUES ('repo-w2', 'repo-w2', ?, 'master', 'token', ?, ?)`, bare, now, now)
	mustExec(t, database, `UPDATE gitops_stack_sources SET allowed_secrets = ? WHERE stack_id = 'stack-1'`, encodeStringList([]string{"DB"}))

	src, err := svc.SetStackSource(t.Context(), "web", "u", StackSourceInput{RepoID: "repo-w", Branch: "other", ComposePath: "deploy/compose.yml"})
	if err != nil || !slices.Equal(src.AllowedSecrets, []string{"DB"}) {
		t.Fatalf("same repository: %+v, %v; want the list kept", src, err)
	}
	src, err = svc.SetStackSource(t.Context(), "web", "u", StackSourceInput{RepoID: "repo-w2", Branch: wbBranch, ComposePath: "deploy/compose.yml"})
	if err != nil || len(src.AllowedSecrets) != 0 {
		t.Fatalf("another repository: %+v, %v; want the list cleared", src, err)
	}
}

func TestAllowedSecretsOfIsTheStackInTheTargetEnvironment(t *testing.T) {
	database := newTestDB(t)
	svc := NewService(database, nil)
	t.Cleanup(svc.Close)
	mustExec(t, database, `INSERT INTO stacks (id, name, project_path, environment_id) VALUES ('st-a', 'web', '/x', 'env-a')`)
	mustExec(t, database, `INSERT INTO gitops_stack_sources (id, stack_id, repo_id, branch, compose_path, allowed_secrets) VALUES ('s', 'st-a', 'r', 'main', 'c.yml', ?)`, encodeStringList([]string{"DB"}))
	// An orphaned source of a stack that no longer exists lends nothing.
	mustExec(t, database, `INSERT INTO gitops_stack_sources (id, stack_id, repo_id, branch, compose_path, allowed_secrets) VALUES ('o', 'st-gone', 'r', 'main', 'c.yml', ?)`, encodeStringList([]string{"ROOT"}))
	if got, err := svc.allowedSecretsOf(t.Context(), "web", "env-a"); err != nil || !slices.Equal(got, []string{"DB"}) {
		t.Fatalf("env-a: %v, %v", got, err)
	}
	if got, err := svc.allowedSecretsOf(t.Context(), "web", "env-b"); err != nil || got != nil {
		t.Fatalf("a stack of that name in another environment lent its list: %v, %v", got, err)
	}
}

func TestPushRefusesAnExternalReferenceOffTheList(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	listSecrets(t, h.db, "web", "DB_PASSWORD")
	pushWebFiles(t, h, "x: ${secret:ext://vault/prod#root}\n", "")
	status, msg := pushResult(t, h)
	assertRefusal(t, status, msg, "web", "ext://vault/prod#root")
}

func TestAnExternalReferenceOnTheListPasses(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	listSecrets(t, h.db, "web", "ext://vault/prod#root")
	pushWebFiles(t, h, "x: ${secret:ext://vault/prod#root}\n", "")
	if status, msg := pushResult(t, h); status != resultOK {
		t.Fatalf("status=%s message=%q, want a listed external reference to pass", status, msg)
	}
}

func TestListingAnExternalReferenceNeedsTheGlobalSecretsUse(t *testing.T) {
	r, ph, _ := allowListHarness(t)
	ph.svc.SetPermissionChecker(secretsUseOn{"env-1": true})
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["ext://vault/prod#root"]}`); rec.Code != http.StatusForbidden {
		t.Fatalf("without the global grant: %d %s, want 403", rec.Code, rec.Body)
	}
	ph.svc.SetPermissionChecker(secretsUseOn{"": true})
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["ext://vault/prod#root"]}`); rec.Code != http.StatusOK {
		t.Fatalf("with the global grant: %d %s, want 200", rec.Code, rec.Body)
	}
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["ext://"]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("a malformed external reference: %d, want 400", rec.Code)
	}
}

func TestPushDeploysReferencesOnTheList(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "stacks/web/.env", "main", true)
	listSecrets(t, h.db, "web", "DB_PASSWORD", "API_KEY")
	h.red.stored = map[string]string{"X": "${secret:API_KEY}"}
	pushWebFiles(t, h, "x: ${secret:DB_PASSWORD}\n", "X=${secret:API_KEY}\n")
	if status, msg := pushResult(t, h); status != resultOK {
		t.Fatalf("status=%s message=%q, want listed references deployed", status, msg)
	}
	if got := h.red.called(); len(got) != 1 {
		t.Fatalf("redeploys = %v, want one", got)
	}
}

func TestPromotionRefusesAReferenceOffTheList(t *testing.T) {
	database := newTestDB(t)
	seedDeployPipeline(t, database, true)
	svc, _ := newPreviewService(t, database, allowAll{})
	svc.setComposeFetcher(func(context.Context, composeRequest) (string, error) {
		return "x: ${secret:PROD_ROOT}\n", nil
	})
	prom, err := svc.Promote(context.Background(), "pipe-d", PromoteInput{StageID: "stage-1", CommitSHA: deploySHA})
	if err != nil {
		t.Fatal(err)
	}
	status, lastError, _, _ := promotionRow(t, database, prom.ID)
	if status != promotionFailed {
		t.Fatalf("status = %s, want failed", status)
	}
	for _, want := range []string{string(ErrGitopsSecretNotAllowed), "gitops-web-app-staging", "PROD_ROOT"} {
		if !strings.Contains(lastError, want) {
			t.Fatalf("last_error %q lacks %q", lastError, want)
		}
	}
	if deploys, _, _ := deployerOf(t, svc).snapshot(); len(deploys) != 0 {
		t.Fatalf("a refused promotion deployed: %+v", deploys)
	}

	// The same reference, listed on the stage stack's Git source, deploys.
	mustExec(t, database, `INSERT INTO stacks (id, name, project_path, environment_id) VALUES ('id-stage', 'gitops-web-app-staging', '/x', 'env-staging')`)
	mustExec(t, database, `INSERT INTO gitops_stack_sources (id, stack_id, repo_id, branch, compose_path, allowed_secrets) VALUES ('s1', 'id-stage', 'repo-d', 'main', 'deploy/compose.yml', ?)`,
		encodeStringList([]string{"PROD_ROOT"}))
	prom, err = svc.Promote(context.Background(), "pipe-d", PromoteInput{StageID: "stage-1", CommitSHA: deploySHA})
	if err != nil {
		t.Fatal(err)
	}
	if status, lastError, _, _ := promotionRow(t, database, prom.ID); status != promotionSucceeded {
		t.Fatalf("listed reference: status=%s last_error=%q, want succeeded", status, lastError)
	}
}

// secretsUseOn grants secrets.use on the environments it names ("" is the global grant).
type secretsUseOn map[string]bool

func (g secretsUseOn) HasPermission(_ context.Context, _, envID string, perm rbac.Permission) (bool, error) {
	return perm == "secrets.use" && g[envID], nil
}

type grantAll struct{}

func (grantAll) HasPermission(context.Context, string, string, rbac.Permission) (bool, error) {
	return true, nil
}

// allowListHarness is a push harness whose service can read the vault.
func allowListHarness(t *testing.T) (*chi.Mux, *pushHarness, *bool) {
	t.Helper()
	ph := newPushHarness(t)
	enc, err := encryption.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	vault := secrets.NewService(ph.db, enc, grantAll{})
	ph.svc.vault = vault
	env, stack := "env-1", "web"
	for _, req := range []secrets.CreateRequest{
		{Name: "GLOBAL_KEY", Scope: secrets.ScopeGlobal, Value: "g"},
		{Name: "ENV_KEY", Scope: secrets.ScopeEnvironment, EnvironmentID: &env, Value: "e"},
		{Name: "STACK_KEY", Scope: secrets.ScopeStack, EnvironmentID: &env, StackName: &stack, Value: "s"},
	} {
		if _, _, err := vault.Create(t.Context(), "u1", env, req); err != nil {
			t.Fatalf("creating %s: %v", req.Name, err)
		}
	}
	ph.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	ph.svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "id-web"})
	canManage := true
	ph.svc.SetStackPermission(func(context.Context, string, string, string) (bool, error) { return canManage, nil })
	h := NewHandler(testAppDeps(ph.db))
	h.service.Close()
	h.service = ph.svc
	h.app.AuditLog = audit.NewLogger(ph.db, "test-secret")
	r := chi.NewRouter()
	r.Put("/gitops/stacks/{name}/allowed-secrets", h.HandleSetAllowedSecrets)
	return r, ph, &canManage
}

func storedList(t *testing.T, database *sql.DB) []string {
	t.Helper()
	var raw string
	if err := database.QueryRow(`SELECT allowed_secrets FROM gitops_stack_sources WHERE stack_id = 'id-web'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	return decodeStringList(raw)
}

func TestSettingTheAllowListNeedsStacksManage(t *testing.T) {
	r, ph, canManage := allowListHarness(t)
	ph.svc.SetPermissionChecker(secretsUseOn{"": true, "env-1": true})
	*canManage = false
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["GLOBAL_KEY"]}`); rec.Code != http.StatusForbidden {
		t.Fatalf("without stacks.manage: %d %s, want 403", rec.Code, rec.Body)
	}
	if got := storedList(t, ph.db); len(got) != 0 {
		t.Fatalf("a refused change stored %v", got)
	}
}

func TestSettingTheAllowListNeedsSecretsUseAtEachSecretsScope(t *testing.T) {
	r, ph, _ := allowListHarness(t)
	// secrets.use on env-1 only: the global secret needs the global grant.
	ph.svc.SetPermissionChecker(secretsUseOn{"env-1": true})
	rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["ENV_KEY","GLOBAL_KEY"]}`)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), string(ErrGitopsAllowedSecretsDenied)) ||
		!strings.Contains(rec.Body.String(), "GLOBAL_KEY") {
		t.Fatalf("global secret without the global grant: %d %s, want 403 naming GLOBAL_KEY", rec.Code, rec.Body)
	}
	if got := storedList(t, ph.db); len(got) != 0 {
		t.Fatalf("a refused change stored %v", got)
	}
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["NO_SUCH_SECRET"]}`); rec.Code != http.StatusForbidden {
		t.Fatalf("unknown secret: %d %s, want the same 403", rec.Code, rec.Body)
	}
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["ENV_KEY","STACK_KEY"]}`); rec.Code != http.StatusOK {
		t.Fatalf("env and stack secrets with secrets.use on env-1: %d %s, want 200", rec.Code, rec.Body)
	}
	if got := storedList(t, ph.db); !slices.Equal(got, []string{"ENV_KEY", "STACK_KEY"}) {
		t.Fatalf("stored %v", got)
	}
	// Removing an entry grants nothing, so it needs no secrets.use.
	ph.svc.SetPermissionChecker(secretsUseOn{})
	rec = doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["STACK_KEY"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("removal: %d %s, want 200", rec.Code, rec.Body)
	}
	var body struct {
		Data StackSource `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || !slices.Equal(body.Data.AllowedSecrets, []string{"STACK_KEY"}) {
		t.Fatalf("response %s, want the source with the new list", rec.Body)
	}
	if n := countRows(t, ph.db, `SELECT COUNT(*) FROM audit_logs WHERE action = 'gitops.stack_source.allowed_secrets'`); n != 2 {
		t.Fatalf("%d audit rows, want one per saved change", n)
	}
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["not a name"]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("malformed name: %d, want 400", rec.Code)
	}
}

func TestSeedingListsWhatALinkedStackAlreadyUsesOnce(t *testing.T) {
	h := newPushHarness(t)
	h.stack(t, "web", "stacks/web/compose.yml", "", "main", true)
	h.stack(t, "api", "stacks/api/compose.yml", "", "main", false)
	mustExec(t, h.db, `UPDATE gitops_stack_sources SET allowed_secrets_seed = 1 WHERE stack_id = 'id-web'`)
	h.svc.AttachWritebackDeps(&fakeWritebackDeps{stackID: "id-web",
		compose: "x: ${secret:IN_COMPOSE}\ny: ${secret:ext://vault/p}\nz: ${secret:lower}\n", env: map[string]string{"A": "${secret:IN_ENV}", "B": "plain"}})
	h.svc.SetAudit(audit.NewLogger(h.db, "test-secret"))

	n, err := h.svc.SeedAllowedSecrets(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("seeded %d, %v; want 1 stack", n, err)
	}
	if got := storedList(t, h.db); !slices.Equal(got, []string{"IN_COMPOSE", "IN_ENV"}) {
		t.Fatalf("seeded %v", got)
	}
	var apiList string
	if err := h.db.QueryRow(`SELECT allowed_secrets FROM gitops_stack_sources WHERE stack_id = 'id-api'`).Scan(&apiList); err != nil || apiList != "" {
		t.Fatalf("a stack not marked for seeding got %q", apiList)
	}
	if n, err := h.svc.SeedAllowedSecrets(t.Context()); err != nil || n != 0 {
		t.Fatalf("second run seeded %d, %v; want nothing", n, err)
	}
	if c := countRows(t, h.db, `SELECT COUNT(*) FROM audit_logs WHERE action = 'gitops.stack_source.allowed_secrets_seeded' AND entity_id = 'id-web'`); c != 1 {
		t.Fatalf("%d seeding audit rows, want exactly 1", c)
	}
}

func TestTheUpgradeMarksOnlyExistingSourcesForSeeding(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+t.TempDir()+"/m.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cerr := database.Close(); cerr != nil {
			t.Log(cerr)
		}
	})
	mustExec(t, database, `CREATE TABLE gitops_stack_sources (id TEXT PRIMARY KEY, stack_id TEXT NOT NULL)`)
	mustExec(t, database, `INSERT INTO gitops_stack_sources (id, stack_id) VALUES ('old', 'st-old')`)
	migration, err := migrationFiles.ReadFile("migrations/160_stack_allowed_secrets.sql")
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, database, string(migration))
	// A row written after the upgrade starts unmarked: a new link begins with an empty list.
	mustExec(t, database, `INSERT INTO gitops_stack_sources (id, stack_id) VALUES ('new', 'st-new')`)
	if n := countRows(t, database, `SELECT COUNT(*) FROM gitops_stack_sources WHERE allowed_secrets_seed = 1 AND id = 'old'`); n != 1 {
		t.Fatal("an existing source was not marked for seeding")
	}
	if n := countRows(t, database, `SELECT COUNT(*) FROM gitops_stack_sources WHERE allowed_secrets_seed = 0 AND allowed_secrets = '' AND id = 'new'`); n != 1 {
		t.Fatal("a new source was marked for seeding")
	}
	if err := refuseUnlistedSecrets("web", nil, "plain compose", map[string]string{"A": "1"}, nil); err != nil {
		t.Fatalf("files without references were refused: %v", err)
	}
	var refusal *SecretNotAllowedError
	if err := refuseUnlistedSecrets("web", nil, "", map[string]string{"A": "${secret:X}"}, nil); !errors.As(err, &refusal) || refusal.Stack != "web" || refusal.Secret != "X" {
		t.Fatalf("refusal = %v, want stack web and secret X", err)
	}
	if err := refuseUnlistedSecrets("web", nil, "", map[string]string{"A": "${secret:X}"}, map[string]string{"A": "${secret:X}"}); err != nil {
		t.Fatalf("a value equal to the saved one was refused: %v", err)
	}
}
