// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// backupGateFixture mounts the real gitops routes over the real RBAC service, so the
// route gates, PinEnvToResource and the handler's own scope checks all run for real.
type backupGateFixture struct {
	router http.Handler
	svc    *Service
	deps   *fakeBackupDeps
	planA  string
	planB  string
	planU  string
	commit string
}

const (
	gateEnvA = "env-a"
	gateEnvB = "env-b"
)

func newBackupGateFixture(t *testing.T) *backupGateFixture {
	t.Helper()
	bare := emptyBare(t)
	database := newTestDB(t)
	now := time.Now().UTC().Format(time.RFC3339)
	for _, env := range []string{gateEnvA, gateEnvB} {
		mustExec(t, database, `INSERT INTO environments (id, name) VALUES (?, ?)`, env, env)
	}
	mustExec(t, database,
		`INSERT INTO git_repos (id, name, url, branch, auth_type, created_at, updated_at) VALUES ('repo-b', 'repo-b', ?, 'master', 'token', ?, ?)`,
		bare, now, now)

	perms := `["backups.view","backups.manage","backups.delete","restore.view","restore.run"]`
	mustExec(t, database, `INSERT INTO roles (id, name, permissions) VALUES ('backuper', 'backuper', ?)`, perms)
	for _, u := range []string{"user-a", "user-global"} {
		mustExec(t, database, `INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, u, u)
	}
	mustExec(t, database, `INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-a', 'user-a', 'backuper', ?)`, gateEnvA)
	mustExec(t, database, `INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-g', 'user-global', 'backuper', NULL)`)

	app := testAppDeps(database)
	app.RBACService = rbac.NewService(database)
	svc := Mount(app, nil, nil, nil)
	t.Cleanup(func() {
		svc.mu.RLock()
		sched := svc.scheduler
		svc.mu.RUnlock()
		sched.Stop()
		svc.Close()
	})
	svc.SetDataDir(t.TempDir())
	deps := &fakeBackupDeps{url: bare, files: []ConfigFile{stackDoc("shop", "kind: Stack\n")}}
	svc.AttachConfigBackupDeps(deps)

	root := chi.NewRouter()
	root.Route("/api", func(r chi.Router) { app.MountProtectedRoutes(r) })

	f := &backupGateFixture{router: root, svc: svc, deps: deps}
	save := func(env string) string {
		plan, err := svc.SaveBackupPlan(context.Background(), "", "seed", BackupPlanInput{
			Name: "plan-" + env, RepoID: "repo-b", Branch: wbBranch, PathPrefix: "p-" + env, Cron: "0 3 * * *", EnvironmentID: env,
		})
		if err != nil {
			t.Fatalf("seeding a plan for %q: %v", env, err)
		}
		return plan.ID
	}
	f.planA, f.planB, f.planU = save(gateEnvA), save(gateEnvB), save("")
	run, err := svc.RunBackupPlan(context.Background(), f.planA, BackupTriggerManual, operator)
	if err != nil {
		t.Fatalf("seeding a restore point: %v", err)
	}
	f.commit = run.Commit
	return f
}

func (f *backupGateFixture) call(t *testing.T, userID, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "/api/gitops/stack-backups"+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: userID, Username: userID}))
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *backupGateFixture) planInput(env string) BackupPlanInput {
	return BackupPlanInput{Name: "edited", RepoID: "repo-b", Branch: wbBranch, PathPrefix: "edited", Cron: "0 4 * * *", EnvironmentID: env}
}

func (f *backupGateFixture) listed(t *testing.T, userID, query string) []string {
	t.Helper()
	rec := f.call(t, userID, http.MethodGet, "/"+query, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %q as %s: %d %s", query, userID, rec.Code, rec.Body)
	}
	var out struct {
		Data []BackupPlan `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(out.Data))
	for _, p := range out.Data {
		ids = append(ids, p.ID)
	}
	return ids
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int, what string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s: got %d, want %d: %s", what, rec.Code, want, strings.TrimSpace(rec.Body.String()))
	}
}

func hasID(ids []string, id string) bool {
	for _, got := range ids {
		if got == id {
			return true
		}
	}
	return false
}

func TestBackupPlanRoutesScopedGrantManagesOnlyItsEnvironment(t *testing.T) {
	f := newBackupGateFixture(t)
	for _, q := range []string{"?env=" + gateEnvA, "?env=" + gateEnvB, ""} {
		wantStatus(t, f.call(t, "user-a", http.MethodPut, "/"+f.planB+"/"+q, f.planInput("")), http.StatusForbidden, "update plan B"+q)
		wantStatus(t, f.call(t, "user-a", http.MethodPost, "/"+f.planB+"/run"+q, nil), http.StatusForbidden, "run plan B"+q)
		wantStatus(t, f.call(t, "user-a", http.MethodDelete, "/"+f.planB+q, nil), http.StatusForbidden, "delete plan B"+q)
		wantStatus(t, f.call(t, "user-a", http.MethodPut, "/"+f.planU+"/"+q, f.planInput("")), http.StatusForbidden, "update unscoped plan"+q)
		wantStatus(t, f.call(t, "user-a", http.MethodPost, "/"+f.planU+"/run"+q, nil), http.StatusForbidden, "run unscoped plan"+q)
		wantStatus(t, f.call(t, "user-a", http.MethodDelete, "/"+f.planU+q, nil), http.StatusForbidden, "delete unscoped plan"+q)
	}
	for _, id := range []string{f.planB, f.planU} {
		if _, err := f.svc.BackupPlanByID(context.Background(), id); err != nil {
			t.Fatalf("a refused request must leave plan %s in place: %v", id, err)
		}
	}

	// ?env=B or none on A's own plan still decides on A, because the pin reads the plan's environment.
	wantStatus(t, f.call(t, "user-a", http.MethodPut, "/"+f.planA+"/?env="+gateEnvB, f.planInput("")), http.StatusOK, "update plan A, ?env=B")
	wantStatus(t, f.call(t, "user-a", http.MethodPut, "/"+f.planA+"/?env="+gateEnvA, f.planInput(gateEnvA)), http.StatusOK, "update plan A")
	wantStatus(t, f.call(t, "user-a", http.MethodPost, "/"+f.planA+"/run?env="+gateEnvA, nil), http.StatusOK, "run plan A")
	wantStatus(t, f.call(t, "user-a", http.MethodPut, "/"+f.planA+"/?env="+gateEnvA, f.planInput(gateEnvB)), http.StatusConflict, "moving plan A to B")

	created := f.call(t, "user-a", http.MethodPost, "/?env="+gateEnvA, f.planInput(gateEnvA))
	wantStatus(t, created, http.StatusOK, "create a plan scoped to A")
	var out struct {
		Data BackupPlan `json:"data"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &out); err != nil || out.Data.EnvironmentID != gateEnvA {
		t.Fatalf("created plan = %+v, %v", out.Data, err)
	}
	wantStatus(t, f.call(t, "user-a", http.MethodDelete, "/"+out.Data.ID+"?env="+gateEnvA, nil), http.StatusNoContent, "delete the plan scoped to A")
	wantStatus(t, f.call(t, "user-a", http.MethodDelete, "/"+f.planA+"?env="+gateEnvA, nil), http.StatusNoContent, "delete plan A")
}

func TestBackupPlanListShowsOnlyTheEnvironmentsPlans(t *testing.T) {
	f := newBackupGateFixture(t)
	got := f.listed(t, "user-a", "?env="+gateEnvA)
	if len(got) != 1 || got[0] != f.planA {
		t.Fatalf("a grant on A must list exactly plan A, got %v (A=%s B=%s unscoped=%s)", got, f.planA, f.planB, f.planU)
	}
	all := f.listed(t, "user-global", "")
	for _, id := range []string{f.planA, f.planB, f.planU} {
		if !hasID(all, id) {
			t.Fatalf("the global grant must list plan %s, got %v", id, all)
		}
	}
}

func TestBackupPlanGlobalGrantManagesEveryPlan(t *testing.T) {
	f := newBackupGateFixture(t)
	for _, id := range []string{f.planA, f.planB, f.planU} {
		wantStatus(t, f.call(t, "user-global", http.MethodPut, "/"+id+"/", f.planInput("")), http.StatusOK, "update "+id)
		wantStatus(t, f.call(t, "user-global", http.MethodPost, "/"+id+"/run", nil), http.StatusOK, "run "+id)
	}
	for _, env := range []string{gateEnvA, gateEnvB, ""} {
		wantStatus(t, f.call(t, "user-global", http.MethodPost, "/", f.planInput(env)), http.StatusOK, "create scoped to "+env)
	}
	for _, id := range []string{f.planA, f.planB, f.planU} {
		wantStatus(t, f.call(t, "user-global", http.MethodDelete, "/"+id, nil), http.StatusNoContent, "delete "+id)
	}
}

func TestBackupPlanCreateRefusesAScopeTheCallerHoldsNoGrantOn(t *testing.T) {
	f := newBackupGateFixture(t)
	before := f.listed(t, "user-global", "")
	wantStatus(t, f.call(t, "user-a", http.MethodPost, "/?env="+gateEnvA, f.planInput(gateEnvB)), http.StatusForbidden, "plan scoped to B with ?env=A")
	wantStatus(t, f.call(t, "user-a", http.MethodPost, "/?env="+gateEnvA, f.planInput("")), http.StatusForbidden, "unscoped plan with ?env=A")
	wantStatus(t, f.call(t, "user-a", http.MethodPost, "/?env="+gateEnvB, f.planInput(gateEnvA)), http.StatusForbidden, "plan scoped to A with ?env=B")
	wantStatus(t, f.call(t, "user-a", http.MethodPost, "/", f.planInput(gateEnvA)), http.StatusForbidden, "no ?env= at all")
	if after := f.listed(t, "user-global", ""); len(after) != len(before) {
		t.Fatalf("a refused create must not write a plan: %v -> %v", before, after)
	}
}

func TestBackupRestoreOnAScopedPlanCannotReachAnotherEnvironment(t *testing.T) {
	f := newBackupGateFixture(t)
	body := BackupRestorePlanInput{Commit: f.commit}
	for _, q := range []string{"?env=" + gateEnvA, "?env=" + gateEnvB} {
		wantStatus(t, f.call(t, "user-a", http.MethodPost, "/"+f.planB+"/restore/plan"+q, body), http.StatusForbidden, "preview on plan B"+q)
		wantStatus(t, f.call(t, "user-a", http.MethodPost, "/"+f.planB+"/restore/apply"+q, BackupRestoreInput{Commit: f.commit, Fingerprint: "fp-1"}), http.StatusForbidden, "apply on plan B"+q)
		wantStatus(t, f.call(t, "user-a", http.MethodPost, "/"+f.planU+"/restore/plan"+q, body), http.StatusForbidden, "preview on the unscoped plan"+q)
		wantStatus(t, f.call(t, "user-a", http.MethodPost, "/"+f.planU+"/restore/apply"+q, BackupRestoreInput{Commit: f.commit, Fingerprint: "fp-1"}), http.StatusForbidden, "apply on the unscoped plan"+q)
	}

	// On a plan scoped to A, the authorizer the restore engine receives answers only for A,
	// for the scoped caller and for the global one alike.
	for _, user := range []string{"user-a", "user-global"} {
		wantStatus(t, f.call(t, user, http.MethodPost, "/"+f.planA+"/restore/plan?env="+gateEnvA, body), http.StatusOK, user+" preview on plan A")
		assertScopedToA(t, f.deps.planCan, user+" preview")
		wantStatus(t, f.call(t, user, http.MethodPost, "/"+f.planA+"/restore/apply?env="+gateEnvA, BackupRestoreInput{Commit: f.commit, Fingerprint: "fp-1"}), http.StatusOK, user+" apply on plan A")
		assertScopedToA(t, f.deps.applyCan, user+" apply")
	}
}

func assertScopedToA(t *testing.T, can ConfigAuthorizer, what string) {
	t.Helper()
	if can == nil {
		t.Fatalf("%s: the engine received no authorizer", what)
	}
	for _, perm := range []string{"restore.run", "backups.manage", "containers.manage"} {
		for _, env := range []string{gateEnvB, ""} {
			if ok, err := can(context.Background(), env, perm); err != nil || ok {
				t.Fatalf("%s: %s on %q must be refused for a plan scoped to A, got %v, %v", what, perm, env, ok, err)
			}
		}
	}
	if ok, err := can(context.Background(), gateEnvA, "restore.run"); err != nil || !ok {
		t.Fatalf("%s: restore.run on A must be allowed, got %v, %v", what, ok, err)
	}
}
