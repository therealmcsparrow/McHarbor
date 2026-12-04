// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package inappnotifications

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

	coreauth "github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/notifyprefs"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

func setPolicy(t *testing.T, db *sql.DB, item string, enabled, changeable int) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO notification_item_policies (id, item_key, enabled, user_changeable) VALUES (?, ?, ?, ?)`, "p-"+item, item, enabled, changeable); err != nil {
		t.Fatal(err)
	}
}

func seedItem(t *testing.T, db *sql.DB, id, item, createdAt string) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO in_app_notifications (id, level, title, message, item_key, created_at, updated_at) VALUES (?, 'info', 't', 'm', ?, ?, ?)`, id, item, createdAt, createdAt); err != nil {
		t.Fatal(err)
	}
}

func TestReadPathsHideFilteredItemsAndKeepPaginationAndCountsRight(t *testing.T) {
	db := openInAppNotificationsTestDB(t)
	createInAppNotificationTables(t, db)
	svc := NewService(db)
	ctx := context.Background()
	for i, item := range []string{"containers.started", "containers.deleted", "containers.started", "containers.deleted", "containers.started"} {
		seedItem(t, db, "n"+string(rune('1'+i)), item, "2026-03-16T09:0"+string(rune('0'+i))+":00Z")
	}
	setPolicy(t, db, "containers.deleted", 0, 1)

	items, total, err := svc.ListForUser(ctx, "user-1", 1, 2, ListFilter{})
	if err != nil || total != 3 || len(items) != 2 {
		t.Fatalf("page 1: total=%d len=%d err=%v", total, len(items), err)
	}
	items, total, err = svc.ListForUser(ctx, "user-1", 2, 2, ListFilter{})
	if err != nil || total != 3 || len(items) != 1 {
		t.Fatalf("page 2: total=%d len=%d err=%v", total, len(items), err)
	}
	counts, err := svc.CountsForUser(ctx, "user-1")
	if err != nil || counts.Total != 3 || counts.Unread != 3 {
		t.Fatalf("counts %+v err=%v", counts, err)
	}
	if n, err := svc.UnreadCount(ctx, "user-1"); err != nil || n != 3 {
		t.Fatalf("unread %d err=%v", n, err)
	}
	if n, err := svc.MarkAllRead(ctx, "user-1"); err != nil || n != 3 {
		t.Fatalf("mark all read marked %d err=%v, hidden rows must stay untouched", n, err)
	}

	if _, err := db.Exec(`DELETE FROM notification_item_policies`); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.UnreadCount(ctx, "user-1"); err != nil || n != 2 {
		t.Fatalf("turning the item back on must bring its history back unread, got %d err=%v", n, err)
	}
}

func prefsHandler(t *testing.T, db *sql.DB) *Handler {
	t.Helper()
	return &Handler{
		app:     &router.AppDeps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
		service: NewService(db),
	}
}

func asUser(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), coreauth.UserContextKey, &coreauth.User{ID: "user-1", Username: "carlo"}))
}

func putPrefs(t *testing.T, h *Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.HandlePreferencesPut(rec, asUser(httptest.NewRequest(http.MethodPut, "/profile/notification-preferences", strings.NewReader(body))))
	return rec
}

func TestPreferencesPutRefusesLockedAndDisabledItems(t *testing.T) {
	db := openInAppNotificationsTestDB(t)
	createInAppNotificationTables(t, db)
	h := prefsHandler(t, db)
	setPolicy(t, db, "images.pulled", 0, 1)
	setPolicy(t, db, "images.deleted", 1, 0)

	for _, item := range []string{"images.pulled", "images.deleted"} {
		rec := putPrefs(t, h, `{"items":[{"item":"`+item+`","enabled":false}]}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("%s: status %d body %s", item, rec.Code, rec.Body)
		}
	}
	if rec := putPrefs(t, h, `{"items":[{"item":"nope.nope","enabled":false}]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown item status %d", rec.Code)
	}
}

func TestPreferencesPutThenGetReportsTheEffectiveState(t *testing.T) {
	db := openInAppNotificationsTestDB(t)
	createInAppNotificationTables(t, db)
	h := prefsHandler(t, db)
	setPolicy(t, db, "images.deleted", 1, 0)

	if rec := putPrefs(t, h, `{"items":[{"item":"containers.started","enabled":false}]}`); rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body)
	}
	rec := httptest.NewRecorder()
	h.HandlePreferencesGet(rec, asUser(httptest.NewRequest(http.MethodGet, "/profile/notification-preferences", nil)))
	var env struct {
		Data PreferencesResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	found := map[string]PreferenceItem{}
	for _, a := range env.Data.Areas {
		for _, it := range a.Items {
			found[it.Key] = it
		}
	}
	if it := found["containers.started"]; it.Enabled || !it.Changeable {
		t.Fatalf("containers.started %+v", it)
	}
	if it := found["images.deleted"]; !it.Enabled || it.Changeable {
		t.Fatalf("locked item must show on and not changeable: %+v", it)
	}
	if got := len(found); got != len(notifyprefs.ItemKeys()) {
		t.Fatalf("view has %d items, catalog %d", got, len(notifyprefs.ItemKeys()))
	}
}
