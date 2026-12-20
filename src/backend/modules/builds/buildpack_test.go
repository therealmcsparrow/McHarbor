// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/api/types/volume"
	"github.com/moby/moby/client"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
)

// fakeBuildpackDocker is a builder's Docker daemon: it keeps images, scratch volumes and helper
// containers in memory, and "runs" a tool helper by calling tool with the volume's files.
type fakeBuildpackDocker struct {
	mu         sync.Mutex
	images     map[string]bool
	pulls      []string
	volumes    map[string]map[string][]byte
	removedVol []string
	// volMeta is what VolumeList reports; usedVolumes are the ones a container still mounts.
	volMeta     map[string]volume.Volume
	arch        string
	variant     string
	usedVolumes map[string]bool
	ctrs        map[string]client.ContainerCreateOptions
	order       []client.ContainerCreateOptions
	removed     int
	started     int
	builds      []client.ImageBuildOptions
	buildCtx    [][]byte
	buildBody   string
	// tool is the helper's behaviour: it may write files into the volume and returns exit and output.
	tool func(opts client.ContainerCreateOptions, vol map[string][]byte) (int64, string)
	exit map[string]int64
	logs map[string]string
}

func newFakeBP() *fakeBuildpackDocker {
	return &fakeBuildpackDocker{
		images: map[string]bool{helperctr.Image: true}, volumes: map[string]map[string][]byte{},
		ctrs: map[string]client.ContainerCreateOptions{}, exit: map[string]int64{}, logs: map[string]string{},
		volMeta: map[string]volume.Volume{}, usedVolumes: map[string]bool{},
	}
}

func (f *fakeBuildpackDocker) ImageInspect(_ context.Context, ref string, _ ...client.ImageInspectOption) (client.ImageInspectResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.images[ref] {
		arch := f.arch
		if arch == "" {
			arch = "amd64"
		}
		return client.ImageInspectResult{InspectResponse: image.InspectResponse{ID: "sha256:" + ref, Os: "linux", Architecture: arch, Variant: f.variant}}, nil
	}
	return client.ImageInspectResult{}, cerrdefs.ErrNotFound
}

type fakePull struct{ io.ReadCloser }

func (fakePull) JSONMessages(context.Context) iter.Seq2[jsonstream.Message, error] {
	return func(func(jsonstream.Message, error) bool) {}
}
func (fakePull) Wait(context.Context) error { return nil }

func (f *fakeBuildpackDocker) ImagePull(_ context.Context, ref string, _ client.ImagePullOptions) (client.ImagePullResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pulls = append(f.pulls, ref)
	f.images[ref] = true
	return fakePull{io.NopCloser(strings.NewReader(""))}, nil
}

func (f *fakeBuildpackDocker) ContainerCreate(_ context.Context, opts client.ContainerCreateOptions) (client.ContainerCreateResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := "c" + string(rune('a'+len(f.ctrs)))
	f.ctrs[id] = opts
	f.order = append(f.order, opts)
	return client.ContainerCreateResult{ID: id}, nil
}

func (f *fakeBuildpackDocker) volumeOf(id string) map[string][]byte {
	return f.volumes[f.ctrs[id].HostConfig.Mounts[0].Source]
}

func (f *fakeBuildpackDocker) ContainerStart(_ context.Context, id string, _ client.ContainerStartOptions) (client.ContainerStartResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started++
	opts := f.ctrs[id]
	exit, out := int64(0), ""
	if f.tool != nil {
		exit, out = f.tool(opts, f.volumeOf(id))
	}
	f.exit[id], f.logs[id] = exit, out
	return client.ContainerStartResult{}, nil
}

func (f *fakeBuildpackDocker) ContainerWait(_ context.Context, id string, _ client.ContainerWaitOptions) client.ContainerWaitResult {
	res := make(chan container.WaitResponse, 1)
	res <- container.WaitResponse{StatusCode: f.exit[id]}
	return client.ContainerWaitResult{Result: res, Error: make(chan error)}
}

func (f *fakeBuildpackDocker) ContainerLogs(_ context.Context, id string, _ client.ContainerLogsOptions) (client.ContainerLogsResult, error) {
	return io.NopCloser(strings.NewReader(f.logs[id])), nil
}

func (f *fakeBuildpackDocker) ContainerRemove(context.Context, string, client.ContainerRemoveOptions) (client.ContainerRemoveResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed++
	return client.ContainerRemoveResult{}, nil
}

func (f *fakeBuildpackDocker) ContainerList(_ context.Context, o client.ContainerListOptions) (client.ContainerListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []container.Summary
	for name := range o.Filters["volume"] {
		if f.usedVolumes[name] {
			out = append(out, container.Summary{ID: "user-of-" + name})
		}
	}
	return client.ContainerListResult{Items: out}, nil
}

func (f *fakeBuildpackDocker) VolumeList(_ context.Context, o client.VolumeListOptions) (client.VolumeListResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []volume.Volume
	for _, v := range f.volMeta {
		for want := range o.Filters["label"] {
			if k, val, _ := strings.Cut(want, "="); v.Labels[k] == val {
				out = append(out, v)
			}
		}
	}
	return client.VolumeListResult{Items: out}, nil
}

func (f *fakeBuildpackDocker) VolumeCreate(_ context.Context, o client.VolumeCreateOptions) (client.VolumeCreateResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.volumes[o.Name] = map[string][]byte{}
	f.volMeta[o.Name] = volume.Volume{Name: o.Name, Labels: o.Labels, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	return client.VolumeCreateResult{}, nil
}

func (f *fakeBuildpackDocker) VolumeRemove(_ context.Context, name string, _ client.VolumeRemoveOptions) (client.VolumeRemoveResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removedVol = append(f.removedVol, name)
	delete(f.volMeta, name)
	return client.VolumeRemoveResult{}, nil
}

func (f *fakeBuildpackDocker) CopyToContainer(_ context.Context, id string, o client.CopyToContainerOptions) (client.CopyToContainerResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	vol := f.volumeOf(id)
	rel := strings.TrimPrefix(strings.TrimPrefix(o.DestinationPath, buildpackWork), "/")
	tr := tar.NewReader(o.Content)
	for {
		h, err := tr.Next()
		if err != nil {
			return client.CopyToContainerResult{}, nil //nolint:nilerr // io.EOF ends the archive
		}
		if h.Typeflag == tar.TypeReg {
			body, _ := io.ReadAll(tr) //nolint:errcheck // an in-memory reader
			vol[path.Join(rel, h.Name)] = body
		}
	}
}

func (f *fakeBuildpackDocker) CopyFromContainer(_ context.Context, id string, o client.CopyFromContainerOptions) (client.CopyFromContainerResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rel := strings.TrimPrefix(strings.TrimPrefix(o.SourcePath, buildpackWork), "/")
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range f.volumeOf(id) {
		if strings.HasPrefix(name, rel+"/") {
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Size: int64(len(body)), Mode: 0o644}); err != nil {
				return client.CopyFromContainerResult{}, err
			}
			if _, err := tw.Write(body); err != nil {
				return client.CopyFromContainerResult{}, err
			}
		}
	}
	if err := tw.Close(); err != nil {
		return client.CopyFromContainerResult{}, err
	}
	return client.CopyFromContainerResult{Content: io.NopCloser(&buf)}, nil
}

func (f *fakeBuildpackDocker) ImageBuild(_ context.Context, r io.Reader, o client.ImageBuildOptions) (client.ImageBuildResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r) //nolint:errcheck // an in-memory reader
	f.builds = append(f.builds, o)
	f.buildCtx = append(f.buildCtx, body)
	for _, tag := range o.Tags {
		f.images[tag] = true
	}
	return client.ImageBuildResult{Body: io.NopCloser(strings.NewReader(f.buildBody))}, nil
}

func (f *fakeBuildpackDocker) ImagePush(context.Context, string, client.ImagePushOptions) (client.ImagePushResponse, error) {
	return nil, errors.New("the buildpack tests do not push")
}

func (f *fakeBuildpackDocker) BuildCachePrune(context.Context, client.BuildCachePruneOptions) (client.BuildCachePruneResult, error) {
	return client.BuildCachePruneResult{}, nil
}

func tarNames(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	out := map[string]string{}
	tr := tar.NewReader(bytes.NewReader(raw))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(tr) //nolint:errcheck // an in-memory reader
		out[h.Name] = string(body)
	}
}

func packDef(builder, repo, branch string) *storedDefinition {
	d := &storedDefinition{Definition: Definition{
		ID: "d1", Name: "app", RepoURL: repo, Ref: branch, Repository: "registry.example.com/team/app",
		Builder: builder, DockerfilePath: "Dockerfile", ContextPath: ".", TagTemplates: []string{"latest"},
		BuilderEnvironmentID: "env-builder", Push: false, Platforms: []string{},
	}}
	if builder == BuilderRailpack {
		// Railpack builds through buildx, which pushes, and its planner needs the network.
		d.Push, d.PlanNetwork = true, true
	}
	return d
}

// wire points svc at fake for helpers and builds, and at a recording buildx target for the
// BuildKit-frontend path, which it returns.
func wire(svc *Service, fake *fakeBuildpackDocker) *fakeTarget {
	target := &fakeTarget{result: &coreagent.BuildxPayload{Success: true, Digest: "sha256:built"}}
	svc.clients = func(_ context.Context, _ string) (builderClient, error) { return fake, nil }
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return target, nil }
	return target
}

func railpackTool(t *testing.T) func(client.ContainerCreateOptions, map[string][]byte) (int64, string) {
	return func(o client.ContainerCreateOptions, vol map[string][]byte) (int64, string) {
		if _, ok := vol["src/package.json"]; !ok {
			t.Errorf("the repository was not staged into src: %v", vol)
		}
		vol["out/railpack-plan.json"] = []byte(`{"steps":[{"name":"install"},{"name":"build"}],"deploy":{"startCommand":"npm start"}}`)
		vol["out/railpack-info.json"] = []byte(`{"success":true,"detectedProviders":["node"],
			"resolvedPackages":{"node":{"name":"node","resolvedVersion":"22.1.0"}}}`)
		return 0, ""
	}
}

// TestRailpackPlansOnAHelperThenBuildsWithTheFrontend: the pinned Railpack image runs as a helper
// on the builder with the repository staged in a scratch volume, its plan joins the context, and
// buildx builds it with the pinned frontend selected by BUILDKIT_SYNTAX, never the daemon API,
// on the builder's own platform. The log names the detected language.
func TestRailpackPlansOnAHelperThenBuildsWithTheFrontend(t *testing.T) {
	repoDir, branch := localRepo(t, map[string]string{"package.json": "{}"})
	svc, _ := newTestService(t)
	fake := newFakeBP()
	fake.tool = railpackTool(t)
	target := wire(svc, fake)
	logbuf := &runLog{}
	run := &Run{ID: "r-rp"}
	if err := svc.build(context.Background(), packDef(BuilderRailpack, repoDir, branch), run, logbuf); err != nil {
		t.Fatalf("build: %v", err)
	}
	var tool client.ContainerCreateOptions
	for _, o := range fake.order {
		if o.Config.Image == railpackImage {
			tool = o
		}
	}
	if tool.Config == nil || tool.Config.Entrypoint[0] != "/railpack" || tool.Config.Cmd[0] != "prepare" ||
		tool.HostConfig.NetworkMode != "bridge" || tool.HostConfig.Mounts[0].Source != "mcharbor-buildpack-r-rp" {
		t.Fatalf("railpack helper spec = %+v / %+v", tool.Config, tool.HostConfig)
	}
	if !strings.Contains(railpackImage, "@sha256:") || len(fake.pulls) != 1 || fake.pulls[0] != railpackImage {
		t.Fatalf("the image must be pinned by digest and pulled once: %v", fake.pulls)
	}
	if len(fake.builds) != 0 || target.runs != 1 {
		t.Fatalf("the daemon API built %d times, buildx %d; Railpack must only use buildx", len(fake.builds), target.runs)
	}
	p := target.got
	if p.Dockerfile != "railpack-plan.json" || p.BuildArgs["BUILDKIT_SYNTAX"] != railpackImage || !slices.Equal(p.Platforms, []string{"linux/amd64"}) || !p.Push {
		t.Fatalf("buildx payload = %+v", p)
	}
	files := tarNames(t, target.gotTar)
	if files["package.json"] != "{}" || !strings.Contains(files["railpack-plan.json"], `"build"`) {
		t.Fatalf("context = %v", files)
	}
	log, _ := logbuf.snapshot()
	for _, want := range []string{"Detected: node", "node@22.1.0", "Plan steps: install, build", "Start command: npm start"} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	if len(fake.removedVol) != 1 || fake.removed != len(fake.order) {
		t.Fatalf("leftovers: volumes %v, containers removed %d of %d", fake.removedVol, fake.removed, len(fake.order))
	}
}

// TestNixpacksBuildsItsHelperImageOnceThenFeedsTheGeneratedDockerfile: the first run builds the
// checksum-pinned helper image on the builder, the plan comes from `nixpacks build --out`, and the
// existing Dockerfile build runs the generated .nixpacks/Dockerfile. A second run reuses the image.
func TestNixpacksBuildsItsHelperImageOnceThenFeedsTheGeneratedDockerfile(t *testing.T) {
	repoDir, branch := localRepo(t, map[string]string{"package.json": "{}"})
	svc, _ := newTestService(t)
	fake := newFakeBP()
	fake.tool = func(o client.ContainerCreateOptions, vol map[string][]byte) (int64, string) {
		if o.Config.Cmd[1] == "plan" {
			return 0, "warning: something recoverable\n" + `{"providers":[],"variables":{"CI":"true","NIXPACKS_METADATA":"node","NODE_ENV":"production"}}`
		}
		vol["out/.nixpacks/Dockerfile"] = []byte("FROM ubuntu\nARG CI NIXPACKS_METADATA NODE_ENV\nCOPY . /app\n")
		vol["out/.nixpacks/build.sh"] = []byte("#!/bin/sh\n")
		return 0, "╔════════ Nixpacks v1.41.0 ═══════╗\n║ setup      │ nodejs_18, npm-9_x ║\n║ start      │ npm run start      ║\n╚═════════════════════════════════╝\n\nSaved output to:\n  /work/out\n"
	}
	wire(svc, fake)
	for i := 0; i < 2; i++ {
		logbuf := &runLog{}
		if err := svc.build(context.Background(), packDef(BuilderNixpacks, repoDir, branch), &Run{ID: "r-nx"}, logbuf); err != nil {
			t.Fatalf("build %d: %v", i, err)
		}
		log, _ := logbuf.snapshot()
		for _, want := range []string{"Detected: node", "║ setup      │ nodejs_18, npm-9_x ║", "║ start      │ npm run start      ║"} {
			if !strings.Contains(log, want) {
				t.Errorf("log lacks %q:\n%s", want, log)
			}
		}
	}
	// builds: helper image once, then the app twice.
	if len(fake.builds) != 3 {
		t.Fatalf("builds = %d, want helper image + 2 app builds", len(fake.builds))
	}
	toolDockerfile := tarNames(t, fake.buildCtx[0])["Dockerfile"]
	if !strings.Contains(toolDockerfile, "sha256sum -c") || !strings.Contains(toolDockerfile, "alpine:3.22@sha256:") ||
		!strings.Contains(toolDockerfile, "0f55de7874507b9cf7502113120bd96f2ab6979f78d10eaf2eb2ade9207b3af6") {
		t.Fatalf("the helper image is not pinned:\n%s", toolDockerfile)
	}
	app := fake.builds[1]
	if app.Dockerfile != ".nixpacks/Dockerfile" || app.Version != "" || app.BuildArgs["BUILDKIT_SYNTAX"] != nil {
		t.Fatalf("app build options = %+v", app)
	}
	// build --out leaves ARGs without values, so the plan's variables become ARG defaults in the
	// Dockerfile, not build arguments (which a buildx run would put into a process environment).
	if len(app.BuildArgs) != 0 {
		t.Fatalf("plan variables travelled as build arguments: %v", app.BuildArgs)
	}
	files := tarNames(t, fake.buildCtx[1])
	if !strings.Contains(files[".nixpacks/Dockerfile"], `ARG CI="true" NIXPACKS_METADATA="node" NODE_ENV="production"`) {
		t.Fatalf("the plan's variables are not ARG defaults:\n%s", files[".nixpacks/Dockerfile"])
	}
	if files["package.json"] != "{}" || !strings.HasPrefix(files[".nixpacks/Dockerfile"], "FROM ubuntu") || files[".nixpacks/build.sh"] == "" {
		t.Fatalf("context = %v", files)
	}
	for _, o := range fake.order {
		if o.Config.Image == nixpacksToolTag() && (o.HostConfig.NetworkMode != "none" || o.Config.Cmd[0] != "nixpacks" || (o.Config.Cmd[1] == "build" && !slices.Contains(o.Config.Cmd, "--no-cache"))) {
			t.Fatalf("nixpacks helper spec = %+v / %+v", o.Config, o.HostConfig)
		}
	}
}

// TestADockerfileBuildNeverStartsAHelper: existing definitions keep the old path exactly: no
// helper, no volume, the stored Dockerfile path on the daemon build.
func TestADockerfileBuildNeverStartsAHelper(t *testing.T) {
	repoDir, branch := localRepo(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	svc, _ := newTestService(t)
	fake := newFakeBP()
	wire(svc, fake)
	d := packDef(BuilderDockerfile, repoDir, branch)
	if err := svc.build(context.Background(), d, &Run{ID: "r-df"}, &runLog{}); err != nil {
		t.Fatalf("build: %v", err)
	}
	if len(fake.order) != 0 || len(fake.volumes) != 0 || len(fake.builds) != 1 {
		t.Fatalf("helper traffic for a Dockerfile build: %d containers, %d volumes", len(fake.order), len(fake.volumes))
	}
	if o := fake.builds[0]; o.Dockerfile != "Dockerfile" || o.Version != "" {
		t.Fatalf("build options = %+v", o)
	}
	d.Builder = ""
	fake.builds = nil
	if err := svc.build(context.Background(), d, &Run{ID: "r-df2"}, &runLog{}); err != nil || len(fake.order) != 0 || len(fake.builds) != 1 {
		t.Fatalf("an empty builder is a Dockerfile build: %v", err)
	}
}

// TestABuilderFailureCarriesTheBuildersOwnMessage: a non-zero exit fails the build with the
// tool's output (Railpack: its own error logs), and the scratch volume still goes.
func TestABuilderFailureCarriesTheBuildersOwnMessage(t *testing.T) {
	repoDir, branch := localRepo(t, map[string]string{"README.md": "x"})
	svc, _ := newTestService(t)
	fake := newFakeBP()
	wire(svc, fake)

	fake.tool = func(_ client.ContainerCreateOptions, vol map[string][]byte) (int64, string) {
		vol["out/railpack-info.json"] = []byte(`{"success":false,"logs":[{"level":"error","msg":"No start command detected"},{"level":"info","msg":"noise"}]}`)
		return 1, "stdout noise"
	}
	err := svc.build(context.Background(), packDef(BuilderRailpack, repoDir, branch), &Run{ID: "r-f1"}, &runLog{})
	if !errors.Is(err, ErrBuildpackFailed) || !strings.Contains(err.Error(), "No start command detected") || strings.Contains(err.Error(), "noise") {
		t.Fatalf("railpack failure = %v", err)
	}
	if len(fake.removedVol) != 1 || len(fake.builds) != 0 {
		t.Fatalf("after a failed plan: volumes removed %v, builds %d", fake.removedVol, len(fake.builds))
	}

	fake = newFakeBP()
	wire(svc, fake)
	fake.tool = func(client.ContainerCreateOptions, map[string][]byte) (int64, string) {
		return 1, "Error: Nixpacks was unable to generate a build plan for this app."
	}
	err = svc.build(context.Background(), packDef(BuilderNixpacks, repoDir, branch), &Run{ID: "r-f2"}, &runLog{})
	if !errors.Is(err, ErrBuildpackFailed) || !strings.Contains(err.Error(), "Nixpacks was unable to generate a build plan") {
		t.Fatalf("nixpacks failure = %v", err)
	}
}

// TestRailpackRetriesATransientFailureOnce: exit 75 is Railpack's "retry me"; a second 75 is final.
func TestRailpackRetriesATransientFailureOnce(t *testing.T) {
	repoDir, branch := localRepo(t, map[string]string{"package.json": "{}"})
	svc, _ := newTestService(t)
	fake := newFakeBP()
	calls := 0
	ok := railpackTool(t)
	fake.tool = func(o client.ContainerCreateOptions, vol map[string][]byte) (int64, string) {
		calls++
		if calls == 1 {
			return 75, "downloading mise failed"
		}
		return ok(o, vol)
	}
	wire(svc, fake)
	logbuf := &runLog{}
	if err := svc.build(context.Background(), packDef(BuilderRailpack, repoDir, branch), &Run{ID: "r-75"}, logbuf); err != nil || calls != 2 {
		t.Fatalf("calls %d, err %v", calls, err)
	}
	fake.tool = func(client.ContainerCreateOptions, map[string][]byte) (int64, string) {
		calls++
		return 75, "still down"
	}
	calls = 0
	if err := svc.build(context.Background(), packDef(BuilderRailpack, repoDir, branch), &Run{ID: "r-75b"}, &runLog{}); !errors.Is(err, ErrBuildpackFailed) || calls != 2 {
		t.Fatalf("second transient: calls %d, err %v", calls, err)
	}
}

// TestTheJanitorRemovesOnlyOurStaleUnusedScratchVolumes: a labelled mcharbor-buildpack-* volume
// older than an hour that no container mounts goes; a young one, a mounted one, an unlabelled
// one and a foreign name all stay, and a plan step runs the sweep before it makes its own volume.
func TestTheJanitorRemovesOnlyOurStaleUnusedScratchVolumes(t *testing.T) {
	svc, _ := newTestService(t)
	fake := newFakeBP()
	now := time.Now().UTC()
	ours := map[string]string{helperctr.Label: buildpackPurpose}
	add := func(name string, age time.Duration, labels map[string]string) {
		fake.volMeta[name] = volume.Volume{Name: name, Labels: labels, CreatedAt: now.Add(-age).Format(time.RFC3339Nano)}
	}
	add("mcharbor-buildpack-stale", 2*time.Hour, ours)
	add("mcharbor-buildpack-young", 10*time.Minute, ours)
	add("mcharbor-buildpack-mounted", 3*time.Hour, ours)
	add("mcharbor-buildpack-unlabelled", 3*time.Hour, map[string]string{})
	add("other-volume", 3*time.Hour, ours)
	fake.usedVolumes["mcharbor-buildpack-mounted"] = true
	if n := svc.sweepBuildpackVolumes(context.Background(), fake, now); n != 1 || len(fake.removedVol) != 1 || fake.removedVol[0] != "mcharbor-buildpack-stale" {
		t.Fatalf("removed %d: %v", n, fake.removedVol)
	}

	fake.volMeta["mcharbor-buildpack-stale2"] = volume.Volume{Name: "mcharbor-buildpack-stale2", Labels: ours, CreatedAt: now.Add(-5 * time.Hour).Format(time.RFC3339Nano)}
	repoDir, branch := localRepo(t, map[string]string{"package.json": "{}"})
	fake.tool = railpackTool(t)
	wire(svc, fake)
	if err := svc.build(context.Background(), packDef(BuilderRailpack, repoDir, branch), &Run{ID: "r-sweep"}, &runLog{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(fake.removedVol, "mcharbor-buildpack-stale2") || !slices.Contains(fake.removedVol, "mcharbor-buildpack-r-sweep") {
		t.Fatalf("removed = %v", fake.removedVol)
	}
}

// TestTheNixpacksHelperImageFindsTheBinaryWhateverItsArchiveMemberIsCalled: a tarball that names
// the member `nixpacks` or `./nixpacks` both install, because the Dockerfile locates the file.
func TestTheNixpacksHelperImageFindsTheBinaryWhateverItsArchiveMemberIsCalled(t *testing.T) {
	if !strings.Contains(nixpacksDockerfile, `find /tmp/nx -type f -name nixpacks`) || strings.Contains(nixpacksDockerfile, "-C /usr/local/bin nixpacks") {
		t.Fatalf("the Dockerfile still names the archive member:\n%s", nixpacksDockerfile)
	}
}

// TestAHostilePlanNeverReachesTheDockerProcessEnvironment: a repository can make `nixpacks plan`
// print any variable. Reserved names (DOCKER_HOST, PATH, LD_PRELOAD), invalid names, unsafe values
// and non-strings are dropped and named in the log; the safe ones become ARG defaults in the
// Dockerfile; none is a build argument on either build route, so none reaches buildxEnv.
func TestAHostilePlanNeverReachesTheDockerProcessEnvironment(t *testing.T) {
	repoDir, branch := localRepo(t, map[string]string{"package.json": "{}"})
	plan := `{"variables":{"DOCKER_HOST":"tcp://evil:2375","LD_PRELOAD":"/tmp/x.so","PATH":"/tmp/bin","HTTPS_PROXY":"http://evil",` +
		`"bad name":"x","EVIL":"a b $(id)","COUNT":3,"NODE_ENV":"production","NIXPACKS_METADATA":"node"}}`
	for _, platforms := range [][]string{nil, {"linux/amd64", "linux/arm64"}} {
		svc, _ := newTestService(t)
		fake := newFakeBP()
		target := wire(svc, fake)
		fake.tool = func(o client.ContainerCreateOptions, vol map[string][]byte) (int64, string) {
			if o.Config.Cmd[1] == "plan" {
				return 0, plan
			}
			vol["out/.nixpacks/Dockerfile"] = []byte("FROM ubuntu\nARG DOCKER_HOST PATH NODE_ENV NIXPACKS_METADATA EVIL\n")
			return 0, ""
		}
		d := packDef(BuilderNixpacks, repoDir, branch)
		d.Platforms, d.Push = platforms, len(platforms) > 1
		logbuf := &runLog{}
		if err := svc.build(context.Background(), d, &Run{ID: "r-hostile"}, logbuf); err != nil {
			t.Fatalf("%v: %v", platforms, err)
		}
		var dockerfile string
		if len(platforms) > 1 {
			if len(target.got.BuildArgs) != 0 {
				t.Fatalf("buildx payload carries plan variables: %v", target.got.BuildArgs)
			}
			dockerfile = tarNames(t, target.gotTar)[".nixpacks/Dockerfile"]
		} else {
			if len(fake.builds[len(fake.builds)-1].BuildArgs) != 0 {
				t.Fatalf("classic build carries plan variables: %v", fake.builds[len(fake.builds)-1].BuildArgs)
			}
			dockerfile = tarNames(t, fake.buildCtx[len(fake.buildCtx)-1])[".nixpacks/Dockerfile"]
		}
		if !strings.Contains(dockerfile, `ARG DOCKER_HOST PATH NODE_ENV="production" NIXPACKS_METADATA="node" EVIL`) {
			t.Fatalf("Dockerfile:\n%s", dockerfile)
		}
		log, _ := logbuf.snapshot()
		if !strings.Contains(log, "Ignored plan variables that are not safe build arguments: COUNT, DOCKER_HOST, EVIL, HTTPS_PROXY, LD_PRELOAD, PATH, bad name") {
			t.Fatalf("log:\n%s", log)
		}
	}
}

// TestBuildxEnvNeverCarriesAReservedBuildArgument: user build arguments do reach the docker
// process environment on the buildx routes, by design (argv would show a secret in ps), so a
// reserved name is refused when saving a Railpack or multi-platform definition and again when the
// run starts, for a definition stored before.
func TestBuildxEnvNeverCarriesAReservedBuildArgument(t *testing.T) {
	in := validInput()
	in.Builder, in.PlanNetwork = BuilderRailpack, true
	in.BuildArgs = map[string]string{"DOCKER_HOST": "tcp://evil:2375"}
	if _, err := normalize(in); !errors.Is(err, ErrInvalidArg) {
		t.Fatalf("railpack with a reserved argument: %v", err)
	}
	in.Builder = BuilderDockerfile
	if _, err := normalize(in); err != nil {
		t.Fatalf("a classic build never uses the process environment: %v", err)
	}
	svc, _ := newTestService(t)
	target := &fakeTarget{result: &coreagent.BuildxPayload{Success: true}}
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return target, nil }
	d := storedMulti()
	err := svc.buildMulti(context.Background(), d, &Run{ID: "r"}, &runLog{}, buildxJob{args: map[string]string{"LD_PRELOAD": "/x.so"}})
	if !errors.Is(err, ErrInvalidArg) || target.runs != 0 {
		t.Fatalf("buildMulti let a reserved argument through: err=%v runs=%d", err, target.runs)
	}
	env := buildxEnv([]string{"PATH=/usr/bin"}, "/cfg", "/bx", map[string]string{"NPM_TOKEN": "t"})
	if !slices.Contains(env, "NPM_TOKEN=t") || !slices.Contains(env, "PATH=/usr/bin") {
		t.Fatalf("env = %v", env)
	}
}

// TestRailpackPlatformIsTheBuildersWithDefaultVariantsDropped: an image reporting arm64/v8 or
// amd64/v1 is the builder's arm64 or amd64, and passes the builder's own platform list.
func TestRailpackPlatformIsTheBuildersWithDefaultVariantsDropped(t *testing.T) {
	for _, tc := range []struct{ os, arch, variant, want string }{
		{"linux", "arm64", "v8", "linux/arm64"}, {"linux", "amd64", "v1", "linux/amd64"}, {"linux", "arm64", "", "linux/arm64"},
		{"linux", "arm", "v7", "linux/arm/v7"}, {"linux", "amd64", "v3", "linux/amd64/v3"},
	} {
		if got := normalizePlatform(tc.os, tc.arch, tc.variant); got != tc.want {
			t.Errorf("%s/%s/%s = %q, want %q", tc.os, tc.arch, tc.variant, got, tc.want)
		}
	}
	repoDir, branch := localRepo(t, map[string]string{"package.json": "{}"})
	svc, _ := newTestService(t)
	fake := newFakeBP()
	fake.arch, fake.variant = "arm64", "v8"
	fake.tool = railpackTool(t)
	target := wire(svc, fake)
	if err := svc.build(context.Background(), packDef(BuilderRailpack, repoDir, branch), &Run{ID: "r-arm"}, &runLog{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(target.got.Platforms, []string{"linux/arm64"}) {
		t.Fatalf("platforms = %v", target.got.Platforms)
	}
}

// TestRailpackWithoutBuildxOnTheBuilderHasItsOwnMessage: a builder that cannot run docker buildx is
// refused for Railpack with Railpack's code, while several platforms keep the multi-platform one.
func TestRailpackWithoutBuildxOnTheBuilderHasItsOwnMessage(t *testing.T) {
	svc, _ := newTestService(t)
	if _, err := svc.FlagBuilder(context.Background(), "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) {
		return &fakeTarget{readyErr: fmt.Errorf("%w: the agent has no buildx", ErrMultiPlatformUnsupported)}, nil
	}
	rp := validInput()
	rp.Builder, rp.PlanNetwork = BuilderRailpack, true
	_, err := svc.Create(context.Background(), rp, "u", "admin")
	if code, ok := codeFor(err); !ok || code != ErrBuildRailpackNeedsBuildx {
		t.Fatalf("railpack: %v (%q)", err, code)
	}
	multi := validInput()
	multi.Platforms = []string{"linux/amd64", "linux/arm64"}
	_, err = svc.Create(context.Background(), multi, "u", "admin")
	if code, ok := codeFor(err); !ok || code != ErrBuildMultiPlatformUnsupported {
		t.Fatalf("multi-platform: %v (%q)", err, code)
	}
}

// TestGeneratedFilesStayInsideTheContext: a helper that returns a path climbing out, or too much
// data, is refused rather than written into the build context.
func TestGeneratedFilesStayInsideTheContext(t *testing.T) {
	fake := newFakeBP()
	fake.volumes["v"] = map[string][]byte{"out/../../etc/passwd": []byte("x")}
	spec := helperctr.Spec{Purpose: buildpackPurpose, Volume: "v", Target: buildpackWork, ReadOnly: true}
	if _, err := readGenerated(context.Background(), fake, spec); !errors.Is(err, ErrContextEscape) {
		t.Fatalf("escaping name: %v", err)
	}
	fake.volumes["v"] = map[string][]byte{"out/big": make([]byte, maxGeneratedBytes+1)}
	if _, err := readGenerated(context.Background(), fake, spec); !errors.Is(err, ErrContextTooLarge) {
		t.Fatalf("oversize output: %v", err)
	}
}

// TestWithGeneratedReplacesARepositoryFileOfTheSameName: a committed railpack-plan.json must not
// make the context refuse a duplicate name; the generated plan wins.
func TestWithGeneratedReplacesARepositoryFileOfTheSameName(t *testing.T) {
	files := []treeFile{generatedFile("a.txt", []byte("a")), generatedFile("railpack-plan.json", []byte("old"))}
	got := withGenerated(files, []treeFile{generatedFile("railpack-plan.json", []byte("new"))})
	if len(got) != 2 {
		t.Fatalf("files = %d", len(got))
	}
	r, err := got[1].open()
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(r)
	if err != nil || string(body) != "new" {
		t.Fatalf("plan = %q, %v", body, err)
	}
	if err := checkContextNames(got); err != nil {
		t.Fatal(err)
	}
}

// TestPlanningNetworkFollowsTheDefinition: both tools plan with no network unless the definition
// allows it, because they read repository-controlled input.
func TestPlanningNetworkFollowsTheDefinition(t *testing.T) {
	repoDir, branch := localRepo(t, map[string]string{"package.json": "{}"})
	for _, tc := range []struct {
		builder string
		allow   bool
		want    string
	}{{BuilderRailpack, false, "none"}, {BuilderRailpack, true, "bridge"}, {BuilderNixpacks, false, "none"}, {BuilderNixpacks, true, "bridge"}} {
		svc, _ := newTestService(t)
		fake := newFakeBP()
		wire(svc, fake)
		fake.tool = func(o client.ContainerCreateOptions, vol map[string][]byte) (int64, string) {
			vol["out/.nixpacks/Dockerfile"] = []byte("FROM ubuntu\n")
			return railpackTool(t)(o, vol)
		}
		d := packDef(tc.builder, repoDir, branch)
		d.PlanNetwork = tc.allow
		if err := svc.build(context.Background(), d, &Run{ID: "r-net"}, &runLog{}); err != nil {
			t.Fatalf("%s: %v", tc.builder, err)
		}
		for _, o := range fake.order {
			if (o.Config.Image == railpackImage || o.Config.Image == nixpacksToolTag()) && string(o.HostConfig.NetworkMode) != tc.want {
				t.Fatalf("%s allow=%v: network %q, want %q", tc.builder, tc.allow, o.HostConfig.NetworkMode, tc.want)
			}
		}
	}
}

// fakeAgentTarget is a recording target that says it runs on an agent; syntaxErr is what its
// BUILDKIT_SYNTAX readiness answers (nil for an agent new enough).
type fakeAgentTarget struct {
	*fakeTarget
	syntaxErr error
}

func (f fakeAgentTarget) syntaxReady() error { return f.syntaxErr }

// oldAgent is an agent target below coreagent.BuildxSyntaxMinBuild.
func oldAgent() fakeAgentTarget {
	return fakeAgentTarget{&fakeTarget{}, fmt.Errorf("%w: %w", ErrRailpackNeedsNewerAgent, coreagent.ErrBuildxSyntaxUnsupported)}
}

// TestRailpackOnAnOldAgentBuilderIsRefusedBeforeAnythingRuns: an agent that predates the
// BUILDKIT_SYNTAX exception would refuse the frontend argument, so the run stops before it
// stages a volume or starts a helper, with a message that says why.
func TestRailpackOnAnOldAgentBuilderIsRefusedBeforeAnythingRuns(t *testing.T) {
	repoDir, branch := localRepo(t, map[string]string{"package.json": "{}"})
	svc, _ := newTestService(t)
	fake := newFakeBP()
	wire(svc, fake)
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return oldAgent(), nil }
	err := svc.build(context.Background(), packDef(BuilderRailpack, repoDir, branch), &Run{ID: "r-ag"}, &runLog{})
	if !errors.Is(err, ErrRailpackNeedsNewerAgent) {
		t.Fatalf("err = %v", err)
	}
	if len(fake.order) != 0 || len(fake.volumes) != 0 {
		t.Fatalf("helpers ran before the refusal: %d containers, %d volumes", len(fake.order), len(fake.volumes))
	}
}

// TestRailpackRunsOnANewAgentBuilder: an agent that accepts BUILDKIT_SYNTAX builds Railpack like
// a local builder, and the payload carries exactly the frontend the agent allows.
func TestRailpackRunsOnANewAgentBuilder(t *testing.T) {
	repoDir, branch := localRepo(t, map[string]string{"package.json": "{}"})
	svc, _ := newTestService(t)
	fake := newFakeBP()
	fake.tool = railpackTool(t)
	target := wire(svc, fake)
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) {
		return fakeAgentTarget{fakeTarget: target}, nil
	}
	if err := svc.build(context.Background(), packDef(BuilderRailpack, repoDir, branch), &Run{ID: "r-ag2"}, &runLog{}); err != nil {
		t.Fatalf("build on a new agent: %v", err)
	}
	if target.runs != 1 || target.got.BuildArgs[coreagent.BuildxSyntaxArg] != coreagent.RailpackFrontendImage {
		t.Fatalf("runs = %d, payload args = %v", target.runs, target.got.BuildArgs)
	}
}
