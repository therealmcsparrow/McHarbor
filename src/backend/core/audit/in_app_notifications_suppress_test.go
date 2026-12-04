// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package audit

import "testing"

func TestNotificationSettingsDoNotPostToTheBell(t *testing.T) {
	for _, entity := range []string{"notification_policy", "notifications", "profile", "in_app_notifications"} {
		if _, ok := notificationRecord(nil, Entry{Action: "notification_policy.update", EntityType: entity}); ok {
			t.Errorf("%s must not create a bell entry", entity)
		}
	}
	if _, ok := notificationRecord(nil, Entry{Action: "container.start", EntityType: "container"}); !ok {
		t.Error("container activity must still create a bell entry")
	}
}
