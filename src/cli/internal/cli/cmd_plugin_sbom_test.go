// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func pluginSBOMServer(t *testing.T, state, reason string, seen *string) *fakeServer {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = r.URL.RequestURI()
		w.Header().Set("Content-Type", "application/json")
		body := `{"success":true,"data":{"slug":"comm-ntfy","version":"2026.12.01","state":"` + state + `","reason":"` + reason + `",` +
			`"tarball_sha256":"ab12","sbom_sha256":"cd34","package_count":1,"packages":[{"name":"example.com/x","version":"v1.2.3","purl":"pkg:golang/example.com/x@v1.2.3"}]}}`
		if _, err := w.Write([]byte(body)); err != nil {
			t.Errorf("writing response: %v", err)
		}
	}))
	t.Cleanup(srv.Close)
	return &fakeServer{Server: srv}
}

// TestPluginSBOMShowsTheHostVerdictAndPackages: the command reads the host's verdict, it does not verify anything itself.
func TestPluginSBOMShowsTheHostVerdictAndPackages(t *testing.T) {
	var seen string
	f := pluginSBOMServer(t, "verified", "", &seen)
	code, stdout, stderr := run(t, f, goodKey, "plugin", "sbom", "comm-ntfy")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if seen != "/api/appstore/plugins/comm-ntfy/sbom" {
		t.Errorf("request %q: no version was named, so none may be sent", seen)
	}
	for _, want := range []string{"verified", "example.com/x", "v1.2.3"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, stdout)
		}
	}
	run(t, f, goodKey, "plugin", "sbom", "comm-ntfy", "--version", "2026.12.01")
	if seen != "/api/appstore/plugins/comm-ntfy/sbom?version=2026.12.01" {
		t.Errorf("request %q does not carry --version", seen)
	}
}

// TestPluginSBOMVerifyFailsUnlessTheHostVerified: --verify is for a script, so anything short of verified exits 1 and names why.
func TestPluginSBOMVerifyFailsUnlessTheHostVerified(t *testing.T) {
	var seen string
	if code, _, stderr := run(t, pluginSBOMServer(t, "verified", "", &seen), goodKey, "plugin", "sbom", "comm-ntfy", "--verify"); code != ExitOK {
		t.Fatalf("verified: exit %d, stderr %q", code, stderr)
	}
	code, _, stderr := run(t, pluginSBOMServer(t, "invalid", "tarball_mismatch", &seen), goodKey, "plugin", "sbom", "comm-ntfy", "--verify")
	if code != ExitFailure || !strings.Contains(stderr, "tarball_mismatch") {
		t.Errorf("invalid: exit %d, stderr %q; want failure naming the reason", code, stderr)
	}
	for _, state := range []string{"unverified", "absent", "pending"} {
		if code, _, _ := run(t, pluginSBOMServer(t, state, "", &seen), goodKey, "plugin", "sbom", "comm-ntfy", "--verify"); code != ExitFailure {
			t.Errorf("%s: exit %d, want failure", state, code)
		}
	}
	if code, _, _ := run(t, pluginSBOMServer(t, "invalid", "signature", &seen), goodKey, "plugin", "sbom", "comm-ntfy"); code != ExitOK {
		t.Errorf("without --verify a failed SBOM is shown, not an error; exit %d", code)
	}
}
