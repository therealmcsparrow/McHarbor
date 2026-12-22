// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package docker

import (
	"archive/tar"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/volume"
	sdkclient "github.com/moby/moby/client"
)

type fakeInspector struct {
	volumes map[string]volume.Volume
}

func (f fakeInspector) VolumeInspect(_ context.Context, name string, _ sdkclient.VolumeInspectOptions) (sdkclient.VolumeInspectResult, error) {
	v, ok := f.volumes[name]
	if !ok {
		return sdkclient.VolumeInspectResult{}, errNotFoundFake{}
	}
	return sdkclient.VolumeInspectResult{Volume: v}, nil
}

type errNotFoundFake struct{}

func (errNotFoundFake) Error() string { return "no such volume" }
func (errNotFoundFake) NotFound()     {}

func sealedVolume(name, owner string) volume.Volume {
	labels := map[string]string{SecretVolumeLabel: "true"}
	if owner != "" {
		labels[SecretVolumeOwnerLabel] = owner
	}
	return volume.Volume{Name: name, Labels: labels}
}

func TestCheckSealedMountsRefusesOtherOwner(t *testing.T) {
	cli := fakeInspector{volumes: map[string]volume.Volume{"v": sealedVolume("v", "stk_A")}}
	err := CheckSealedMounts(context.Background(), cli, "stk_B", []string{"v"})
	if !errors.Is(err, ErrSealedNotOwner) {
		t.Fatalf("want ErrSealedNotOwner, got %v", err)
	}
	if !strings.Contains(err.Error(), "v") {
		t.Fatalf("error should name the volume: %v", err)
	}
}

func TestCheckSealedMountsRefusesMissingOwner(t *testing.T) {
	cli := fakeInspector{volumes: map[string]volume.Volume{"v": sealedVolume("v", "")}}
	err := CheckSealedMounts(context.Background(), cli, "stk_A", []string{"v"})
	if !errors.Is(err, ErrSealedNoOwner) {
		t.Fatalf("want ErrSealedNoOwner, got %v", err)
	}
}

func TestCheckSealedMountsAllowsOwnerAndPlainVolumes(t *testing.T) {
	cli := fakeInspector{volumes: map[string]volume.Volume{
		"sealed": sealedVolume("sealed", "stk_A"),
		"plain":  {Name: "plain", Labels: map[string]string{"x": "y"}},
	}}
	err := CheckSealedMounts(context.Background(), cli, "stk_A", []string{"sealed", "plain", "not-created-yet"})
	if err != nil {
		t.Fatalf("owner and plain volumes must pass: %v", err)
	}
}

// A stack deleted and recreated under the same name gets a new id; the old
// volume's owner label is the old id, so the new stack must not mount it.
func TestSameNameNewIDCannotMount(t *testing.T) {
	cli := fakeInspector{volumes: map[string]volume.Volume{"mcharbor-secrets-web": sealedVolume("mcharbor-secrets-web", "stk_old")}}
	err := CheckSealedMounts(context.Background(), cli, "stk_new", []string{"mcharbor-secrets-web"})
	if !errors.Is(err, ErrSealedNotOwner) {
		t.Fatalf("new id must not mount the old volume, got %v", err)
	}
	if err := CheckSealedMounts(context.Background(), cli, "stk_old", []string{"mcharbor-secrets-web"}); err != nil {
		t.Fatalf("old id still owns it: %v", err)
	}
}

func TestSecretTarModes(t *testing.T) {
	buf, err := secretTar(map[string]string{"b": "2", "a": "1"})
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(buf)
	var names []string
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
		if h.Uid != 0 || h.Gid != 0 {
			t.Errorf("%s: owner %d:%d, want 0:0", h.Name, h.Uid, h.Gid)
		}
		if h.Typeflag == tar.TypeDir {
			if h.Mode != 0o700 {
				t.Errorf("dir %s mode %o, want 0700", h.Name, h.Mode)
			}
			continue
		}
		if h.Mode != 0o400 {
			t.Errorf("file %s mode %o, want 0400", h.Name, h.Mode)
		}
	}
	if len(names) != 3 || names[0] != "./" || names[1] != "a" || names[2] != "b" {
		t.Fatalf("entries = %v, want root dir first then sorted files", names)
	}
}

func TestSealedMountDestinations(t *testing.T) {
	info := container.InspectResponse{Mounts: []container.MountPoint{
		{Type: "volume", Name: SecretVolumeName("stk_A"), Destination: "/run/secrets"},
		{Type: "volume", Name: "pgdata", Destination: "/var/lib/postgresql"},
		{Type: "bind", Source: "/etc", Destination: "/etc/host"},
	}}
	got := SealedMountDestinations(info)
	if !reflect.DeepEqual(got, []string{"/run/secrets"}) {
		t.Fatalf("got %v", got)
	}
	if got := SealedMountDestinations(container.InspectResponse{}); len(got) != 0 {
		t.Fatalf("no mounts, got %v", got)
	}
}

func TestIsSealedVolume(t *testing.T) {
	if !IsSealedVolume(map[string]string{SecretVolumeLabel: "true"}) {
		t.Fatal("labelled volume is sealed")
	}
	if IsSealedVolume(map[string]string{SecretVolumeLabel: "seeder"}) || IsSealedVolume(nil) {
		t.Fatal("seeder and unlabelled are not sealed")
	}
}

type apiCall struct {
	method, path, query, body string
}

type fakeDocker struct {
	mu       sync.Mutex
	calls    []apiCall
	rootMiss bool
	waitCode int
	// volOpts, when set, makes the secret volume exist with these driver options until it is
	// deleted; volBusy keeps it after a delete, like a volume a container still holds.
	volOpts map[string]string
	volBusy bool
	volGone bool
	// volList answers VolumeList with these names; listFail makes it fail.
	volList    []string
	listFail   bool
	volCreated map[string]time.Time
}

func (f *fakeDocker) record(r *http.Request) apiCall {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		b = []byte("unreadable body: " + err.Error())
	}
	c := apiCall{r.Method, r.URL.Path, r.URL.RawQuery, string(b)}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
	return c
}

func (f *fakeDocker) find(method, suffix string) []apiCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []apiCall
	for _, c := range f.calls {
		if c.method == method && strings.HasSuffix(c.path, suffix) {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeDocker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c := f.record(r)
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.HasSuffix(c.path, "/_ping"):
		w.Header().Set("API-Version", "1.47")
		if _, err := w.Write([]byte("OK")); err != nil {
			return
		}
	case c.method == http.MethodGet && strings.HasSuffix(c.path, "/volumes"):
		if f.listFail {
			http.Error(w, `{"message":"daemon busy"}`, http.StatusInternalServerError)
			return
		}
		items := make([]map[string]any, 0, len(f.volList))
		for _, n := range f.volList {
			items = append(items, map[string]any{"Name": n, "Labels": map[string]string{SecretVolumeLabel: "true"}, "CreatedAt": f.volCreated[n].Format(time.RFC3339)})
		}
		v, err := json.Marshal(map[string]any{"Volumes": items})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if _, err := w.Write(v); err != nil {
			return
		}
	case f.volOpts != nil && c.method == http.MethodDelete && strings.Contains(c.path, "/volumes/"):
		f.mu.Lock()
		f.volGone = !f.volBusy
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	case f.volOpts != nil && c.method == http.MethodGet && strings.Contains(c.path, "/volumes/"):
		f.mu.Lock()
		gone := f.volGone
		f.mu.Unlock()
		if gone {
			http.Error(w, `{"message":"no such volume"}`, http.StatusNotFound)
			return
		}
		v, err := json.Marshal(map[string]any{"Name": path.Base(c.path), "Driver": "local", "Options": f.volOpts})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if _, err := w.Write(v); err != nil {
			return
		}
	case c.method == http.MethodDelete && strings.Contains(c.path, "/volumes/"):
		w.WriteHeader(http.StatusNotFound)
		if _, err := w.Write([]byte(`{"message":"no such volume"}`)); err != nil {
			return
		}
	case c.method == http.MethodPost && strings.HasSuffix(c.path, "/volumes/create"):
		w.WriteHeader(http.StatusCreated)
		if _, err := w.Write([]byte(`{"Name":"x"}`)); err != nil {
			return
		}
	case c.method == http.MethodPost && strings.HasSuffix(c.path, "/containers/create"):
		w.WriteHeader(http.StatusCreated)
		if _, err := w.Write([]byte(`{"Id":"helper1"}`)); err != nil {
			return
		}
	case c.method == http.MethodPost && strings.HasSuffix(c.path, "/start"):
		w.WriteHeader(http.StatusNoContent)
	case c.method == http.MethodPost && strings.HasSuffix(c.path, "/wait"):
		if _, err := fmt.Fprintf(w, `{"StatusCode":%d}`, f.waitCode); err != nil {
			return
		}
	case c.method == http.MethodPut && strings.HasSuffix(c.path, "/archive"):
		w.WriteHeader(http.StatusOK)
	case c.method == http.MethodHead && strings.HasSuffix(c.path, "/archive"):
		if f.rootMiss {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		st, err := json.Marshal(map[string]any{"name": sealedMarker, "size": 0, "mode": 0o644})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("X-Docker-Container-Path-Stat", base64.StdEncoding.EncodeToString(st))
		w.WriteHeader(http.StatusOK)
	case c.method == http.MethodDelete && strings.Contains(c.path, "/containers/"):
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusNotFound)
		if _, err := w.Write([]byte(`{"message":"unexpected"}`)); err != nil {
			return
		}
	}
}

func fakeClient(t *testing.T, f *fakeDocker) *sdkclient.Client {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	cli, err := sdkclient.New(sdkclient.WithHost("tcp://" + strings.TrimPrefix(srv.URL, "http://")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := cli.Close(); err != nil {
			t.Logf("closing the docker client: %v", err)
		}
	})
	return cli
}

func TestMaterialiseTPMUsesBindDevice(t *testing.T) {
	f := &fakeDocker{}
	cli := fakeClient(t, f)

	name, err := MaterialiseSecretVolume(context.Background(), cli, "stk_A", "img:1",
		map[string]string{"db": "s3cret"}, AtRest{Mode: "tpm", Root: "/var/lib/mcharbor/sealed"})
	if err != nil {
		t.Fatal(err)
	}
	if name != SecretVolumeName("stk_A") {
		t.Fatalf("name %q", name)
	}

	creates := f.find(http.MethodPost, "/volumes/create")
	if len(creates) != 1 {
		t.Fatalf("want 1 VolumeCreate, got %d", len(creates))
	}
	var body struct {
		Driver     string
		DriverOpts map[string]string
		Labels     map[string]string
	}
	if err := json.Unmarshal([]byte(creates[0].body), &body); err != nil {
		t.Fatal(err)
	}
	wantOpts := map[string]string{"type": "none", "o": "bind", "device": "/var/lib/mcharbor/sealed/" + name}
	if body.Driver != "local" || !reflect.DeepEqual(body.DriverOpts, wantOpts) {
		t.Fatalf("driver %q opts %v, want local %v", body.Driver, body.DriverOpts, wantOpts)
	}
	if body.Labels[SecretVolumeLabel] != "true" || body.Labels[SecretVolumeOwnerLabel] != "stk_A" {
		t.Fatalf("labels %v", body.Labels)
	}

	// The per-volume directory is created through a helper with the sealed
	// root bind-mounted, before the volume that points at it.
	helpers := f.find(http.MethodPost, "/containers/create")
	if len(helpers) < 2 {
		t.Fatalf("want a dir helper and a seeder, got %d container creates", len(helpers))
	}
	var hc struct {
		HostConfig struct {
			Mounts []struct{ Type, Source, Target string }
		}
	}
	if err := json.Unmarshal([]byte(helpers[0].body), &hc); err != nil {
		t.Fatal(err)
	}
	if len(hc.HostConfig.Mounts) != 1 || hc.HostConfig.Mounts[0].Type != "bind" || hc.HostConfig.Mounts[0].Source != "/var/lib/mcharbor/sealed" {
		t.Fatalf("dir helper mounts %+v", hc.HostConfig.Mounts)
	}
	var order []string
	f.mu.Lock()
	for _, c := range f.calls {
		switch {
		case c.method == http.MethodPut && strings.HasSuffix(c.path, "/archive"):
			order = append(order, "archive")
		case strings.HasSuffix(c.path, "/volumes/create"):
			order = append(order, "volume")
		}
	}
	f.mu.Unlock()
	if len(order) != 3 || order[0] != "archive" || order[1] != "volume" || order[2] != "archive" {
		t.Fatalf("order %v, want dir archive, volume, secret archive", order)
	}
}

func TestMaterialisePlainCreatesNoBindVolume(t *testing.T) {
	f := &fakeDocker{}
	cli := fakeClient(t, f)
	if _, err := MaterialiseSecretVolume(context.Background(), cli, "stk_A", "img:1",
		map[string]string{"db": "x"}, AtRest{Mode: "plain"}); err != nil {
		t.Fatal(err)
	}
	creates := f.find(http.MethodPost, "/volumes/create")
	if len(creates) != 1 || strings.Contains(creates[0].body, "device") {
		t.Fatalf("plain must create an ordinary volume: %+v", creates)
	}
}

func TestMaterialiseTPMWithoutRootRefuses(t *testing.T) {
	f := &fakeDocker{}
	cli := fakeClient(t, f)
	_, err := MaterialiseSecretVolume(context.Background(), cli, "stk_A", "img:1",
		map[string]string{"db": "x"}, AtRest{Mode: "tpm"})
	if !errors.Is(err, ErrSealedRootMissing) {
		t.Fatalf("want ErrSealedRootMissing, got %v", err)
	}
	if len(f.find(http.MethodPost, "/volumes/create")) != 0 {
		t.Fatal("must not fall back to a plain volume")
	}
}

func TestCheckSealedRoot(t *testing.T) {
	f := &fakeDocker{}
	if err := CheckSealedRoot(context.Background(), fakeClient(t, f), "img:1", "/sealed"); err != nil {
		t.Fatalf("marker present: %v", err)
	}
	m := f.find(http.MethodPost, "/containers/create")
	if len(m) != 1 || !strings.Contains(m[0].body, `"Source":"/sealed"`) {
		t.Fatalf("helper must bind the root: %+v", m)
	}
	if len(f.find(http.MethodDelete, "/helper1")) != 1 {
		t.Fatal("helper must be removed")
	}

	miss := &fakeDocker{rootMiss: true}
	err := CheckSealedRoot(context.Background(), fakeClient(t, miss), "img:1", "/sealed")
	if !errors.Is(err, ErrSealedRootMissing) {
		t.Fatalf("want ErrSealedRootMissing, got %v", err)
	}
	if err := CheckSealedRoot(context.Background(), fakeClient(t, &fakeDocker{}), "img:1", ""); !errors.Is(err, ErrSealedRootMissing) {
		t.Fatalf("empty root must refuse: %v", err)
	}
}

func TestUnprivilegedExecUser(t *testing.T) {
	if UnprivilegedExecUser != "65534:65534" {
		t.Fatal(UnprivilegedExecUser)
	}
}

func TestMaterialiseTPMClearsStaleFiles(t *testing.T) {
	f := &fakeDocker{}
	cli := fakeClient(t, f)
	if _, err := MaterialiseSecretVolume(context.Background(), cli, "stk_A", "img:1",
		map[string]string{"db": "x"}, AtRest{Mode: "tpm", Root: "/sealed"}); err != nil {
		t.Fatal(err)
	}
	var order []string
	f.mu.Lock()
	for _, c := range f.calls {
		switch {
		case c.method == http.MethodPost && strings.HasSuffix(c.path, "/start"):
			order = append(order, "clear")
		case c.method == http.MethodPut && strings.HasSuffix(c.path, "/archive"):
			order = append(order, "archive")
		}
	}
	f.mu.Unlock()
	if want := []string{"archive", "clear", "archive"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("order %v, want %v (dir, clear, then seed)", order, want)
	}
	creates := f.find(http.MethodPost, "/containers/create")
	dir := "/mcharbor-sealed-root/" + SecretVolumeName("stk_A")
	if len(creates) != 4 || !strings.Contains(creates[2].body, "-delete") || !strings.Contains(creates[2].body, dir) {
		t.Fatalf("clear helper must find-delete the volume dir: %+v", creates)
	}
}

func TestMaterialiseTPMClearFailureRefuses(t *testing.T) {
	f := &fakeDocker{waitCode: 1}
	cli := fakeClient(t, f)
	_, err := MaterialiseSecretVolume(context.Background(), cli, "stk_A", "img:1",
		map[string]string{"db": "x"}, AtRest{Mode: "tpm", Root: "/sealed"})
	if err == nil {
		t.Fatal("a failed clear must refuse")
	}
	if len(f.find(http.MethodPost, "/volumes/create")) != 0 {
		t.Fatal("must not create the volume after a failed clear")
	}
}

func TestMaterialiseRefusesUnknownMode(t *testing.T) {
	for _, mode := range []string{"", "TPM", "enc", "plain "} {
		f := &fakeDocker{}
		cli := fakeClient(t, f)
		_, err := MaterialiseSecretVolume(context.Background(), cli, "stk_A", "img:1",
			map[string]string{"db": "x"}, AtRest{Mode: mode, Root: "/sealed"})
		if err == nil {
			t.Fatalf("mode %q must be refused, not treated as plain", mode)
		}
		if len(f.find(http.MethodPost, "/volumes/create")) != 0 {
			t.Fatalf("mode %q created a volume", mode)
		}
	}
}

func TestMaterialiseTPMMissingMarkerWritesNothing(t *testing.T) {
	f := &fakeDocker{rootMiss: true}
	cli := fakeClient(t, f)
	_, err := MaterialiseSecretVolume(context.Background(), cli, "stk_A", "img:1",
		map[string]string{"db": "x"}, AtRest{Mode: AtRestTPM, Root: "/sealed"})
	if !errors.Is(err, ErrSealedRootMissing) {
		t.Fatalf("want ErrSealedRootMissing, got %v", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if c.method == http.MethodPut || strings.HasSuffix(c.path, "/volumes/create") || strings.HasSuffix(c.path, "/start") {
			t.Fatalf("wrote under a root without its marker: %s %s", c.method, c.path)
		}
	}
}

func TestIsSecretVolumeName(t *testing.T) {
	if !IsSecretVolumeName(SecretVolumeName("stk_A")) || IsSecretVolumeName("pgdata") || IsSecretVolumeName("") {
		t.Fatal("only names SecretVolumeName builds are secret volume names")
	}
}

// TestMaterialiseTPMClearRunsOnHelperImage is final-review finding 4: the clear step is the one
// root helper that runs a shell, so it runs the pinned helper image, not the stack's own image,
// which may be distroless; the never-started helpers keep the stack's image.
func TestMaterialiseTPMClearRunsOnHelperImage(t *testing.T) {
	f := &fakeDocker{}
	cli := fakeClient(t, f)
	if _, err := MaterialiseSecretVolume(context.Background(), cli, "stk_A", "distroless:1",
		map[string]string{"db": "x"}, AtRest{Mode: AtRestTPM, Root: "/sealed", HelperImage: "busybox:pinned"}); err != nil {
		t.Fatal(err)
	}
	creates := f.find(http.MethodPost, "/containers/create")
	if len(creates) != 4 {
		t.Fatalf("creates = %d, want check, dir, clear and seed helpers", len(creates))
	}
	if !strings.Contains(creates[2].body, `"Image":"busybox:pinned"`) || !strings.Contains(creates[2].body, "-delete") {
		t.Fatalf("clear helper must run the helper image: %s", creates[2].body)
	}
	for _, i := range []int{0, 1, 3} {
		if !strings.Contains(creates[i].body, `"Image":"distroless:1"`) {
			t.Fatalf("never-started helper %d must keep the stack image: %s", i, creates[i].body)
		}
	}
}

// TestRemoveSecretVolumeDeletesTPMDir is review finding 1: a TPM volume is a bind into the
// sealed root, so removing the volume alone leaves the plaintext files; the directory goes too.
// pinnedHelper is a RemoveSecretVolume image resolver that counts how often it was asked.
func pinnedHelper(asked *int) func(context.Context) string {
	return func(context.Context) string {
		*asked++
		return "busybox:pinned"
	}
}

func TestRemoveSecretVolumeDeletesTPMDir(t *testing.T) {
	name := SecretVolumeName("stk_A")
	f := &fakeDocker{volOpts: map[string]string{"type": "none", "o": "bind", "device": "/sealed/" + name}}
	cli := fakeClient(t, f)
	var asked int
	if err := RemoveSecretVolume(context.Background(), cli, "stk_A", pinnedHelper(&asked)); err != nil {
		t.Fatal(err)
	}
	creates := f.find(http.MethodPost, "/containers/create")
	if len(creates) != 1 {
		t.Fatalf("want one delete helper, got %d", len(creates))
	}
	body := creates[0].body
	if !strings.Contains(body, `"Image":"busybox:pinned"`) || !strings.Contains(body, "rm -rf") ||
		!strings.Contains(body, "/mcharbor-sealed-root/"+name) || !strings.Contains(body, `"Source":"/sealed"`) {
		t.Fatalf("delete helper must rm -rf the volume dir on the helper image: %s", body)
	}
	if len(f.find(http.MethodPost, "/start")) != 1 || asked != 1 {
		t.Fatalf("the delete helper must run, resolved once (asked %d)", asked)
	}
}

func TestRemoveSecretVolumePlainRunsNoHelper(t *testing.T) {
	f := &fakeDocker{volOpts: map[string]string{}}
	cli := fakeClient(t, f)
	var asked int
	if err := RemoveSecretVolume(context.Background(), cli, "stk_A", pinnedHelper(&asked)); err != nil {
		t.Fatal(err)
	}
	if n := len(f.find(http.MethodPost, "/containers/create")); n != 0 || asked != 0 {
		t.Fatalf("a plain volume needs no helper and must not resolve (pull) one: %d helpers, asked %d", n, asked)
	}
}

func TestRemoveSecretVolumeTPMInUseKeepsDir(t *testing.T) {
	name := SecretVolumeName("stk_A")
	f := &fakeDocker{volBusy: true, volOpts: map[string]string{"type": "none", "o": "bind", "device": "/sealed/" + name}}
	cli := fakeClient(t, f)
	var asked int
	if err := RemoveSecretVolume(context.Background(), cli, "stk_A", pinnedHelper(&asked)); err != nil {
		t.Fatal(err)
	}
	if n := len(f.find(http.MethodPost, "/containers/create")); n != 0 || asked != 0 {
		t.Fatalf("a volume a container still holds keeps its files: %d helpers, asked %d", n, asked)
	}
}

func TestRemoveSecretVolumeTPMWithoutHelperImageReports(t *testing.T) {
	name := SecretVolumeName("stk_A")
	f := &fakeDocker{volOpts: map[string]string{"type": "none", "o": "bind", "device": "/sealed/" + name}}
	cli := fakeClient(t, f)
	if err := RemoveSecretVolume(context.Background(), cli, "stk_A", func(context.Context) string { return "" }); err == nil {
		t.Fatal("files left under the sealed root must be reported")
	}
}

// TestSweepSealedDirsKeepsBoundVolumes: the sweep runs on the helper image under the root, keeps
// every secret volume Docker still has, and only touches secret-named directories older than ten minutes.
func TestSweepSealedDirsKeepsBoundVolumes(t *testing.T) {
	keep := SecretVolumeName("stk_live")
	f := &fakeDocker{volList: []string{keep}}
	cli := fakeClient(t, f)
	if err := SweepSealedDirs(context.Background(), cli, "busybox:pinned", "/sealed", []string{keep}); err != nil {
		t.Fatal(err)
	}
	creates := f.find(http.MethodPost, "/containers/create")
	if len(creates) != 1 {
		t.Fatalf("want one sweep helper, got %d", len(creates))
	}
	var body struct {
		Image      string
		Entrypoint []string
		HostConfig struct {
			Mounts []struct{ Type, Source, Target string }
		}
	}
	if err := json.Unmarshal([]byte(creates[0].body), &body); err != nil {
		t.Fatal(err)
	}
	ep := strings.Join(body.Entrypoint, " ")
	if body.Image != "busybox:pinned" || !strings.Contains(ep, "-cmin +10") || !strings.Contains(ep, "-name '"+secretVolumeNamePrefix+"*'") {
		t.Fatalf("sweep helper %s: %s", body.Image, ep)
	}
	if n := len(body.Entrypoint); n < 2 || body.Entrypoint[n-2] != sealedRootPath || body.Entrypoint[n-1] != keep {
		t.Fatalf("the sweep must get the root and every live volume to keep: %q", body.Entrypoint)
	}
	if len(body.HostConfig.Mounts) != 1 || body.HostConfig.Mounts[0].Source != "/sealed" {
		t.Fatalf("mounts %+v", body.HostConfig.Mounts)
	}
}

func TestSweepSealedDirsChecksChangeTime(t *testing.T) {
	if !strings.Contains(sealedOrphanSweepScript, "-cmin +10") || strings.Contains(sealedOrphanSweepScript, "-mmin") {
		t.Fatal("the age test must read ctime: ensureSealedDir backdates the directory's mtime to 1970")
	}
}

// TestRemoveIdleSecretVolumesOnlyOldOnes: only an unmounted secret volume older than minAge goes.
func TestRemoveIdleSecretVolumesOnlyOldOnes(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	old, fresh := SecretVolumeName("stk_old"), SecretVolumeName("stk_new")
	f := &fakeDocker{volOpts: map[string]string{}, volList: []string{old, fresh}, volCreated: map[string]time.Time{old: now.Add(-2 * time.Hour), fresh: now.Add(-5 * time.Minute)}}
	cli := fakeClient(t, f)
	n, err := RemoveIdleSecretVolumes(context.Background(), cli, time.Hour, now)
	if err != nil || n != 1 {
		t.Fatalf("removed %d, %v; want 1", n, err)
	}
	dels := f.find(http.MethodDelete, "/volumes/"+old)
	if len(dels) != 1 || len(f.find(http.MethodDelete, "/volumes/"+fresh)) != 0 {
		t.Fatalf("only the old idle volume goes: %+v", f.calls)
	}
	lists := f.find(http.MethodGet, "/volumes")
	if len(lists) != 1 || !strings.Contains(lists[0].query, "dangling") {
		t.Fatalf("the list must ask for dangling volumes only: %+v", lists)
	}
}
