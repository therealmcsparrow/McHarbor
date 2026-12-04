// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeVault struct {
	value   string
	err     error
	reads   []string
	release []string
}

func (v *fakeVault) Available() bool { return true }

func (v *fakeVault) Resolve(_ context.Context, userID, envID, name, resourceID, _, field string) (string, error) {
	v.reads = append(v.reads, userID+"|"+envID+"|"+name+"|"+field)
	if resourceID == "" {
		return "", errors.New("the vault must be told which container uses the secret")
	}
	return v.value, v.err
}

func (v *fakeVault) Release(_ context.Context, resourceID string) error {
	v.release = append(v.release, resourceID)
	return nil
}

// fakeReveal answers the secrets.reveal question and remembers what was asked.
type fakeReveal struct {
	allow bool
	err   error
	asked *[]string
}

func (f fakeReveal) HasPermission(userID, envID, perm string) (bool, error) {
	if f.asked != nil {
		*f.asked = append(*f.asked, userID+"|"+envID+"|"+perm)
	}
	return f.allow, f.err
}

func ociRequest() CreateRequest {
	req := createRequest()
	req.ImageID = ""
	req.OCI = &OCISource{Image: "ghcr.io/acme/app:1.2", RegistrySecret: "acme-pull"}
	req.requesterID = "user-1"
	return req
}

func ociReply(initSystem string, argv []string) func(string, agentPayload) ([]byte, error) {
	return func(messageType string, _ agentPayload) ([]byte, error) {
		if messageType != msgCTCreate {
			return []byte(`{"success":true}`), nil
		}
		return json.Marshal(agentPayload{Success: true, OCIResult: &agentOCIResult{
			Image: "ghcr.io/acme/app:1.2", InitSystem: initSystem, InitArgv: argv,
		}})
	}
}

func rowInit(t *testing.T, db *sql.DB, id string) (string, string) {
	t.Helper()
	var system, argv string
	if err := db.QueryRow(`SELECT init_system, init_argv FROM plugin_addon_lxc_containers WHERE id = ?`, id).Scan(&system, &argv); err != nil {
		t.Fatal(err)
	}
	return system, argv
}

func TestValidateCreateTakesExactlyOneSource(t *testing.T) {
	base := ociRequest()
	if err := validateCreate(base); err != nil {
		t.Fatalf("an OCI create is valid: %v", err)
	}
	both := base
	both.ImageID = "img"
	if err := validateCreate(both); err == nil {
		t.Error("an image and an OCI source together must be refused")
	}
	tmpl := base
	tmpl.TemplateID = "ct-1"
	if err := validateCreate(tmpl); err == nil {
		t.Error("a template and an OCI source together must be refused")
	}
	none := base
	none.OCI = nil
	if err := validateCreate(none); err == nil {
		t.Error("no source at all must be refused")
	}
	if err := validateRecreate(base); err == nil {
		t.Error("a recreate from a backup must refuse an OCI source")
	}
}

func TestValidateOCIImageReference(t *testing.T) {
	for _, good := range []string{"alpine", "ghcr.io/a/b:1", "reg.example:5000/a@sha256:" + strings.Repeat("a", 64)} {
		if err := validateOCI(&OCISource{Image: good}); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	for _, bad := range []string{"", " ", "a b", "https://ghcr.io/a", "a/../b", "-flag", "a;rm", "a$(x)", strings.Repeat("a", 600)} {
		err := validateOCI(&OCISource{Image: bad})
		if code, ok := validationCode(err); !ok || code != codeOCIImageInvalid {
			t.Errorf("%q: %v, want the image-invalid code", bad, err)
		}
	}
	if err := validateOCI(&OCISource{Image: "a", RegistrySecret: "x\ny"}); err == nil {
		t.Error("a secret name with a newline must be refused")
	}
}

func TestSplitRegistrySecret(t *testing.T) {
	user, pass, err := splitRegistrySecret("bot:p:a:ss\n")
	if err != nil || user != "bot" || pass != "p:a:ss" {
		t.Fatalf("%q %q %v", user, pass, err)
	}
	for _, bad := range []string{"", "nocolon", ":pw", "user:"} {
		if _, _, err := splitRegistrySecret(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}

func TestCreateFromOCISendsTheSourceAndStoresTheInit(t *testing.T) {
	rpc := &fakeRPC{canRun: true}
	rpc.reply = ociReply(InitNone, []string{"/.mcharbor/oci-run"})
	svc, db := newTestService(t, rpc)
	vault := &fakeVault{value: "bot:s3cret"}
	svc.vault = vault
	var asked []string
	svc.reveal = fakeReveal{allow: true, asked: &asked}

	ct, err := svc.Create(context.Background(), ociRequest())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len(asked) != 1 || asked[0] != "user-1|env-a|secrets.reveal" {
		t.Fatalf("a registry secret needs secrets.reveal in the container's environment: %v", asked)
	}
	sent, ok := rpc.last(msgCTCreate)
	if !ok || sent.OCI == nil {
		t.Fatal("ct_create carried no OCI source")
	}
	if sent.OCI.Image != "ghcr.io/acme/app:1.2" || sent.OCI.Username != "bot" || sent.OCI.Password != "s3cret" {
		t.Fatalf("oci = %+v", sent.OCI)
	}
	if sent.ImageID != "" || sent.Spec.TemplatePath != "" {
		t.Fatalf("an OCI create also named an image or template: %q %q", sent.ImageID, sent.Spec.TemplatePath)
	}
	if len(vault.reads) != 1 || vault.reads[0] != "user-1|env-a|acme-pull|oci.registry" {
		t.Fatalf("the vault must be read as the requester, for this purpose: %v", vault.reads)
	}

	system, argv := rowInit(t, db, ct.ID)
	if system != InitNone || argv != `["/.mcharbor/oci-run"]` {
		t.Fatalf("stored init = %s %s", system, argv)
	}

	rpc.mu.Lock()
	rpc.sent = nil
	rpc.mu.Unlock()
	if err := svc.Start(context.Background(), ct.ID); err != nil {
		t.Fatalf("Start: %v", err)
	}
	start, _ := rpc.last(msgCTStart)
	if start.Spec == nil || start.Spec.InitSystem != InitNone || len(start.Spec.InitArgv) != 1 {
		t.Fatalf("every start must resend the image's init: %+v", start.Spec)
	}

	second := ociRequest()
	second.Name = "web2"
	other, err := svc.Create(context.Background(), second)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := svc.Delete(context.Background(), other.ID, DeleteRequest{}); err != nil {
		t.Fatal(err)
	}
	if len(vault.release) != 1 || vault.release[0] != other.ID {
		t.Fatalf("deleting the container must release its vault reference: %v", vault.release)
	}
}

func TestCreateFromOCIWithoutASecretIsAnonymous(t *testing.T) {
	rpc := &fakeRPC{canRun: true}
	rpc.reply = ociReply(InitSystemd, nil)
	svc, _ := newTestService(t, rpc)
	req := ociRequest()
	req.OCI.RegistrySecret = ""

	if _, err := svc.Create(context.Background(), req); err != nil {
		t.Fatalf("Create: %v", err)
	}
	sent, _ := rpc.last(msgCTCreate)
	if sent.OCI == nil || sent.OCI.Username != "" || sent.OCI.Password != "" {
		t.Fatalf("no secret named, so no credential may be sent: %+v", sent.OCI)
	}
}

func TestCreateFromOCIRefusesWhenTheVaultCannotServeTheSecret(t *testing.T) {
	cases := map[string]struct {
		vault *fakeVault
		want  error
	}{
		"no vault":  {nil, ErrVaultUnavailable},
		"bad value": {&fakeVault{value: "no-colon"}, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rpc := &fakeRPC{canRun: true}
			svc, db := newTestService(t, rpc)
			if tc.vault != nil {
				svc.vault = tc.vault
			}
			svc.reveal = fakeReveal{allow: true}
			_, err := svc.Create(context.Background(), ociRequest())
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("Create = %v", err)
			}
			if _, sent := rpc.last(msgCTCreate); sent {
				t.Fatal("ct_create reached the host without a usable credential")
			}
			var rows int
			if err := db.QueryRow(`SELECT COUNT(*) FROM plugin_addon_lxc_containers`).Scan(&rows); err != nil || rows != 0 {
				t.Fatalf("a refused create left %d row(s): %v", rows, err)
			}
		})
	}
}

func TestRegistrySecretNeedsRevealNotJustView(t *testing.T) {
	cases := map[string]struct {
		reveal revealChecker
		want   error
	}{
		"holds view but not reveal": {fakeReveal{allow: false}, ErrVaultRevealRequired},
		"the check itself fails":    {fakeReveal{err: errors.New("rbac down")}, ErrVaultRevealRequired},
		"no way to check":           {nil, ErrVaultUnavailable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rpc := &fakeRPC{canRun: true}
			svc, db := newTestService(t, rpc)
			vault := &fakeVault{value: "bot:s3cret"}
			svc.vault = vault
			svc.reveal = tc.reveal

			_, err := svc.Create(context.Background(), ociRequest())
			if !errors.Is(err, tc.want) {
				t.Fatalf("Create = %v, want %v", err, tc.want)
			}
			if len(vault.reads) != 0 {
				t.Fatalf("the vault value was read for a requester who may not reveal it: %v", vault.reads)
			}
			if _, sent := rpc.last(msgCTCreate); sent {
				t.Fatal("ct_create, which carries the credential, reached the host")
			}
			var rows int
			if err := db.QueryRow(`SELECT COUNT(*) FROM plugin_addon_lxc_containers`).Scan(&rows); err != nil || rows != 0 {
				t.Fatalf("a refused create left %d row(s): %v", rows, err)
			}
		})
	}
}

func TestCreateFromOCIOnAnAgentThatIgnoresTheSourceIsRefusedAndCleaned(t *testing.T) {
	rpc := &fakeRPC{canRun: true}
	svc, db := newTestService(t, rpc)
	svc.vault = &fakeVault{value: "bot:s3cret"}
	svc.reveal = fakeReveal{allow: true}

	_, err := svc.Create(context.Background(), ociRequest())
	if !errors.Is(err, ErrAgentTooOldOCI) {
		t.Fatalf("Create = %v, want ErrAgentTooOldOCI", err)
	}
	cleanup, ok := rpc.last(msgCTDelete)
	if !ok || !cleanup.DeleteRootfs {
		t.Fatal("the empty container an old agent built must be removed from the host")
	}
	var rows int
	if err := db.QueryRow(`SELECT COUNT(*) FROM plugin_addon_lxc_containers`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("%d row(s) left behind: %v", rows, err)
	}
}

func TestOCIErrorsReachTheClientWithTheirCodes(t *testing.T) {
	cases := map[error]string{
		ErrAgentTooOldOCI:      codeOCIAgentTooOld,
		ErrVaultUnavailable:    codeVaultUnavailable,
		ErrVaultDenied:         codeVaultDenied,
		ErrVaultRevealRequired: codeVaultRevealRequired,
		ErrVaultSecretNotFound: codeVaultNotFound,
	}
	for cause, code := range cases {
		rec := newRecorder()
		(&Handler{logger: quietLogger{}}).respondErr(rec.w, rec.r, "create", cause)
		if !strings.Contains(rec.w.Body.String(), code) {
			t.Errorf("%v: body %s lacks %s", cause, rec.w.Body.String(), code)
		}
	}
}

type recorder struct {
	w *httptest.ResponseRecorder
	r *http.Request
}

func newRecorder() recorder {
	return recorder{w: httptest.NewRecorder(), r: httptest.NewRequest(http.MethodPost, "/", nil)}
}

func TestCreateFromOCIReturnsWarningsAndPersistsTheSource(t *testing.T) {
	rpc := &fakeRPC{canRun: true}
	rpc.reply = func(messageType string, _ agentPayload) ([]byte, error) {
		if messageType != msgCTCreate {
			return []byte(`{"success":true}`), nil
		}
		return json.Marshal(agentPayload{Success: true, DetectedInit: "busybox", OCIResult: &agentOCIResult{
			Image: "ghcr.io/acme/app:1.2", Digest: "sha256:abc", InitSystem: InitNone,
			InitArgv: []string{"/.mcharbor/oci-run"},
			Warnings: []string{
				`the image environment entry "BAD KEY" is not a valid variable and was skipped`,
				"the image has no /bin/sh, so its environment, working directory and user cannot be applied; the command runs as root in /",
				"something new",
			},
		}})
	}
	svc, _ := newTestService(t, rpc)
	svc.vault = &fakeVault{value: "bot:s3cret"}
	svc.reveal = fakeReveal{allow: true}

	ct, err := svc.Create(context.Background(), ociRequest())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	want := []OCIWarning{{warnEnvSkipped, "BAD KEY"}, {warnNoShell, ""}, {warnOther, "something new"}}
	if len(ct.Warnings) != len(want) {
		t.Fatalf("warnings = %+v, want %+v", ct.Warnings, want)
	}
	for index := range want {
		if ct.Warnings[index] != want[index] {
			t.Fatalf("warning %d = %+v, want %+v", index, ct.Warnings[index], want[index])
		}
	}
	if ct.OCIImage != "ghcr.io/acme/app:1.2" || ct.OCIDigest != "sha256:abc" || ct.DetectedInit != "busybox" {
		t.Fatalf("source = %q %q detected %q", ct.OCIImage, ct.OCIDigest, ct.DetectedInit)
	}

	again, err := svc.Get(context.Background(), ct.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.OCIDigest != "sha256:abc" || len(again.Warnings) != 0 {
		t.Fatalf("a later read must carry the source and no warnings: %q %+v", again.OCIDigest, again.Warnings)
	}
}

func TestCreateFromAnImageStoresTheDetectedInit(t *testing.T) {
	rpc := &fakeRPC{canRun: true}
	rpc.reply = func(messageType string, _ agentPayload) ([]byte, error) {
		if messageType != msgCTCreate {
			return []byte(`{"success":true}`), nil
		}
		return []byte(`{"success":true,"detectedInit":"busybox"}`), nil
	}
	svc, _ := newTestService(t, rpc)

	ct, err := svc.Create(context.Background(), createRequest())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if ct.DetectedInit != "busybox" || ct.OCIImage != "" {
		t.Fatalf("detected = %q, oci image = %q", ct.DetectedInit, ct.OCIImage)
	}
}
