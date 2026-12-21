// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"archive/tar"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/go-chi/chi/v5"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/system"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// fakeSealedDocker answers the few Docker calls the sealed view makes; any other call panics on the
// nil embedded interface, which fails the test loudly.
type fakeSealedDocker struct {
	helperctr.Docker
	volumes  map[string]volume.Volume
	files    map[string]string
	info     system.Info
	onCopy   func()
	created  int
	copies   int
	listCall int
}

func (f *fakeSealedDocker) ImageInspect(_ context.Context, ref string, _ ...client.ImageInspectOption) (client.ImageInspectResult, error) {
	return client.ImageInspectResult{InspectResponse: image.InspectResponse{ID: ref}}, nil
}

func (f *fakeSealedDocker) ContainerCreate(context.Context, client.ContainerCreateOptions) (client.ContainerCreateResult, error) {
	f.created++
	return client.ContainerCreateResult{ID: "helper1"}, nil
}

func (f *fakeSealedDocker) ContainerRemove(context.Context, string, client.ContainerRemoveOptions) (client.ContainerRemoveResult, error) {
	return client.ContainerRemoveResult{}, nil
}

func (f *fakeSealedDocker) VolumeInspect(_ context.Context, name string, _ client.VolumeInspectOptions) (client.VolumeInspectResult, error) {
	v, ok := f.volumes[name]
	if !ok {
		return client.VolumeInspectResult{}, cerrdefs.ErrNotFound
	}
	return client.VolumeInspectResult{Volume: v}, nil
}

func (f *fakeSealedDocker) VolumeList(context.Context, client.VolumeListOptions) (client.VolumeListResult, error) {
	f.listCall++
	out := client.VolumeListResult{}
	for _, v := range f.volumes {
		out.Items = append(out.Items, v)
	}
	return out, nil
}

func (f *fakeSealedDocker) Info(context.Context, client.InfoOptions) (client.SystemInfoResult, error) {
	return client.SystemInfoResult{Info: f.info}, nil
}

// CopyFromContainer serves the mount root as a directory archive and any other path as one file,
// the shapes the daemon returns.
func (f *fakeSealedDocker) CopyFromContainer(_ context.Context, _ string, opts client.CopyFromContainerOptions) (client.CopyFromContainerResult, error) {
	f.copies++
	if f.onCopy != nil {
		f.onCopy()
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	src := strings.TrimSuffix(opts.SourcePath, "/")
	var stat container.PathStat
	if src == sealedViewMount {
		stat = container.PathStat{Name: path.Base(src), Mode: fs.ModeDir | 0o700}
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: path.Base(src) + "/", Mode: 0o700}); err != nil {
			return client.CopyFromContainerResult{}, err
		}
		for name, body := range f.files {
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: path.Base(src) + "/" + name, Mode: 0o400, Size: int64(len(body))}); err != nil {
				return client.CopyFromContainerResult{}, err
			}
			if _, err := tw.Write([]byte(body)); err != nil {
				return client.CopyFromContainerResult{}, err
			}
		}
	} else {
		rel := strings.TrimPrefix(src, sealedViewMount+"/")
		body, ok := f.files[rel]
		if !ok {
			return client.CopyFromContainerResult{}, cerrdefs.ErrNotFound
		}
		stat = container.PathStat{Name: path.Base(rel), Size: int64(len(body)), Mode: 0o400}
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: path.Base(rel), Mode: 0o400, Size: int64(len(body))}); err != nil {
			return client.CopyFromContainerResult{}, err
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			return client.CopyFromContainerResult{}, err
		}
	}
	if err := tw.Close(); err != nil {
		return client.CopyFromContainerResult{}, err
	}
	return client.CopyFromContainerResult{Content: io.NopCloser(&buf), Stat: stat}, nil
}

type sealedFix struct {
	db     *sql.DB
	h      *sealedHandler
	docker *fakeSealedDocker
	mux    *chi.Mux
}

const testOwner = "stack0001"

func newSealedFix(t *testing.T) *sealedFix {
	t.Helper()
	dir := t.TempDir()
	database, err := db.OpenSQLite(filepath.Join(dir, "sealed-h.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("INSERT INTO users (id, username, password_hash) VALUES ('u1', 'alice', 'x')"); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	name := docker.SecretVolumeName(testOwner)
	fd := &fakeSealedDocker{
		volumes: map[string]volume.Volume{name: {Name: name, Labels: map[string]string{
			docker.SecretVolumeLabel: "true", docker.SecretVolumeOwnerLabel: testOwner,
		}}},
		files: map[string]string{"DB_PASSWORD": "hunter2-secret-value"},
		info:  system.Info{OSType: "linux", OperatingSystem: "Debian GNU/Linux 12 (bookworm)"},
	}
	app := &router.AppDeps{DB: database, Encryption: enc, AuditLog: audit.NewLogger(database, "test-hmac")}
	h := newSealedHandler(app)
	h.docker = func(context.Context, string) (sealedDocker, error) { return fd, nil }
	h.allowed = func(*http.Request, string, rbac.Permission) (bool, error) { return true, nil }
	h.sudo = func(*http.Request) error { return nil }
	mux := chi.NewRouter()
	mux.Get("/sealed/{owner}/files", h.HandleSealedFiles)
	mux.Get("/sealed/{owner}/content", h.HandleSealedContent)
	mux.Get("/backup-key", h.HandleBackupKeyStatus)
	mux.Put("/backup-key", h.HandleSetBackupKey)
	mux.Get("/sealed-storage/{env}", h.HandleSealedStorage)
	mux.Put("/sealed-storage/{env}", h.HandleSetSealedStorage)
	mux.Post("/sealed-storage/{env}/setup", h.HandleSealedStorageSetup)
	mux.Post("/sealed-storage/{env}/verify", h.HandleSealedStorageVerify)
	return &sealedFix{db: database, h: h, docker: fd, mux: mux}
}

type sealedReply struct {
	Success bool            `json:"success"`
	Code    string          `json:"code"`
	Data    json.RawMessage `json:"data"`
}

func (f *sealedFix) do(t *testing.T, method, target, body string, apiKey bool) (*httptest.ResponseRecorder, sealedReply) {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, rd)
	ctx := context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "alice"})
	if apiKey {
		ctx = rbac.WithAPIKey(ctx, &rbac.APIKeyPrincipal{KeyID: "k1"})
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req.WithContext(ctx))
	var out sealedReply
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %s %s: %v (%s)", method, target, err, rec.Body)
	}
	return rec, out
}

func (f *sealedFix) auditCount(t *testing.T, action string) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = ?`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// seedViews writes n view rows for u1 inside the last hour, as n earlier views would have.
func (f *sealedFix) seedViews(t *testing.T, n int) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339)
	for i := 0; i < n; i++ {
		if _, err := f.db.Exec(`INSERT INTO audit_logs (id, user_id, username, action, entity_type, timestamp) VALUES (?, 'u1', 'alice', ?, 'secret_mount', ?)`,
			fmt.Sprintf("seed%04d", i), auditSealedView, now); err != nil {
			t.Fatal(err)
		}
	}
}

// auditDetails returns the details of the one row of action, failing when there is none.
func (f *sealedFix) auditDetails(t *testing.T, action string) string {
	t.Helper()
	var details string
	if err := f.db.QueryRow(`SELECT COALESCE(details, '') FROM audit_logs WHERE action = ?`, action).Scan(&details); err != nil {
		t.Fatalf("no %s row: %v", action, err)
	}
	return details
}

// failAuditInserts makes every audit insert of action fail, as a full disk or a locked database would.
func (f *sealedFix) failAuditInserts(t *testing.T, action string) {
	t.Helper()
	if _, err := f.db.Exec(`CREATE TRIGGER fail_sealed_audit BEFORE INSERT ON audit_logs
		WHEN NEW.action = '` + action + `' BEGIN SELECT RAISE(ABORT, 'audit write refused'); END`); err != nil {
		t.Fatal(err)
	}
}
