// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// TestBootRepairLoadsARingThatAppearedDuringTheCheck covers the boot's repair step: the key check
// fails because another node created the ring and moved the digest meanwhile, so Boot re-reads the
// keys, loads that ring and checks against it instead of resetting the digest (reset arrives only
// as allowReset=true with a ring loaded). In the reset branch a ring that appears during the reset
// is loaded and checked again, so the raw-master digest the reset wrote moves to the ring digest.
func TestBootRepairLoadsARingThatAppearedDuringTheCheck(t *testing.T) {
	for _, tc := range []struct {
		name string
		// failures is how many leading check calls fail; the ring appears during call appearAt.
		failures, appearAt int
		want               []bool
	}{
		{"ring appears while the first check fails", 1, 1, []bool{false, true}},
		{"ring appears during the reset", 1, 2, []bool{false, true, true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			database, _ := migratedDB(t)
			// An upgraded install: without the repair it would wait for a switch beside a ring that exists.
			if _, err := database.ExecContext(context.Background(), `INSERT INTO users (id, username, password_hash) VALUES ('u1', 'admin', 'x')`); err != nil {
				t.Fatal(err)
			}
			enc := newEnc(t, masterA)
			var calls []bool
			check := func(ctx context.Context, allowReset bool) error {
				calls = append(calls, allowReset)
				if len(calls) == tc.appearAt {
					if _, err := createFirstRing(ctx, NewStore(database), newEnc(t, masterA)); err != nil {
						t.Fatal(err)
					}
				}
				if len(calls) <= tc.failures {
					return errors.New("key mismatch")
				}
				return nil
			}
			if err := bootNode(context.Background(), NewStore(database), enc, check); err != nil {
				t.Fatalf("Boot = %v", err)
			}
			if !slices.Equal(calls, tc.want) {
				t.Fatalf("check calls (allowReset) = %v, want %v", calls, tc.want)
			}
			if enc.ActiveKid() == "" || rowCount(t, database) != 2 {
				t.Fatalf("the other node's ring was not loaded (kid %q, rows %d)", enc.ActiveKid(), rowCount(t, database))
			}
		})
	}
}
