// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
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
	case strings.HasSuffix(p, "/containers/json"):
		if _, err := w.Write([]byte(`[]`)); err != nil {
			return
		}
	default:
		w.WriteHeader(http.StatusNotFound)
		if _, err := w.Write([]byte(`{"message":"not found"}`)); err != nil {
			return
		}
	}
}

// fileModeResolver stands in for the vault: every reference is one file.
type fileModeResolver struct{}

func (fileModeResolver) ResolveMap(_ context.Context, vars map[string]string, _ secrets.ResolveScope) (map[string]string, error) {
	return vars, nil
}

func (fileModeResolver) PlanFileMode(_ context.Context, vars map[string]string, _ secrets.ResolveScope) (*secrets.FileModePlan, error) {
	plan := &secrets.FileModePlan{Env: map[string]string{}, Files: map[string]string{}}
	for k, v := range vars {
		if strings.HasPrefix(v, "${secret:") {
			plan.Files[strings.ToLower(k)] = "s3cret"
			plan.Env[k+"_FILE"] = "/run/secrets/" + strings.ToLower(k)
			plan.Replaced = append(plan.Replaced, k)
			continue
		}
		plan.Env[k] = v
	}
	return plan, nil
}

// tpmStack is a stack in file mode with one secret reference, on an environment whose sealed
// storage is at, served by a daemon whose marker is present or not.
func tpmStack(t *testing.T, mode string, markerPresent bool) (*Service, *tpmDaemon, *markLog, string) {
	t.Helper()
	svc, _ := sgService(t)
	d := &tpmDaemon{markerPresent: markerPresent}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	svc.dockerPool.SetClient("envBBB", cli)
	id := createStackOn(t, svc, "shop", "envBBB", "services:\n  app:\n    image: nginx\n")
	if _, err := svc.db.Exec("UPDATE stacks SET secret_file_mode = 1 WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if err := svc.writeEnvVarRows(context.Background(), id, map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}); err != nil {
		t.Fatal(err)
	}
	svc.SetSecretResolver(fileModeResolver{})
	ran := 0
	svc.composeRunner = func(*exec.Cmd) error { ran++; return nil }
	marks := &markLog{}
	setSealedSecrets(fakeSealedPort{at: sealedsecrets.AtRest{Mode: mode, Root: "/sealed"}, marks: marks})
	t.Cleanup(func() { setSealedSecrets(nil) })
	return svc, d, marks, id
}

// requireRefused fails unless res is the sealed-root-missing refusal and nothing was written.
func requireRefused(t *testing.T, res *ComposeResult, d *tpmDaemon, marks *markLog) {
	t.Helper()
	if res == nil || res.Success {
		t.Fatalf("a TPM environment without its marker must refuse: %+v", res)
	}
	if want := i18n.T(i18n.FromContext(context.Background()), ErrStackSealedRootMissing); res.Error != want {
		t.Fatalf("error %q, want the sealed-root-missing message %q", res.Error, want)
	}
	if n := d.count(http.MethodPost, "/volumes/create"); n != 0 {
		t.Fatalf("a volume was created without the sealed root (%d): it must never fall back to plain storage", n)
	}
	if len(marks.all()) != 0 {
		t.Fatalf("a refused deploy cleared a rematerialise mark: %v", marks.all())
	}
}

func TestTPMDeployRefusedWhenMarkerMissing(t *testing.T) {
	svc, d, marks, _ := tpmStack(t, docker.AtRestTPM, false)
	requireRefused(t, svc.Up(context.Background(), "shop"), d, marks)
}

func TestRedeployRefusedWhenMarkerMissing(t *testing.T) {
	svc, d, marks, _ := tpmStack(t, docker.AtRestTPM, false)
	res, err := svc.ReinstallManagedStack(context.Background(), "shop")
	if err != nil {
		t.Fatal(err)
	}
	requireRefused(t, res, d, marks)
}

func TestAutoUpdateRefusedWhenMarkerMissing(t *testing.T) {
	svc, d, marks, _ := tpmStack(t, docker.AtRestTPM, false)
	res, err := svc.UpdateManagedStack(context.Background(), "shop")
	if err != nil {
		t.Fatal(err)
	}
	requireRefused(t, res, d, marks)
}

// A scheduled restart is down then up: the down must still work with the root locked, and the up
// is the McHarbor-initiated recreate that is refused.
func TestScheduledRestartRefusedWhenMarkerMissing(t *testing.T) {
	svc, d, marks, _ := tpmStack(t, docker.AtRestTPM, false)
	requireRefused(t, svc.Restart(context.Background(), "shop"), d, marks)
}

// Rolling a stack back re-applies an earlier compose file through the same up, so it meets the
// same check; the container-side rollback is covered in modules/containers.
func TestRollbackRefusedWhenMarkerMissing(t *testing.T) {
	svc, d, marks, _ := tpmStack(t, docker.AtRestTPM, false)
	res := svc.runDockerCompose(context.Background(), []string{"up", "-d", "--force-recreate"},
		projectOf(t, svc, "shop"), map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}, "envBBB")
	requireRefused(t, res, d, marks)
}

func projectOf(t *testing.T, svc *Service, name string) string {
	t.Helper()
	st, err := svc.ByName(context.Background(), name)
	if err != nil || st == nil {
		t.Fatalf("stack %s: %v", name, err)
	}
	return st.ProjectPath
}

func TestPlainEnvSkipsRootCheck(t *testing.T) {
	svc, d, marks, id := tpmStack(t, docker.AtRestPlain, false)
	res := svc.Up(context.Background(), "shop")
	if res == nil || !res.Success {
		t.Fatalf("a plain environment deploys with no sealed root: %+v", res)
	}
	if n := d.count(http.MethodHead, "/archive"); n != 0 {
		t.Fatalf("a plain environment looked for the sealed marker (%d probes)", n)
	}
	if got := marks.all(); len(got) != 1 || got[0] != "envBBB/"+docker.SecretVolumeName(id) {
		t.Fatalf("marks cleared %v", got)
	}
}

func TestTPMDeployWithMarkerSucceedsAndClearsMark(t *testing.T) {
	svc, d, marks, id := tpmStack(t, docker.AtRestTPM, true)
	res := svc.Up(context.Background(), "shop")
	if res == nil || !res.Success {
		t.Fatalf("marker present must deploy: %+v", res)
	}
	if n := d.count(http.MethodPost, "/volumes/create"); n != 1 {
		t.Fatalf("want one bind volume, got %d", n)
	}
	if got := marks.all(); len(got) != 1 || got[0] != "envBBB/"+docker.SecretVolumeName(id) {
		t.Fatalf("marks cleared %v", got)
	}
}

func TestModeChangeRematerialisesOnNextDeploy(t *testing.T) {
	svc, _, marks, id := tpmStack(t, docker.AtRestTPM, true)
	if res := svc.Up(context.Background(), "shop"); !res.Success {
		t.Fatalf("%+v", res)
	}
	if got := marks.all(); len(got) != 1 || !strings.HasSuffix(got[0], docker.SecretVolumeName(id)) {
		t.Fatalf("the deploy must rewrite the volume and clear its mark: %v", got)
	}
}
