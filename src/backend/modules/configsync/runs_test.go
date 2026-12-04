// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

func openRunsDB(t *testing.T) *sql.DB {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "runs.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	return database
}

func TestApplyRunCountsOnlyAppliedStepsByAction(t *testing.T) {
	res := ApplyResult{Applied: 3, Skipped: 1, Failed: 1, Results: []StepResult{
		{Step: Step{Action: ActionCreate}, Status: StatusApplied},
		{Step: Step{Action: ActionChange}, Status: StatusApplied},
		{Step: Step{Action: ActionDelete}, Status: StatusApplied},
		{Step: Step{Action: ActionCreate}, Status: StatusSkipped},
		{Step: Step{Action: ActionChange}, Status: StatusFailed, Error: "boom"},
	}}
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	run := ApplyRun("u1", "op", true, "fp", now, now.Add(time.Second), res, nil)
	if run.Created != 1 || run.Changed != 1 || run.Deleted != 1 || run.Skipped != 1 || run.Failed != 1 {
		t.Fatalf("counts: %+v", run)
	}
	if run.Status != RunFailed || run.Error != "boom" || !run.Prune || run.User != "op" {
		t.Fatalf("a failed step makes the run failed and keeps its message: %+v", run)
	}
}

func TestApplyRunClassifiesARefusalAndAnError(t *testing.T) {
	now := time.Now()
	if r := ApplyRun("u", "op", false, "", now, now, ApplyResult{}, ErrStalePlan); r.Status != RunRefused {
		t.Fatalf("a stale plan is refused, got %q", r.Status)
	}
	if r := ApplyRun("u", "op", false, "", now, now, ApplyResult{}, errors.New("disk gone")); r.Status != RunError || r.Error == "" {
		t.Fatalf("an unexpected failure is an error with its cause: %+v", r)
	}
	if r := ApplyRun("u", "op", false, "", now, now, ApplyResult{Applied: 2}, nil); r.Status != RunSuccess {
		t.Fatalf("a clean apply succeeds, got %q", r.Status)
	}
}

func TestRunStoreRoundTripFiltersAndPages(t *testing.T) {
	ctx := context.Background()
	store := NewRunStore(openRunsDB(t))
	base := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		at := base.Add(time.Duration(i) * time.Hour).Format(time.RFC3339)
		status := RunSuccess
		if i == 3 {
			status = RunFailed
		}
		if _, err := store.Record(ctx, Run{StartedAt: at, FinishedAt: at, User: "op", Created: i, Status: status, Prune: i == 4}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := store.ListRuns(ctx, RunQuery{Limit: 2})
	if err != nil || page.Total != 5 || len(page.Items) != 2 || page.Items[0].Created != 4 || !page.Items[0].Prune {
		t.Fatalf("newest first, paged: %+v %v", page, err)
	}
	page, err = store.ListRuns(ctx, RunQuery{Limit: 2, Offset: 4})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Created != 0 {
		t.Fatalf("offset reaches the oldest: %+v", page)
	}
	page, err = store.ListRuns(ctx, RunQuery{Status: RunFailed})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].Created != 3 {
		t.Fatalf("status filter: %+v", page)
	}
	page, err = store.ListRuns(ctx, RunQuery{From: base.Add(time.Hour).Format(time.RFC3339), To: base.Add(2 * time.Hour).Format(time.RFC3339)})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Fatalf("range filter is inclusive: %+v", page)
	}
	if page, err = store.ListRuns(ctx, RunQuery{Mode: RunModePlan}); err != nil || page.Total != 0 {
		t.Fatalf("no plan rows were written: %+v", page)
	}
}

func TestNilRunStoreRecordsNothingAndListsEmpty(t *testing.T) {
	var s *RunStore
	if id, err := s.Record(context.Background(), Run{}); id != "" || err != nil {
		t.Fatalf("nil store: %q %v", id, err)
	}
	if page, err := s.ListRuns(context.Background(), RunQuery{}); err != nil || page.Items == nil || len(page.Items) != 0 {
		t.Fatalf("a nil store lists an empty, non-null page: %+v %v", page, err)
	}
}

func runsHandler(t *testing.T) (*Handler, *fakeKind) {
	t.Helper()
	database := openRunsDB(t)
	k := newFakeKind("Policy", "updates")
	svc := NewService(k)
	svc.SetRuns(NewRunStore(database))
	app := &router.AppDeps{
		DB: database, RBACService: rbac.NewService(database),
		AuditLog: audit.NewLogger(database, "test"), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	return NewHandler(app, svc), k
}

func systemReq(method, target string, body []byte) *http.Request {
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	return req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "system", Username: "root"}))
}

func TestHandleApplyRecordsARunAndRunsRouteReturnsIt(t *testing.T) {
	h, k := runsHandler(t)
	content := "apiVersion: " + APIVersion + "\nkind: Policy\nmetadata:\n  name: nightly\nspec:\n  a: 1\n"
	docs, err := DecodeBundle(FormatYAML, content)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := h.svc.Plan(context.Background(), docs, false, allowAll)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(ApplyRequest{Format: FormatYAML, Content: content, Fingerprint: plan.Fingerprint})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.HandleApply(rec, systemReq(http.MethodPost, "/apply", body))
	if rec.Code != http.StatusOK || len(k.items) != 1 {
		t.Fatalf("apply: %d %s", rec.Code, rec.Body.String())
	}
	stale := httptest.NewRecorder()
	body, err = json.Marshal(ApplyRequest{Format: FormatYAML, Content: content, Fingerprint: "nope"})
	if err != nil {
		t.Fatal(err)
	}
	h.HandleApply(stale, systemReq(http.MethodPost, "/apply", body))
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale apply: %d", stale.Code)
	}

	out := httptest.NewRecorder()
	h.HandleRuns(out, systemReq(http.MethodGet, "/runs?per_page=10", nil))
	var env struct {
		Data RunPage `json:"data"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &env); err != nil || out.Code != http.StatusOK {
		t.Fatalf("runs: %d %s", out.Code, out.Body.String())
	}
	if env.Data.Total != 2 {
		t.Fatalf("both the applied and the refused apply are recorded: %+v", env.Data)
	}
	got := map[string]Run{}
	for _, r := range env.Data.Items {
		got[r.Status] = r
	}
	if got[RunSuccess].Created != 1 || got[RunSuccess].User != "root" || got[RunRefused].Created != 0 {
		t.Fatalf("run contents: %+v", got)
	}
}

func TestRunsRouteRejectsABadRange(t *testing.T) {
	h, _ := runsHandler(t)
	rec := httptest.NewRecorder()
	h.HandleRuns(rec, systemReq(http.MethodGet, "/runs?from=yesterday", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a non-RFC 3339 from is a 400, got %d", rec.Code)
	}
}

func TestRunsRouteIsGatedByConfigSyncViewOnly(t *testing.T) {
	reg := apispec.NewRegistry()
	mux := chi.NewRouter()
	r := apispec.NewRouter(mux, reg, "/api", apispec.GroupProtected)
	registerRunRoutes(r, &Handler{}, &router.AppDeps{})
	var keys []string
	for _, op := range reg.Operations() {
		if op.Path == "/api/runs" && op.Method == http.MethodGet {
			keys = op.PermissionKeys()
		}
	}
	if len(keys) != 1 || keys[0] != string(rbac.PermConfigSyncView) {
		t.Fatalf("GET runs is gated by %v, want only config_sync.view (not audit.view)", keys)
	}
}

func TestRunsRouteRefusesAnUnauthenticatedCaller(t *testing.T) {
	h, _ := runsHandler(t)
	rec := httptest.NewRecorder()
	h.HandleRuns(rec, httptest.NewRequest(http.MethodGet, "/runs", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no user is a 401, got %d", rec.Code)
	}
}
