// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"testing"
	"time"
)

// TestSecretsHygieneLifecycle: the vault's own rotation interval and expiry date reach the report
// as "due for rotation" and "expiring in 30 days", and a host that sends neither changes nothing.
func TestSecretsHygieneLifecycle(t *testing.T) {
	snap := govFixture(t, true)
	if base := govSecrets(snap); len(base.DueForRotation)+len(base.Expiring)+len(base.Expired) != 0 {
		t.Fatalf("a fixture without lifecycle dates reported some: %+v", base)
	}
	now := govNow(snap.Period)
	at := func(d time.Duration) *string {
		s := now.Add(d).UTC().Format(time.RFC3339)
		return &s
	}
	rows := snap.Governance.Secrets
	rows[0].RotationDueAt = at(-24 * time.Hour)
	rows[1].ExpiresAt = at(10 * 24 * time.Hour)
	rows[2].ExpiresAt = at(-time.Hour)

	f := govSecrets(snap)
	if len(f.DueForRotation) != 1 || f.DueForRotation[0].Row.ID != rows[0].ID {
		t.Errorf("due for rotation = %+v", f.DueForRotation)
	}
	if len(f.Expiring) != 1 || len(f.Expired) != 1 {
		t.Errorf("expiring %d expired %d", len(f.Expiring), len(f.Expired))
	}
	fs := secretFindings(f)
	govHasFinding(t, fs, SevMedium, "past its own rotation interval")
	govHasFinding(t, fs, SevHigh, "expire within 30 days")
}
