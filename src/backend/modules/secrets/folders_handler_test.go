// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// TestFolderGrantChangeIsAuditedAtWarning: who a folder grants is an access decision, so each
// change leaves a warning row with the set before and after.
func TestFolderGrantChangeIsAuditedAtWarning(t *testing.T) {
	f := folderVault(t)
	rec, _ := f.do(t, http.MethodPut, "/folders/grants", `{"path":"team","grants":[{"principalType":"role","principalId":"r-a","action":"view"}]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	rec, _ = f.do(t, http.MethodPut, "/folders/grants", `{"path":"team","grants":[]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	rows := f.audits(t, "secret_folder_grants_changed")
	if len(rows) != 2 {
		t.Fatalf("audit rows = %v", rows)
	}
	for _, row := range rows {
		if row["severity"] != "warning" {
			t.Errorf("grant change not at warning: %v", row)
		}
	}
	if !strings.Contains(rows[1]["details"], "before=role:r-a:view after=none") &&
		!strings.Contains(rows[0]["details"], "before=role:r-a:view after=none") {
		t.Errorf("before/after missing: %v", rows)
	}
	rec, _ = f.do(t, http.MethodPut, "/folders/grants", `{"path":"team","grants":[{"principalType":"role","principalId":"nobody","action":"view"}]}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("an unknown principal was accepted: %d", rec.Code)
	}
}

// TestHiddenFolderReadsAsNotFound: a secret in a folder the caller may not view is missing from
// the list and the tree, and every /{id} read of it is the same 404 an absent secret gets.
func TestHiddenFolderReadsAsNotFound(t *testing.T) {
	f := folderVault(t)
	f.grants[rbac.PermSecretsReveal] = true
	hidden := f.inFolder(t, "HIDDEN_ONE", "locked")
	shown := f.inFolder(t, "SHOWN_ONE", "mine")
	if _, _, err := f.svc.SetFolderGrants(t.Context(), "user1", "locked", []coresecrets.FolderGrant{{PrincipalType: "role", PrincipalID: "r-b", Action: "view"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.svc.SetFolderGrants(t.Context(), "user1", "mine", []coresecrets.FolderGrant{{PrincipalType: "role", PrincipalID: "r-a", Action: "view"}}); err != nil {
		t.Fatal(err)
	}

	_, list := f.do(t, http.MethodGet, "/list", "")
	body := strings.Join(strings.Fields(strings.TrimSpace(toJSON(t, list))), "")
	if strings.Contains(body, hidden.ID) || !strings.Contains(body, shown.ID) {
		t.Fatalf("list: %s", body)
	}
	_, tree := f.do(t, http.MethodGet, "/folders", "")
	if s := toJSON(t, tree); strings.Contains(s, `"locked"`) || !strings.Contains(s, `"mine"`) {
		t.Fatalf("tree: %s", s)
	}
	for _, path := range []string{"/" + hidden.ID, "/" + hidden.ID + "/versions"} {
		if rec, _ := f.do(t, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d", path, rec.Code)
		}
	}
	if rec, _ := f.do(t, http.MethodPost, "/"+hidden.ID+"/reveal", `{"reason":"checking the hidden one"}`); rec.Code != http.StatusNotFound {
		t.Errorf("reveal of a hidden secret = %d", rec.Code)
	}
	if rec, _ := f.do(t, http.MethodDelete, "/"+hidden.ID, ""); rec.Code != http.StatusNotFound {
		t.Errorf("delete of a hidden secret = %d", rec.Code)
	}
	if n := f.audits(t, coresecrets.RevealAuditAction); len(n) != 0 {
		t.Fatalf("a hidden secret was revealed: %v", n)
	}
}

// TestRevealNeedsTheFolderRevealGrant: view alone shows the secret, but reveal answers 403 with a
// warning row and never reads the value.
func TestRevealNeedsTheFolderRevealGrant(t *testing.T) {
	f := folderVault(t)
	f.grants[rbac.PermSecretsReveal] = true
	sec := f.inFolder(t, "VIEW_ONLY", "team")
	if _, _, err := f.svc.SetFolderGrants(t.Context(), "user1", "team", []coresecrets.FolderGrant{{PrincipalType: "role", PrincipalID: "r-a", Action: "view"}}); err != nil {
		t.Fatal(err)
	}
	if rec, _ := f.do(t, http.MethodGet, "/"+sec.ID, ""); rec.Code != http.StatusOK {
		t.Fatalf("view = %d", rec.Code)
	}
	rec, body := f.do(t, http.MethodPost, "/"+sec.ID+"/reveal", `{"reason":"rotating by hand today"}`)
	if rec.Code != http.StatusForbidden || body["code"] != string(ErrSecretFolderDenied) {
		t.Fatalf("reveal = %d %v", rec.Code, body)
	}
	if rows := f.audits(t, "secret_access_denied"); len(rows) != 1 || rows[0]["severity"] != "warning" {
		t.Fatalf("denial audit = %v", rows)
	}
	if rows := f.audits(t, coresecrets.RevealAuditAction); len(rows) != 0 {
		t.Fatalf("revealed: %v", rows)
	}
	if _, _, err := f.svc.SetFolderGrants(t.Context(), "user1", "team", []coresecrets.FolderGrant{{PrincipalType: "role", PrincipalID: "r-a", Action: "reveal"}}); err != nil {
		t.Fatal(err)
	}
	if rec, _ := f.do(t, http.MethodPost, "/"+sec.ID+"/reveal", `{"reason":"rotating by hand today"}`); rec.Code != http.StatusOK {
		t.Fatalf("reveal with the grant = %d", rec.Code)
	}
}

// TestPatchLifecycleAndBulkAreAudited: a PATCH names the lifecycle fields it set, and a bulk
// request records counts and ids.
func TestPatchLifecycleAndBulkAreAudited(t *testing.T) {
	f := folderVault(t)
	sec := f.secret(t, "LIFE_ONE")
	date := time.Now().AddDate(0, 1, 0).UTC().Format("2006-01-02")
	rec, body := f.do(t, http.MethodPatch, "/"+sec.ID, `{"expiresAt":"`+date+`","rotateEveryDays":90,"tags":["prod","DB"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch = %d %v", rec.Code, body)
	}
	data, _ := body["data"].(map[string]any)
	if data["rotateEveryDays"] != float64(90) || data["rotationDueAt"] == nil || toJSON(t, data["tags"]) != `["db","prod"]` {
		t.Fatalf("lifecycle fields = %v", data)
	}
	if rows := f.audits(t, "update_secret"); len(rows) != 1 || !strings.Contains(rows[0]["details"], "lifecycle=expiresAt,rotateEveryDays,tags") {
		t.Fatalf("update audit = %v", rows)
	}
	if rec, _ := f.do(t, http.MethodPatch, "/"+sec.ID, `{"rotateEveryDays":5000}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("an out-of-range interval = %d", rec.Code)
	}
	rec, body = f.do(t, http.MethodPost, "/bulk", `{"ids":["`+sec.ID+`","nope"],"folder":"prod/db","addTags":["moved"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("bulk = %d %v", rec.Code, body)
	}
	if rows := f.audits(t, "secrets_bulk_updated"); len(rows) != 1 || !strings.Contains(rows[0]["details"], "updated=1 skipped=1") || !strings.Contains(rows[0]["details"], sec.ID) {
		t.Fatalf("bulk audit = %v", rows)
	}
}

// TestFolderDeleteRouteRefusesNonEmpty answers 409 for a folder that still holds a secret.
func TestFolderDeleteRouteRefusesNonEmpty(t *testing.T) {
	f := folderVault(t)
	f.inFolder(t, "KEEP_ME", "full")
	if _, _, err := f.svc.SetFolderGrants(t.Context(), "user1", "full", nil); err != nil {
		t.Fatal(err)
	}
	if rec, body := f.do(t, http.MethodDelete, "/folders?path=full", ""); rec.Code != http.StatusConflict || body["code"] != string(ErrSecretFolderNotEmpty) {
		t.Fatalf("delete non-empty = %d %v", rec.Code, body)
	}
}
