// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func configServer(t *testing.T, summary map[string]int) *fakeServer {
	t.Helper()
	return groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/config-sync/plan": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"fingerprint": "fp1", "summary": summary, "steps": []any{
				map[string]any{"action": "create", "kind": "Role", "name": "ops", "allowed": true, "permission": "roles.manage"},
			}, "warnings": []any{
				map[string]any{"code": "secret_missing", "kind": "Stack", "name": "web", "field": "compose", "secret": "DB_PASS"},
			}})
		},
		"POST /api/config-sync/apply": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"applied": 1, "skipped": 0, "failed": 0, "results": []any{}})
		},
	})
}

func writeConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{
		"roles/ops.yaml":           "apiVersion: mcharbor.io/v1\nkind: Role\nmetadata:\n  name: ops\nspec: {}",
		"update-policies/n.yml":    "apiVersion: mcharbor.io/v1\nkind: UpdatePolicy\nmetadata:\n  name: n\nspec: {}\n",
		"update-policies/notes.md": "ignored",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestConfigPlanSendsEveryYAMLFileOfAFolder(t *testing.T) {
	f := configServer(t, map[string]int{"create": 1})
	if code, out, stderr := run(t, f, goodKey, "config", "plan", "-f", writeConfigDir(t), "--prune"); code != ExitOK || !strings.Contains(out, "roles.manage") {
		t.Fatalf("exit %d: %s %s", code, out, stderr)
	}
	var body configBundle
	if err := json.Unmarshal([]byte(f.bodies["POST /api/config-sync/plan"]), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Prune || body.Format != "yaml" || strings.Count(body.Content, "kind:") != 2 || strings.Contains(body.Content, "ignored") {
		t.Fatalf("bundle = %+v", body)
	}
}

func TestConfigApplySendsThePlansFingerprint(t *testing.T) {
	f := configServer(t, map[string]int{"create": 1})
	if code, _, stderr := run(t, f, goodKey, "config", "apply", "-f", writeConfigDir(t), "--yes"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body configBundle
	if err := json.Unmarshal([]byte(f.bodies["POST /api/config-sync/apply"]), &body); err != nil {
		t.Fatal(err)
	}
	if body.Fingerprint != "fp1" {
		t.Fatalf("apply must carry the reviewed plan's fingerprint, got %q", body.Fingerprint)
	}
}

func TestConfigApplyWithDeletesNeedsConfirm(t *testing.T) {
	f := configServer(t, map[string]int{"delete": 2})
	if code, _, _ := run(t, f, goodKey, "config", "apply", "-f", writeConfigDir(t), "--prune", "--yes"); code != ExitUsage {
		t.Fatalf("a plan that deletes must refuse --yes alone, exit %d", code)
	}
	if _, sent := f.bodies["POST /api/config-sync/apply"]; sent {
		t.Fatal("apply was sent without confirmation")
	}
	if code, _, stderr := run(t, f, goodKey, "config", "apply", "-f", writeConfigDir(t), "--prune", "--confirm", "config"); code != ExitOK {
		t.Fatalf("--confirm config must apply, exit %d: %s", code, stderr)
	}
}

func TestConfigApplyRefusesAnInvalidPlan(t *testing.T) {
	f := configServer(t, map[string]int{"create": 1, "invalid": 1})
	if code, _, _ := run(t, f, goodKey, "config", "apply", "-f", writeConfigDir(t), "--yes"); code != ExitUsage {
		t.Fatalf("exit %d, want usage", code)
	}
	if _, sent := f.bodies["POST /api/config-sync/apply"]; sent {
		t.Fatal("an invalid plan was applied")
	}
}

func TestConfigExtractRefusesEscapingEntries(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("../evil.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := extractConfigZip(buf.Bytes(), dir, false); err == nil {
		t.Fatal("an entry outside <kind>/<name>.yaml must be refused")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "evil.yaml")); err == nil {
		t.Fatal("the entry escaped the output folder")
	}
}

func TestConfigRunsListsRecordedAppliesAndForwardsFilters(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"GET /api/config-sync/runs": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"total": 1, "items": []any{
				map[string]any{"id": "r1", "startedAt": "2026-12-01T08:00:00Z", "user": "op", "status": "failed", "created": 1, "changed": 2, "deleted": 0, "skipped": 0, "failed": 1, "prune": true, "error": "boom"},
			}})
		},
	})
	code, out, stderr := run(t, f, goodKey, "config", "runs", "--status", "failed", "--limit", "10")
	if code != ExitOK || !strings.Contains(out, "r1") || !strings.Contains(out, "failed") || !strings.Contains(out, "boom") {
		t.Fatalf("exit %d: %s %s", code, out, stderr)
	}
	q := f.requests[len(f.requests)-1].URL.Query()
	if q.Get("status") != "failed" || q.Get("per_page") != "10" {
		t.Fatalf("filters not forwarded: %v", q)
	}
	if code, _, _ := run(t, f, goodKey, "config", "runs", "--limit", "0"); code != ExitUsage {
		t.Fatalf("a zero limit is a usage error, exit %d", code)
	}
}

func TestConfigRunsSurfacesAPermissionRefusal(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){})
	if code, _, stderr := run(t, f, goodKey, "config", "runs"); code == ExitOK || !strings.Contains(stderr, "permission") {
		t.Fatalf("a 403 must fail with the server message, exit %d: %s", code, stderr)
	}
}

func TestConfigPlanWarnsAboutAMissingSecretOnStderr(t *testing.T) {
	f := configServer(t, map[string]int{"create": 1})
	code, out, stderr := run(t, f, goodKey, "config", "plan", "-f", writeConfigDir(t))
	if code != ExitOK || !strings.Contains(stderr, "WARNING: Stack web: compose references secret DB_PASS") || strings.Contains(out, "DB_PASS") {
		t.Fatalf("exit %d: out=%s stderr=%s", code, out, stderr)
	}
}

func TestConfigApplyRefusesWideningWithoutTheFlag(t *testing.T) {
	f := configServer(t, map[string]int{"create": 1, "widening": 1})
	if code, _, stderr := run(t, f, goodKey, "config", "apply", "-f", writeConfigDir(t), "--yes"); code == ExitOK || !strings.Contains(stderr, "--accept-widening") {
		t.Fatalf("a widening plan applied without --accept-widening: exit %d %s", code, stderr)
	}
	if _, sent := f.bodies["POST /api/config-sync/apply"]; sent {
		t.Fatal("apply was sent for an unaccepted widening plan")
	}
	if code, _, stderr := run(t, f, goodKey, "config", "apply", "-f", writeConfigDir(t), "--yes", "--accept-widening"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body configBundle
	if err := json.Unmarshal([]byte(f.bodies["POST /api/config-sync/apply"]), &body); err != nil {
		t.Fatal(err)
	}
	if !body.AcceptWidening {
		t.Fatal("--accept-widening was not sent")
	}
}

func TestConfigGitApplySendsThePlannedCommitAndFingerprint(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"POST /api/config-sync/git-source/plan": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"commit": "abc1234def", "plan": map[string]any{"fingerprint": "fpg", "summary": map[string]int{"change": 1}, "steps": []any{}}})
		},
		"POST /api/config-sync/git-source/apply": func(w http.ResponseWriter, _ string) {
			ok(w, map[string]any{"commit": "abc1234def", "result": map[string]any{"applied": 1}})
		},
	})
	if code, _, stderr := run(t, f, goodKey, "config", "git", "apply", "--yes"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["POST /api/config-sync/git-source/apply"]), &body); err != nil {
		t.Fatal(err)
	}
	if body["commit"] != "abc1234def" || body["fingerprint"] != "fpg" {
		t.Fatalf("apply body = %v, want the planned commit and fingerprint", body)
	}
}

func TestConfigGitSetValidatesAndSends(t *testing.T) {
	f := groupServer(t, map[string]func(http.ResponseWriter, string){
		"PUT /api/config-sync/git-source": func(w http.ResponseWriter, _ string) { ok(w, map[string]any{"source": map[string]any{}}) },
	})
	if code, _, _ := run(t, f, goodKey, "config", "git", "set", "--repo", "r1", "--mode", "auto"); code == ExitOK {
		t.Fatal("an unknown mode was accepted")
	}
	if code, _, stderr := run(t, f, goodKey, "config", "git", "set", "--repo", "r1", "--path", "cfg", "--enabled"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(f.bodies["PUT /api/config-sync/git-source"]), &body); err != nil {
		t.Fatal(err)
	}
	if body["repoId"] != "r1" || body["path"] != "cfg" || body["enabled"] != true || body["mode"] != "propose" {
		t.Fatalf("set body = %v", body)
	}
}
