// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

// TestPluginCatalogTrustShowsTheServersReason: the refusal reaches the terminal as the server's
// own message, beside the versions and the stored-copy flag.
func TestPluginCatalogTrustShowsTheServersReason(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/appstore/plugins/catalog/trust": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"sources": []map[string]any{
				{"name": "McHarbor Catalog", "url": "https://example.invalid/Plugins/index.json", "state": "stored_copy",
					"reason": "replayed", "code": "err.plugin.catalog_replayed", "message": "This host was offered an older copy",
					"root_version": 1, "index_version": 202612041530, "timestamp_version": 202612041531,
					"expires": "2027-01-03T15:31:00Z", "using_stored_copy": true},
				{"name": "Local dev", "url": "/mnt/plugin-catalog", "state": "unverified"},
			}})
		},
		"GET /api/appstore/plugins/catalog": func(w http.ResponseWriter, _ string) {
			ok(w, []map[string]any{{"slug": "addon-x", "name": "X", "version": "2026.12.01"}})
		},
	})
	code, stdout, stderr := run(t, f, goodKey, "plugin", "catalog", "trust")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"McHarbor Catalog", "stored_copy", "replayed", "This host was offered an older copy", "202612041530", "2027-01-03T15:31:00Z", "unverified"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("trust output lacks %q:\n%s", want, stdout)
		}
	}

	// The catalog listing itself still answers on the parent command.
	code, stdout, stderr = run(t, f, goodKey, "plugin", "catalog")
	if code != ExitOK || !strings.Contains(stdout, "addon-x") {
		t.Fatalf("plugin catalog: exit %d stdout=%s stderr=%s", code, stdout, stderr)
	}
}
