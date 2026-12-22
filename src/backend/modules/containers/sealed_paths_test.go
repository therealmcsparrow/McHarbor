// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
)

const vaultContainerID = "eeeeeeeeeeee0000000000000000000000000000000000000000000000000005"

// vaultInspect is a container that mounts a sealed volume at /run/secrets and a second one at /etc/creds.
const vaultInspect = `{"Id":"` + vaultContainerID + `","Name":"/vault","State":{"Status":"running","Running":true},` +
	`"Config":{"Image":"app:1","Env":[],"Labels":{}},` +
	`"Mounts":[{"Type":"volume","Name":"mcharbor-secrets-c1","Source":"/var/lib/docker/volumes/mcharbor-secrets-c1/_data","Destination":"/run/secrets","RW":false},` +
	`{"Type":"volume","Name":"mcharbor-secrets-c2","Source":"/var/lib/docker/volumes/mcharbor-secrets-c2/_data","Destination":"/etc/creds","RW":false},` +
	`{"Type":"volume","Name":"appdata","Source":"/var/lib/docker/volumes/appdata/_data","Destination":"/data","RW":true}],` +
	`"HostConfig":{},"NetworkSettings":{"Networks":{}}}`

// authPort is the sealed port with AuthorizeView answering err.
type authPort struct {
	fakePort
	mu    sync.Mutex
	err   error
	calls int
}

func (p *authPort) AuthorizeView(*http.Request, string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	return p.err
}

func withPort(t *testing.T, p sealedsecrets.Port) {
	t.Helper()
	setSealedSecrets(p)
	t.Cleanup(func() { setSealedSecrets(nil) })
}

// newSealedPathFixture is the protected fixture with a "vault" container whose sealed mounts sit at
// /run/secrets and /etc/creds, and a "revealer" holding secrets.reveal and containers.view on envA.
func newSealedPathFixture(t *testing.T) *revealFixture {
	t.Helper()
	fakeInspect["vault"] = vaultInspect
	t.Cleanup(func() { delete(fakeInspect, "vault") })
	f := newProtectedFixture(t)
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('revealer', 'revealer', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-rev', 'r-rev', '["containers.view","secrets.reveal"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('ur4', 'revealer', 'r-rev', 'envA')`,
	} {
		if _, err := f.db.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	return f
}

// TestFileCopyFromSealedDestinationGated: on a container that mounts a sealed volume, every sealed
// destination is a protected root that needs secrets.mount.view and a step-up window through the
// sealed port; secrets.reveal alone (or system.manage) no longer opens it, and a missing port refuses.
func TestFileCopyFromSealedDestinationGated(t *testing.T) {
	f := newSealedPathFixture(t)
	f.daemon.links = map[string]string{"/tmp/creds-link": "/etc/creds"}
	reads := []string{
		"/containers/vault/files/content?env=envA&path=/run/secrets/db_password",
		"/containers/vault/files/content?env=envA&path=/run/secrets/db_password&download=true",
		"/containers/vault/files/content?env=envA&path=/etc/creds/token",
		"/containers/vault/files/content?env=envA&path=/tmp/creds-link/token",
		"/containers/vault/files?env=envA&path=/run/secrets",
		"/containers/vault/files?env=envA&path=/etc/creds",
	}

	setSealedSecrets(nil)
	for _, user := range []string{"revealer", "admin", "viewer"} {
		for _, target := range reads {
			if rec := f.get(t, user, target); rec.Code != http.StatusForbidden {
				t.Errorf("no sealed port, %s %s: HTTP %d, want 403", user, target, rec.Code)
			}
		}
	}

	port := &authPort{err: sealedsecrets.ErrSudoRequired}
	withPort(t, port)
	for _, target := range reads {
		rec := f.get(t, "revealer", target)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "err.auth.sudo_required") {
			t.Errorf("secrets.reveal without sudo, %s: HTTP %d %s, want 403 sudo_required", target, rec.Code, rec.Body.String())
		}
	}
	port.err = sealedsecrets.ErrForbidden
	if rec := f.get(t, "admin", reads[0]); rec.Code != http.StatusForbidden {
		t.Errorf("system.manage without mount.view: HTTP %d, want 403", rec.Code)
	}
	if n := f.auditCount(t, "secret_file_read_denied"); n == 0 {
		t.Error("refused sealed reads left no secret_file_read_denied audit rows")
	}

	port.err = nil
	for _, target := range reads {
		if rec := f.get(t, "viewer", target); rec.Code != http.StatusOK {
			t.Errorf("mount.view + sudo, %s: HTTP %d %s, want 200", target, rec.Code, rec.Body.String())
		}
	}
	if n := f.auditCount(t, "secret_file_read"); n == 0 {
		t.Error("a permitted sealed read left no secret_file_read audit row")
	}

	port.err = sealedsecrets.ErrForbidden
	for _, p := range []string{"/data/app.db", "/etc/hostname", "/etc/credsfile"} {
		if rec := f.get(t, "viewer", "/containers/vault/files/content?env=envA&path="+p); rec.Code != http.StatusOK {
			t.Errorf("viewer read of unsealed %s on the sealed container: HTTP %d, want 200", p, rec.Code)
		}
	}
}

// TestPlainContainerRunSecretsKeepsRevealRule: without a sealed mount, /run/secrets (Docker or Swarm
// secrets) keeps the secrets.reveal rule and never asks the sealed port.
func TestPlainContainerRunSecretsKeepsRevealRule(t *testing.T) {
	f := newSealedPathFixture(t)
	port := &authPort{err: sealedsecrets.ErrForbidden}
	withPort(t, port)
	if rec := f.get(t, "revealer", "/containers/web/files/content?env=envA&path=/run/secrets/db_password"); rec.Code != http.StatusOK {
		t.Errorf("secrets.reveal read of a plain container's /run/secrets: HTTP %d, want 200", rec.Code)
	}
	if rec := f.get(t, "viewer", "/containers/web/files/content?env=envA&path=/run/secrets/db_password"); rec.Code != http.StatusForbidden {
		t.Errorf("viewer read of a plain container's /run/secrets: HTTP %d, want 403", rec.Code)
	}
	if port.calls != 0 {
		t.Errorf("the sealed port was asked %d times about a plain container", port.calls)
	}
}

// execDaemon fakes the exec surface: inspect of vault and web, exec create (recorded), attached and
// detached start, exec inspect with a per-command exit code, and the archive copy fallback.
type execDaemon struct {
	mu      sync.Mutex
	execs   []map[string]any
	cmds    map[string][]string
	exits   map[string]int
	copies  []string
	serial  int
	failCmd string
}

func newExecDaemon() *execDaemon {
	return &execDaemon{cmds: map[string][]string{}, exits: map[string]int{}}
}

func (d *execDaemon) users() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []string
	for _, e := range d.execs {
		u, _ := e["User"].(string)
		out = append(out, u)
	}
	return out
}

func (d *execDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case strings.HasSuffix(p, "/containers/vault/json") || strings.HasSuffix(p, "/containers/"+vaultContainerID+"/json"):
		w.Header().Set("Content-Type", "application/json")
		mustWrite(w, vaultInspect)
	case strings.HasSuffix(p, "/containers/web/json") || strings.HasSuffix(p, "/containers/"+appContainerID+"/json"):
		w.Header().Set("Content-Type", "application/json")
		mustWrite(w, fakeInspect["web"])
	case strings.HasSuffix(p, "/exec") && r.Method == http.MethodPost:
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		d.mu.Lock()
		d.execs = append(d.execs, body)
		d.serial++
		id := "exec" + strconv.Itoa(d.serial)
		var cmd []string
		if raw, ok := body["Cmd"].([]any); ok {
			for _, c := range raw {
				s, _ := c.(string)
				cmd = append(cmd, s)
			}
		}
		d.cmds[id] = cmd
		d.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		mustWrite(w, `{"Id":"`+id+`"}`)
	case strings.Contains(p, "/exec/") && strings.HasSuffix(p, "/start"):
		if r.Header.Get("Upgrade") == "" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			return
		}
		hj, ok := w.(http.Hijacker)
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		conn, buf, err := hj.Hijack()
		if err != nil {
			return
		}
		mustWrite(buf, "HTTP/1.1 101 UPGRADED\r\nContent-Type: application/vnd.docker.raw-stream\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
		if err := buf.Flush(); err != nil {
			return
		}
		if err := conn.Close(); err != nil {
			return
		}
	case strings.Contains(p, "/exec/") && strings.HasSuffix(p, "/json"):
		id := strings.TrimSuffix(p[strings.Index(p, "/exec/")+len("/exec/"):], "/json")
		d.mu.Lock()
		cmd := strings.Join(d.cmds[id], " ")
		exit := 0
		if d.failCmd != "" && strings.Contains(cmd, d.failCmd) {
			exit = 2
		}
		d.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		mustWrite(w, `{"Running":false,"ExitCode":`+strconv.Itoa(exit)+`}`)
	case strings.HasSuffix(p, "/archive") && r.Method == http.MethodGet:
		d.mu.Lock()
		d.copies = append(d.copies, r.URL.Query().Get("path"))
		d.mu.Unlock()
		stat, err := json.Marshal(map[string]any{"name": "secrets", "size": 0, "mode": uint32(os.ModeDir | 0o700), "mtime": "2026-12-21T00:00:00Z"})
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString(stat))
		w.Header().Set("Content-Type", "application/x-tar")
		var b bytes.Buffer
		tw := tar.NewWriter(&b)
		if err := tw.WriteHeader(&tar.Header{Name: "secrets/", Typeflag: tar.TypeDir, Mode: 0o700}); err != nil {
			return
		}
		if err := tw.WriteHeader(&tar.Header{Name: "secrets/db_password", Mode: 0o400, Size: 0}); err != nil {
			return
		}
		if err := tw.Close(); err != nil {
			return
		}
		if _, err := w.Write(b.Bytes()); err != nil {
			return
		}
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		mustWrite(w, `{"message":"not found"}`)
	}
}

func newExecService(t *testing.T, d *execDaemon) *Service {
	t.Helper()
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	f := newRevealFixture(t)
	pool := coredocker.NewClientPool(f.db, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pool.SetClient("envA", cli)
	return NewService(pool, f.db, t.TempDir(), nil)
}

// TestBackgroundExecsOnSealedRunAsNobody: the one-shot exec, shell detection, service detection and
// the file listing run as 65534:65534 on a sealed container, and keep the image's user on a plain one.
func TestBackgroundExecsOnSealedRunAsNobody(t *testing.T) {
	d := newExecDaemon()
	svc := newExecService(t, d)
	ctx := context.Background()
	for _, target := range []string{"vault", "web"} {
		d.mu.Lock()
		d.execs = nil
		d.mu.Unlock()
		if _, err := svc.RunExec(ctx, "envA", target, "ops", "ops", ExecRequest{Command: []string{"id"}}); err != nil {
			t.Fatalf("%s exec: %v", target, err)
		}
		if _, err := svc.RunExec(ctx, "envA", target, "ops", "ops", ExecRequest{Command: []string{"id"}, User: "root"}); err != nil {
			t.Fatalf("%s exec as root: %v", target, err)
		}
		if _, err := svc.DetectShells(ctx, "envA", target); err != nil {
			t.Fatalf("%s shells: %v", target, err)
		}
		if _, err := svc.DetectServices(ctx, "envA", target); err != nil {
			t.Fatalf("%s services: %v", target, err)
		}
		if _, err := svc.ListFiles(ctx, "envA", target, "/data"); err != nil {
			t.Fatalf("%s list: %v", target, err)
		}
		users := d.users()
		if len(users) < 6 {
			t.Fatalf("%s: only %d execs recorded", target, len(users))
		}
		for i, u := range users {
			switch {
			case target == "vault" && u != coredocker.UnprivilegedExecUser:
				t.Errorf("vault exec %d ran as %q, want %q (an ungranted root request is downgraded)", i, u, coredocker.UnprivilegedExecUser)
			case target == "web" && i == 1 && u != "root":
				t.Errorf("plain exec with user root ran as %q", u)
			case target == "web" && i != 1 && u != "":
				t.Errorf("plain exec %d ran as %q, want the image's user", i, u)
			}
		}
	}
}

// TestGrantedRootExecOnSealed: only a request the handler has authorised runs as the asked user, or
// 0:0 when none was asked.
func TestGrantedRootExecOnSealed(t *testing.T) {
	d := newExecDaemon()
	svc := newExecService(t, d)
	req := ExecRequest{Command: []string{"id"}}
	req.rootGranted = true
	if _, err := svc.RunExec(context.Background(), "envA", "vault", "ops", "ops", req); err != nil {
		t.Fatal(err)
	}
	req.User = "app"
	if _, err := svc.RunExec(context.Background(), "envA", "vault", "ops", "ops", req); err != nil {
		t.Fatal(err)
	}
	if got := d.users(); len(got) != 2 || got[0] != "0:0" || got[1] != "app" {
		t.Fatalf("granted exec users = %q, want [0:0 app]", got)
	}
}

// TestSealedListingFallsBackToCopyNeverRoot: when ls as nobody fails on a sealed container the listing
// comes from the archive copy (gated by the handler), never from a root exec.
func TestSealedListingFallsBackToCopyNeverRoot(t *testing.T) {
	d := newExecDaemon()
	d.failCmd = "ls -la"
	svc := newExecService(t, d)
	entries, err := svc.ListFiles(context.Background(), "envA", "vault", "/run")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 || len(d.copies) == 0 {
		t.Fatalf("no copy fallback: entries %v copies %v", entries, d.copies)
	}
	for _, u := range d.users() {
		if u != coredocker.UnprivilegedExecUser {
			t.Fatalf("listing exec ran as %q", u)
		}
	}
}

// TestHandleExecRootNeedsViewAndSudo: the one-shot exec route asking for another user on a sealed
// container needs mount.view + sudo, is audited secret_mount_root_shell before the exec, and fails closed.
func TestHandleExecRootNeedsViewAndSudo(t *testing.T) {
	d := newExecDaemon()
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	f := newRevealFixture(t)
	f.h.app.DockerPool.SetClient("envA", cli)
	r := chi.NewRouter()
	r.Post("/containers/{id}/exec", f.h.HandleExec)
	post := func(target, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "ops", Username: "ops"}))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	setSealedSecrets(nil)
	if rec := post("/containers/vault/exec?env=envA", `{"command":["cat","/run/secrets/x"],"user":"root"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("root exec with no sealed port: HTTP %d %s, want 403", rec.Code, rec.Body.String())
	}
	port := &authPort{err: sealedsecrets.ErrSudoRequired}
	withPort(t, port)
	if rec := post("/containers/vault/exec?env=envA", `{"command":["id"],"user":"0"}`); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "err.auth.sudo_required") {
		t.Fatalf("root exec without sudo: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if len(d.users()) != 0 {
		t.Fatalf("a refused root exec still created %d execs", len(d.users()))
	}
	if rec := post("/containers/vault/exec?env=envA", `{"command":["id"]}`); rec.Code != http.StatusOK {
		t.Fatalf("unprivileged exec on a sealed container: HTTP %d %s", rec.Code, rec.Body.String())
	}
	port.err = nil
	if rec := post("/containers/vault/exec?env=envA", `{"command":["id"],"user":"root"}`); rec.Code != http.StatusOK {
		t.Fatalf("authorised root exec: HTTP %d %s", rec.Code, rec.Body.String())
	}
	if got := d.users(); len(got) != 2 || got[0] != coredocker.UnprivilegedExecUser || got[1] != "root" {
		t.Fatalf("exec users = %q, want [%s root]", got, coredocker.UnprivilegedExecUser)
	}
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = 'secret_mount_root_shell'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("secret_mount_root_shell rows = %d, want 1", n)
	}
	if _, err := f.db.Exec(`DROP TABLE audit_logs`); err != nil {
		t.Fatal(err)
	}
	if rec := post("/containers/vault/exec?env=envA", `{"command":["id"],"user":"root"}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("root exec whose audit row failed: HTTP %d %s, want 500", rec.Code, rec.Body.String())
	}
	if len(d.users()) != 2 {
		t.Fatal("a root exec whose audit row failed still ran")
	}
}
