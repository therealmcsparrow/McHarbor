// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package inappnotifications

import (
	"context"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/contracts/usernotice"
)

// newRecipientFixture builds the tables with this module's own migration applied and seeds a
// second user, so the tests run against the schema the module ships.
func newRecipientFixture(t *testing.T) *Service {
	t.Helper()
	db := openInAppNotificationsTestDB(t)
	createInAppNotificationTables(t, db)
	if _, err := db.Exec(`INSERT INTO users (id, username) VALUES ('user-2', 'dana')`); err != nil {
		t.Fatalf("seeding second user: %v", err)
	}
	seedNotification(t, db, "broadcast-1", "info", "Clock drift detected", "drift", "2026-03-16T09:00:00Z")
	return NewService(db)
}

func TestNotifyUserIsVisibleToItsRecipientOnly(t *testing.T) {
	svc := newRecipientFixture(t)
	ctx := context.Background()
	notifier := svc.UserNotifier()
	if err := notifier.NotifyUser(ctx, "user-1", usernotice.Notice{Level: "warning", Title: "New sign-in", Message: "New sign-in from 203.0.113.7, Firefox"}); err != nil {
		t.Fatalf("NotifyUser: %v", err)
	}

	mine, total, err := svc.ListForUser(ctx, "user-1", 1, 10, ListFilter{})
	if err != nil {
		t.Fatalf("ListForUser(user-1): %v", err)
	}
	if total != 2 || len(mine) != 2 {
		t.Fatalf("recipient sees %d (total %d), want the broadcast and their own notice", len(mine), total)
	}

	theirs, total, err := svc.ListForUser(ctx, "user-2", 1, 10, ListFilter{})
	if err != nil {
		t.Fatalf("ListForUser(user-2): %v", err)
	}
	if total != 1 || len(theirs) != 1 || theirs[0].ID != "broadcast-1" {
		t.Fatalf("another user sees %+v (total %d); a per-user notice leaked an IP address to them", theirs, total)
	}

	for _, check := range []struct {
		user string
		want int64
	}{{"user-1", 2}, {"user-2", 1}} {
		n, err := svc.UnreadCount(ctx, check.user)
		if err != nil {
			t.Fatalf("UnreadCount(%s): %v", check.user, err)
		}
		if n != check.want {
			t.Errorf("UnreadCount(%s) = %d, want %d", check.user, n, check.want)
		}
		counts, err := svc.CountsForUser(ctx, check.user)
		if err != nil {
			t.Fatalf("CountsForUser(%s): %v", check.user, err)
		}
		if counts.Total != check.want {
			t.Errorf("CountsForUser(%s).Total = %d, want %d", check.user, counts.Total, check.want)
		}
	}
}

func TestAnotherUserCannotReadOrHideAPersonalNotice(t *testing.T) {
	svc := newRecipientFixture(t)
	ctx := context.Background()
	if err := svc.UserNotifier().NotifyUser(ctx, "user-1", usernotice.Notice{Title: "New sign-in", Message: "m"}); err != nil {
		t.Fatalf("NotifyUser: %v", err)
	}
	items, _, err := svc.ListForUser(ctx, "user-1", 1, 10, ListFilter{})
	if err != nil {
		t.Fatalf("ListForUser: %v", err)
	}
	var personal string
	for _, it := range items {
		if it.ID != "broadcast-1" {
			personal = it.ID
		}
	}
	if personal == "" {
		t.Fatal("personal notice not found")
	}
	if ok, err := svc.MarkRead(ctx, personal, "user-2"); err != nil || ok {
		t.Fatalf("MarkRead by another user = %v, %v; want not found", ok, err)
	}
	if ok, err := svc.DeleteForUser(ctx, personal, "user-2"); err != nil || ok {
		t.Fatalf("DeleteForUser by another user = %v, %v; want not found", ok, err)
	}
	marked, err := svc.MarkAllRead(ctx, "user-2")
	if err != nil {
		t.Fatalf("MarkAllRead: %v", err)
	}
	if marked != 1 {
		t.Fatalf("MarkAllRead(user-2) marked %d, want only the broadcast", marked)
	}
	if ok, err := svc.MarkRead(ctx, personal, "user-1"); err != nil || !ok {
		t.Fatalf("MarkRead by the recipient = %v, %v; want ok", ok, err)
	}
}

func TestNotifyUserRefusesAnEmptyRecipient(t *testing.T) {
	svc := newRecipientFixture(t)
	if err := svc.UserNotifier().NotifyUser(context.Background(), "", usernotice.Notice{Title: "t", Message: "m"}); err == nil {
		t.Fatal("NotifyUser with no recipient stored a broadcast")
	}
}
