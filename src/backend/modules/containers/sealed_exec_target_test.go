// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// execTargetID is what the daemon's inspect of "vault" answers with.
const execTargetID = "0a11ce0000000000000000000000000000000000000000000000000000000001"

// execTargetDaemon answers inspect of the sealed container "vault" with execTargetID and records the
// container each exec is created on; every later step fails, which the callers tolerate.
type execTargetDaemon struct {
	mu      sync.Mutex
	targets []string
}

func (d *execTargetDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	p := r.URL.Path
	switch {
	case strings.HasSuffix(p, "/containers/vault/json"):
		writeExecTarget(w, `{"Id":"`+execTargetID+`","Name":"/vault","State":{"Running":true},"Config":{"Image":"app","Labels":{}},"HostConfig":{},`+
			`"Mounts":[{"Type":"volume","Name":"mcharbor-secrets-c1","Destination":"/run/secrets"}]}`)
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/exec") && strings.Contains(p, "/containers/"):
		d.mu.Lock()
		d.targets = append(d.targets, strings.TrimSuffix(p[strings.LastIndex(p, "/containers/")+len("/containers/"):], "/exec"))
		d.mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		writeExecTarget(w, `{"Id":"e1"}`)
	default:
		w.WriteHeader(http.StatusNotFound)
		writeExecTarget(w, `{"message":"not found"}`)
	}
}

func writeExecTarget(w io.Writer, s string) {
	if _, err := io.WriteString(w, s); err != nil {
		slog.Debug("exec target daemon: write failed", "error", err)
	}
}

// TestExecsTargetTheInspectedID is final-review finding 2: every exec that chose its user from an
// inspect is created on the id that inspect returned, never on the caller's name, so a container
// swapped in between the two cannot receive an exec whose user was chosen for another one.
func TestExecsTargetTheInspectedID(t *testing.T) {
	d := &execTargetDaemon{}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "exec.db")+"?_pragma=foreign_keys(0)")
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
	pool := docker.NewClientPool(database, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pool.SetClient("envA", cli)
	s := NewService(pool, nil, t.TempDir(), nil)
	ctx := context.Background()

	calls := map[string]func(){
		"RunExec": func() {
			if _, err := s.RunExec(ctx, "envA", "vault", "ops", "u1", ExecRequest{Command: []string{"id"}}); err == nil {
				t.Error("RunExec against a daemon that refuses the attach succeeded")
			}
		},
		"DetectShells": func() {
			if _, err := s.DetectShells(ctx, "envA", "vault"); err != nil {
				t.Errorf("DetectShells: %v", err)
			}
		},
		"ListFiles": func() {
			if _, err := s.ListFiles(ctx, "envA", "vault", "/"); err == nil {
				t.Error("ListFiles against a daemon that refuses every listing succeeded")
			}
		},
		"execCommand": func() {
			if _, err := s.execCommand(ctx, "envA", "vault", []string{"id"}); err == nil {
				t.Error("execCommand against a daemon that refuses the attach succeeded")
			}
		},
		"DetectServices": func() {
			if _, err := s.DetectServices(ctx, "envA", "vault"); err == nil {
				t.Error("DetectServices against a daemon that refuses the attach succeeded")
			}
		},
	}
	for name, call := range calls {
		d.mu.Lock()
		d.targets = nil
		d.mu.Unlock()
		call()
		d.mu.Lock()
		got := append([]string(nil), d.targets...)
		d.mu.Unlock()
		if len(got) == 0 {
			t.Errorf("%s created no exec", name)
		}
		for _, target := range got {
			if target != execTargetID {
				t.Errorf("%s created an exec on %q, want the inspected id", name, target)
			}
		}
	}
}
