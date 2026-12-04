// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func reply(t *testing.T, w http.ResponseWriter, v any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Error(err)
	}
}

func approvalsServer(t *testing.T) (*httptest.Server, *string) {
	t.Helper()
	var posted string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/approvals/rules" && r.Method == http.MethodGet:
			reply(t, w, map[string]any{"success": true, "data": []map[string]any{
				{"id": "r1", "category": "plugin:kvm.vm.delete", "enabled": true, "requiredApprovers": 1, "expiryMinutes": 60},
				{"id": "r2", "category": "volume.remove", "enabled": true, "requiredApprovers": 2, "expiryMinutes": 60},
			}})
		case r.URL.Path == "/api/approvals/rules" && r.Method == http.MethodPost:
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			posted = string(raw)
			if strings.Contains(posted, "plugin:nope.x.y") {
				w.WriteHeader(http.StatusBadRequest)
				reply(t, w, map[string]any{"success": false, "error": "Invalid request body", "code": "err.invalid_body", "data": map[string]string{"reason": "unknown_plugin_permission"}, "requestId": "req-9"})
				return
			}
			reply(t, w, map[string]any{"success": true, "data": map[string]any{"id": "r3"}})
		default:
			w.WriteHeader(http.StatusNotFound)
			reply(t, w, map[string]any{"success": false, "error": "no route"})
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &posted
}

func runApprovals(t *testing.T, url string, args ...string) (int, string, string) {
	t.Helper()
	t.Setenv("MCHARBOR_CONFIG_DIR", t.TempDir())
	t.Setenv("MCHARBOR_NO_KEYRING", "1")
	t.Setenv("MCHARBOR_CONTEXT", "")
	t.Setenv("MCHARBOR_ENV", "")
	t.Setenv("MCHARBOR_URL", url)
	t.Setenv("MCHARBOR_API_KEY", "k")
	var out, errOut bytes.Buffer
	code := Execute(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestApprovalsRulesListShowsPluginCategories(t *testing.T) {
	srv, _ := approvalsServer(t)
	code, out, stderr := runApprovals(t, srv.URL, "approvals", "rules", "list")
	if code != ExitOK || !strings.Contains(out, "plugin:kvm.vm.delete") || !strings.Contains(out, "volume.remove") {
		t.Fatalf("exit %d, out %q, stderr %q", code, out, stderr)
	}
}

func TestApprovalsRulesCreatePassesAPluginCategoryThroughUnchanged(t *testing.T) {
	srv, posted := approvalsServer(t)
	code, _, stderr := runApprovals(t, srv.URL, "approvals", "rules", "create", "--category", "plugin:kvm.vm.delete", "--approvers", "2")
	if code != ExitOK {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if !strings.Contains(*posted, `"category":"plugin:kvm.vm.delete"`) || !strings.Contains(*posted, `"requiredApprovers":2`) {
		t.Fatalf("server received %s", *posted)
	}
}

func TestApprovalsRulesCreateShowsTheServersRefusalAndRequestID(t *testing.T) {
	srv, _ := approvalsServer(t)
	code, _, stderr := runApprovals(t, srv.URL, "approvals", "rules", "create", "--category", "plugin:nope.x.y")
	if code != ExitUsage || !strings.Contains(stderr, "Invalid request body") || !strings.Contains(stderr, "request id: req-9") {
		t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	if code, _, _ := runApprovals(t, srv.URL, "approvals", "rules", "create"); code != ExitUsage {
		t.Fatalf("a missing --category is a usage error, got exit %d", code)
	}
}

func TestApprovalsCreateHelpNamesThePluginForm(t *testing.T) {
	srv, _ := approvalsServer(t)
	_, out, _ := runApprovals(t, srv.URL, "approvals", "rules", "create", "--help")
	if !strings.Contains(out, "plugin:<permission key>") {
		t.Fatalf("help lacks the plugin: category form:\n%s", out)
	}
}
