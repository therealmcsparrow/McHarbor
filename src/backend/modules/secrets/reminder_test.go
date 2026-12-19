// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/notifyprefs"
)

// TestReminderPostsCountsOnceWithoutNames: the reminder is a broadcast, so it names no secret;
// an unchanged due set does not post twice.
func TestReminderPostsCountsOnceWithoutNames(t *testing.T) {
	f := newVaultFixture(t)
	sec := f.secret(t, "PAYMENT_ROOT_TOKEN")
	if _, err := f.db.Exec("UPDATE secrets SET rotate_every_days = 30, created_at = ? WHERE id = ?",
		time.Now().AddDate(0, 0, -60).UTC().Format(time.RFC3339), sec.ID); err != nil {
		t.Fatal(err)
	}
	m := NewReminder(f.db)
	posted, err := m.RunOnce(t.Context())
	if err != nil || !posted {
		t.Fatalf("first run: posted=%v err=%v", posted, err)
	}
	if posted, err := m.RunOnce(t.Context()); err != nil || posted {
		t.Fatalf("an unchanged due set posted again: %v %v", posted, err)
	}
	var message, item string
	if err := f.db.QueryRow("SELECT message, COALESCE(item_key, '') FROM in_app_notifications ORDER BY created_at DESC LIMIT 1").Scan(&message, &item); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(message, "PAYMENT_ROOT_TOKEN") || !strings.Contains(message, "1 due for rotation") {
		t.Fatalf("message = %q", message)
	}
	if item != notifyprefs.ItemSecretRotation {
		t.Fatalf("item = %q", item)
	}
}
