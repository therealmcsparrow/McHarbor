// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import (
	"strings"
	"testing"
)

// TestEncryptMasterIgnoresRing guards values read before the database opens (database.json): they
// stay v1 on the raw master even with a ring loaded, so a ring-less Service at the next boot opens them.
func TestEncryptMasterIgnoresRing(t *testing.T) {
	ringed := newTestService(t, 11)
	loadTestRing(t, ringed)
	sealed, err := ringed.EncryptMaster("postgres://u:p@h/db")
	if err != nil {
		t.Fatalf("EncryptMaster: %v", err)
	}
	if !strings.HasPrefix(sealed, prefix) {
		t.Fatalf("EncryptMaster with a ring wrote %q, want the v1 prefix", sealed[:min(len(sealed), 8)])
	}
	if kid, format := KidOf(sealed); format != "v1" || kid != "" {
		t.Fatalf("KidOf = %q, %q; want v1 with no kid", kid, format)
	}
	fresh := newTestService(t, 11)
	if got, err := fresh.Decrypt(sealed); err != nil || got != "postgres://u:p@h/db" {
		t.Fatalf("ring-less Decrypt = %q, %v", got, err)
	}
	if got, err := ringed.Decrypt(sealed); err != nil || got != "postgres://u:p@h/db" {
		t.Fatalf("ringed Decrypt = %q, %v", got, err)
	}
}
