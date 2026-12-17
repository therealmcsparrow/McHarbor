// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package images

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

type routeFixture struct {
	router http.Handler
	db     *sql.DB
	daemon *fakeDaemon
}

func newRouteFixture(t *testing.T) *routeFixture {
	t.Helper()
	database := newScheduleDB(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := database.Exec(q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	exec(`INSERT INTO roles (id, name, permissions) VALUES ('viewer', 'viewer', '["images.view"]')`)
	exec(`INSERT INTO roles (id, name, permissions) VALUES ('manager', 'manager', '["images.view","images.manage"]')`)
	for _, u := range []string{"viewer", "manager", "manager-b", "global"} {
		exec(`INSERT INTO users (id, username, password_hash) VALUES (?, ?, 'x')`, u, u)
	}
	exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur1', 'viewer', 'viewer', 'env-test')`)
	exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur2', 'manager', 'manager', 'env-test')`)
	exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur3', 'manager-b', 'manager', 'env-b')`)
	exec(`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur4', 'global', 'manager', NULL)`)

	d := &fakeDaemon{images: twoImages()}
	d.t = t
	d.now = fixedNow()
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	pool := docker.NewClientPool(nil, nil, logger)
	pool.SetClient("env-test", cli)

	app := &router.AppDeps{DB: database, DockerPool: pool, Logger: logger, RBACService: rbac.NewService(database), AuditLog: audit.NewLogger(database, "")}
	Mount(app)
	root := chi.NewRouter()
	root.Route("/api", func(r chi.Router) { app.MountProtectedRoutes(r) })
	return &routeFixture{router: root, db: database, daemon: d}
}

func (f *routeFixture) call(user, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/images"+target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: user, Username: user}))
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func codeOf(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("response is not JSON: %s", rec.Body)
	}
	return env.Code
}

func fixedNow() time.Time { return time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC) }

const validSchedule = `{"enabled":true,"cron":"0 3 * * 0","olderThanDays":14,"keepLabels":["keep"],"danglingOnly":false}`

func TestCleanupScheduleRoutesAreGatedByImagesManage(t *testing.T) {
	f := newRouteFixture(t)

	for _, c := range []struct{ method, target, body string }{
		{http.MethodPut, "/cleanup-schedule?env=env-test", validSchedule},
		{http.MethodDelete, "/cleanup-schedule?env=env-test", ""},
		{http.MethodPost, "/prune?env=env-test", `{"dryRun":true}`},
	} {
		if rec := f.call("viewer", c.method, c.target, c.body); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s by an images.view holder: HTTP %d, want 403", c.method, c.target, rec.Code)
		}
	}
	if rec := f.call("viewer", http.MethodGet, "/cleanup-schedule?env=env-test", ""); rec.Code != http.StatusOK {
		t.Errorf("viewing the schedule needs only images.view: HTTP %d %s", rec.Code, rec.Body)
	}
	if rec := f.call("manager-b", http.MethodPut, "/cleanup-schedule?env=env-test", validSchedule); rec.Code != http.StatusForbidden {
		t.Errorf("images.manage on another environment must not edit this one: HTTP %d", rec.Code)
	}
	if n := f.rowCount(t); n != 0 {
		t.Fatalf("a refused request left %d schedule rows", n)
	}
	if got := f.daemon.removedIDs(); len(got) != 0 {
		t.Fatalf("a refused prune removed %v", got)
	}
}

func (f *routeFixture) rowCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM image_cleanup_schedules`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCleanupScheduleCRUDOverHTTP(t *testing.T) {
	f := newRouteFixture(t)

	if rec := f.call("manager", http.MethodPut, "/cleanup-schedule?env=env-test", validSchedule); rec.Code != http.StatusOK {
		t.Fatalf("save: HTTP %d %s", rec.Code, rec.Body)
	}
	rec := f.call("manager", http.MethodGet, "/cleanup-schedule?env=env-test", "")
	var got struct {
		Data CleanupSchedule `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Data.Cron != "0 3 * * 0" || got.Data.NextRunAt == "" || got.Data.KeepLabels[0] != "keep" {
		t.Fatalf("get: %d %s (%v)", rec.Code, rec.Body, err)
	}
	if rec := f.call("manager", http.MethodDelete, "/cleanup-schedule?env=env-test", ""); rec.Code != http.StatusOK {
		t.Fatalf("delete: HTTP %d %s", rec.Code, rec.Body)
	}
	if rec := f.call("manager", http.MethodDelete, "/cleanup-schedule?env=env-test", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("deleting again: HTTP %d, want 404", rec.Code)
	}
}

func TestCleanupScheduleValidationAnswersWithI18nCodes(t *testing.T) {
	f := newRouteFixture(t)

	rec := f.call("manager", http.MethodPut, "/cleanup-schedule?env=env-test", `{"enabled":true,"cron":"every day"}`)
	if rec.Code != http.StatusBadRequest || codeOf(t, rec) != string(ErrImageCleanupCronInvalid) {
		t.Errorf("bad cron: HTTP %d code %q, want 400 %s", rec.Code, codeOf(t, rec), ErrImageCleanupCronInvalid)
	}
	rec = f.call("manager", http.MethodPut, "/cleanup-schedule?env=env-test", `{"enabled":true,"cron":"0 3 * * *","olderThanDays":-3}`)
	if rec.Code != http.StatusBadRequest || codeOf(t, rec) != string(ErrImagePruneOptionsInvalid) {
		t.Errorf("bad days: HTTP %d code %q", rec.Code, codeOf(t, rec))
	}
	rec = f.call("global", http.MethodPut, "/cleanup-schedule", validSchedule)
	if rec.Code != http.StatusBadRequest || codeOf(t, rec) != string(ErrImageCleanupEnvRequired) {
		t.Errorf("no environment: HTTP %d code %q", rec.Code, codeOf(t, rec))
	}
	rec = f.call("global", http.MethodPut, "/cleanup-schedule?env=no-such-env", validSchedule)
	if rec.Code != http.StatusBadRequest || codeOf(t, rec) != string(ErrImageCleanupEnvRequired) {
		t.Errorf("unknown environment: HTTP %d code %q", rec.Code, codeOf(t, rec))
	}
	rec = f.call("manager", http.MethodPut, "/cleanup-schedule?env=env-test", `{"enabled":true,"cron":"*/5 * * * *"}`)
	if rec.Code != http.StatusBadRequest || codeOf(t, rec) != string(ErrImageCleanupIntervalTooShort) {
		t.Errorf("every 5 minutes: HTTP %d code %q", rec.Code, codeOf(t, rec))
	}
	if n := f.rowCount(t); n != 0 {
		t.Errorf("%d rows saved from invalid requests", n)
	}
}

func TestPruneRouteKeepsAnEmptyBodyWorkingAndHonoursDryRun(t *testing.T) {
	f := newRouteFixture(t)

	rec := f.call("manager", http.MethodPost, "/prune?env=env-test", `{"olderThanDays":14,"keepLabels":["keep"],"dryRun":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("dry run: HTTP %d %s", rec.Code, rec.Body)
	}
	var preview struct {
		Data PruneOutcome `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &preview); err != nil || !preview.Data.DryRun || len(preview.Data.Candidates) != 1 {
		t.Fatalf("preview %s (%v)", rec.Body, err)
	}
	if got := f.daemon.removedIDs(); len(got) != 0 {
		t.Fatalf("the preview removed %v", got)
	}

	rec = f.call("manager", http.MethodPost, "/prune?env=env-test", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("a body-less prune (the original call shape): HTTP %d %s", rec.Code, rec.Body)
	}
	if got := f.daemon.removedIDs(); len(got) != 3 {
		t.Fatalf("a body-less prune removed %v, want every unused image as before", got)
	}

	rec = f.call("manager", http.MethodPost, "/prune?env=env-test", `{"olderThanDays":-1}`)
	if rec.Code != http.StatusBadRequest || codeOf(t, rec) != string(ErrImagePruneOptionsInvalid) {
		t.Errorf("invalid options: HTTP %d code %q", rec.Code, codeOf(t, rec))
	}
}
