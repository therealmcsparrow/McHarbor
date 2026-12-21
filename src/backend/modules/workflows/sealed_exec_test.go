// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	dockerclient "github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// execUserDaemon serves inspect for a sealed "vault" and a plain "web", records each exec create's
// user, and answers the attached start with an empty raw stream.
type execUserDaemon struct {
	mu      sync.Mutex
	users   []string
	targets []string
}

func (d *execUserDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case strings.HasSuffix(p, "/containers/vault/json"):
		w.Header().Set("Content-Type", "application/json")
		wsgWrite(w, `{"Id":"`+vaultInspectedID+`","Name":"/vault","State":{"Running":true},"Config":{"Image":"app","Labels":{}},"HostConfig":{},`+
			`"Mounts":[{"Type":"volume","Name":"mcharbor-secrets-c1","Destination":"/run/secrets"}]}`)
	case strings.HasSuffix(p, "/containers/web/json"):
		w.Header().Set("Content-Type", "application/json")
		wsgWrite(w, `{"Id":"`+webInspectedID+`","Name":"/web","State":{"Running":true},"Config":{"Image":"nginx","Labels":{}},"HostConfig":{},"Mounts":[]}`)
	case strings.HasSuffix(p, "/exec") && r.Method == http.MethodPost:
		var body struct{ User string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		d.mu.Lock()
		d.users = append(d.users, body.User)
		d.targets = append(d.targets, strings.TrimSuffix(p[strings.LastIndex(p, "/containers/")+len("/containers/"):], "/exec"))
		d.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		wsgWrite(w, `{"Id":"e1"}`)
	case strings.HasSuffix(p, "/exec/e1/start"):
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
		wsgWrite(buf, "HTTP/1.1 101 UPGRADED\r\nContent-Type: application/vnd.docker.raw-stream\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\n")
		if err := buf.Flush(); err != nil {
			return
		}
		if err := conn.Close(); err != nil {
			return
		}
	case strings.HasSuffix(p, "/exec/e1/json"):
		w.Header().Set("Content-Type", "application/json")
		wsgWrite(w, `{"Running":false,"ExitCode":0}`)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		wsgWrite(w, `{"message":"not found"}`)
	}
}

// TestWorkflowExecNodeOnSealedRunsAsNobody: the container-exec node runs as 65534:65534 on a
// container that mounts a sealed volume, with no override, and as the image's user elsewhere.
func TestWorkflowExecNodeOnSealedRunsAsNobody(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "wf-exec.db")+"?_pragma=foreign_keys(0)")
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
	d := &execUserDaemon{}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := dockerclient.New(dockerclient.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), dockerclient.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	pool := docker.NewClientPool(database, nil, logger)
	pool.SetClient("envA", cli)
	s := &Service{pool: pool, logger: logger}
	ctx := withSelfHostAuthorized(context.Background(), true)

	for _, target := range []string{"vault", "web"} {
		node := &CanvasNode{ID: "n1", Config: map[string]interface{}{"container": target, "command": "cat /run/secrets/db"}}
		port, _, err := s.executeContainerExec(ctx, node, Msg{}, "envA")
		if err != nil || port != "output" {
			t.Fatalf("%s exec node: port %q err %v", target, port, err)
		}
	}
	if len(d.users) != 2 || d.users[0] != docker.UnprivilegedExecUser || d.users[1] != "" {
		t.Fatalf("exec users = %q, want [%s \"\"]", d.users, docker.UnprivilegedExecUser)
	}
}

// The ids the daemon's inspect answers with: an exec created by name rather than by these could
// land on a container swapped in after the sealed check (final-review finding 2).
const (
	vaultInspectedID = "0a11ce0000000000000000000000000000000000000000000000000000000001"
	webInspectedID   = "0b0b000000000000000000000000000000000000000000000000000000000002"
)

// TestWorkflowExecTargetsTheInspectedID: the exec node creates its exec on the id the sealed check
// inspected, never on the name the node was configured with.
func TestWorkflowExecTargetsTheInspectedID(t *testing.T) {
	d := &execUserDaemon{}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := dockerclient.New(dockerclient.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), dockerclient.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	pool := docker.NewClientPool(nil, nil, logger)
	pool.SetClient("envA", cli)
	s := &Service{pool: pool, logger: logger}
	ctx := withSelfHostAuthorized(context.Background(), true)
	for _, target := range []string{"vault", "web"} {
		node := &CanvasNode{ID: "n1", Config: map[string]interface{}{"container": target, "command": "id"}}
		if port, _, err := s.executeContainerExec(ctx, node, Msg{}, "envA"); err != nil || port != "output" {
			t.Fatalf("%s exec node: port %q err %v", target, port, err)
		}
	}
	if len(d.targets) != 2 || d.targets[0] != vaultInspectedID || d.targets[1] != webInspectedID {
		t.Fatalf("exec created on %q, want the inspected ids", d.targets)
	}
}
