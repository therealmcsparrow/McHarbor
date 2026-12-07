// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// fakeLink is an agent transport that answers each op from a table and records what it was sent.
type fakeLink struct {
	mu       sync.Mutex
	ready    error
	validate ValidateResult
	browse   map[string]BrowseResult
	cfgErr   error
	calls    []string
	bodies   map[string][]byte
}

func (f *fakeLink) DataRootReady() error { return f.ready }

func (f *fakeLink) DataRoot(_ context.Context, op string, body []byte, _ time.Duration, _ func([]byte)) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, op)
	if f.bodies == nil {
		f.bodies = map[string][]byte{}
	}
	f.bodies[op] = body
	switch op {
	case OpValidate:
		return json.Marshal(f.validate)
	case OpConfig:
		if f.cfgErr != nil {
			return nil, f.cfgErr
		}
		var in ConfigBody
		if err := json.Unmarshal(body, &in); err != nil {
			return nil, err
		}
		return json.Marshal(ConfigResult{Active: in.Root != "", Resolved: in.Root})
	case OpBrowse:
		if f.browse == nil {
			break
		}
		var in BrowseBody
		if err := json.Unmarshal(body, &in); err != nil {
			return nil, err
		}
		res, ok := f.browse[in.Path]
		if !ok {
			return nil, &coreagent.DataRootError{Code: "missing"}
		}
		return json.Marshal(res)
	case OpMkdir:
		var in MkdirBody
		if err := json.Unmarshal(body, &in); err != nil {
			return nil, err
		}
		return json.Marshal(MkdirResult{Path: in.Root + "/" + in.Rel})
	}
	return nil, &coreagent.DataRootError{Code: "unsupported"}
}

func (f *fakeLink) opCalls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

const (
	envAgent  = "env-1"
	envTCP    = "env-tcp"
	userScope = "user-scoped"
	userGlob  = "user-global"
	userView  = "user-view"
	userPick  = "user-browse"
)

type routeFixture struct {
	router http.Handler
	svc    *Service
	link   *fakeLink
	bus    *hooks.Bus
	demo   bool
}

func newRouteFixture(t *testing.T) *routeFixture {
	t.Helper()
	_, database := newTestStore(t)
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := database.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	mustExec(`UPDATE environments SET connection_type = 'agent'`)
	mustExec(`INSERT INTO environments (id, name, connection_type) VALUES (?, ?, 'tcp')`, envTCP, envTCP)
	mustExec(`INSERT INTO roles (id, name, permissions) VALUES ('env-admin', 'env-admin', '["environments.view","environments.manage"]')`)
	mustExec(`INSERT INTO roles (id, name, permissions) VALUES ('env-viewer', 'env-viewer', '["environments.view"]')`)
	mustExec(`INSERT INTO roles (id, name, permissions) VALUES ('env-browser', 'env-browser', '["data_root.browse"]')`)
	for _, u := range []string{userScope, userGlob, userView, userPick} {
		mustExec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, u, u)
	}
	mustExec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-s', ?, 'env-admin', ?)`, userScope, envAgent)
	mustExec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-g', ?, 'env-admin', NULL)`, userGlob)
	mustExec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-v', ?, 'env-viewer', NULL)`, userView)
	mustExec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur-b', ?, 'env-browser', ?)`, userPick, envAgent)

	f := &routeFixture{
		link: &fakeLink{validate: ValidateResult{Resolved: "/srv/data", OK: true, Errors: []Check{}, Warnings: []Check{}}},
		bus:  hooks.NewBus(hooks.WithWorkers(1)),
	}
	t.Cleanup(func() { _ = f.bus.Close(context.Background()) }) //nolint:errcheck // test teardown
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	app := &router.AppDeps{DB: database, Logger: logger, RBACService: rbac.NewService(database), AuditLog: audit.NewLogger(database, "test-secret")}
	f.svc = NewService(database, nil, nil, f.bus, func() bool { return f.demo }, logger)
	f.svc.agents = func(string) agentLink { return f.link }
	f.svc.requesterOK = func(context.Context, string) (bool, error) { return true, nil }
	Mount(app, NewHandler(app, f.svc))
	root := chi.NewRouter()
	root.Route("/api", func(r chi.Router) { app.MountProtectedRoutes(r) })
	f.router = root
	return f
}

func (f *routeFixture) call(t *testing.T, userID, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "/api/data-root/"+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: userID, Username: userID}))
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, want int, what string) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("%s: got %d, want %d: %s", what, rec.Code, want, strings.TrimSpace(rec.Body.String()))
	}
}

func codeOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var out struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out.Code
}

func storedRoot(t *testing.T, f *routeFixture, envID string) string {
	t.Helper()
	row, err := f.svc.store.Get(context.Background(), envID)
	if err != nil {
		return ""
	}
	return row.DataRoot
}

func TestPutNeedsAGlobalManageGrant(t *testing.T) {
	f := newRouteFixture(t)
	body := SettingsUpdate{DataRoot: "/srv/data"}
	for _, q := range []string{"", "?env=" + envAgent} {
		wantStatus(t, f.call(t, userScope, http.MethodPut, envAgent+q, body), http.StatusForbidden, "scoped grant PUT"+q)
		wantStatus(t, f.call(t, userScope, http.MethodPost, envAgent+"/validate"+q, Candidate{DataRoot: "/srv/data"}), http.StatusForbidden, "scoped grant validate"+q)
	}
	if got := storedRoot(t, f, envAgent); got != "" {
		t.Fatalf("a refused PUT stored %q", got)
	}
	// environments.view is global-scoped in the catalog, so an environment grant does not carry it either.
	wantStatus(t, f.call(t, userScope, http.MethodGet, envAgent, nil), http.StatusForbidden, "scoped grant GET")
	wantStatus(t, f.call(t, userView, http.MethodGet, envAgent, nil), http.StatusOK, "global view GET")
	wantStatus(t, f.call(t, userView, http.MethodPut, envAgent, body), http.StatusForbidden, "global view PUT")
	wantStatus(t, f.call(t, userGlob, http.MethodPut, envAgent, body), http.StatusOK, "global grant PUT")
	if got := storedRoot(t, f, envAgent); got != "/srv/data" {
		t.Fatalf("stored root = %q", got)
	}
}

func TestPutStoresTheResolvedPathAppliesItAndAuditsOldAndNew(t *testing.T) {
	f := newRouteFixture(t)
	changed := make(chan dr.Changed, 4)
	if _, err := hooks.Subscribe(f.bus, dr.ChangedEvent, func(_ context.Context, c dr.Changed) { changed <- c }); err != nil {
		t.Fatal(err)
	}
	f.link.validate.Resolved = "/srv/real"
	rec := f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/link"})
	wantStatus(t, rec, http.StatusOK, "PUT")
	var out struct {
		Data Settings `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Data.DataRoot != "/srv/real" || out.Data.AppliedRoot != "/srv/real" || out.Data.LastErrorCode != "" {
		t.Fatalf("settings = %+v, want the resolved root stored and applied", out.Data)
	}
	if calls := f.link.opCalls(); len(calls) != 2 || calls[0] != OpValidate || calls[1] != OpConfig {
		t.Fatalf("agent ops = %v, want validate then config", calls)
	}
	var severity, before, after string
	var n int
	if err := f.svc.db.QueryRow(`SELECT COUNT(*), MAX(severity), MAX(state_before), MAX(state_after) FROM audit_logs WHERE action = ? AND entity_id = ?`,
		AuditActionChanged, envAgent).Scan(&n, &severity, &before, &after); err != nil {
		t.Fatal(err)
	}
	if n != 1 || severity != "warning" || !strings.Contains(before, `"dataRoot":""`) || !strings.Contains(after, `"dataRoot":"/srv/real"`) {
		t.Fatalf("audit rows = %d, severity %q, before %s, after %s", n, severity, before, after)
	}
	select {
	case c := <-changed:
		if c.EnvironmentID != envAgent || c.DataRoot != "/srv/real" || c.PreviousRoot != "" || c.Reason != ChangeSet {
			t.Fatalf("Changed = %+v", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no Changed event published")
	}

	// The same value again is no change: no second audit row.
	wantStatus(t, f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/link"}), http.StatusOK, "PUT again")
	if err := f.svc.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = ?`, AuditActionChanged).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows after a no-op PUT = %d, %v", n, err)
	}
}

func TestPutRefusesAFailedCheckAndStoresNothing(t *testing.T) {
	f := newRouteFixture(t)
	f.link.validate = ValidateResult{Resolved: "/etc", OK: false, Errors: []Check{{Code: "denied_path"}}}
	rec := f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/etc"})
	wantStatus(t, rec, http.StatusBadRequest, "denied path")
	if got := codeOf(t, rec); got != string(ErrDataRootDeniedPath) {
		t.Fatalf("code = %q", got)
	}
	if !strings.Contains(rec.Body.String(), `"denied_path"`) {
		t.Fatalf("the failing check must come back in data: %s", rec.Body)
	}
	if got := storedRoot(t, f, envAgent); got != "" {
		t.Fatalf("a refused root was stored: %q", got)
	}
	for _, bad := range []string{"relative/path", "/srv/../etc", "/srv/a\x01b", "/" + strings.Repeat("a", 600)} {
		wantStatus(t, f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: bad}), http.StatusBadRequest, "syntax "+bad[:min(len(bad), 20)])
	}
	if calls := f.link.opCalls(); len(calls) != 1 {
		t.Fatalf("a syntax refusal must not reach the agent, ops = %v", calls)
	}
}

func TestPutNeedsWarningsAcknowledged(t *testing.T) {
	f := newRouteFixture(t)
	f.link.validate.Warnings = []Check{{Code: "not_root_owned"}}
	rec := f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/mnt/user/appdata"})
	wantStatus(t, rec, http.StatusConflict, "unacknowledged warnings")
	if got := codeOf(t, rec); got != string(ErrDataRootWarningsNotAcknowledged) {
		t.Fatalf("code = %q", got)
	}
	if got := storedRoot(t, f, envAgent); got != "" {
		t.Fatalf("stored %q without acknowledgement", got)
	}
	wantStatus(t, f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/mnt/user/appdata", AcknowledgeWarnings: true}), http.StatusOK, "acknowledged")
}

func TestWritesAreRefusedInDemoMode(t *testing.T) {
	f := newRouteFixture(t)
	f.demo = true
	rec := f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/data"})
	wantStatus(t, rec, http.StatusConflict, "demo PUT")
	if got := codeOf(t, rec); got != string(ErrDataRootDemoMode) {
		t.Fatalf("code = %q", got)
	}
	wantStatus(t, f.call(t, userGlob, http.MethodPost, envAgent+"/validate", Candidate{DataRoot: "/srv/data"}), http.StatusConflict, "demo validate")
	if calls := f.link.opCalls(); len(calls) != 0 {
		t.Fatalf("demo mode reached the agent: %v", calls)
	}
}

func TestPutAnswersConflictWhileAMoveRuns(t *testing.T) {
	f := newRouteFixture(t)
	f.svc.moveRunning = func(context.Context, string) (bool, error) { return true, nil }
	rec := f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/data"})
	wantStatus(t, rec, http.StatusConflict, "PUT during a move")
	if got := codeOf(t, rec); got != string(ErrDataRootMoveRunning) {
		t.Fatalf("code = %q", got)
	}
}

// localFunc is a LocalRunner from a function.
type localFunc func(ctx context.Context, envID, op string, body []byte) ([]byte, error)

func (l localFunc) Run(ctx context.Context, envID, op string, body []byte) ([]byte, error) {
	return l(ctx, envID, op, body)
}

func TestUnsupportedEnvironmentsAnswerAtOnce(t *testing.T) {
	f := newRouteFixture(t)
	// A working local runner must not make a tcp environment look local.
	f.svc.local = localFunc(func(ctx context.Context, _, op string, body []byte) ([]byte, error) {
		return f.link.DataRoot(ctx, op, body, 0, nil)
	})
	rec := f.call(t, userGlob, http.MethodPut, envTCP, SettingsUpdate{DataRoot: "/srv/data"})
	wantStatus(t, rec, http.StatusConflict, "tcp environment")
	if got := codeOf(t, rec); got != string(ErrDataRootUnsupported) {
		t.Fatalf("code = %q", got)
	}
	f.link.ready = coreagent.ErrDataRootUnsupported
	rec = f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/data"})
	wantStatus(t, rec, http.StatusConflict, "old agent")
	if got := codeOf(t, rec); got != string(ErrDataRootUnsupported) {
		t.Fatalf("code = %q", got)
	}
	if calls := f.link.opCalls(); len(calls) != 0 {
		t.Fatalf("an unsupported environment was sent %v", calls)
	}
	rec = f.call(t, userGlob, http.MethodGet, envAgent, nil)
	wantStatus(t, rec, http.StatusOK, "GET")
	if !strings.Contains(rec.Body.String(), `"supported":false`) || !strings.Contains(rec.Body.String(), ReasonAgentUnsupported) {
		t.Fatalf("GET must say why: %s", rec.Body)
	}
}

func TestClearingTheRootPushesAnEmptyConfig(t *testing.T) {
	f := newRouteFixture(t)
	wantStatus(t, f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/data"}), http.StatusOK, "set")
	wantStatus(t, f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: ""}), http.StatusOK, "clear")
	row, err := f.svc.store.Get(context.Background(), envAgent)
	if err != nil || row.DataRoot != "" || row.AppliedRoot != "" {
		t.Fatalf("after clear: %+v, %v", row, err)
	}
	if !strings.Contains(string(f.link.bodies[OpConfig]), `"root":""`) {
		t.Fatalf("last config = %s", f.link.bodies[OpConfig])
	}
}

func TestAFailedConfigLeavesTheRootStoredButNotApplied(t *testing.T) {
	f := newRouteFixture(t)
	f.link.cfgErr = &coreagent.DataRootError{Code: "not_writable"}
	rec := f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/data"})
	wantStatus(t, rec, http.StatusOK, "PUT")
	row, err := f.svc.store.Get(context.Background(), envAgent)
	if err != nil || row.DataRoot != "/srv/data" || row.AppliedRoot != "" || row.LastErrorCode != string(ErrDataRootApplyFailed) {
		t.Fatalf("row = %+v, %v", row, err)
	}
}

func TestRouteGatesAreGlobalForWritesAndPinnedForReads(t *testing.T) {
	reg := apispec.NewRegistry()
	app := &router.AppDeps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	MountRoutes(apispec.NewRouter(chi.NewRouter(), reg, "/api", apispec.GroupProtected), app, &Handler{})
	seen := map[string]bool{}
	for _, op := range reg.Operations() {
		if op.Path == "/api/data-root/{envId}/move-plan" || (op.Method == http.MethodPost && op.Path == "/api/data-root/{envId}/moves") {
			if len(op.Perms) != 2 || op.Perms[0].Keys[0] != rbac.PermEnvironmentsManage || op.Perms[1].Keys[0] != PermDataRootMove ||
				op.Perms[0].Scope != rbac.ScopeGlobal || op.Perms[1].Scope != rbac.ScopeGlobal {
				t.Fatalf("%s gates = %+v, want environments.manage and data_root.move granted globally", op.Path, op.Perms)
			}
			seen[op.Method+" "+op.Path] = true
			continue
		}
		if len(op.Perms) != 1 || len(op.Perms[0].Keys) != 1 {
			t.Fatalf("%s %s gates = %+v", op.Method, op.Path, op.Perms)
		}
		gate := op.Perms[0]
		seen[op.Method+" "+op.Path] = true
		switch op.Method {
		case http.MethodGet:
			if op.Path == "/api/data-root/{envId}/browse" {
				if gate.Keys[0] != PermDataRootBrowse || gate.Scope != rbac.ScopeEnvironment || gate.EnvParam != "envId" {
					t.Fatalf("GET %s gate = %+v, want data_root.browse pinned to envId", op.Path, gate)
				}
				continue
			}
			if op.Path != "/api/data-root/{envId}" {
				if gate.Keys[0] != rbac.PermEnvironmentsManage || gate.Scope != rbac.ScopeGlobal {
					t.Fatalf("GET %s gate = %+v, want environments.manage granted globally: it reveals paths, sizes and errors", op.Path, gate)
				}
				continue
			}
			if gate.Keys[0] != rbac.PermEnvironmentsView || gate.Scope != rbac.ScopeEnvironment || gate.EnvParam != "envId" {
				t.Fatalf("GET %s gate = %+v, want environments.view pinned to envId", op.Path, gate)
			}
		default:
			if strings.HasSuffix(op.Path, "/keep") || strings.HasSuffix(op.Path, "/delete-now") {
				if gate.Keys[0] != PermDataRootMove || gate.Scope != rbac.ScopeGlobal {
					t.Fatalf("%s %s gate = %+v, want data_root.move granted globally", op.Method, op.Path, gate)
				}
				continue
			}
			if gate.Keys[0] != rbac.PermEnvironmentsManage || gate.Scope != rbac.ScopeGlobal {
				t.Fatalf("%s %s gate = %+v, want environments.manage granted globally", op.Method, op.Path, gate)
			}
		}
	}
	for _, want := range []string{"GET /api/data-root/{envId}", "PUT /api/data-root/{envId}", "POST /api/data-root/{envId}/validate", "POST /api/data-root/{envId}/move-plan",
		"POST /api/data-root/{envId}/moves", "GET /api/data-root/{envId}/moves", "GET /api/data-root/{envId}/moves/{moveId}",
		"POST /api/data-root/{envId}/moves/{moveId}/items/{itemId}/keep", "POST /api/data-root/{envId}/moves/{moveId}/items/{itemId}/delete-now", "GET /api/data-root/{envId}/old-copies", "GET /api/data-root/{envId}/browse"} {
		if !seen[want] {
			t.Fatalf("route %s missing; have %v", want, seen)
		}
	}
}

func TestTheLocalEnvironmentValidatesThroughTheLocalRunner(t *testing.T) {
	f := newRouteFixture(t)
	if _, err := f.svc.db.Exec(`UPDATE environments SET connection_type = 'socket' WHERE id = ?`, envAgent); err != nil {
		t.Fatal(err)
	}
	var ops []string
	f.svc.local = localFunc(func(_ context.Context, envID, op string, _ []byte) ([]byte, error) {
		ops = append(ops, envID+":"+op)
		if op == OpConfig {
			return json.Marshal(ConfigResult{Active: true, Resolved: "/srv/local"})
		}
		return json.Marshal(ValidateResult{Resolved: "/srv/local", OK: true})
	})
	rec := f.call(t, userGlob, http.MethodPut, envAgent, SettingsUpdate{DataRoot: "/srv/local"})
	wantStatus(t, rec, http.StatusOK, "local PUT")
	if !slices.Equal(ops, []string{envAgent + ":" + OpValidate, envAgent + ":" + OpConfig}) || len(f.link.opCalls()) != 0 {
		t.Fatalf("local ops = %v, agent ops = %v", ops, f.link.opCalls())
	}
	row, err := f.svc.store.Get(context.Background(), envAgent)
	if err != nil || row.DataRoot != "/srv/local" || row.AppliedRoot != "/srv/local" {
		t.Fatalf("row = %+v, %v", row, err)
	}
}
