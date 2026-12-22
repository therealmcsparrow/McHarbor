// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/system"
	"github.com/moby/moby/api/types/volume"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

func filesURL() string   { return "/sealed/" + testOwner + "/files?env=env1" }
func contentURL() string { return "/sealed/" + testOwner + "/content?env=env1&path=DB_PASSWORD" }

func TestViewNeedsPermission(t *testing.T) {
	f := newSealedFix(t)
	f.h.allowed = func(*http.Request, string, rbac.Permission) (bool, error) { return false, nil }
	for _, u := range []string{filesURL(), contentURL()} {
		rec, out := f.do(t, http.MethodGet, u, "", false)
		if rec.Code != http.StatusForbidden || out.Code != string(i18n.ErrRBACPermissionDenied) {
			t.Errorf("%s: status %d code %q, want 403 %s", u, rec.Code, out.Code, i18n.ErrRBACPermissionDenied)
		}
	}
	if f.docker.created != 0 || f.docker.copies != 0 {
		t.Errorf("docker reached without permission: created %d copies %d", f.docker.created, f.docker.copies)
	}
	if n := f.auditCount(t, auditSealedViewDenied); n != 2 {
		t.Errorf("denied rows = %d, want 2", n)
	}
}

func TestViewNeedsSudo(t *testing.T) {
	f := newSealedFix(t)
	f.h.sudo = func(*http.Request) error { return auth.ErrSudoRequired }
	rec, out := f.do(t, http.MethodGet, contentURL(), "", false)
	if rec.Code != http.StatusForbidden || out.Code != string(i18n.ErrSudoRequired) {
		t.Fatalf("status %d code %q, want 403 %s", rec.Code, out.Code, i18n.ErrSudoRequired)
	}
	if n := f.auditCount(t, auditSealedViewDenied); n != 1 {
		t.Errorf("secret_mount_view_denied rows = %d, want 1", n)
	}
	if n := f.auditCount(t, auditSealedView); n != 0 {
		t.Errorf("secret_mount_view rows = %d, want 0", n)
	}
	if f.docker.copies != 0 {
		t.Error("content read without a sudo window")
	}
}

func TestViewAuditsBeforeContent(t *testing.T) {
	f := newSealedFix(t)
	seenAtCopy := -1
	f.docker.onCopy = func() { seenAtCopy = f.auditCount(t, auditSealedView) }
	rec, out := f.do(t, http.MethodGet, contentURL(), "", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d code %q", rec.Code, out.Code)
	}
	if seenAtCopy != 1 {
		t.Errorf("audit rows when the content was read = %d, want 1 (audit first)", seenAtCopy)
	}
	var got SealedFileContent
	if err := json.Unmarshal(out.Data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Content != "hunter2-secret-value" || got.Path != "DB_PASSWORD" {
		t.Errorf("content = %+v", got)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	if row := f.auditDetails(t, auditSealedView); strings.Contains(row, "hunter2") {
		t.Errorf("audit row carries the content: %q", row)
	}

	rec, out = f.do(t, http.MethodGet, filesURL(), "", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("files status %d code %q", rec.Code, out.Code)
	}
	var list []SealedFile
	if err := json.Unmarshal(out.Data, &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "DB_PASSWORD" || list[0].Size != int64(len("hunter2-secret-value")) {
		t.Errorf("files = %+v", list)
	}
	if strings.Contains(string(out.Data), "hunter2") {
		t.Error("file listing carries content")
	}
}

func TestViewRateLimited(t *testing.T) {
	f := newSealedFix(t)
	f.seedViews(t, sealedViewsPerHour)
	rec, out := f.do(t, http.MethodGet, contentURL(), "", false)
	if rec.Code != http.StatusTooManyRequests || out.Code != string(ErrSealedViewRateLimited) {
		t.Fatalf("status %d code %q, want 429 %s", rec.Code, out.Code, ErrSealedViewRateLimited)
	}
	if f.docker.copies != 0 {
		t.Error("content read past the rate limit")
	}
}

func TestAPIKeyCallerRefused(t *testing.T) {
	f := newSealedFix(t)
	cases := []struct{ method, url, body string }{
		{http.MethodGet, filesURL(), ""},
		{http.MethodGet, contentURL(), ""},
		{http.MethodPut, "/backup-key", `{"passphrase":"correct horse battery staple"}`},
		{http.MethodPut, "/sealed-storage/env1", `{"mode":"plain"}`},
	}
	for _, c := range cases {
		rec, out := f.do(t, c.method, c.url, c.body, true)
		if rec.Code != http.StatusForbidden || out.Code != string(i18n.ErrSudoRequired) {
			t.Errorf("%s %s: status %d code %q, want 403 %s", c.method, c.url, rec.Code, out.Code, i18n.ErrSudoRequired)
		}
	}
	if f.docker.copies != 0 || f.docker.created != 0 {
		t.Error("an API key reached Docker")
	}
	if _, _, err := f.h.store.ActiveBackupKey(t.Context()); err == nil {
		t.Error("an API key set the backup key")
	}
}

func TestBackupKeyNeverReturned(t *testing.T) {
	f := newSealedFix(t)
	const pass = "correct horse battery staple"
	rec, out := f.do(t, http.MethodPut, "/backup-key", `{"keyId":"k-2026","passphrase":"`+pass+`"}`, false)
	if rec.Code != http.StatusOK {
		t.Fatalf("set status %d code %q", rec.Code, out.Code)
	}
	if strings.Contains(rec.Body.String(), pass) {
		t.Error("set response carries the passphrase")
	}
	rec, out = f.do(t, http.MethodGet, "/backup-key", "", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d code %q", rec.Code, out.Code)
	}
	if strings.Contains(rec.Body.String(), pass) {
		t.Error("status response carries the passphrase")
	}
	var st BackupKeyStatus
	if err := json.Unmarshal(out.Data, &st); err != nil {
		t.Fatal(err)
	}
	if !st.Configured || st.KeyID != "k-2026" || st.SetBy != "alice" || st.SetAt == "" {
		t.Errorf("status = %+v", st)
	}
	if details := f.auditDetails(t, auditBackupKeySet); strings.Contains(details, pass) {
		t.Error("audit row carries the passphrase")
	}

	rec, out = f.do(t, http.MethodPut, "/backup-key", `{"keyId":"k-2026","passphrase":"another long passphrase"}`, false)
	if rec.Code != http.StatusConflict || out.Code != string(ErrSealedBackupKeyDuplicate) {
		t.Errorf("duplicate key id: status %d code %q, want 409 %s", rec.Code, out.Code, ErrSealedBackupKeyDuplicate)
	}
	rec, out = f.do(t, http.MethodPut, "/backup-key", `{"passphrase":"short"}`, false)
	if rec.Code != http.StatusBadRequest || out.Code != string(ErrSealedBackupKeyInvalid) {
		t.Errorf("short passphrase: status %d code %q, want 400 %s", rec.Code, out.Code, ErrSealedBackupKeyInvalid)
	}
}

func TestTPMModeRefusedWithoutTPM(t *testing.T) {
	for _, info := range []system.Info{
		{OSType: "linux", OperatingSystem: "Docker Desktop"},
		{OSType: "windows", OperatingSystem: "Windows Server 2022"},
	} {
		f := newSealedFix(t)
		f.docker.info = info
		rec, out := f.do(t, http.MethodPut, "/sealed-storage/env1", `{"mode":"tpm","root":"/var/lib/mcharbor-sealed"}`, false)
		if rec.Code != http.StatusBadRequest || out.Code != string(ErrSealedStorageUnsupported) {
			t.Errorf("%s: status %d code %q, want 400 %s", info.OperatingSystem, rec.Code, out.Code, ErrSealedStorageUnsupported)
		}
		at, err := f.h.store.AtRest(t.Context(), "env1")
		if err != nil || at.Mode != docker.AtRestPlain {
			t.Errorf("%s: mode after refusal = %+v, %v", info.OperatingSystem, at, err)
		}
		rec, out = f.do(t, http.MethodGet, "/sealed-storage/env1", "", false)
		var st SealedStorageState
		if err := json.Unmarshal(out.Data, &st); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("get: %d %v", rec.Code, err)
		}
		if st.TPMSupported || st.UnsupportedReason == "" {
			t.Errorf("%s: state = %+v, want unsupported with a reason", info.OperatingSystem, st)
		}
	}
}

func TestSealedStorageModeChangeMarksVolumes(t *testing.T) {
	f := newSealedFix(t)
	rec, out := f.do(t, http.MethodPut, "/sealed-storage/env1", `{"mode":"tpm","root":"/var/lib/mcharbor-sealed"}`, false)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d code %q", rec.Code, out.Code)
	}
	at, err := f.h.store.AtRest(t.Context(), "env1")
	if err != nil || at != (sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/var/lib/mcharbor-sealed"}) {
		t.Fatalf("at rest = %+v, %v", at, err)
	}
	pending, err := f.h.store.PendingRematerialise(t.Context(), "env1", docker.SecretVolumeName(testOwner))
	if err != nil || !pending {
		t.Errorf("volume not marked for rematerialisation: %v %v", pending, err)
	}
	if n := f.auditCount(t, auditSealedStorageChanged); n != 1 {
		t.Errorf("mode change rows = %d, want 1", n)
	}
	for _, body := range []string{`{"mode":"tpm","root":"relative/path"}`, `{"mode":"bogus"}`, `{"mode":"tpm"}`} {
		rec, out = f.do(t, http.MethodPut, "/sealed-storage/env1", body, false)
		if rec.Code != http.StatusBadRequest || out.Code != string(ErrSealedStorageModeInvalid) {
			t.Errorf("%s: status %d code %q, want 400 %s", body, rec.Code, out.Code, ErrSealedStorageModeInvalid)
		}
	}
}

func TestPathTraversalRefused(t *testing.T) {
	f := newSealedFix(t)
	for _, p := range []string{"../x", "/etc/passwd", "a/../../b", "", ".", "..", `..\x`} {
		rec, out := f.do(t, http.MethodGet, "/sealed/"+testOwner+"/content?env=env1&path="+urlQuery(p), "", false)
		if rec.Code != http.StatusBadRequest || out.Code != string(ErrSealedPathInvalid) {
			t.Errorf("path %q: status %d code %q, want 400 %s", p, rec.Code, out.Code, ErrSealedPathInvalid)
		}
	}
	if f.docker.copies != 0 {
		t.Error("a traversal path reached Docker")
	}
}

func TestViewRefusesForeignOrUnsealedVolume(t *testing.T) {
	f := newSealedFix(t)
	name := docker.SecretVolumeName("other")
	f.docker.volumes[name] = volume.Volume{Name: name, Labels: map[string]string{docker.SecretVolumeLabel: "true", docker.SecretVolumeOwnerLabel: "someone-else"}}
	for _, owner := range []string{"other", "missing"} {
		rec, out := f.do(t, http.MethodGet, "/sealed/"+owner+"/files?env=env1", "", false)
		if rec.Code != http.StatusNotFound || out.Code != string(ErrSealedNotReadable) {
			t.Errorf("%s: status %d code %q, want 404 %s", owner, rec.Code, out.Code, ErrSealedNotReadable)
		}
	}
}

func urlQuery(s string) string {
	r := strings.NewReplacer("%", "%25", "&", "%26", "+", "%2B", "#", "%23", " ", "%20", `\`, "%5C")
	return r.Replace(s)
}

// TestStatusReadsNeedNoSudo pins the ruling that the two status GETs are metadata: they need the
// permission but no step-up window, an API key may read them, and neither carries the passphrase.
func TestStatusReadsNeedNoSudo(t *testing.T) {
	f := newSealedFix(t)
	const pass = "correct horse battery staple"
	if err := f.h.store.SetBackupKey(t.Context(), "k-status", []byte(pass), "u1"); err != nil {
		t.Fatal(err)
	}
	f.h.sudo = func(*http.Request) error { return auth.ErrSudoRequired }
	for _, apiKey := range []bool{false, true} {
		for _, u := range []string{"/backup-key", "/sealed-storage/env1"} {
			rec, out := f.do(t, http.MethodGet, u, "", apiKey)
			if rec.Code != http.StatusOK {
				t.Errorf("GET %s apiKey=%v: status %d code %q, want 200", u, apiKey, rec.Code, out.Code)
			}
			if strings.Contains(rec.Body.String(), pass) {
				t.Errorf("GET %s carries the passphrase", u)
			}
		}
	}
	// The write and view routes keep the step-up requirement.
	rec, out := f.do(t, http.MethodPut, "/backup-key", `{"passphrase":"another long passphrase"}`, false)
	if rec.Code != http.StatusForbidden || out.Code != string(i18n.ErrSudoRequired) {
		t.Errorf("PUT without sudo: status %d code %q", rec.Code, out.Code)
	}
	f.h.allowed = func(*http.Request, string, rbac.Permission) (bool, error) { return false, nil }
	for _, u := range []string{"/backup-key", "/sealed-storage/env1"} {
		rec, out := f.do(t, http.MethodGet, u, "", true)
		if rec.Code != http.StatusForbidden || out.Code != string(i18n.ErrRBACPermissionDenied) {
			t.Errorf("GET %s without permission: status %d code %q, want 403", u, rec.Code, out.Code)
		}
	}
	// No field of the status shapes can hold a passphrase.
	for _, v := range []any{BackupKeyStatus{}, SealedStorageState{}} {
		typ := reflect.TypeOf(v)
		for i := 0; i < typ.NumField(); i++ {
			if strings.Contains(strings.ToLower(typ.Field(i).Name+typ.Field(i).Tag.Get("json")), "pass") {
				t.Errorf("%s.%s could carry a passphrase", typ.Name(), typ.Field(i).Name)
			}
		}
	}
}

// TestViewRefusedWhenAuditFails proves a view whose audit row cannot be written answers the error
// code and never reaches the volume: no row, no disclosure.
func TestViewRefusedWhenAuditFails(t *testing.T) {
	f := newSealedFix(t)
	f.failAuditInserts(t, auditSealedView)
	for _, u := range []string{filesURL(), contentURL()} {
		rec, out := f.do(t, http.MethodGet, u, "", false)
		if rec.Code != http.StatusInternalServerError || out.Code != string(ErrSealedViewFailed) {
			t.Errorf("%s: status %d code %q, want 500 %s", u, rec.Code, out.Code, ErrSealedViewFailed)
		}
		if strings.Contains(rec.Body.String(), "hunter2") {
			t.Errorf("%s: content returned without an audit row", u)
		}
	}
	if f.docker.copies != 0 {
		t.Errorf("CopyFromContainer called %d times without an audit row", f.docker.copies)
	}
}
