// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"net/http"
	"testing"
)

// A per-user deny on alerts.manage refuses every manage route, not only the acknowledge
// handler that maps it onto the narrower key.
func TestDenyOverrideOnManageBlocksUpdateAndTest(t *testing.T) {
	f := newAckFixture(t)

	// Without an override the gate lets the manager through to the handler (anything but 403).
	if rec := f.call("mgr", http.MethodPut, "/a1", `{}`); rec.Code == http.StatusForbidden {
		t.Fatalf("manager without an override on PUT: HTTP %d, want it past the gate", rec.Code)
	}

	mustExec(t, f.db, `INSERT INTO user_permissions (id, user_id, permission_key, effect, granted_by)
		VALUES ('d-mgr', 'mgr', 'alerts.manage', 'deny', 'admin')`)
	if rec := f.call("mgr", http.MethodPut, "/a1", `{}`); rec.Code != http.StatusForbidden {
		t.Errorf("PUT /api/alerts/{id} under a deny override on alerts.manage: HTTP %d %s, want 403", rec.Code, rec.Body)
	}
	if rec := f.call("mgr", http.MethodPost, "/a1/test", `{}`); rec.Code != http.StatusForbidden {
		t.Errorf("POST /api/alerts/{id}/test under a deny override on alerts.manage: HTTP %d %s, want 403", rec.Code, rec.Body)
	}

	// An expired deny blocks nothing.
	mustExec(t, f.db, `UPDATE user_permissions SET expires_at = '2000-01-01T00:00:00Z' WHERE id = 'd-mgr'`)
	if rec := f.call("mgr", http.MethodPut, "/a1", `{}`); rec.Code == http.StatusForbidden {
		t.Errorf("PUT under an expired deny override: HTTP %d, want it past the gate", rec.Code)
	}
}
