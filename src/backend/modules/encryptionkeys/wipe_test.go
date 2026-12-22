// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import "testing"

// TestSealedTokenLeavesTheRestOfACell guards what a reset removes from JSON: every sealed form, whole,
// and nothing beside it.
func TestSealedTokenLeavesTheRestOfACell(t *testing.T) {
	in := `{"host":"nas","password":"enc:v2:kid-1:aGk+/w==","old":"enc:v1:enc:v2:kid_2:YQ==","vault":"enc:v2a:k:YQ","v1":"enc:v1:YWJj","note":"see enc: docs"}`
	want := `{"host":"nas","password":"","old":"","vault":"","v1":"","note":"see enc: docs"}`
	if got := sealedToken.ReplaceAllString(in, ""); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
