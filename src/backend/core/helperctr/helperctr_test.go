// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package helperctr

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"iter"
	"strings"
	"sync"
	"testing"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
)

const (
	amd64ID       = "sha256:6829467b9c16a1c6e24da47133fdfd63f0a297a39d39e3d642c3454b2d03ceb2"
	amd64Manifest = "sha256:aa0fa572d0630601cc88d8f42cd617c4703cef2448bef4a1dbfdcd7c64c39e8a"
)

// fakeDocker records what the helper asked of the daemon. images maps a reference the daemon
// answers to the image ID it reports.
type fakeDocker struct {
	mu        sync.Mutex
	images    map[string]string
	pullErr   error
	pulls     []string
	created   map[string]client.ContainerCreateOptions
	started   []string
	removed   []string
	removeCtx []error
	listed    []container.Summary
	exitCode  int64
	logs      []byte
	nextID    int
}

func newFake() *fakeDocker {
	return &fakeDocker{images: map[string]string{Image: amd64ID}, created: map[string]client.ContainerCreateOptions{}}
}

func (f *fakeDocker) ImageInspect(_ context.Context, ref string, _ ...client.ImageInspectOption) (client.ImageInspectResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id, ok := f.images[ref]; ok {
		return client.ImageInspectResult{InspectResponse: image.InspectResponse{ID: id}}, nil
	}
	return client.ImageInspectResult{}, cerrdefs.ErrNotFound
}

type pullResp struct{ io.ReadCloser }

func (pullResp) JSONMessages(context.Context) iter.Seq2[jsonstream.Message, error] {
	return func(func(jsonstream.Message, error) bool) {}
}
func (pullResp) Wait(context.Context) error { return nil }

func (f *fakeDocker) ImagePull(_ context.Context, ref string, _ client.ImagePullOptions) (client.ImagePullResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pulls = append(f.pulls, ref)
	if f.pullErr != nil {
		return nil, f.pullErr
	}
	f.images[ref] = amd64ID
	return pullResp{io.NopCloser(strings.NewReader(""))}, nil
}

func (f *fakeDocker) ContainerCreate(_ context.Context, opts client.ContainerCreateOptions) (client.ContainerCreateResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	id := "helper-" + string(rune('a'+f.nextID))
	f.created[id] = opts
	return client.ContainerCreateResult{ID: id}, nil
}

func (f *fakeDocker) ContainerStart(_ context.Context, id string, _ client.ContainerStartOptions) (client.ContainerStartResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, id)
	return client.ContainerStartResult{}, nil
}

func (f *fakeDocker) ContainerWait(_ context.Context, _ string, _ client.ContainerWaitOptions) client.ContainerWaitResult {
	res := make(chan container.WaitResponse, 1)
	res <- container.WaitResponse{StatusCode: f.exitCode}
	return client.ContainerWaitResult{Result: res, Error: make(chan error)}
}

func (f *fakeDocker) ContainerLogs(context.Context, string, client.ContainerLogsOptions) (client.ContainerLogsResult, error) {
	return io.NopCloser(bytes.NewReader(f.logs)), nil
}

func (f *fakeDocker) ContainerRemove(ctx context.Context, id string, _ client.ContainerRemoveOptions) (client.ContainerRemoveResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, id)
	f.removeCtx = append(f.removeCtx, ctx.Err())
	return client.ContainerRemoveResult{}, nil
}

func (f *fakeDocker) removedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.removed)
}

func (f *fakeDocker) ContainerList(_ context.Context, opts client.ContainerListOptions) (client.ContainerListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []container.Summary
	for _, c := range f.listed {
		if opts.Filters != nil {
			want := opts.Filters["label"]
			match := len(want) == 0
			for l := range want {
				k, v, _ := strings.Cut(l, "=")
				if c.Labels[k] == v {
					match = true
				}
			}
			if !match {
				continue
			}
		}
		out = append(out, c)
	}
	return client.ContainerListResult{Items: out}, nil
}

var spec = Spec{Purpose: "volume-files", Volume: "data", Target: "/v", ReadOnly: true}

// TestWithRemovesTheHelperOnEveryPathOut: success, an error, a panic and a cancelled request all
// leave no helper behind, the helper still exists while fn runs, and the removal runs on a
// context the cancel did not reach.
func TestWithRemovesTheHelperOnEveryPathOut(t *testing.T) {
	cases := map[string]func(ctx context.Context, cancel context.CancelFunc) error{
		"success": func(context.Context, context.CancelFunc) error { return nil },
		"error":   func(context.Context, context.CancelFunc) error { return errors.New("boom") },
		"panic":   func(context.Context, context.CancelFunc) error { panic("boom") },
		"cancel":  func(_ context.Context, cancel context.CancelFunc) error { cancel(); return context.Canceled },
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			d := newFake()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ranWithHelper := false
			func() {
				defer func() {
					if r := recover(); r != nil && name != "panic" {
						t.Fatalf("unexpected panic: %v", r)
					}
				}()
				//nolint:errcheck // each case checks removal, not the error
				With(ctx, d, spec, func(opCtx context.Context, _ string) error {
					ranWithHelper = d.removedCount() == 0
					if deadline, ok := opCtx.Deadline(); !ok || time.Until(deadline) > MaxLifetime {
						t.Errorf("fn ran without a deadline at most MaxLifetime away: %v %v", deadline, ok)
					}
					return fn(ctx, cancel)
				})
			}()
			if !ranWithHelper {
				t.Fatal("the helper was removed before fn ran")
			}
			if len(d.created) != 1 || len(d.removed) != 1 {
				t.Fatalf("created %d, removed %d; want one of each", len(d.created), len(d.removed))
			}
			if d.removeCtx[0] != nil {
				t.Fatalf("the removal ran on a dead context: %v", d.removeCtx[0])
			}
			if len(d.started) != 0 {
				t.Fatal("a With helper was started")
			}
		})
	}
	if MaxLifetime >= JanitorAge {
		t.Fatalf("MaxLifetime %v must stay below the janitor's age %v, or a live helper is swept", MaxLifetime, JanitorAge)
	}
}

// TestCreateMountsTheVolumeReadOnlyAndLabelsIt: the browse helper mounts the volume read-only,
// carries the helper label the janitor and self-protection read, and has no network.
func TestCreateMountsTheVolumeReadOnlyAndLabelsIt(t *testing.T) {
	d := newFake()
	if err := With(context.Background(), d, spec, func(context.Context, string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	var opts client.ContainerCreateOptions
	for _, o := range d.created {
		opts = o
	}
	if opts.Config.Image != Image || opts.Config.Labels[Label] != "volume-files" {
		t.Fatalf("config = %+v", opts.Config)
	}
	m := opts.HostConfig.Mounts
	if len(m) != 1 || m[0].Type != mount.TypeVolume || m[0].Source != "data" || m[0].Target != "/v" || !m[0].ReadOnly {
		t.Fatalf("mounts = %+v", m)
	}
	if opts.HostConfig.NetworkMode != "none" || !opts.HostConfig.ReadonlyRootfs {
		t.Fatalf("host config = %+v", opts.HostConfig)
	}
	if m[0].VolumeOptions == nil || !m[0].VolumeOptions.NoCopy {
		t.Fatal("the mount would copy image content into the volume")
	}

	rw := spec
	rw.ReadOnly = false
	rw.Image = amd64ID
	d = newFake()
	if err := With(context.Background(), d, rw, func(context.Context, string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	for _, o := range d.created {
		if o.HostConfig.Mounts[0].ReadOnly {
			t.Fatal("a write helper mounted the volume read-only")
		}
		if o.Config.Image != amd64ID {
			t.Fatalf("the resolved image was not used: %s", o.Config.Image)
		}
	}
}

// TestResolveAcceptsALoadedImageByID: the pinned reference, a pinned image ID (what docker load
// keeps), or the tag whose ID is pinned are all used without a pull; a tag with another ID is
// not trusted; nothing local and no registry is ErrImageUnavailable.
func TestResolveAcceptsALoadedImageByID(t *testing.T) {
	cases := []struct {
		name    string
		images  map[string]string
		pullErr error
		want    string
		pulls   int
		err     error
	}{
		{"pinned reference", map[string]string{Image: amd64ID}, nil, Image, 0, nil},
		{"loaded, found by ID", map[string]string{amd64ID: amd64ID}, nil, amd64ID, 0, nil},
		// Found by the smoke test: Docker's containerd image store gives a single-platform load
		// the platform manifest's digest as its ID, not the config digest.
		{"loaded into the containerd store", map[string]string{amd64Manifest: amd64Manifest}, nil, amd64Manifest, 0, nil},
		{"loaded under its tag", map[string]string{Tag: amd64ID}, nil, amd64ID, 0, nil},
		{"tag with another ID", map[string]string{Tag: "sha256:" + strings.Repeat("0", 64)}, errors.New("offline"), "", 1, ErrImageUnavailable},
		{"nothing, offline", map[string]string{}, errors.New("dial tcp: lookup registry-1.docker.io: no such host"), "", 1, ErrImageUnavailable},
		{"nothing, online", map[string]string{}, nil, Image, 1, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := newFake()
			d.images, d.pullErr = c.images, c.pullErr
			got, err := Resolve(context.Background(), d)
			if !errors.Is(err, c.err) || (c.err == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, c.err)
			}
			if got != c.want || len(d.pulls) != c.pulls {
				t.Fatalf("resolved %q with %d pulls; want %q with %d", got, len(d.pulls), c.want, c.pulls)
			}
		})
	}
	if !strings.Contains(Image, "@sha256:") {
		t.Fatal("the helper image is not pinned by digest")
	}
}

func frame(stream byte, s string) []byte {
	h := make([]byte, 8)
	h[0] = stream
	binary.BigEndian.PutUint32(h[4:], uint32(len(s)))
	return append(h, s...)
}

// TestRunStartsWaitsAndRemoves: a command helper is started, its exit code and its demultiplexed
// output returned, and it is removed afterwards.
func TestRunStartsWaitsAndRemoves(t *testing.T) {
	d := newFake()
	d.exitCode = 3
	d.logs = append(frame(1, "moved\n"), frame(2, "rm: can't remove 'x'\n")...)
	rw := spec
	rw.ReadOnly = false
	code, out, err := Run(context.Background(), d, rw, []string{"rm", "-rf", "--", "/v/x"})
	if err != nil {
		t.Fatal(err)
	}
	if code != 3 || len(d.started) != 1 || len(d.removed) != 1 {
		t.Fatalf("code %d, started %v, removed %v", code, d.started, d.removed)
	}
	if out != "moved\nrm: can't remove 'x'\n" {
		t.Fatalf("output %q still carries stream headers", out)
	}
	for _, o := range d.created {
		if strings.Join(o.Config.Cmd, " ") != "rm -rf -- /v/x" || len(o.Config.Entrypoint) != 0 {
			t.Fatalf("cmd = %v entrypoint = %v", o.Config.Cmd, o.Config.Entrypoint)
		}
	}
}

// TestSweepRemovesOnlyStaleHelpersOfItsPurpose is the janitor: a leftover older than maxAge goes,
// a fresh one and another purpose's helper stay.
func TestSweepRemovesOnlyStaleHelpersOfItsPurpose(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	d := newFake()
	d.listed = []container.Summary{
		{ID: "old", Created: now.Add(-2 * time.Hour).Unix(), Labels: map[string]string{Label: "volume-files"}},
		{ID: "fresh", Created: now.Add(-time.Minute).Unix(), Labels: map[string]string{Label: "volume-files"}},
		{ID: "other", Created: now.Add(-2 * time.Hour).Unix(), Labels: map[string]string{Label: "bind-cleanup"}},
		{ID: "app", Created: now.Add(-2 * time.Hour).Unix(), Labels: map[string]string{}},
	}
	n, err := Sweep(context.Background(), d, "volume-files", JanitorAge, now)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || len(d.removed) != 1 || d.removed[0] != "old" {
		t.Fatalf("swept %d, removed %v; want only old", n, d.removed)
	}
}

// TestToolSpecWidensOnlyWhatItAsksFor: a Spec that sets the tool fields gets a network, limits,
// an entrypoint, env and a working directory, while the zero Spec keeps the volume-browse
// profile (no network, 64 MiB, 16 pids, no entrypoint override).
func TestToolSpecWidensOnlyWhatItAsksFor(t *testing.T) {
	d := newFake()
	tool := Spec{Purpose: "buildpack", Volume: "v", Target: "/work", Network: "bridge", MemoryBytes: 1 << 30, PidsLimit: 256,
		Entrypoint: []string{"/railpack"}, Env: []string{"HOME=/work/home"}, WorkingDir: "/work", Tmpfs: map[string]string{"/tmp": "rw,size=64m"}}
	if _, _, err := Run(context.Background(), d, tool, []string{"prepare"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Run(context.Background(), d, spec, []string{"ls"}); err != nil {
		t.Fatal(err)
	}
	var wide, narrow client.ContainerCreateOptions
	for _, o := range d.created {
		if o.HostConfig.NetworkMode == "bridge" {
			wide = o
		} else {
			narrow = o
		}
	}
	if wide.HostConfig == nil || wide.HostConfig.Memory != 1<<30 || *wide.HostConfig.PidsLimit != 256 ||
		wide.Config.Entrypoint[0] != "/railpack" || wide.Config.Env[0] != "HOME=/work/home" || wide.Config.WorkingDir != "/work" || wide.HostConfig.Tmpfs["/tmp"] != "rw,size=64m" {
		t.Fatalf("tool spec not applied: %+v %+v", wide.HostConfig, wide.Config)
	}
	if narrow.HostConfig == nil || narrow.HostConfig.NetworkMode != "none" || narrow.HostConfig.Memory != 64<<20 ||
		*narrow.HostConfig.PidsLimit != 16 || len(narrow.Config.Entrypoint) != 0 {
		t.Fatalf("the zero Spec changed: %+v %+v", narrow.HostConfig, narrow.Config)
	}
}

// TestRunReturnsAtMostOutputBytes: the default cap is 4 KiB and a tool spec can raise it.
func TestRunReturnsAtMostOutputBytes(t *testing.T) {
	d := newFake()
	d.logs = bytes.Repeat([]byte("x"), 10<<10)
	_, out, err := Run(context.Background(), d, spec, []string{"ls"})
	if err != nil || len(out) != maxOutputBytes {
		t.Fatalf("default: %d bytes, %v", len(out), err)
	}
	wide := spec
	wide.OutputBytes = 64 << 10
	if _, out, err = Run(context.Background(), d, wide, []string{"ls"}); err != nil || len(out) != 10<<10 {
		t.Fatalf("raised: %d bytes, %v", len(out), err)
	}
}

// TestEnsureImagePullsOnlyWhatIsMissing: a present reference is used as is, an absent one is
// pulled once, and a failed pull names ErrImageUnavailable.
func TestEnsureImagePullsOnlyWhatIsMissing(t *testing.T) {
	d := newFake()
	d.images["tool@sha256:aa"] = "sha256:img"
	if err := EnsureImage(context.Background(), d, "tool@sha256:aa"); err != nil || len(d.pulls) != 0 {
		t.Fatalf("present image: %v pulls=%v", err, d.pulls)
	}
	if err := EnsureImage(context.Background(), d, "tool@sha256:bb"); err != nil || len(d.pulls) != 1 {
		t.Fatalf("absent image: %v pulls=%v", err, d.pulls)
	}
	d.pullErr = errors.New("offline")
	if err := EnsureImage(context.Background(), d, "tool@sha256:cc"); !errors.Is(err, ErrImageUnavailable) {
		t.Fatalf("failed pull: %v", err)
	}
}

// TestBindsAreReadOnlyUnlessMarkedWritable: a host bind is read-only by default, a spec with
// no volume mounts none, and only a bind marked Writable is read-write.
func TestBindsAreReadOnlyUnlessMarkedWritable(t *testing.T) {
	opts := createOptions(Spec{Purpose: "import", Binds: []Bind{
		{Source: "/opt/stacks", Target: "/src"},
		{Source: "/data/root/web", Target: "/dst", Writable: true},
	}}, nil)
	m := opts.HostConfig.Mounts
	if len(m) != 2 {
		t.Fatalf("want two bind mounts and no volume, got %+v", m)
	}
	if m[0].Type != mount.TypeBind || m[0].Source != "/opt/stacks" || !m[0].ReadOnly {
		t.Fatalf("the source bind must be read-only: %+v", m[0])
	}
	if m[1].ReadOnly || m[1].Target != "/dst" {
		t.Fatalf("only the writable bind is read-write: %+v", m[1])
	}
	vol := createOptions(spec, nil).HostConfig.Mounts
	if len(vol) != 1 || vol[0].Type != mount.TypeVolume {
		t.Fatalf("a volume spec keeps exactly its volume mount: %+v", vol)
	}
}
