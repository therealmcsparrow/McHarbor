// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package reconciler

import "testing"

// TestDesiredBackfillSkipsV2 keeps the boot backfill from selecting, and so from sealing a
// second time, a desired state whose config or spec is already a v2 or v2a ciphertext.
func TestDesiredBackfillSkipsV2(t *testing.T) {
	loop, database, _, _ := newLoopFixture(t)
	for _, row := range [][3]string{
		{"v2-config", "enc:v2:kid1:AAAA", "enc:v2:kid1:BBBB"},
		{"v2a-spec", "enc:v1:AAAA", "enc:v2a:kid1:BBBB"},
	} {
		if _, err := database.Exec(`INSERT INTO desired_states (id, name, container_name, image_ref, desired_status, config, spec, created_at, updated_at)
			VALUES (?, ?, 'c', 'i:1', 'running', ?, ?, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, row[0], row[0], row[1], row[2]); err != nil {
			t.Fatal(err)
		}
	}
	pending, err := loop.service.pendingDesiredBackfill(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range pending {
		if row.id == "v2-config" || row.id == "v2a-spec" {
			t.Errorf("sealed row %s was selected for backfill", row.id)
		}
	}
}
