// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func (f *fixture) history(t *testing.T, envs ...string) HistoryPage {
	t.Helper()
	page, err := f.svc.History(context.Background(), HistoryFilter{EnvIDs: envs, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	return page
}

type drainRecorder struct {
	mu    sync.Mutex
	users []string
}

func (d *drainRecorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		d.mu.Lock()
		if u, ok := r.Context().Value(auth.UserContextKey).(*auth.User); ok {
			d.users = append(d.users, u.ID)
		}
		d.mu.Unlock()
		reply(w, `{"success":true,"data":{"moved":[{"id":"1","name":"vm1","target":"b"}],"failed":[{"id":"2","name":"vm2","reason":"no"}]}}`)
		return
	}
	reply(w, `{"success":true,"data":{"items":[]}}`)
}

func vmDecls() []plugincaps.Capability {
	return []plugincaps.Capability{{Plugin: "p-vm", SubjectType: "vm", LabelKey: "k", LabelNS: "ns", Routes: map[string]string{"plan": "/api/vm/x", "drain": "/api/vm/x"}}}
}

func TestHistoryRowsOnEveryEnterAndExitPath(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	rec := &drainRecorder{}
	f.svc.SetDrainer(NewDrainer(rec, vmDecls))
	user := &auth.User{ID: "u1", Username: "op"}

	if _, err := f.svc.Enter(ctx, operator, user, "env-1", EnterRequest{Reason: "kernel", Drain: true}); err != nil {
		t.Fatal(err)
	}
	page := f.history(t, "env-1")
	if page.Total != 1 || page.Items[0].EndedAt != nil || page.Items[0].Source != HistoryManual || !page.Items[0].Drained ||
		page.Items[0].Moved != 1 || page.Items[0].Failed != 1 || page.Items[0].StartedBy != "op" || page.Items[0].Reason != "kernel" {
		t.Fatalf("an active manual period with its drain counts: %+v", page.Items)
	}
	if _, err := f.svc.Exit(ctx, Actor{ID: "u2", Username: "other"}, "env-1"); err != nil {
		t.Fatal(err)
	}
	item := f.history(t, "env-1").Items[0]
	if item.EndedAt == nil || item.EndedBy != "other" {
		t.Fatalf("a manual exit closes the row as the operator: %+v", item)
	}

	until := f.clock.Add(10 * time.Minute).Format(time.RFC3339)
	if _, err := f.svc.Enter(ctx, operator, nil, "env-2", EnterRequest{Until: until}); err != nil {
		t.Fatal(err)
	}
	f.advance(11 * time.Minute)
	f.svc.Tick(ctx, *f.clock)
	item = f.history(t, "env-2").Items[0]
	if item.Source != HistoryTimed || item.EndedAt == nil || item.EndedBy != "system" || item.Drained {
		t.Fatalf("a timed period ends by the system: %+v", item)
	}

	if _, err := f.svc.CreateWindow(ctx, operator, "env-2", WindowRequest{Name: "w", Cron: "11 10 * * *", DurationMinutes: 5, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	f.svc.Tick(ctx, *f.clock)
	if got := f.history(t, "env-2"); got.Total != 2 || got.Items[0].Source != HistoryWindow || got.Items[0].EndedAt != nil {
		t.Fatalf("a window opens a window-sourced row: %+v", got.Items)
	}
	f.advance(6 * time.Minute)
	f.svc.Tick(ctx, *f.clock)
	if got := f.history(t, "env-2").Items[0]; got.EndedAt == nil || got.EndedBy != "system" {
		t.Fatalf("a window ends by the system: %+v", got)
	}
}

func TestHistoryRecordsRestoreCounts(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.svc.SetDrainer(NewDrainer(&restoreRecorder{}, restoreDecls))
	user := &auth.User{ID: "u1", Username: "op"}
	if _, err := f.svc.Enter(ctx, operator, user, "env-1", EnterRequest{Drain: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Exit(ctx, operator, "env-1"); err != nil {
		t.Fatal(err)
	}
	if it := f.history(t, "env-1").Items[0]; it.Restored != 1 || it.RestoreFailed != 0 {
		t.Fatalf("restore counts belong on the closed row: %+v", it)
	}
}

type allowOnly map[string]bool

func (a allowOnly) CanMaintain(_ context.Context, userID, _ string) (bool, error) {
	return a[userID], nil
}

func windowFixture(t *testing.T, authz DrainAuthorizer) (*fixture, *drainRecorder) {
	t.Helper()
	f := newFixture(t)
	rec := &drainRecorder{}
	f.svc.SetDrainer(NewDrainer(rec, vmDecls))
	f.svc.SetDrainAuthorizer(authz)
	creator := Actor{ID: "u-creator", Username: "carl"}
	if _, err := f.svc.CreateWindow(context.Background(), creator, "env-1", WindowRequest{Name: "w", Cron: "0 10 * * *", DurationMinutes: 30, Enabled: true, Drain: true}); err != nil {
		t.Fatal(err)
	}
	f.svc.Tick(context.Background(), *f.clock)
	return f, rec
}

func TestWindowDrainRunsAsItsCreator(t *testing.T) {
	f, rec := windowFixture(t, allowOnly{"u-creator": true})
	if len(rec.users) != 1 || rec.users[0] != "u-creator" {
		t.Fatalf("the window's drain must run as its creator: %v", rec.users)
	}
	st := f.state(t, "env-1")
	if st == nil || st.DrainReport == nil || st.DrainedByID != "u-creator" {
		t.Fatalf("the drain report and the identity are kept for the restore: %+v", st)
	}
	if it := f.history(t, "env-1").Items[0]; !it.Drained || it.Source != HistoryWindow || it.DrainNote != "" {
		t.Fatalf("history shows a drained window: %+v", it)
	}
}

func TestWindowWithARevokedCreatorEntersWithoutDraining(t *testing.T) {
	f, rec := windowFixture(t, allowOnly{})
	if len(rec.users) != 0 {
		t.Fatalf("a creator who lost environments.maintenance must not drain: %v", rec.users)
	}
	if f.state(t, "env-1") == nil {
		t.Fatal("the environment still enters maintenance")
	}
	it := f.history(t, "env-1").Items[0]
	if it.Drained || !strings.Contains(it.DrainNote, "environments.maintenance") {
		t.Fatalf("history records why no drain ran: %+v", it)
	}
}

func newHistoryHandler(t *testing.T, f *fixture) *Handler {
	t.Helper()
	if err := rbac.UpsertCatalog(f.db); err != nil {
		t.Fatal(err)
	}
	svc := rbac.NewService(f.db)
	if _, err := f.db.Exec(`INSERT INTO users (id, username, password_hash) VALUES ('u-viewer', 'viewer', 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO roles (id, name, permissions) VALUES ('r-view', 'r-view', '["environments.view"]')`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec(`INSERT INTO user_roles (id, user_id, role_id) VALUES ('ur-1', 'u-viewer', 'r-view')`); err != nil {
		t.Fatal(err)
	}
	app := &router.AppDeps{RBACService: svc, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return NewHandler(app, f.svc)
}

func callHistory(t *testing.T, h *Handler, query string) (int, HistoryPage) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/history?"+query, nil)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u-viewer", Username: "viewer"}))
	req = req.WithContext(rbac.WithAPIKey(req.Context(), &rbac.APIKeyPrincipal{KeyID: "k1", Scopes: []rbac.Permission{rbac.PermEnvironmentsView}, EnvironmentIDs: []string{"env-1"}}))
	rec := httptest.NewRecorder()
	h.HandleHistory(rec, req)
	var env struct {
		Data HistoryPage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil && rec.Code == http.StatusOK {
		t.Fatal(err)
	}
	return rec.Code, env.Data
}

func TestHistoryRouteShowsOnlyEnvironmentsTheCallerMayView(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	for _, env := range []string{"env-1", "env-2"} {
		if _, err := f.svc.Enter(ctx, operator, nil, env, EnterRequest{Reason: env}); err != nil {
			t.Fatal(err)
		}
	}
	h := newHistoryHandler(t, f)
	code, page := callHistory(t, h, "")
	if code != http.StatusOK || page.Total != 1 || len(page.Items) != 1 || page.Items[0].EnvironmentID != "env-1" || page.Items[0].EnvironmentName != "prod" {
		t.Fatalf("a key limited to env-1 sees only env-1: %d %+v", code, page)
	}
	if _, page := callHistory(t, h, "env=env-2"); page.Total != 0 || len(page.Items) != 0 {
		t.Fatalf("asking for a hidden environment returns nothing: %+v", page)
	}
	future := f.clock.Add(48 * time.Hour).Format(time.RFC3339)
	if _, page := callHistory(t, h, "from="+future); page.Total != 1 {
		t.Fatalf("an unfinished period overlaps any later from: %+v", page)
	}
	if _, page := callHistory(t, h, "to="+f.clock.Add(-time.Hour).Format(time.RFC3339)); page.Total != 0 {
		t.Fatalf("a period that starts after to is excluded: %+v", page)
	}
	if code, _ := callHistory(t, h, "from=yesterday"); code != http.StatusBadRequest {
		t.Fatalf("a bad time is a 400, got %d", code)
	}
}
