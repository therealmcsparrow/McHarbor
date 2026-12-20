// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package users

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

const firefoxUA = "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0"

func seedAttempt(t *testing.T, database *sql.DB, id, userID, ip, ua, reason string, succeeded bool, at time.Time) {
	t.Helper()
	ok := 0
	if succeeded {
		ok = 1
	}
	if _, err := database.Exec(`INSERT INTO login_attempts (id, username, ip_address, ip_source, succeeded, user_id, user_agent, reason, created_at)
		VALUES (?, 'x', ?, 'peer', ?, ?, ?, ?, ?)`, id, ip, ok, userID, ua, reason, at.UTC().Format(time.RFC3339)); err != nil {
		t.Fatalf("seeding attempt %s: %v", id, err)
	}
}

func TestListSignInsReturnsOnlyThatUsersRowsNewestFirst(t *testing.T) {
	database, svc := openGovernanceDB(t)
	now := time.Now()
	seedAttempt(t, database, "a1", "u1", "203.0.113.7", firefoxUA, "", true, now.Add(-2*time.Hour))
	seedAttempt(t, database, "a2", "u1", "198.51.100.20", "curl/8.5.0", "invalid_credentials", false, now.Add(-time.Hour))
	seedAttempt(t, database, "a3", "u2", "192.0.2.1", firefoxUA, "", true, now)
	seedAttempt(t, database, "a4", "u1", "192.0.2.9", "", "some_new_reason", false, now.Add(-3*time.Hour))

	items, total, err := svc.ListSignIns(context.Background(), "u1", 1, 25)
	if err != nil {
		t.Fatalf("ListSignIns: %v", err)
	}
	if total != 3 || len(items) != 3 {
		t.Fatalf("u1 history = %d rows (total %d); want 3, never another user's", len(items), total)
	}
	if items[0].ID != "a2" || items[1].ID != "a1" || items[2].ID != "a4" {
		t.Fatalf("order = %s,%s,%s; want newest first", items[0].ID, items[1].ID, items[2].ID)
	}
	if items[0].Succeeded || items[0].Reason != "invalid_credentials" || items[0].Browser != "curl" {
		t.Fatalf("failure row = %+v", items[0])
	}
	if !items[1].Succeeded || items[1].Reason != "" || items[1].Browser != "Firefox" || items[1].UserAgent != firefoxUA || items[1].IPAddress != "203.0.113.7" {
		t.Fatalf("success row = %+v", items[1])
	}
	if items[2].Reason != "other" {
		t.Fatalf("unknown reason mapped to %q; want other, so the UI always has a key to translate", items[2].Reason)
	}
}

func TestListSignInsPaginates(t *testing.T) {
	database, svc := openGovernanceDB(t)
	now := time.Now()
	for i := 0; i < 30; i++ {
		seedAttempt(t, database, fmt.Sprintf("p%02d", i), "u1", "203.0.113.7", firefoxUA, "", true, now.Add(-time.Duration(i)*time.Minute))
	}
	page1, total, err := svc.ListSignIns(context.Background(), "u1", 1, 25)
	if err != nil {
		t.Fatal(err)
	}
	page2, _, err := svc.ListSignIns(context.Background(), "u1", 2, 25)
	if err != nil {
		t.Fatal(err)
	}
	if total != 30 || len(page1) != 25 || len(page2) != 5 {
		t.Fatalf("total %d, page1 %d, page2 %d; want 30, 25, 5", total, len(page1), len(page2))
	}
	if page2[0].ID != "p25" {
		t.Fatalf("page 2 starts at %s; want p25", page2[0].ID)
	}
}

func signInsHandler(t *testing.T, database *sql.DB, svc *Service) http.Handler {
	t.Helper()
	h := &Handler{app: &router.AppDeps{DB: database, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, service: svc}
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			caller := &auth.User{ID: req.Header.Get("X-Test-User")}
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, caller)))
		})
	})
	r.Get("/auth/sign-ins", h.HandleMySignIns)
	r.Get("/users/{id}/sign-ins", h.HandleUserSignIns)
	return r
}

type signInPage struct {
	Success bool `json:"success"`
	Data    struct {
		Items []SignInView `json:"items"`
		Total int64        `json:"total"`
	} `json:"data"`
}

func getSignIns(t *testing.T, h http.Handler, caller, path string) (int, signInPage) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("X-Test-User", caller)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body signInPage
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decoding %s: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, body
}

func TestOwnHistoryNeverShowsAnotherUser(t *testing.T) {
	database, svc := openGovernanceDB(t)
	now := time.Now()
	seedAttempt(t, database, "mine", "u1", "203.0.113.7", firefoxUA, "", true, now)
	seedAttempt(t, database, "theirs", "u2", "192.0.2.1", firefoxUA, "", true, now)
	h := signInsHandler(t, database, svc)

	code, body := getSignIns(t, h, "u1", "/auth/sign-ins?userId=u2&user_id=u2")
	if code != http.StatusOK {
		t.Fatalf("own history = %d", code)
	}
	if body.Data.Total != 1 || len(body.Data.Items) != 1 || body.Data.Items[0].ID != "mine" {
		t.Fatalf("own history = %+v; a query parameter must not reach another user's rows", body.Data)
	}
}

func TestAdminSeesTheNamedUsersHistory(t *testing.T) {
	database, svc := openGovernanceDB(t)
	seedAttempt(t, database, "theirs", "u2", "192.0.2.1", firefoxUA, "", true, time.Now())
	h := signInsHandler(t, database, svc)

	code, body := getSignIns(t, h, "a1", "/users/u2/sign-ins")
	if code != http.StatusOK || body.Data.Total != 1 || body.Data.Items[0].ID != "theirs" {
		t.Fatalf("admin view = %d %+v", code, body.Data)
	}
	if code, _ := getSignIns(t, h, "a1", "/users/nobody/sign-ins"); code != http.StatusNotFound {
		t.Fatalf("unknown user = %d; want 404", code)
	}
}

// TestAdminHistoryNeedsSessionsView mounts the module's real routes: users.view alone must not
// reach another account's sign-in addresses; sessions.view does.
func TestAdminHistoryNeedsSessionsView(t *testing.T) {
	database, _ := openGovernanceDB(t)
	seedAttempt(t, database, "a1-row", "a1", "203.0.113.7", firefoxUA, "", true, time.Now())
	for _, q := range []string{
		`INSERT INTO roles (id, name, permissions) VALUES ('r-users', 'viewer', '["users.view"]'), ('r-sess', 'session viewer', '["sessions.view"]')`,
		`INSERT INTO user_roles (id, user_id, role_id) VALUES ('ur-1', 'u1', 'r-users'), ('ur-2', 'u2', 'r-sess')`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	app := &router.AppDeps{
		DB:          database,
		RBACService: rbac.NewService(database),
		AuthService: auth.NewService(database),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	mountRoutes(app, NewHandler(app))
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			caller := &auth.User{ID: req.Header.Get("X-Test-User")}
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, caller)))
		})
	})
	app.MountProtectedRoutes(r)

	if code, _ := getSignIns(t, r, "u1", "/users/a1/sign-ins"); code != http.StatusForbidden {
		t.Fatalf("users.view without sessions.view = %d; want 403", code)
	}
	code, body := getSignIns(t, r, "u2", "/users/a1/sign-ins")
	if code != http.StatusOK || body.Data.Total != 1 {
		t.Fatalf("sessions.view = %d %+v; want the history", code, body.Data)
	}
}

func TestRetentionDeletesOnlyOldRows(t *testing.T) {
	database, svc := openGovernanceDB(t)
	now := time.Now()
	for i := 0; i < 7; i++ {
		seedAttempt(t, database, fmt.Sprintf("old%d", i), "u1", "203.0.113.7", firefoxUA, "", true, now.Add(-100*24*time.Hour))
	}
	seedAttempt(t, database, "edge", "u1", "203.0.113.7", firefoxUA, "", true, now.Add(-89*24*time.Hour))
	seedAttempt(t, database, "new", "u1", "203.0.113.7", firefoxUA, "", true, now)

	deleted, err := svc.pruneSignInsOlderThan(context.Background(), 90, 3)
	if err != nil {
		t.Fatalf("prune: %v", err)
	}
	if deleted != 7 {
		t.Fatalf("deleted %d; want the 7 rows older than 90 days, across several bounded batches", deleted)
	}
	var left int
	if err := database.QueryRow(`SELECT COUNT(*) FROM login_attempts`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 2 {
		t.Fatalf("%d rows left; want the 2 inside the window", left)
	}
}

func TestSignInHistoryDaysIsBounded(t *testing.T) {
	database, svc := openGovernanceDB(t)
	ctx := context.Background()
	if got := svc.SignInHistoryDays(ctx); got != DefaultSignInHistoryDays {
		t.Fatalf("no setting = %d; want the default %d", got, DefaultSignInHistoryDays)
	}
	for _, c := range []struct {
		stored string
		want   int
	}{{"30", 30}, {"3", MinSignInHistoryDays}, {"9999", MaxSignInHistoryDays}, {"abc", DefaultSignInHistoryDays}, {"7", 7}, {"365", 365}} {
		if _, err := database.Exec(`INSERT INTO settings (id, key, value, category, created_at, updated_at) VALUES ('s1', ?, ?, 'security', '', '')
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, SettingSignInHistoryDays, c.stored); err != nil {
			t.Fatalf("storing setting: %v", err)
		}
		if got := svc.SignInHistoryDays(ctx); got != c.want {
			t.Errorf("stored %q = %d; want %d", c.stored, got, c.want)
		}
	}
}

func TestSessionListNamesTheBrowser(t *testing.T) {
	database, svc := openGovernanceDB(t)
	ctx := context.Background()
	id, err := auth.NewService(database).CreateSessionContext(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE sessions SET ip_address = '203.0.113.7', user_agent = ? WHERE id = ?`, firefoxUA, auth.SessionKey(id)); err != nil {
		t.Fatal(err)
	}
	items, err := svc.ListSessions(ctx, "u1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Browser != "Firefox" || items[0].IPAddress != "203.0.113.7" {
		t.Fatalf("sessions = %+v; want the browser family next to the address", items)
	}
}

func TestSignInFeedCoversEveryUserInsideTheWindowNewestFirst(t *testing.T) {
	database, svc := openGovernanceDB(t)
	now := time.Now()
	seedAttempt(t, database, "f1", "u1", "203.0.113.7", firefoxUA, "", true, now.Add(-48*time.Hour))
	seedAttempt(t, database, "f2", "u2", "198.51.100.20", "curl/8.5.0", "invalid_credentials", false, now.Add(-2*time.Hour))
	seedAttempt(t, database, "f3", "u1", "192.0.2.9", firefoxUA, "", true, now.Add(-time.Hour))

	all, total, err := svc.ListSignInFeed(context.Background(), time.Time{}, time.Time{}, 1, 25)
	if err != nil || total != 3 || len(all) != 3 {
		t.Fatalf("feed = %d rows, total %d, err %v; want 3", len(all), total, err)
	}
	windowed, total, err := svc.ListSignInFeed(context.Background(), now.Add(-24*time.Hour), time.Time{}, 1, 25)
	if err != nil || total != 2 || len(windowed) != 2 {
		t.Fatalf("windowed feed = %d rows, total %d, err %v; want 2", len(windowed), total, err)
	}
	if windowed[0].Succeeded != true || windowed[1].Reason != "invalid_credentials" || windowed[1].Browser != "curl" {
		t.Fatalf("rows = %+v", windowed)
	}
}

func TestSignInFeedRouteRefusesAMalformedWindow(t *testing.T) {
	database, svc := openGovernanceDB(t)
	h := &Handler{app: &router.AppDeps{DB: database, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, service: svc}
	r := chi.NewRouter()
	r.Get("/users/sign-ins", h.HandleSignInFeed)
	for path, want := range map[string]int{"/users/sign-ins?since=yesterday": http.StatusBadRequest, "/users/sign-ins": http.StatusOK} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Fatalf("%s = %d, want %d", path, rec.Code, want)
		}
	}
}
