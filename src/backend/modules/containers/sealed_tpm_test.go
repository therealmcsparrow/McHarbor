// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// tpmDaemon answers the calls a sealed materialise makes; markerPresent says whether the sealed
// root's marker file is visible through a helper.
type tpmDaemon struct {
	mu            sync.Mutex
	markerPresent bool
	paths         []string
}

func (d *tpmDaemon) count(method, suffix string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for _, p := range d.paths {
		if strings.HasPrefix(p, method+" ") && strings.HasSuffix(p, suffix) {
			n++
		}
	}
	return n
}

func (d *tpmDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	d.paths = append(d.paths, r.Method+" "+r.URL.Path)
	d.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	p := r.URL.Path
	switch {
	case strings.HasSuffix(p, "/_ping"):
		w.Header().Set("API-Version", "1.47")
		if _, err := w.Write([]byte("OK")); err != nil {
			return
		}
	case r.Method == http.MethodDelete && strings.Contains(p, "/volumes/"):
		w.WriteHeader(http.StatusNotFound)
		if _, err := w.Write([]byte(`{"message":"no such volume"}`)); err != nil {
			return
		}
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/volumes/create"):
		w.WriteHeader(http.StatusCreated)
		if _, err := w.Write([]byte(`{"Name":"x"}`)); err != nil {
			return
		}
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/containers/create"):
		w.WriteHeader(http.StatusCreated)
		if _, err := w.Write([]byte(`{"Id":"helper1"}`)); err != nil {
			return
		}
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/start"):
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasSuffix(p, "/wait"):
		if _, err := w.Write([]byte(`{"StatusCode":0}`)); err != nil {
			return
		}
	case r.Method == http.MethodPut && strings.HasSuffix(p, "/archive"):
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodHead && strings.HasSuffix(p, "/archive"):
		if !d.markerPresent {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		st, err := json.Marshal(map[string]any{"name": ".mcharbor-sealed", "size": 0, "mode": 0o644})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString(st))
		w.WriteHeader(http.StatusOK)
	case r.Method == http.MethodDelete && strings.Contains(p, "/containers/"):
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
		if _, err := w.Write([]byte(`{"message":"not found"}`)); err != nil {
			return
		}
	}
}

// fileResolver stands in for the vault: a whole-value reference becomes one secret file.
type fileResolver struct{}

func (fileResolver) ResolveSlice(_ context.Context, env []string, _ secrets.ResolveScope) ([]string, error) {
	return env, nil
}

func (fileResolver) PlanFileModeSlice(_ context.Context, env []string, _ secrets.ResolveScope) (*secrets.FileModePlan, []string, error) {
	plan := &secrets.FileModePlan{Env: map[string]string{}, Files: map[string]string{}}
	var out []string
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		if strings.HasPrefix(v, "${secret:") {
			plan.Files[strings.ToLower(k)] = "s3cret"
			plan.Replaced = append(plan.Replaced, k)
			out = append(out, k+"_FILE=/run/secrets/"+strings.ToLower(k))
			continue
		}
		out = append(out, e)
	}
	return plan, out, nil
}

// tpmPrepare runs the funnel every create, recreate, auto-update and rollback of a file-mode
// container goes through, with the environment's sealed storage read from the port as the
// service reads it.
func tpmPrepare(t *testing.T, mode string, markerPresent bool) (*tpmDaemon, *markLog, error) {
	t.Helper()
	d := &tpmDaemon{markerPresent: markerPresent}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	marks := &markLog{}
	setSealedSecrets(fakePort{at: sealedsecrets.AtRest{Mode: mode, Root: "/sealed"}, marks: marks})
	t.Cleanup(func() { setSealedSecrets(nil) })
	at, err := sealedAtRest(context.Background(), "envA")
	if err != nil {
		t.Fatal(err)
	}
	svc := &Service{resolver: fileResolver{}}
	_, _, perr := svc.prepareSecrets(context.Background(), cli, "envA", "web", "ctrXID", "approval", "nginx:1",
		[]string{"DB_PASSWORD=${secret:TEAM_DB}"}, true, at)
	return d, marks, perr
}

func requireNothingWritten(t *testing.T, err error, d *tpmDaemon, marks *markLog) {
	t.Helper()
	if !errors.Is(err, docker.ErrSealedRootMissing) {
		t.Fatalf("want ErrSealedRootMissing, got %v", err)
	}
	if n := d.count(http.MethodPost, "/volumes/create"); n != 0 {
		t.Fatalf("a volume was created without the sealed root (%d): it must never fall back to plain storage", n)
	}
	if len(marks.all()) != 0 {
		t.Fatalf("a refused recreate cleared a rematerialise mark: %v", marks.all())
	}
}

// The create, auto-update and rollback of a container all recreate through prepareSecrets.
func TestTPMDeployRefusedWhenMarkerMissing(t *testing.T) {
	d, marks, err := tpmPrepare(t, docker.AtRestTPM, false)
	requireNothingWritten(t, err, d, marks)
}

func TestAutoUpdateRefusedWhenMarkerMissing(t *testing.T) {
	d, marks, err := tpmPrepare(t, docker.AtRestTPM, false)
	requireNothingWritten(t, err, d, marks)
}

func TestRollbackRefusedWhenMarkerMissing(t *testing.T) {
	d, marks, err := tpmPrepare(t, docker.AtRestTPM, false)
	requireNothingWritten(t, err, d, marks)
}

func TestPlainEnvSkipsRootCheck(t *testing.T) {
	d, marks, err := tpmPrepare(t, docker.AtRestPlain, false)
	if err != nil {
		t.Fatalf("plain storage needs no sealed root: %v", err)
	}
	if n := d.count(http.MethodHead, "/archive"); n != 0 {
		t.Fatalf("a plain environment looked for the sealed marker (%d probes)", n)
	}
	if got := marks.all(); len(got) != 1 || got[0] != "envA/"+docker.SecretVolumeName("ctrXID") {
		t.Fatalf("marks cleared %v", got)
	}
}

func TestTPMWithMarkerCreatesBindVolumeAndClearsMark(t *testing.T) {
	d, marks, err := tpmPrepare(t, docker.AtRestTPM, true)
	if err != nil {
		t.Fatal(err)
	}
	if n := d.count(http.MethodPost, "/volumes/create"); n != 1 {
		t.Fatalf("want one bind volume, got %d", n)
	}
	if got := marks.all(); len(got) != 1 {
		t.Fatalf("marks cleared %v", got)
	}
}
