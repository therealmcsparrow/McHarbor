// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/build"
	"github.com/moby/moby/client"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
)

const (
	smokeRepository = "mcharbor-smoke-buildpack"
	smokeRegistry   = "mcharbor-smoke-registry"
	smokeNetwork    = "mcharbor-smoke-net"
	smokeBuilder    = "mcharbor-smoke-builder"
)

// TestSmokeBuildpacksAgainstTheLocalDocker runs the buildpack paths through the real service code
// against the Docker daemon the environment points at. It is opt-in (MCHARBOR_SMOKE_DOCKER=1),
// creates only images tagged mcharbor-smoke-buildpack:* and labelled scratch volumes, and removes
// every image it brought to the daemon at the end. It never prunes and never forces a removal.
// MCHARBOR_SMOKE_BUILDX=1 adds the real docker buildx build of a Railpack plan, which also starts a
// local registry container, a network and a buildx builder, all named mcharbor-smoke-* and removed.
func TestSmokeBuildpacksAgainstTheLocalDocker(t *testing.T) {
	if os.Getenv("MCHARBOR_SMOKE_DOCKER") != "1" {
		t.Skip("set MCHARBOR_SMOKE_DOCKER=1 to run against a real Docker daemon")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Minute)
	defer cancel()
	cli, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Ping(ctx, client.PingOptions{}); err != nil {
		t.Fatalf("no Docker daemon: %v", err)
	}
	images := newSmokeTracker(ctx, cli)
	t.Cleanup(func() { images.remove(t) })

	svc, _ := newTestService(t)
	svc.clients = func(context.Context, string) (builderClient, error) { return cli, nil }
	stub := &fakeTarget{result: &coreagent.BuildxPayload{Success: true, Digest: "sha256:stub"}}
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return stub, nil }
	node := map[string]string{
		"package.json": `{"name":"smoke","version":"1.0.0","scripts":{"start":"node index.js"}}`,
		"index.js":     "console.log('smoke ok');\n",
	}

	run := func(t *testing.T, id, builder string, files map[string]string, tag string, mutate func(*storedDefinition)) (*Run, string, error) {
		t.Helper()
		repoDir, branch := localRepo(t, files)
		d := packDef(builder, repoDir, branch)
		d.Repository, d.TagTemplates = smokeRepository, []string{tag}
		if mutate != nil {
			mutate(d)
		}
		r := &Run{ID: id}
		logbuf := &runLog{}
		err := svc.build(ctx, d, r, logbuf)
		text, _ := logbuf.snapshot()
		tail := text
		if len(tail) > 3000 {
			tail = "..." + tail[len(tail)-3000:]
		}
		t.Logf("run %s log (tail):\n%s", id, tail)
		return r, text, err
	}
	mustImage := func(t *testing.T, r *Run) {
		t.Helper()
		if len(r.ImageRefs) != 1 || !strings.HasPrefix(r.ImageRefs[0], smokeRepository+":") {
			t.Fatalf("image refs = %v", r.ImageRefs)
		}
		if _, err := cli.ImageInspect(ctx, r.ImageRefs[0]); err != nil {
			t.Fatalf("the built image is not on the daemon: %v", err)
		}
	}
	noScratch := func(t *testing.T) {
		t.Helper()
		res, err := cli.VolumeList(ctx, client.VolumeListOptions{Filters: make(client.Filters).Add("label", helperctr.Label+"="+buildpackPurpose)})
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range res.Items {
			if strings.HasPrefix(v.Name, buildpackVolumePrefix+"smoke-") {
				t.Fatalf("scratch volume %s was left behind", v.Name)
			}
		}
	}

	t.Run("c existing Dockerfile definition still builds", func(t *testing.T) {
		r, _, err := run(t, "smoke-df", BuilderDockerfile, map[string]string{"Dockerfile": "FROM " + helperctr.Image + "\nCMD [\"echo\",\"ok\"]\n"}, "dockerfile", nil)
		if err != nil {
			t.Fatal(err)
		}
		mustImage(t, r)
	})

	t.Run("a nixpacks helper image, offline plan, generated Dockerfile builds", func(t *testing.T) {
		const basePrefix = "ghcr.io/railwayapp/nixpacks:"
		baseBefore := images.tags(ctx, basePrefix)
		r, log, err := run(t, "smoke-nx", BuilderNixpacks, node, "nixpacks", nil)
		for tag := range images.tags(ctx, basePrefix) {
			if !baseBefore[tag] {
				images.adopt(tag, false)
			}
		}
		if err != nil {
			t.Fatal(err)
		}
		mustImage(t, r)
		if !strings.Contains(log, "Detected: node") {
			t.Fatalf("no detection in the log")
		}
		if _, err := cli.ImageInspect(ctx, nixpacksToolTag()); err != nil {
			t.Fatalf("the helper image %s is missing: %v", nixpacksToolTag(), err)
		}
		noScratch(t)
	})

	t.Run("b railpack prepare with network none", func(t *testing.T) {
		_, _, err := run(t, "smoke-rp-offline", BuilderRailpack, node, "railpack-offline", func(d *storedDefinition) { d.PlanNetwork = false })
		// Recorded, not asserted: the answer decides whether the planning network may default off.
		t.Logf("RAILPACK PREPARE WITH NETWORK NONE: err=%v", err)
		if err == nil {
			t.Log("Railpack planned offline")
		}
		noScratch(t)
	})

	t.Run("b railpack prepare with network hands buildx its plan", func(t *testing.T) {
		stub.runs = 0
		_, log, err := run(t, "smoke-rp-plan", BuilderRailpack, node, "railpack-plan", nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(log, "Detected: node") || stub.runs != 1 || stub.got.Dockerfile != "railpack-plan.json" || stub.got.BuildArgs[buildkitSyntaxArg] != railpackImage {
			t.Fatalf("buildx payload = %+v", stub.got)
		}
		t.Logf("buildx payload platforms=%v args=%v", stub.got.Platforms, stub.got.BuildArgs)
		noScratch(t)
	})

	t.Run("b the daemon API cannot run BuildKit without a client session", func(t *testing.T) {
		tar := writeTestTar(t, map[string]string{"Dockerfile": "FROM " + helperctr.Image + "\nCMD [\"echo\",\"ok\"]\n"})
		f, err := os.Open(tar) //nolint:gosec // a fixture written above
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }() //nolint:errcheck // a read-only fixture
		res, err := cli.ImageBuild(ctx, f, client.ImageBuildOptions{Version: build.BuilderBuildKit, Tags: []string{smokeRepository + ":bk-probe"}, Remove: true})
		if err != nil {
			t.Logf("BUILDKIT VERSION 2 THROUGH /build: %v", err)
			return
		}
		_, err = streamProgress(res.Body, &runLog{})
		t.Logf("BUILDKIT VERSION 2 THROUGH /build (a pinned local image only): err=%v", err)
	})

	t.Run("d a failing plan removes its scratch volume and carries the tool's message", func(t *testing.T) {
		_, _, err := run(t, "smoke-fail", BuilderNixpacks, map[string]string{"README.md": "nothing to detect\n"}, "fail", nil)
		if !errors.Is(err, ErrBuildpackFailed) {
			t.Fatalf("err = %v", err)
		}
		t.Logf("failure text: %v", err)
		noScratch(t)
	})

	t.Run("e a stale scratch volume is swept", func(t *testing.T) {
		if _, err := cli.VolumeCreate(ctx, client.VolumeCreateOptions{Name: buildpackVolumePrefix + "smoke-stale", Labels: map[string]string{helperctr.Label: buildpackPurpose}}); err != nil {
			t.Fatal(err)
		}
		n := svc.sweepBuildpackVolumes(ctx, cli, time.Now().Add(2*time.Hour))
		if n < 1 {
			t.Fatalf("swept %d volumes", n)
		}
		noScratch(t)
	})

	t.Run("b railpack through real docker buildx to a local registry", func(t *testing.T) {
		if os.Getenv("MCHARBOR_SMOKE_BUILDX") != "1" {
			t.Skip("set MCHARBOR_SMOKE_BUILDX=1 to run the real buildx build")
		}
		host := os.Getenv("DOCKER_HOST")
		if host == "" {
			host = "npipe:////./pipe/docker_engine"
		}
		cfg := t.TempDir()
		docker := func(args ...string) error {
			cmd := exec.CommandContext(ctx, "docker", args...) //nolint:gosec // G204: fixed binary, fixed smoke-test argv
			// The builder endpoint must be the host itself, not a named docker context, because the
			// service's own buildx runs with DOCKER_HOST and no contexts.
			cmd.Env = append(os.Environ(), "BUILDX_CONFIG="+cfg, "DOCKER_HOST="+host)
			out, err := cmd.CombinedOutput()
			t.Logf("docker %s: %s", strings.Join(args, " "), strings.TrimSpace(string(out)))
			return err
		}
		t.Cleanup(func() {
			_ = docker("buildx", "rm", "-f", smokeBuilder) //nolint:errcheck // best-effort cleanup of the builder this test created
			_ = docker("rm", "-f", smokeRegistry)          //nolint:errcheck // best-effort cleanup of the registry this test created
			_ = docker("network", "rm", smokeNetwork)      //nolint:errcheck // best-effort cleanup of the network this test created
		})
		if err := docker("network", "create", smokeNetwork); err != nil {
			t.Fatal(err)
		}
		if err := docker("run", "-d", "--name", smokeRegistry, "--network", smokeNetwork, "registry:2"); err != nil {
			t.Fatal(err)
		}
		toml := filepath.Join(cfg, "buildkitd.toml")
		if err := os.WriteFile(toml, []byte("[registry.\""+smokeRegistry+":5000\"]\n  http = true\n  insecure = true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := docker("buildx", "create", "--name", smokeBuilder, "--driver", "docker-container",
			"--driver-opt", "network="+smokeNetwork, "--buildkitd-config", toml); err != nil {
			t.Fatal(err)
		}
		logged := func(ctx context.Context, args, env []string, stdin io.Reader, out io.Writer) error {
			var buf bytes.Buffer
			err := execDocker(ctx, args, env, stdin, io.MultiWriter(&buf, out))
			if len(args) > 2 && args[1] == "inspect" {
				t.Logf("docker %s -> err=%v\n%s", strings.Join(args, " "), err, buf.String())
			}
			return err
		}
		// Started up front: ensureBuilder reads an inactive builder as missing and then fails to
		// create it again (found by this test, in code older than the buildpacks).
		if err := docker("buildx", "inspect", "--bootstrap", smokeBuilder); err != nil {
			t.Fatal(err)
		}
		local := &localBuildx{dockerHost: host, buildxConfig: cfg, docker: logged, builder: smokeBuilder}
		svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return local, nil }
		r, _, err := run(t, "smoke-rp-buildx", BuilderRailpack, node, "railpack-buildx", func(d *storedDefinition) {
			d.Repository = smokeRegistry + ":5000/smoke/railpack"
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("pushed digest %s refs %v", r.ImageDigest, r.ImageRefs)
		if r.ImageDigest == "" {
			t.Fatal("no digest")
		}
	})
}

// smokeTracker remembers which of the images this test can bring to the daemon were already there,
// so cleanup removes only those it added and names, by exact reference, nothing else.
type smokeTracker struct {
	cli     *client.Client
	present map[string]bool
	extra   []string
}

// smokeCandidates are the exact references the buildpack paths pull or build; the Nixpacks base
// image is added once its name is read from a run log.
func smokeCandidates() []string {
	return []string{railpackImage, helperctr.Image, nixpacksToolTag(), "registry:2"}
}

func newSmokeTracker(ctx context.Context, cli *client.Client) *smokeTracker {
	tr := &smokeTracker{cli: cli, present: map[string]bool{}}
	for _, ref := range smokeCandidates() {
		tr.note(ctx, ref)
	}
	return tr
}

func (tr *smokeTracker) note(ctx context.Context, ref string) {
	if _, seen := tr.present[ref]; seen {
		return
	}
	_, err := tr.cli.ImageInspect(ctx, ref)
	tr.present[ref] = err == nil
}

// tags lists the image tags that start with prefix, so a run that pulls an image whose exact name
// is only known afterwards (the Nixpacks base) can be told apart from one already on the daemon.
func (tr *smokeTracker) tags(ctx context.Context, prefix string) map[string]bool {
	out := map[string]bool{}
	res, err := tr.cli.ImageList(ctx, client.ImageListOptions{All: true})
	if err != nil {
		return out
	}
	for _, img := range res.Items {
		for _, tag := range img.RepoTags {
			if strings.HasPrefix(tag, prefix) {
				out[tag] = true
			}
		}
	}
	return out
}

// adopt records an image reference learned during the run, such as the Nixpacks base image; it
// must be called before anything could have pulled it, so it only counts as ours when the caller
// saw it absent first.
func (tr *smokeTracker) adopt(ref string, wasPresent bool) {
	if _, seen := tr.present[ref]; !seen {
		tr.present[ref] = wasPresent
		tr.extra = append(tr.extra, ref)
	}
}

// remove deletes, never forced and never by listing, the images tagged mcharbor-smoke-buildpack:*
// and each candidate reference that was absent when the test started. An image another container
// uses is refused by the daemon and stays; whatever stays is logged.
func (tr *smokeTracker) remove(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	res, err := tr.cli.ImageList(ctx, client.ImageListOptions{All: true})
	if err != nil {
		t.Logf("cleanup: listing images failed: %v", err)
		return
	}
	var refs []string
	for _, img := range res.Items {
		for _, tag := range img.RepoTags {
			if strings.HasPrefix(tag, smokeRepository+":") {
				refs = append(refs, tag)
			}
		}
	}
	for _, ref := range append(smokeCandidates(), tr.extra...) {
		if present, known := tr.present[ref]; known && !present {
			refs = append(refs, ref)
		}
	}
	for _, ref := range refs {
		if _, err := tr.cli.ImageRemove(ctx, ref, client.ImageRemoveOptions{}); err != nil {
			t.Logf("cleanup: %s stays: %v", ref, err)
			continue
		}
		t.Logf("cleanup: removed %s", ref)
	}
}
