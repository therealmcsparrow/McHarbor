// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import "testing"

// TestDefaultElevatableExactKeys pins the exact-key exceptions: the sealed view is borrowable though
// "view" is no operational verb, and the backup passphrase and sealed root never are though
// "manage" is one.
func TestDefaultElevatableExactKeys(t *testing.T) {
	cases := []struct {
		key  string
		want bool
	}{
		{"secrets.mount.view", true},
		{"secrets.backup_key.manage", false},
		{"secrets.sealed_storage.manage", false},
		{"secrets.view", false},
		{"secrets.manage", true},
	}
	for _, c := range cases {
		if got := DefaultElevatable(c.key); got != c.want {
			t.Errorf("DefaultElevatable(%q) = %v, want %v", c.key, got, c.want)
		}
	}
}
