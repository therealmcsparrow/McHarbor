// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package container_backups

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/moby/moby/client"

	backupc "github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
)

var gateArchiveKey = strings.Repeat("ab", 32)

// foreignSealedArchive is container A's backup: one sealed mount at sealedTestTarget, sealed under
// keyID, encrypted under gateArchiveKey as an operator would download it.
func foreignSealedArchive(t *testing.T, keyID string, pass []byte) []byte {
	t.Helper()
	var outer bytes.Buffer
	tw := tar.NewWriter(&outer)
	manifest := []byte(`{"format":"mcharbor.container.backup.v1","plan":{"selectedMounts":["` + sealedTestTarget + `"]},"sealedMounts":["` + sealedTestTarget + `"]}`)
	if err := writeBytes(tw, "manifest.json", manifest); err != nil {
		t.Fatal(err)
	}
	if err := writeBytes(tw, backupMountEntryName(sealedTestTarget), sealedEntry(t, keyID, pass)); err != nil {
		t.Fatal(err)
	}
	// A full restore replays the filesystem layer after the mounts; an empty layer is enough.
	if err := writeBytes(tw, "container/filesystem.tar", make([]byte, 1024)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return encryptedArchive(t, gateArchiveKey, outer.Bytes())
}

// uploadSealed posts archive to container web's restore-upload route, with the form's optional
// typed passphrase.
func (f *sgFixture) uploadSealed(t *testing.T, archive []byte, passphrase string) (int, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("file", "backup.tar.enc")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(archive); err != nil {
		t.Fatal(err)
	}
	fields := map[string]string{"secretKey": gateArchiveKey}
	if passphrase != "" {
		fields["sealedPassphrase"] = passphrase
	}
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/containers/web/restore?env=envA", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Test-User", "ops")
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// gateDaemon is sgDaemon plus the archive upload a restore makes for the filesystem layer; every
// archive upload it takes is counted, so a refused restore can show it wrote nothing.
func gateDaemon(t *testing.T, writes *atomic.Int64) *client.Client {
	t.Helper()
	web := `{"Id":"` + sgWebID + `","Name":"/web","State":{"Running":true},"Config":{"Image":"nginx","Env":[],"Labels":{}},"HostConfig":{}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
			w.Header().Set("API-Version", "1.47")
		case len(parts) == 3 && parts[1] == "containers" && parts[2] == "json":
			writeString(t, w, "[]")
		case len(parts) == 4 && parts[1] == "containers" && parts[2] == "web" && parts[3] == "json":
			writeString(t, w, web)
		case r.Method == http.MethodPut && len(parts) == 4 && parts[3] == "archive":
			writes.Add(1)
		default:
			w.WriteHeader(http.StatusNotFound)
			writeString(t, w, `{"message":"not found"}`)
		}
	}))
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	return cli
}

func gateFixture(t *testing.T, port *fakeSealedPort) (*sgFixture, *recordingWriter, *atomic.Int64) {
	t.Helper()
	f := newSGFixture(t)
	writes := &atomic.Int64{}
	f.svc.pool.SetClient("envA", gateDaemon(t, writes))
	w := &recordingWriter{}
	f.svc.sealedWrite = w.write
	f.svc.SetSealedSecrets(port)
	return f, w, writes
}

// TestUploadRestoreOfForeignSealedRunNeedsSudo is final-review finding 1: container A's run,
// uploaded into container B, may not be opened by the instance's stored key unless the caller
// passes the sealed view check; refused before anything is written, and the refusal is audited.
func TestUploadRestoreOfForeignSealedRunNeedsSudo(t *testing.T) {
	pass := []byte("stored passphrase")
	port := &fakeSealedPort{stored: map[string][]byte{"bk_a": pass}, authErr: sealedsecrets.ErrSudoRequired}
	f, w, writes := gateFixture(t, port)

	code, body := f.uploadSealed(t, foreignSealedArchive(t, "bk_a", pass), "")
	if code != http.StatusForbidden || !strings.Contains(body, "err.auth.sudo_required") {
		t.Fatalf("no passphrase, no sudo: HTTP %d %s; want 403 sudo_required", code, body)
	}
	if w.calls != 0 || writes.Load() != 0 {
		t.Fatalf("a refused restore wrote the sealed volume %d times and the container %d times", w.calls, writes.Load())
	}
	if len(port.asked) != 0 {
		t.Fatalf("a refused restore read the stored passphrase for %v", port.asked)
	}
	if port.authCalls != 1 {
		t.Fatalf("view check asked %d times, want 1", port.authCalls)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM audit_logs WHERE action = 'backup.restore_sealed_denied'`); n != 1 {
		t.Fatalf("denied restore audit rows = %d, want 1", n)
	}

	port.authErr = sealedsecrets.ErrForbidden
	code, body = f.uploadSealed(t, foreignSealedArchive(t, "bk_a", pass), "")
	if code != http.StatusForbidden || !strings.Contains(body, "err.rbac.permission_denied") || w.calls != 0 {
		t.Fatalf("no passphrase, no permission: HTTP %d %s, writes %d; want 403 and nothing written", code, body, w.calls)
	}
}

func TestUploadRestoreStoredKeyWithSudo(t *testing.T) {
	pass := []byte("stored passphrase")
	port := &fakeSealedPort{stored: map[string][]byte{"bk_a": pass}}
	f, w, _ := gateFixture(t, port)

	code, body := f.uploadSealed(t, foreignSealedArchive(t, "bk_a", pass), "")
	if code != http.StatusOK {
		t.Fatalf("stored key with sudo and permission: HTTP %d %s; want 200", code, body)
	}
	if w.calls != 1 || !bytes.Contains(w.data, []byte(sealedTestMarker)) {
		t.Fatalf("sealed volume written %d times", w.calls)
	}
	if port.authCalls != 1 {
		t.Fatalf("view check asked %d times, want 1", port.authCalls)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM audit_logs WHERE action = 'backup.restore_upload' AND details LIKE '%sealed_unlock=stored%'`); n != 1 {
		t.Fatalf("restore audit rows naming the stored key = %d, want 1", n)
	}
}

func TestUploadRestoreTypedPassphraseNeedsNoSudo(t *testing.T) {
	pass := []byte("typed passphrase")
	port := &fakeSealedPort{authErr: sealedsecrets.ErrSudoRequired}
	f, w, _ := gateFixture(t, port)

	code, body := f.uploadSealed(t, foreignSealedArchive(t, "bk_a", pass), string(pass))
	if code != http.StatusOK {
		t.Fatalf("typed passphrase without sudo: HTTP %d %s; want 200", code, body)
	}
	if w.calls != 1 || port.authCalls != 0 || len(port.asked) != 0 {
		t.Fatalf("typed passphrase: writes %d, view checks %d, stored lookups %v", w.calls, port.authCalls, port.asked)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM audit_logs WHERE action = 'backup.restore_upload' AND details LIKE '%sealed_unlock=typed%'`); n != 1 {
		t.Fatalf("restore audit rows naming the typed passphrase = %d, want 1", n)
	}
}

// TestStartRestoreRefusesStoredKeyWithoutCaller covers the background path: a restore with
// nobody to vouch for (a workflow, or no authorizer) is refused synchronously and leaves no run.
func TestStartRestoreRefusesStoredKeyWithoutCaller(t *testing.T) {
	pass := []byte("stored passphrase")
	port := &fakeSealedPort{stored: map[string][]byte{"bk_a": pass}}
	f, w, writes := gateFixture(t, port)
	staged, err := f.svc.StageUploaded(context.Background(), RestoreUploadedBackupInput{
		EnvironmentID: "envA", ContainerID: "web", SecretKey: gateArchiveKey,
		Reader: bytes.NewReader(foreignSealedArchive(t, "bk_a", pass)),
	})
	if err != nil {
		t.Fatalf("StageUploaded: %v", err)
	}
	if _, err := f.svc.StartRestore(context.Background(), staged.ID, RestoreBackupInput{SecretKey: gateArchiveKey}); !errors.Is(err, ErrSealedPassphraseRequired) {
		t.Fatalf("StartRestore with no passphrase and no caller: %v; want ErrSealedPassphraseRequired", err)
	}
	if n := f.count(t, `SELECT COUNT(*) FROM container_backup_runs WHERE operation = 'restore'`); n != 0 || w.calls != 0 || writes.Load() != 0 || len(port.asked) != 0 {
		t.Fatalf("refused restore left %d runs, %d writes, stored lookups %v", n, w.calls, port.asked)
	}
	// Skipping the sealed volume needs no key at all.
	if _, unlock, err := f.svc.gateSealedRestore(context.Background(), staged, "envA", RestoreBackupInput{SecretKey: gateArchiveKey, SkipSealed: true}); err != nil || unlock != sealedUnlockSkipped {
		t.Fatalf("gate skipping sealed volumes: %q, %v", unlock, err)
	}
}

// TestSealedEntryNeverOpensStoredKeyUngated: an archive whose manifest hides its sealed mount
// passes the up-front gate, so the entry itself refuses the stored key.
func TestSealedEntryNeverOpensStoredKeyUngated(t *testing.T) {
	pass := []byte("stored passphrase")
	port := &fakeSealedPort{stored: map[string][]byte{"bk_a": pass}}
	w := &recordingWriter{}
	s := &Service{sealedWrite: w.write}
	s.SetSealedSecrets(port)
	if _, err := restoreSealedForTest(s, RestoreBackupInput{}, sealedEntry(t, "bk_a", pass)); !errors.Is(err, ErrSealedPassphraseRequired) {
		t.Fatalf("ungated stored key: %v; want ErrSealedPassphraseRequired", err)
	}
	if w.calls != 0 || len(port.asked) != 0 {
		t.Fatalf("ungated stored key: writes %d, stored lookups %v", w.calls, port.asked)
	}
}

// TestWorkflowRestoreSkipsSealed is review finding 3: a workflow restore of a run holding a sealed
// mount passes the gate by skipping it, instead of failing on a passphrase it cannot supply.
func TestWorkflowRestoreSkipsSealed(t *testing.T) {
	pass := []byte("stored passphrase")
	port := &fakeSealedPort{stored: map[string][]byte{"bk_a": pass}}
	f, _, _ := gateFixture(t, port)
	staged, err := f.svc.StageUploaded(context.Background(), RestoreUploadedBackupInput{
		EnvironmentID: "envA", ContainerID: "web", SecretKey: gateArchiveKey,
		Reader: bytes.NewReader(foreignSealedArchive(t, "bk_a", pass)),
	})
	if err != nil {
		t.Fatalf("StageUploaded: %v", err)
	}
	in := workflowRestoreInput(backupc.RestoreInput{SecretKey: gateArchiveKey})
	if in.AuthorizeStoredKey != nil || in.SealedPassphrase != "" {
		t.Fatal("a workflow restore must never open the stored key")
	}
	if _, unlock, err := f.svc.gateSealedRestore(context.Background(), staged, "envA", in); err != nil || unlock != sealedUnlockSkipped {
		t.Fatalf("workflow restore gate: %q, %v; want skipped", unlock, err)
	}
	if len(port.asked) != 0 {
		t.Fatalf("stored key looked up: %v", port.asked)
	}
}
