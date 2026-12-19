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
	"github.com/therealmcsparrow/mcharbor/core/auth"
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

// listingCaller is the secrets module behind the vault for these tests: it records what is
// approved, and approves only for a person holding secrets.use on the source (approve), the way
// the real per-source check does; anyone else only re-saves an approval that exists.
type listingCaller struct {
	approve bool
	// only, when set, limits approve to these references: the source of any other one refuses.
	only     map[string]bool
	approved map[listingKey]bool
}

// listingKey is one approval: a reference on a resource.
type listingKey struct {
	res secrets.ExternalResource
	ref string
}

func newListingCaller() *listingCaller { return &listingCaller{approved: map[listingKey]bool{}} }

func (c *listingCaller) has(res secrets.ExternalResource, ref string) bool {
	return c.approved[listingKey{res, ref}]
}

func (c *listingCaller) ExternalApproved(_ context.Context, ref secrets.ExternalRef, res secrets.ExternalResource) (bool, error) {
	return c.has(res, ref.Raw), nil
}

func (c *listingCaller) RevokeExternal(_ context.Context, ref secrets.ExternalRef, res secrets.ExternalResource) error {
	delete(c.approved, listingKey{res, ref.Raw})
	return nil
}

func (c *listingCaller) FetchExternal(_ context.Context, ref secrets.ExternalRef, _ secrets.ResolveScope) (string, error) {
	return "", &secrets.ExternalError{Ref: ref.Raw, Reason: secrets.ReasonNotApproved}
}

func (c *listingCaller) ApproveExternal(ctx context.Context, ref secrets.ExternalRef, res secrets.ExternalResource) error {
	if u := auth.UserFromContext(ctx); u != nil && c.approve && (c.only == nil || c.only[ref.Raw]) {
		c.approved[listingKey{res, ref.Raw}] = true
		return nil
	}
	if c.has(res, ref.Raw) {
		return nil
	}
	return &secrets.ExternalError{Ref: ref.Raw, Reason: secrets.ReasonDenied}
}

func (c *listingCaller) SourceEnvironment(context.Context, string) (string, bool, error) {
	return "", true, nil
}

func (c *listingCaller) RebindExternal(context.Context, string, string, string) error { return nil }

func (c *listingCaller) ForgetExternal(context.Context, string, string) error { return nil }

// TestListingAnExternalReferenceApprovesItForTheStack: the allow-list no longer takes a global
// secrets.use stand-in for an `ext://` name; listing one is its source's per-source approval for
// this stack (its id, in its environment), refused to someone the source does not let use it.
func TestListingAnExternalReferenceApprovesItForTheStack(t *testing.T) {
	r, ph, _ := allowListHarness(t)
	caller := withListingCaller(t, ph)
	// A global secrets.use grant alone is not enough any more: the source decides.
	ph.svc.SetPermissionChecker(secretsUseOn{"": true})
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["ext://vault/prod#root"]}`); rec.Code != http.StatusForbidden {
		t.Fatalf("without secrets.use on the source: %d %s, want 403", rec.Code, rec.Body)
	}
	if len(caller.approved) != 0 || len(storedList(t, ph.db)) != 0 {
		t.Fatalf("a refused listing approved %v or stored %v", caller.approved, storedList(t, ph.db))
	}
	caller.approve = true
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["ext://vault/prod#root"]}`); rec.Code != http.StatusOK {
		t.Fatalf("with secrets.use on the source: %d %s, want 200", rec.Code, rec.Body)
	}
	if !caller.has(webStack, "ext://vault/prod#root") {
		t.Fatalf("approved %v, want the reference on %+v (the resource a deploy resolves under)", caller.approved, webStack)
	}
	for _, bad := range []string{"ext://", "ext://Vault/prod", "ext://vault/../prod"} {
		if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["`+bad+`"]}`); rec.Code != http.StatusBadRequest {
			t.Fatalf("a malformed external reference %q: %d, want 400", bad, rec.Code)
		}
	}
}

// webStack is the resource the allow-list harness's stack resolves under.
var webStack = secrets.ExternalResource{Type: "stack", ID: "id-web", EnvironmentID: "env-1"}

func withListingCaller(t *testing.T, ph *pushHarness) *listingCaller {
	t.Helper()
	caller := newListingCaller()
	reg := secrets.NewCallerRegistry()
	if err := reg.Register(caller); err != nil {
		t.Fatal(err)
	}
	ph.svc.vault = secrets.NewServiceWithCallers(ph.db, nil, grantAll{}, reg)
	return caller
}

// TestAllowListChangeIsAllOrNothing: one refused `ext://` name, or a list that cannot be saved,
// leaves no approval behind from the same change, while an approval that existed before stays.
func TestAllowListChangeIsAllOrNothing(t *testing.T) {
	r, ph, _ := allowListHarness(t)
	caller := withListingCaller(t, ph)
	caller.approve = true
	caller.only = map[string]bool{"ext://vault/a": true}
	caller.approved[listingKey{webStack, "ext://vault/kept"}] = true

	body := `{"secrets":["ext://vault/a","ext://vault/b","ext://vault/kept"]}`
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", body); rec.Code != http.StatusForbidden {
		t.Fatalf("a change with one refused name: %d %s, want 403", rec.Code, rec.Body)
	}
	if caller.has(webStack, "ext://vault/a") || !caller.has(webStack, "ext://vault/kept") || len(storedList(t, ph.db)) != 0 {
		t.Fatalf("a refused change must undo only its own approvals: %v, list %v", caller.approved, storedList(t, ph.db))
	}

	// Every name is approved, but the list cannot be saved: the new approval is undone too.
	caller.only = nil
	mustExec(t, ph.db, `CREATE TRIGGER refuse_list BEFORE UPDATE ON gitops_stack_sources BEGIN SELECT RAISE(ABORT, 'disk full'); END`)
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["ext://vault/a"]}`); rec.Code == http.StatusOK {
		t.Fatal("a list that could not be saved was reported saved")
	}
	if caller.has(webStack, "ext://vault/a") {
		t.Fatalf("an approval survived a list that was not saved: %v", caller.approved)
	}
}

// TestRemovingAnExternalNameRevokesItsApproval: taking an `ext://` name off the list withdraws
// the stack's approval, so a value pushed earlier stops resolving; a vault name grants nothing to undo.
func TestRemovingAnExternalNameRevokesItsApproval(t *testing.T) {
	r, ph, _ := allowListHarness(t)
	caller := withListingCaller(t, ph)
	caller.approve = true
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["ext://vault/a","ext://vault/b"]}`); rec.Code != http.StatusOK {
		t.Fatalf("listing: %d %s", rec.Code, rec.Body)
	}
	if rec := doAs(r, http.MethodPut, "/gitops/stacks/web/allowed-secrets", `{"secrets":["ext://vault/b"]}`); rec.Code != http.StatusOK {
		t.Fatalf("removing one: %d %s", rec.Code, rec.Body)
	}
	if caller.has(webStack, "ext://vault/a") || !caller.has(webStack, "ext://vault/b") {
		t.Fatalf("after removing ext://vault/a: %v", caller.approved)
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
