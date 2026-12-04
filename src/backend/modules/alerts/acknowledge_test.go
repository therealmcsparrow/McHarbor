// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"testing"
)

func TestAcknowledgeMarksOnlyAFiringState(t *testing.T) {
	svc := newTestService(t)
	for _, stmt := range []string{
		`ALTER TABLE alert_states ADD COLUMN acknowledged_at TEXT`,
		`ALTER TABLE alert_states ADD COLUMN acknowledged_by TEXT NOT NULL DEFAULT ''`,
		`INSERT INTO alert_states (state_key, alert_id, active, last_seen) VALUES ('a1:e1:c1', 'a1', 1, 'now')`,
		`INSERT INTO alert_states (state_key, alert_id, active, last_seen) VALUES ('a1:e1:c2', 'a1', 0, 'now')`,
	} {
		if _, err := svc.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	ok, err := svc.Acknowledge(ctx, "a1", "e1", "c1", "user-1")
	if err != nil || !ok {
		t.Fatalf("firing state: ok=%v err=%v", ok, err)
	}
	var by string
	if err := svc.db.QueryRow(`SELECT acknowledged_by FROM alert_states WHERE state_key = 'a1:e1:c1'`).Scan(&by); err != nil || by != "user-1" {
		t.Fatalf("acknowledged_by = %q %v", by, err)
	}
	if ok, err := svc.Acknowledge(ctx, "a1", "e1", "c2", "user-1"); err != nil || ok {
		t.Fatalf("a resolved state must not be acknowledged: ok=%v err=%v", ok, err)
	}
}
