// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// sealedDaemon answers volume inspects from labels, so a compose deploy can be checked against
// sealed volumes without a Docker daemon.
type sealedDaemon struct {
	volumes map[string]map[string]string
	inspect atomic.Int32
	creates atomic.Int32
}

func (d *sealedDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if i := strings.LastIndex(r.URL.Path, "/volumes/"); i >= 0 {
		d.inspect.Add(1)
		name := r.URL.Path[i+len("/volumes/"):]
		labels, ok := d.volumes[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			if _, err := w.Write([]byte(`{"message":"no such volume"}`)); err != nil {
				return
			}
			return
		}
		parts := make([]string, 0, len(labels))
		for k, v := range labels {
			parts = append(parts, `"`+k+`":"`+v+`"`)
		}
		if _, err := w.Write([]byte(`{"Name":"` + name + `","Driver":"local","Labels":{` + strings.Join(parts, ",") + `}}`)); err != nil {
			return
		}
		return
	}
	if strings.HasSuffix(r.URL.Path, "/containers/create") {
		d.creates.Add(1)
	}
	if strings.HasSuffix(r.URL.Path, "/containers/json") {
		if _, err := w.Write([]byte(`[]`)); err != nil {
			return
		}
		return
	}
	w.WriteHeader(http.StatusNotFound)
	if _, err := w.Write([]byte(`{"message":"not found"}`)); err != nil {
		return
	}
}

// sealedStack builds a service whose environment envBBB is the fake daemon, with stack "shop"
// recorded and its project folder ready for a compose file.
func sealedStack(t *testing.T) (*Service, *sealedDaemon, string, string) {
	t.Helper()
	svc, _ := sgService(t)
	d := &sealedDaemon{volumes: map[string]map[string]string{}}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	svc.dockerPool.SetClient("envBBB", cli)
	id := createStackOn(t, svc, "shop", "envBBB", "services:\n  app:\n    image: nginx\n")
	project := filepath.Join(t.TempDir(), "shop")
	if err := os.MkdirAll(project, 0o750); err != nil {
		t.Fatal(err)
	}
	return svc, d, project, id
}

func writeCompose(t *testing.T, project, compose string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(project, "docker-compose.yml"), []byte(compose), 0o600); err != nil {
		t.Fatal(err)
	}
}

func composeNaming(volume string) string {
	return "services:\n  app:\n    image: nginx\n    volumes:\n      - sec:/run/secrets:ro\nvolumes:\n  sec:\n    external: true\n    name: " + volume + "\n"
}

func sealedLabels(owner string) map[string]string {
	labels := map[string]string{docker.SecretVolumeLabel: "true"}
	if owner != "" {
		labels[docker.SecretVolumeOwnerLabel] = owner
	}
	return labels
}

func TestStackDeployRefusesForeignSealedVolume(t *testing.T) {
	svc, d, project, _ := sealedStack(t)
	d.volumes["mcharbor-secrets-stk_OTHER"] = sealedLabels("stk_OTHER")
	writeCompose(t, project, composeNaming("mcharbor-secrets-stk_OTHER"))

	err := svc.checkSealedVolumes(context.Background(), project, "envBBB")
	if !errors.Is(err, docker.ErrSealedNotOwner) {
		t.Fatalf("want ErrSealedNotOwner, got %v", err)
	}
	if !strings.Contains(err.Error(), "mcharbor-secrets-stk_OTHER") {
		t.Fatalf("the logged error must name the volume: %v", err)
	}

	ran := false
	svc.composeRunner = func(*exec.Cmd) error { ran = true; return nil }
	res := svc.runDockerCompose(context.Background(), []string{"up", "-d"}, project, nil, "envBBB")
	if res.Success || ran {
		t.Fatalf("a foreign sealed volume must stop the deploy before compose runs: %+v ran=%v", res, ran)
	}
	if want := i18n.T(i18n.FromContext(context.Background()), ErrStackSealedForeign); res.Error != want {
		t.Fatalf("error %q, want %q", res.Error, want)
	}
	if strings.Contains(res.Error, "stk_OTHER") {
		t.Fatalf("response must not name the volume or owner: %q", res.Error)
	}
}

func TestStackDeployRefusesOwnerlessSealedVolume(t *testing.T) {
	svc, d, project, _ := sealedStack(t)
	d.volumes["mcharbor-secrets-orphan"] = sealedLabels("")
	writeCompose(t, project, composeNaming("mcharbor-secrets-orphan"))
	if err := svc.checkSealedVolumes(context.Background(), project, "envBBB"); !errors.Is(err, docker.ErrSealedNoOwner) {
		t.Fatalf("want ErrSealedNoOwner, got %v", err)
	}
}

func TestStackDeployAllowsOwnSealedVolume(t *testing.T) {
	svc, d, project, id := sealedStack(t)
	own := docker.SecretVolumeName(id)
	d.volumes[own] = sealedLabels(id)
	writeCompose(t, project, composeNaming(own))
	if err := svc.checkSealedVolumes(context.Background(), project, "envBBB"); err != nil {
		t.Fatalf("a stack's own sealed volume must pass: %v", err)
	}
}

func TestStackStopAndDownIgnoreForeignSealedVolume(t *testing.T) {
	svc, d, project, _ := sealedStack(t)
	d.volumes["mcharbor-secrets-stk_OTHER"] = sealedLabels("stk_OTHER")
	writeCompose(t, project, composeNaming("mcharbor-secrets-stk_OTHER"))
	svc.composeRunner = func(*exec.Cmd) error { return nil }
	for _, args := range [][]string{{"stop"}, {"down", "--remove-orphans"}, {"start"}} {
		if res := svc.runDockerCompose(context.Background(), args, project, nil, "envBBB"); !res.Success {
			t.Fatalf("%v must not be refused: %+v", args, res)
		}
	}
}

func TestStackDeployWithoutVolumesAsksNoDocker(t *testing.T) {
	svc, d, project, _ := sealedStack(t)
	writeCompose(t, project, "services:\n  app:\n    image: nginx\n")
	if err := svc.checkSealedVolumes(context.Background(), project, "envBBB"); err != nil {
		t.Fatal(err)
	}
	if d.inspect.Load() != 0 {
		t.Fatal("a compose file naming no volume must not inspect any")
	}
}

type fakeSealedPort struct {
	at    sealedsecrets.AtRest
	marks *markLog
}

// markLog records the rematerialise marks a deploy cleared.
type markLog struct {
	mu      sync.Mutex
	cleared []string
}

func (l *markLog) add(envID, volume string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cleared = append(l.cleared, envID+"/"+volume)
}

func (l *markLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.cleared...)
}

func (p fakeSealedPort) AtRest(context.Context, string) (sealedsecrets.AtRest, error) {
	return p.at, nil
}
func (fakeSealedPort) ActiveBackupKey(context.Context) (string, []byte, error) {
	return "", nil, sealedsecrets.ErrNoBackupKey
}
func (fakeSealedPort) PassphraseFor(context.Context, string) ([]byte, error) {
	return nil, sealedsecrets.ErrNoBackupKey
}
func (fakeSealedPort) AuthorizeView(*http.Request, string) error { return sealedsecrets.ErrForbidden }

func TestSealedAtRestReadsPortAndDefaultsToPlain(t *testing.T) {
	setSealedSecrets(nil)
	at, err := sealedAtRest(context.Background(), "envBBB")
	if err != nil || at.Mode != docker.AtRestPlain {
		t.Fatalf("no port means plain: %+v %v", at, err)
	}
	setSealedSecrets(fakeSealedPort{at: sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/sealed"}})
	t.Cleanup(func() { setSealedSecrets(nil) })
	at, err = sealedAtRest(context.Background(), "envBBB")
	if err != nil || at.Mode != docker.AtRestTPM || at.Root != "/sealed" {
		t.Fatalf("port answer lost: %+v %v", at, err)
	}
}

func TestDeploySecretErrorMapsSealedRefusals(t *testing.T) {
	svc := newListTestService(t)
	ctx := context.Background()
	if got, want := svc.deploySecretError(ctx, docker.ErrSealedRootMissing), i18n.T(i18n.FromContext(ctx), ErrStackSealedRootMissing); got != want {
		t.Fatalf("root missing: %q want %q", got, want)
	}
	if got, want := svc.deploySecretError(ctx, docker.ErrSealedNotOwner), i18n.T(i18n.FromContext(ctx), ErrStackSealedForeign); got != want {
		t.Fatalf("foreign: %q want %q", got, want)
	}
}

func TestStopAndDownNeverMaterialiseInTPMModeWithLockedRoot(t *testing.T) {
	svc, d, project, id := sealedStack(t)
	if _, err := svc.db.Exec("UPDATE stacks SET secret_file_mode = 1 WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	writeCompose(t, project, "services:\n  app:\n    image: nginx\n")
	setSealedSecrets(fakeSealedPort{at: sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/locked"}})
	t.Cleanup(func() { setSealedSecrets(nil) })
	svc.composeRunner = func(*exec.Cmd) error { return nil }
	vars := map[string]string{"DB_PASSWORD": "${secret:TEAM_DB}"}

	for _, args := range [][]string{{"stop"}, {"down", "--remove-orphans"}, {"start"}} {
		res := svc.runDockerCompose(context.Background(), args, project, vars, "envBBB")
		if !res.Success {
			t.Fatalf("%v with the sealed root locked must succeed: %+v", args, res)
		}
	}
	if d.creates.Load() != 0 {
		t.Fatalf("a stop or down materialised a secret volume (%d helper creates)", d.creates.Load())
	}
}

func (fakeSealedPort) PendingRematerialise(context.Context, string, string) (bool, error) {
	return false, nil
}

func (p fakeSealedPort) ClearRematerialise(_ context.Context, envID, volume string) error {
	if p.marks != nil {
		p.marks.add(envID, volume)
	}
	return nil
}
