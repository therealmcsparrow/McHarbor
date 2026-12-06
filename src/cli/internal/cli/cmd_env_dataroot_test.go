// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"net/http"
	"strings"
	"testing"
)

func dataRootServer(t *testing.T, validation map[string]any) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/data-root/k3x9": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"environmentId": "k3x9", "dataRoot": "/srv/mch", "graceHours": 48, "supported": true})
		},
		"POST /api/data-root/k3x9/validate": func(w http.ResponseWriter, _ string) { ok(w, validation) },
		"PUT /api/data-root/k3x9": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"environmentId": "k3x9", "dataRoot": "/srv/mch", "graceHours": 12, "supported": true})
		},
	})
}

var cleanValidation = map[string]any{"resolved": "/srv/mch", "ok": true, "errors": []any{}, "warnings": []any{}, "fsType": "ext4"}

var warnValidation = map[string]any{
	"resolved": "/srv/mch", "ok": true, "errors": []any{}, "fsType": "ext4",
	"warnings": []any{map[string]any{"code": "err.data_root.not_owned", "detail": "owned by root"}},
}

func TestDataRootGetShowsTheRoot(t *testing.T) {
	f := dataRootServer(t, cleanValidation)
	code, stdout, stderr := run(t, f, goodKey, "env", "data-root", "get", "k3x9")
	if code != ExitOK || !strings.Contains(stdout, "/srv/mch") {
		t.Fatalf("get: exit %d %q %s", code, stdout, stderr)
	}
}

func TestDataRootSetValidatesThenPutsWithGrace(t *testing.T) {
	f := dataRootServer(t, cleanValidation)
	code, _, stderr := run(t, f, goodKey, "env", "data-root", "set", "k3x9", "/srv/mch", "--grace-hours", "12", "--yes")
	if code != ExitOK {
		t.Fatalf("set: exit %d %s", code, stderr)
	}
	if !strings.Contains(f.bodies["POST /api/data-root/k3x9/validate"], `"dataRoot":"/srv/mch"`) {
		t.Errorf("validate body: %s", f.bodies["POST /api/data-root/k3x9/validate"])
	}
	put := f.bodies["PUT /api/data-root/k3x9"]
	for _, want := range []string{`"dataRoot":"/srv/mch"`, `"graceHours":12`} {
		if !strings.Contains(put, want) {
			t.Errorf("PUT lacks %s: %s", want, put)
		}
	}
	if strings.Contains(put, "acknowledgeWarnings") {
		t.Errorf("no warnings, so no acknowledgement: %s", put)
	}
}

func TestDataRootSetWithWarningsNeedsAcknowledgement(t *testing.T) {
	f := dataRootServer(t, warnValidation)
	code, _, stderr := run(t, f, goodKey, "env", "data-root", "set", "k3x9", "/srv/mch", "--yes")
	if code != ExitUsage || !strings.Contains(stderr, "owned by root") || !strings.Contains(stderr, "--acknowledge-warnings") {
		t.Fatalf("warnings must be shown and block: exit %d %s", code, stderr)
	}
	if _, sent := f.bodies["PUT /api/data-root/k3x9"]; sent {
		t.Fatal("no PUT without acknowledgement")
	}
	code, _, stderr = run(t, f, goodKey, "env", "data-root", "set", "k3x9", "/srv/mch", "--yes", "--acknowledge-warnings")
	if code != ExitOK || !strings.Contains(f.bodies["PUT /api/data-root/k3x9"], `"acknowledgeWarnings":true`) {
		t.Fatalf("acknowledged set: exit %d %s %s", code, stderr, f.bodies["PUT /api/data-root/k3x9"])
	}
}

func TestDataRootSetRefusesAFailedCheck(t *testing.T) {
	bad := map[string]any{"resolved": "/x", "ok": false, "warnings": []any{},
		"errors": []any{map[string]any{"code": "err.data_root.not_writable", "detail": "read-only"}}}
	f := dataRootServer(t, bad)
	code, _, stderr := run(t, f, goodKey, "env", "data-root", "set", "k3x9", "/x", "--yes", "--acknowledge-warnings")
	if code != ExitFailure || !strings.Contains(stderr, "read-only") {
		t.Fatalf("exit %d %s", code, stderr)
	}
	if _, sent := f.bodies["PUT /api/data-root/k3x9"]; sent {
		t.Fatal("a failed check must not reach PUT")
	}
}

func TestDataRootSetEmptyPathClearsWithoutValidating(t *testing.T) {
	f := dataRootServer(t, cleanValidation)
	code, _, stderr := run(t, f, goodKey, "env", "data-root", "set", "k3x9", "", "--yes")
	if code != ExitOK {
		t.Fatalf("clear: exit %d %s", code, stderr)
	}
	if _, sent := f.bodies["POST /api/data-root/k3x9/validate"]; sent {
		t.Error("an empty path has nothing to validate")
	}
	if !strings.Contains(f.bodies["PUT /api/data-root/k3x9"], `"dataRoot":""`) {
		t.Errorf("PUT must carry an empty dataRoot: %s", f.bodies["PUT /api/data-root/k3x9"])
	}
	if code, _, _ := run(t, f, goodKey, "env", "data-root", "set", "k3x9", ""); code == ExitOK {
		t.Fatal("clearing still needs --yes")
	}
}

func TestDataRootSetAsksBeforeChangingWithoutYes(t *testing.T) {
	f := dataRootServer(t, cleanValidation)
	code, _, _ := run(t, f, goodKey, "env", "data-root", "set", "k3x9", "/srv/mch")
	if code == ExitOK {
		t.Fatal("set is disruptive and must not run unattended without --yes")
	}
	if _, sent := f.bodies["PUT /api/data-root/k3x9"]; sent {
		t.Fatal("PUT sent without confirmation")
	}
}

func TestDataRootValidateReportsAndRejectsBadInput(t *testing.T) {
	f := dataRootServer(t, warnValidation)
	code, stdout, _ := run(t, f, goodKey, "env", "data-root", "validate", "k3x9", "/srv/mch")
	if code != ExitOK || !strings.Contains(stdout, "owned by root") {
		t.Fatalf("validate: exit %d %q", code, stdout)
	}
	if code, _, _ := run(t, f, goodKey, "env", "data-root", "get", "../x"); code != ExitUsage {
		t.Fatalf("a path-like environment must be refused, got %d", code)
	}
	if code, _, _ := run(t, f, goodKey, "env", "data-root", "set", "k3x9", "/srv", "--grace-hours", "721", "--yes"); code != ExitUsage {
		t.Fatalf("grace over 720 must be refused, got %d", code)
	}
}
