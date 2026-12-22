// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// sealedDaemon answers volume and container inspects from fixed maps and records every create.
type sealedDaemon struct {
	mu         sync.Mutex
	volumes    map[string]map[string]string
	containers map[string]string
	creates    int
}

func (d *sealedDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	d.mu.Lock()
	defer d.mu.Unlock()
	path := r.URL.Path
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/containers/create"):
		d.creates++
		w.WriteHeader(http.StatusCreated)
		if _, err := io.WriteString(w, `{"Id":"c1","Warnings":[]}`); err != nil {
			return
		}
	case strings.Contains(path, "/volumes/"):
		name := path[strings.LastIndex(path, "/volumes/")+len("/volumes/"):]
		labels, ok := d.volumes[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			if _, err := io.WriteString(w, `{"message":"no such volume"}`); err != nil {
				return
			}
			return
		}
		parts := make([]string, 0, len(labels))
		for k, v := range labels {
			parts = append(parts, `"`+k+`":"`+v+`"`)
		}
		if _, err := io.WriteString(w, `{"Name":"`+name+`","Driver":"local","Labels":{`+strings.Join(parts, ",")+`}}`); err != nil {
			return
		}
	case strings.Contains(path, "/containers/") && strings.HasSuffix(path, "/json"):
		id := strings.TrimSuffix(path[strings.LastIndex(path, "/containers/")+len("/containers/"):], "/json")
		vol, ok := d.containers[id]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			if _, err := io.WriteString(w, `{"message":"no such container"}`); err != nil {
				return
			}
			return
		}
		if _, err := io.WriteString(w, `{"Id":"`+id+`","Name":"/`+id+`","Config":{"Image":"x","Labels":{}},"HostConfig":{},"Mounts":[{"Type":"volume","Name":"`+vol+`","Destination":"/run/secrets"}]}`); err != nil {
			return
		}
	default:
		w.WriteHeader(http.StatusNotFound)
		if _, err := io.WriteString(w, `{"message":"not found"}`); err != nil {
			return
		}
	}
}

func sealedLabels(owner string) map[string]string {
	labels := map[string]string{docker.SecretVolumeLabel: "true"}
	if owner != "" {
		labels[docker.SecretVolumeOwnerLabel] = owner
	}
	return labels
}

func sealedFixture(t *testing.T) (*Service, *sealedDaemon, *client.Client) {
	t.Helper()
	d := &sealedDaemon{volumes: map[string]map[string]string{}, containers: map[string]string{}}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	pool := docker.NewClientPool(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pool.SetClient("envA", cli)
	return NewService(pool, nil, t.TempDir(), nil), d, cli
}

func TestContainerCreateRefusesForeignSealedVolume(t *testing.T) {
	svc, d, _ := sealedFixture(t)
	d.volumes["mcharbor-secrets-ctrA"] = sealedLabels("ctrA")
	foreign := &container.HostConfig{Mounts: []mount.Mount{{Type: mount.TypeVolume, Source: "mcharbor-secrets-ctrA", Target: "/stolen"}}}

	_, err := svc.Create(context.Background(), "envA", CreateRequest{Name: "thief", Image: "alpine", HostConfig: foreign})
	if !errors.Is(err, docker.ErrSealedNotOwner) {
		t.Fatalf("want ErrSealedNotOwner, got %v", err)
	}
	if d.creates != 0 {
		t.Fatal("a refused create reached ContainerCreate")
	}
	if !strings.Contains(err.Error(), "mcharbor-secrets-ctrA") {
		t.Fatalf("the logged error must name the volume: %v", err)
	}
}

func TestCheckSealedHostConfigCoversBindsOwnerlessAndVolumesFrom(t *testing.T) {
	svc, d, cli := sealedFixture(t)
	d.volumes["mcharbor-secrets-ctrA"] = sealedLabels("ctrA")
	d.volumes["mcharbor-secrets-orphan"] = sealedLabels("")
	d.volumes["plain"] = map[string]string{}
	d.containers["holder"] = "mcharbor-secrets-ctrA"
	ctx := context.Background()

	cases := []struct {
		name  string
		owner string
		hc    *container.HostConfig
		want  error
	}{
		{"short bind of a foreign sealed volume", "ctrB", &container.HostConfig{Binds: []string{"mcharbor-secrets-ctrA:/x:ro"}}, docker.ErrSealedNotOwner},
		{"ownerless sealed volume", "ctrB", &container.HostConfig{Mounts: []mount.Mount{{Type: mount.TypeVolume, Source: "mcharbor-secrets-orphan", Target: "/x"}}}, docker.ErrSealedNoOwner},
		{"volumes-from a container that mounts one", "ctrB", &container.HostConfig{VolumesFrom: []string{"holder:ro"}}, docker.ErrSealedNotOwner},
		{"plain volume and host bind", "ctrB", &container.HostConfig{Binds: []string{"plain:/a", "/srv/x:/b"}}, nil},
		{"own sealed volume", "ctrA", &container.HostConfig{Mounts: []mount.Mount{{Type: mount.TypeVolume, Source: "mcharbor-secrets-ctrA", Target: "/run/secrets"}}}, nil},
		{"no owner at all", "", &container.HostConfig{Mounts: []mount.Mount{{Type: mount.TypeVolume, Source: "mcharbor-secrets-ctrA", Target: "/x"}}}, docker.ErrSealedNotOwner},
		{"nil host config", "ctrB", nil, nil},
	}
	for _, c := range cases {
		err := svc.checkSealedHostConfig(ctx, cli, c.owner, c.hc)
		if !errors.Is(err, c.want) || (c.want == nil && err != nil) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}

func TestMountEditRefusesSealed(t *testing.T) {
	err := validateMountEdits([]MountEdit{{Type: "volume", Source: docker.SecretVolumeName("ctrA"), Target: "/data"}})
	if !errors.Is(err, ErrSealedMountEdit) || !errors.Is(err, ErrInvalidMount) {
		t.Fatalf("a hand-mounted secret volume must be refused as an invalid sealed edit, got %v", err)
	}
	if err := validateMountEdits([]MountEdit{{Type: "volume", Source: "pgdata", Target: "/data"}}); err != nil {
		t.Fatalf("a plain volume stays editable: %v", err)
	}
}

func TestMoveRefusesSealedVolume(t *testing.T) {
	_, d, cli := sealedFixture(t)
	d.volumes["mcharbor-secrets-ctrA"] = sealedLabels("ctrA")
	info := container.InspectResponse{Mounts: []container.MountPoint{
		{Type: mount.TypeVolume, Name: "mcharbor-secrets-ctrA", Destination: "/run/secrets"},
		{Type: mount.TypeVolume, Name: "pgdata", Destination: "/var/lib/postgresql"},
	}}
	err := refuseSealedMove(context.Background(), cli, info)
	if !errors.Is(err, ErrSealedMove) {
		t.Fatalf("want ErrSealedMove, got %v", err)
	}
	plain := container.InspectResponse{Mounts: []container.MountPoint{{Type: mount.TypeVolume, Name: "pgdata", Destination: "/d"}}}
	if err := refuseSealedMove(context.Background(), cli, plain); err != nil {
		t.Fatalf("a container with no sealed volume moves: %v", err)
	}
}

func TestDataRootMoveSkipsBindBackedSealed(t *testing.T) {
	root := "/srv/data"
	mounts := []container.MountPoint{
		{Type: mount.TypeVolume, Name: docker.SecretVolumeName("ctrA"), Source: "/srv/data/sealed/mcharbor-secrets-ctrA", Destination: "/run/secrets"},
		{Type: mount.TypeBind, Source: "/srv/data/app", Destination: "/app"},
	}
	paths, named := dataRootPaths(mounts, root)
	if len(paths) != 1 || paths[0] != "/srv/data/app" || named {
		t.Fatalf("a sealed volume's folder must never be a path to copy: %v named=%v", paths, named)
	}

	info := container.InspectResponse{
		HostConfig: &container.HostConfig{},
		Mounts:     append(mounts, container.MountPoint{Type: mount.TypeVolume, Name: "pgdata", Source: "/var/lib/docker/volumes/pgdata/_data", Destination: "/db", RW: true}),
	}
	edits, changed, err := repointMounts(info, root, "/srv/new")
	if err != nil || !changed {
		t.Fatalf("repoint: %v changed=%v", err, changed)
	}
	for _, e := range edits {
		if docker.IsSecretVolumeName(e.Source) {
			t.Fatalf("the sealed mount must not enter the edit list: %+v", edits)
		}
	}
}

type fakePort struct {
	at      sealedsecrets.AtRest
	marks   *markLog
	pending map[string]bool
	pendErr error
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

func (p fakePort) AtRest(context.Context, string) (sealedsecrets.AtRest, error) { return p.at, nil }
func (fakePort) ActiveBackupKey(context.Context) (string, []byte, error) {
	return "", nil, sealedsecrets.ErrNoBackupKey
}
func (fakePort) PassphraseFor(context.Context, string) ([]byte, error) {
	return nil, sealedsecrets.ErrNoBackupKey
}
func (fakePort) AuthorizeView(*http.Request, string) error { return sealedsecrets.ErrForbidden }

func TestSealedAtRestReadsPortAndDefaultsToPlain(t *testing.T) {
	setSealedSecrets(nil)
	at, err := sealedAtRest(context.Background(), "envA")
	if err != nil || at.Mode != docker.AtRestPlain {
		t.Fatalf("no port means plain: %+v %v", at, err)
	}
	setSealedSecrets(fakePort{at: sealedsecrets.AtRest{Mode: docker.AtRestTPM, Root: "/sealed"}})
	t.Cleanup(func() { setSealedSecrets(nil) })
	at, err = sealedAtRest(context.Background(), "envA")
	if err != nil || at.Mode != docker.AtRestTPM || at.Root != "/sealed" {
		t.Fatalf("port answer lost: %+v %v", at, err)
	}
}

func TestContainerSecretOwnerIsAnIDNeverTheName(t *testing.T) {
	labels := map[string]string{secretOwnerLabel: "d1abc"}
	if got := volumeOwnerOf(labels, true); got != "d1abc" {
		t.Fatalf("recreate must keep the owner id, got %q", got)
	}
	minted := volumeOwnerOf(map[string]string{}, true)
	if minted == "" || strings.Contains(minted, "/") {
		t.Fatalf("a first file-mode build mints an id, got %q", minted)
	}
	if volumeOwnerOf(map[string]string{}, false) != "" {
		t.Fatal("no file mode and no label means no owner")
	}
	if volumeOwnerOf(labels, false) != "d1abc" {
		t.Fatal("the label stays the owner while the old volume still has to be removed")
	}
}

func TestDataCopyRefusesSealedSource(t *testing.T) {
	_, d, cli := sealedFixture(t)
	d.volumes["mcharbor-secrets-ctrA"] = sealedLabels("ctrA")
	d.volumes["pgdata"] = map[string]string{}
	ctx := context.Background()
	if err := refuseSealedSource(ctx, cli, containersc.Source{Volume: "mcharbor-secrets-ctrA"}); !errors.Is(err, docker.ErrSealedNotOwner) {
		t.Fatalf("a sealed volume must not be copied, measured or checksummed: %v", err)
	}
	if err := refuseSealedSource(ctx, cli, containersc.Source{Volume: "pgdata"}); err != nil {
		t.Fatalf("a plain volume copies: %v", err)
	}
	if err := refuseSealedSource(ctx, cli, containersc.Source{Path: "/srv/x"}); err != nil {
		t.Fatalf("a folder source asks nothing: %v", err)
	}
}

func TestSealedRefusalAnswersCodeNeverTheVolume(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("volume mcharbor-secrets-ctrA: %w", docker.ErrSealedNotOwner), http.StatusForbidden, string(ErrContainerSealedForeign)},
		{fmt.Errorf("volume mcharbor-secrets-orphan: %w", docker.ErrSealedNoOwner), http.StatusForbidden, string(ErrContainerSealedForeign)},
		{fmt.Errorf("root /sealed: %w", docker.ErrSealedRootMissing), http.StatusConflict, string(ErrContainerSealedRootMissing)},
		{ErrSealedMove, http.StatusConflict, string(ErrContainerSealedMove)},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		if !writeSealedRefusal(rec, httptest.NewRequest(http.MethodPost, "/containers", nil), logger, c.err) {
			t.Fatalf("%v: not recognised as sealed", c.err)
		}
		body := rec.Body.String()
		if rec.Code != c.status || !strings.Contains(body, c.code) {
			t.Errorf("%v: %d %s", c.err, rec.Code, body)
		}
		if strings.Contains(body, "mcharbor-secrets") || strings.Contains(body, "/sealed") {
			t.Errorf("the response leaks a volume or path: %s", body)
		}
	}
	if writeSealedRefusal(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), logger, errors.New("other")) {
		t.Fatal("an unrelated error must not be answered as sealed")
	}
}

func TestFirstRecreateOfLegacyContainerRemovesNameKeyedVolume(t *testing.T) {
	if got := staleSecretOwner(true, "", "xid1", "db"); got != "db" {
		t.Fatalf("legacy container staying in file mode must drop the name-keyed volume, got %q", got)
	}
	if got := staleSecretOwner(true, "xid1", "xid1", "db"); got != "" {
		t.Fatalf("an id-owned volume is reused in place, got %q", got)
	}
	if got := staleSecretOwner(false, "xid1", "", "db"); got != "xid1" {
		t.Fatalf("file mode off removes the previous owner, got %q", got)
	}
	if got := staleSecretOwner(false, "", "", "db"); got != "db" {
		t.Fatalf("file mode off on a legacy container removes the name-keyed volume, got %q", got)
	}
}

func (p fakePort) PendingRematerialise(_ context.Context, envID, volume string) (bool, error) {
	return p.pending[envID+"/"+volume], p.pendErr
}

func (p fakePort) ClearRematerialise(_ context.Context, envID, volume string) error {
	if p.marks != nil {
		p.marks.add(envID, volume)
	}
	return nil
}

// TestRefreshInPlaceStepsAsideForMarkedVolume is review finding 4: after a storage mode change the
// in-place refresh would write into the old storage, so a marked volume (or an unreadable mark)
// makes it step aside and the applier recreates under the new mode.
func TestRefreshInPlaceStepsAsideForMarkedVolume(t *testing.T) {
	vol := docker.SecretVolumeName("ctr_A")
	t.Cleanup(func() { setSealedSecrets(nil) })

	setSealedSecrets(nil)
	if needsRematerialise(context.Background(), "envA", vol) {
		t.Fatal("no port: nothing is marked")
	}
	setSealedSecrets(fakePort{pending: map[string]bool{"envA/" + vol: true}})
	if !needsRematerialise(context.Background(), "envA", vol) {
		t.Fatal("a marked volume must not be refreshed in place")
	}
	if needsRematerialise(context.Background(), "envB", vol) {
		t.Fatal("the mark is per environment")
	}
	setSealedSecrets(fakePort{pendErr: errors.New("db locked")})
	if !needsRematerialise(context.Background(), "envA", vol) {
		t.Fatal("an unreadable mark must fall back to recreate")
	}
}
