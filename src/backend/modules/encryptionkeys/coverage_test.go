// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestEveryEncryptedHostColumnIsResealed ties the reviewed list of encrypted columns to the sweep's
// registry. A column missing here keeps its old key after a rotation, and is unreadable once that key goes.
func TestEveryEncryptedHostColumnIsResealed(t *testing.T) {
	raw, err := os.ReadFile("../../../../scripts/sanity/security/encrypted-columns.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Table, Column, Protection string }
	if err := json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), &rows); err != nil {
		t.Fatal(err)
	}
	swept := map[string]bool{}
	for _, r := range Registry() {
		swept[r.Name()] = true
	}
	checked := 0
	for _, r := range rows {
		if r.Protection != "encrypted" || (strings.HasPrefix(r.Table, pluginTablePrefix) && r.Table != "plugin_config") {
			continue
		}
		checked++ // a plugin's own tables are found by discovery, not listed
		if name := r.Table + "." + r.Column; !swept[name] {
			t.Errorf("%s is encrypted but the re-encryption registry does not list it", name)
		}
	}
	if checked < 10 {
		t.Fatalf("only %d encrypted columns found; the list was not read as expected", checked)
	}
}
