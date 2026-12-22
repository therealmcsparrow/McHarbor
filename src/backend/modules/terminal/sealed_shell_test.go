// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package terminal

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	dockerclient "github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/db"
	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

const (
	sealedTermID = "5e5e5e5e5e5e0000000000000000000000000000000000000000000000000005"
	plainTermID  = "7a7a7a7a7a7a0000000000000000000000000000000000000000000000000007"
)

// shellDaemon answers the inspect, exec create, start and inspect calls a terminal session makes, and
// records the body of every exec create so a test can read the user it would run as.
type shellDaemon struct {
	mu      sync.Mutex
	execs   []map[string]any
	targets []string
}

func (d *shellDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	p := r.URL.Path
	switch {
	case strings.HasSuffix(p, "/containers/vault/json"):
		mustWriteTerm(w, `{"Id":"`+sealedTermID+`","Name":"/vault","State":{"Running":true},"Config":{"Image":"app:1","Labels":{}},"HostConfig":{},`+
			`"Mounts":[{"Type":"volume","Name":"mcharbor-secrets-c1","Source":"/var/lib/docker/volumes/mcharbor-secrets-c1/_data","Destination":"/run/secrets","RW":false}]}`)
	case strings.HasSuffix(p, "/containers/web/json"):
		mustWriteTerm(w, `{"Id":"`+plainTermID+`","Name":"/web","State":{"Running":true},"Config":{"Image":"nginx","Labels":{}},"HostConfig":{},`+
			`"Mounts":[{"Type":"volume","Name":"webdata","Destination":"/data","RW":true}]}`)
	case strings.HasSuffix(p, "/exec") && r.Method == http.MethodPost:
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		d.mu.Lock()
		d.execs = append(d.execs, body)
		d.targets = append(d.targets, strings.TrimSuffix(p[strings.Index(p, "/containers/")+len("/containers/"):], "/exec"))
		n := len(d.execs)
		d.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		mustWriteTerm(w, `{"Id":"exec`+strconv.Itoa(n)+`"}`)
	case strings.Contains(p, "/exec/") && strings.HasSuffix(p, "/start"):
		w.WriteHeader(http.StatusOK)
	case strings.Contains(p, "/exec/") && strings.HasSuffix(p, "/json"):
		mustWriteTerm(w, `{"Running":false,"ExitCode":0}`)
	default:
		w.WriteHeader(http.StatusNotFound)
		mustWriteTerm(w, `{"message":"not found"}`)
	}
}

// shellExecs returns the user of every exec create seen so far, and of the interactive one (TTY) last.
func (d *shellDaemon) shellExecs() (all []string, tty []string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, e := range d.execs {
		u, _ := e["User"].(string)
		all = append(all, u)
		if t, _ := e["Tty"].(bool); t {
			tty = append(tty, u)
		}
	}
	return all, tty
}

func mustWriteTerm(w io.Writer, s string) {
	if _, err := io.WriteString(w, s); err != nil {
		panic(err) // panic-ok: test fixture; a failed write to the fake daemon's response is a broken test
	}
}

// viewPort is a sealed-secrets port whose AuthorizeView answers err and counts its calls.
type viewPort struct {
	mu    sync.Mutex
	err   error
	calls int
}

func (*viewPort) AtRest(context.Context, string) (sealedsecrets.AtRest, error) {
	return sealedsecrets.AtRest{Mode: coredocker.AtRestPlain}, nil
}
func (*viewPort) ActiveBackupKey(context.Context) (string, []byte, error) {
	return "", nil, sealedsecrets.ErrNoBackupKey
}
func (*viewPort) PassphraseFor(context.Context, string) ([]byte, error) {
	return nil, sealedsecrets.ErrNoBackupKey
}
func (p *viewPort) AuthorizeView(*http.Request, string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	return p.err
}

type shellFixture struct {
	h      *Handler
	db     *sql.DB
	daemon *shellDaemon
	srv    *httptest.Server
}

func newShellFixture(t *testing.T) *shellFixture {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "term-sealed.db")+"?_pragma=foreign_keys(0)")
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if err := rbac.UpsertCatalog(database); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO users (id, username, password_hash) VALUES ('ops', 'ops', 'x')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-ops', 'r-ops', '["terminal.access"]')`,
		`INSERT INTO user_roles (id, user_id, role_id, environment_id) VALUES ('u1', 'ops', 'r-ops', NULL)`,
	} {
		if _, err := database.Exec(q); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	daemon := &shellDaemon{}
	dsrv := httptest.NewServer(daemon)
	t.Cleanup(dsrv.Close)
	cli, err := dockerclient.New(dockerclient.WithHost("tcp://"+strings.TrimPrefix(dsrv.URL, "http://")), dockerclient.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	pool := coredocker.NewClientPool(database, nil, logger)
	pool.SetClient("envA", cli)
	h := NewHandler(&router.AppDeps{DB: database, DockerPool: pool, Config: &config.Config{}, RBACService: rbac.NewService(database), AuditLog: audit.NewLogger(database, ""), Logger: logger})
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "ops", Username: "ops"})))
		})
	})
	r.Get("/terminal/ws", h.HandleWS)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return &shellFixture{h: h, db: database, daemon: daemon, srv: srv}
}

// plain sends the request without upgrading, for the refusals answered before the socket opens.
func (f *shellFixture) plain(t *testing.T, query string) (int, string) {
	t.Helper()
	resp, err := http.Get(f.srv.URL + "/terminal/ws?env=envA&" + query)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { closeutil.Report(resp.Body.Close(), "resp.Body") }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

// open dials the socket and waits for the interactive exec to be created, returning its user.
func (f *shellFixture) open(t *testing.T, query string) string {
	t.Helper()
	before := 0
	if _, tty := f.daemon.shellExecs(); tty != nil {
		before = len(tty)
	}
	hdr := http.Header{"Origin": []string{f.srv.URL}}
	conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(f.srv.URL, "http")+"/terminal/ws?env=envA&"+query, hdr)
	if err != nil {
		code := 0
		if resp != nil {
			code = resp.StatusCode
		}
		t.Fatalf("dial %s: %v (HTTP %d)", query, err, code)
	}
	if resp != nil && resp.Body != nil {
		closeutil.Report(resp.Body.Close(), "resp.Body")
	}
	defer func() { closeutil.Report(conn.Close(), "conn") }()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, tty := f.daemon.shellExecs(); len(tty) > before {
			return tty[len(tty)-1]
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no interactive exec was created for %s", query)
	return ""
}

func (f *shellFixture) audits(t *testing.T, action string) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = ?`, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestShellOnSealedContainerRunsAsNobody: a container mounting a sealed volume gets its shell, and
// the shell detection before it, as 65534:65534, so the 0400 secret files are unreadable.
func TestShellOnSealedContainerRunsAsNobody(t *testing.T) {
	f := newShellFixture(t)
	if got := f.open(t, "container=vault"); got != coredocker.UnprivilegedExecUser {
		t.Fatalf("shell on a sealed container runs as %q, want %q", got, coredocker.UnprivilegedExecUser)
	}
	all, _ := f.daemon.shellExecs()
	for i, u := range all {
		if u != coredocker.UnprivilegedExecUser {
			t.Errorf("exec %d on the sealed container ran as %q; shell detection must be unprivileged too", i, u)
		}
	}
	if got := f.open(t, "container=vault&user="+coredocker.UnprivilegedExecUser); got != coredocker.UnprivilegedExecUser {
		t.Fatalf("asking for the unprivileged user by name: %q", got)
	}
}

// TestRootShellNeedsViewAndSudo: a root shell, or any other user, on a sealed container needs
// secrets.mount.view plus a step-up window through the sealed port; without the port it is refused.
func TestRootShellNeedsViewAndSudo(t *testing.T) {
	f := newShellFixture(t)
	cases := []struct {
		name  string
		port  sealedsecrets.Port
		query string
		want  string
	}{
		{"no secrets module", nil, "container=vault&root=true", "err.rbac.permission_denied"},
		{"no mount.view", &viewPort{err: sealedsecrets.ErrForbidden}, "container=vault&root=true", "err.rbac.permission_denied"},
		{"no sudo window", &viewPort{err: sealedsecrets.ErrSudoRequired}, "container=vault&root=true", "err.auth.sudo_required"},
		{"another user by name", &viewPort{err: sealedsecrets.ErrSudoRequired}, "container=vault&user=root", "err.auth.sudo_required"},
	}
	for _, tc := range cases {
		f.h.sealed = tc.port
		code, body := f.plain(t, tc.query)
		if code != http.StatusForbidden || !strings.Contains(body, tc.want) {
			t.Errorf("%s: HTTP %d %s, want 403 %s", tc.name, code, body, tc.want)
		}
	}
	if all, _ := f.daemon.shellExecs(); len(all) != 0 {
		t.Fatalf("a refused root shell still created %d execs", len(all))
	}
	if n := f.audits(t, "shell.session.denied"); n != len(cases) {
		t.Errorf("refusals audited %d times, want %d", n, len(cases))
	}
	if n := f.audits(t, "secret_mount_root_shell"); n != 0 {
		t.Errorf("a refused root shell wrote %d secret_mount_root_shell rows", n)
	}
}

// TestRootShellAudited: with view and sudo the root shell opens as 0:0, after its
// secret_mount_root_shell row is written; a failed audit write refuses it before any exec.
func TestRootShellAudited(t *testing.T) {
	f := newShellFixture(t)
	port := &viewPort{}
	f.h.sealed = port
	if got := f.open(t, "container=vault&root=true"); got != "0:0" {
		t.Fatalf("authorised root shell runs as %q, want 0:0", got)
	}
	if n := f.audits(t, "secret_mount_root_shell"); n != 1 {
		t.Fatalf("secret_mount_root_shell rows = %d, want 1", n)
	}
	if got := f.open(t, "container=vault&user=app"); got != "app" {
		t.Fatalf("authorised named user runs as %q, want app", got)
	}
	if n := f.audits(t, "secret_mount_root_shell"); n != 2 {
		t.Fatalf("secret_mount_root_shell rows = %d, want 2", n)
	}

	execsBefore, _ := f.daemon.shellExecs()
	if _, err := f.db.Exec(`DROP TABLE audit_logs`); err != nil {
		t.Fatal(err)
	}
	code, body := f.plain(t, "container=vault&root=true")
	if code != http.StatusInternalServerError || !strings.Contains(body, "err.terminal.failed") {
		t.Fatalf("root shell whose audit row failed: HTTP %d %s, want 500", code, body)
	}
	if after, _ := f.daemon.shellExecs(); len(after) != len(execsBefore) {
		t.Fatal("a root shell whose audit row failed still created an exec")
	}
}

// TestPlainContainerShellUnchanged: without a sealed mount the exec user is exactly what was asked,
// root=true is ignored and the sealed port is never consulted.
func TestPlainContainerShellUnchanged(t *testing.T) {
	f := newShellFixture(t)
	port := &viewPort{err: sealedsecrets.ErrForbidden}
	f.h.sealed = port
	for query, want := range map[string]string{
		"container=web":           "",
		"container=web&user=www":  "www",
		"container=web&root=true": "",
		"container=web&user=0:0":  "0:0",
	} {
		if got := f.open(t, query); got != want {
			t.Errorf("%s: shell runs as %q, want %q", query, got, want)
		}
	}
	if port.calls != 0 {
		t.Errorf("the sealed port was asked %d times about a plain container", port.calls)
	}
	if n := f.audits(t, "secret_mount_root_shell"); n != 0 {
		t.Errorf("a plain shell wrote %d secret_mount_root_shell rows", n)
	}
}

// TestShellExecsTargetTheInspectedID: the user is decided from the inspect of name x, so every exec
// (shell detection and the shell) must target the id that inspect returned, never the name; a
// container swapped in under x afterwards then fails the exec instead of running unjudged.
func TestShellExecsTargetTheInspectedID(t *testing.T) {
	f := newShellFixture(t)
	f.h.sealed = &viewPort{}
	for _, tc := range []struct{ query, id string }{
		{"container=web&user=0:0", plainTermID},
		{"container=vault", sealedTermID},
		{"container=vault&root=true", sealedTermID},
	} {
		f.daemon.mu.Lock()
		f.daemon.targets = nil
		f.daemon.mu.Unlock()
		f.open(t, tc.query)
		f.daemon.mu.Lock()
		targets := append([]string(nil), f.daemon.targets...)
		f.daemon.mu.Unlock()
		if len(targets) == 0 {
			t.Fatalf("%s: no exec recorded", tc.query)
		}
		for i, got := range targets {
			if got != tc.id {
				t.Errorf("%s: exec %d targeted %q, want the inspected id %s", tc.query, i, got, tc.id)
			}
		}
	}
}

func (*viewPort) PendingRematerialise(context.Context, string, string) (bool, error) {
	return false, nil
}

func (*viewPort) ClearRematerialise(context.Context, string, string) error { return nil }
