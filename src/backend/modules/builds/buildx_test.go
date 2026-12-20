// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
)

// fakeTarget records what a multi-platform run was asked to do.
type fakeTarget struct {
	readyErr error
	isRemote bool
	result   *coreagent.BuildxPayload
	output   []string
	got      coreagent.BuildxPayload
	gotTar   []byte
	runs     int
	during   func()
}

func (f *fakeTarget) ready(context.Context) error { return f.readyErr }
func (f *fakeTarget) remote() bool                { return f.isRemote }
func (f *fakeTarget) run(_ context.Context, p coreagent.BuildxPayload, contextTar string, onOutput func(string)) (*coreagent.BuildxPayload, error) {
	f.runs++
	f.got = p
	raw, err := os.ReadFile(contextTar) //nolint:gosec // test fixture path
	if err != nil {
		return nil, err
	}
	f.gotTar = raw
	if f.during != nil {
		f.during()
	}
	for _, chunk := range f.output {
		onOutput(chunk)
	}
	return f.result, nil
}

// fakeLogins answers stored registry logins by host.
type fakeLogins map[string][2]string

func (f fakeLogins) CredentialsForHost(_ context.Context, host string) (string, string, bool, error) {
	login, ok := f[host]
	return login[0], login[1], ok, nil
}

func multiInput() DefinitionInput {
	in := validInput()
	in.Platforms = []string{"linux/amd64", "linux/arm64"}
	in.Push = true
	return in
}

func TestValidateForSaveChecksTheBuilderForMultiPlatform(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if _, err := svc.FlagBuilder(ctx, "env-builder", "admin"); err != nil {
		t.Fatal(err)
	}
	asked := 0
	target := &fakeTarget{readyErr: fmt.Errorf("%w: %w", ErrMultiPlatformUnsupported, coreagent.ErrBuildxUnsupported)}
	var resolveErr error
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) {
		asked++
		if resolveErr != nil {
			return nil, resolveErr
		}
		return target, nil
	}

	_, err := svc.Create(ctx, multiInput(), "u1", "admin")
	if !errors.Is(err, ErrMultiPlatformUnsupported) {
		t.Fatalf("an incapable builder must refuse two platforms, got %v", err)
	}
	if code, ok := codeFor(err); !ok || code != ErrBuildMultiPlatformUnsupported {
		t.Fatalf("code = %q, %v", code, ok)
	}

	resolveErr = ErrMultiPlatformConnection
	if _, err := svc.Create(ctx, multiInput(), "u1", "admin"); !errors.Is(err, ErrMultiPlatformConnection) {
		t.Fatalf("a TCP/TLS/SSH builder must refuse two platforms, got %v", err)
	} else if code, _ := codeFor(err); code != ErrBuildMultiPlatformConnection {
		t.Fatalf("code = %q", code)
	}

	resolveErr, target.readyErr = nil, nil
	if _, err := svc.Create(ctx, multiInput(), "u1", "admin"); err != nil {
		t.Fatalf("a buildx-capable builder must accept two platforms: %v", err)
	}

	before := asked
	single := validInput()
	single.Name = "single"
	if _, err := svc.Create(ctx, single, "u1", "admin"); err != nil {
		t.Fatal(err)
	}
	if asked != before {
		t.Fatal("a single-platform definition must not ask for buildx")
	}
}

func TestBaseImageHostsReadsFromLines(t *testing.T) {
	dockerfile := "# syntax=docker/dockerfile:1\n" +
		"ARG BASE=alpine\n" +
		"FROM --platform=$BUILDPLATFORM ghcr.io/acme/golang:1.27 AS build\n" +
		"from registry.example.com:5000/base/node@sha256:abc as web\n" +
		"FROM build AS again\n" +
		"FROM ${BASE}\n" +
		"FROM scratch\n" +
		"FROM nginx:1.27\n" +
		"FROM ghcr.io/acme/other\n"
	got := baseImageHosts(dockerfile)
	want := []string{"ghcr.io", "registry.example.com:5000", "registry-1.docker.io"}
	if !slices.Equal(got, want) {
		t.Fatalf("hosts = %v, want %v", got, want)
	}
}

func writeTestTar(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for k := range files {
			if !yield(k) {
				return
			}
		}
	}) {
		body := files[name]
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "context.tar")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func storedMulti() *storedDefinition {
	return &storedDefinition{Definition: Definition{
		ID: "d1", Name: "app", RepoURL: "https://git.example.com/team/app.git", Repository: "registry.example.com/team/app",
		DockerfilePath: "Dockerfile", Platforms: []string{"linux/amd64", "linux/arm64"}, Push: true,
		BuilderEnvironmentID: "env-builder", Target: "runtime",
	}}
}

func TestBuildMultiOnAnAgentSendsAOneShotContextAndTheLogins(t *testing.T) {
	svc, _ := newTestService(t)
	svc.registries = fakeLogins{
		"registry.example.com": {"pusher", "push-pass-123"},
		"ghcr.io":              {"puller", "pull-pass-456"},
	}
	svc.registryUse = func(context.Context, string) (bool, error) { return true, nil }
	target := &fakeTarget{
		isRemote: true,
		output:   []string{"#1 [linux/arm64] FROM ghcr.io/acme/base\n", "#2 login pull-pass-456 ok\n"},
		result:   &coreagent.BuildxPayload{Success: true, Digest: "sha256:list"},
	}
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return target, nil }
	tarPath := writeTestTar(t, map[string]string{"Dockerfile": "FROM ghcr.io/acme/base:1\n"})
	var consumedDuring bool
	target.during = func() {
		consumedDuring = spend(t, svc.transfers, strings.TrimPrefix(target.got.ContextURL, contextTransferPath), "Bearer "+target.got.ContextToken)
	}

	run := &Run{ID: "r1", ImageRefs: []string{"registry.example.com/team/app:latest"}}
	logbuf := &runLog{}
	d := storedMulti()
	d.creatorID = "u1"
	err := svc.buildMulti(context.Background(), d, run, logbuf, buildxJob{
		tarPath: tarPath, dockerfile: "FROM ghcr.io/acme/base:1\n", refs: run.ImageRefs, revision: "abc",
		args: map[string]string{"NPM_TOKEN": "npm-secret-789"},
	})
	if err != nil {
		t.Fatalf("buildMulti: %v", err)
	}
	p := target.got
	if !p.Push || !slices.Equal(p.Platforms, []string{"linux/amd64", "linux/arm64"}) || !slices.Equal(p.Tags, run.ImageRefs) {
		t.Fatalf("payload = %+v", p)
	}
	if p.BuildArgs["NPM_TOKEN"] != "npm-secret-789" || p.Target != "runtime" || p.Dockerfile != "Dockerfile" {
		t.Fatalf("payload args/target/dockerfile = %+v", p)
	}
	if p.Auths["registry.example.com"].Password != "push-pass-123" || p.Auths["ghcr.io"].Password != "pull-pass-456" {
		t.Fatalf("auths = %+v", p.Auths)
	}
	sum := sha256.Sum256(target.gotTar)
	if !strings.HasPrefix(p.ContextURL, contextTransferPath) || p.ContextSHA256 != hex.EncodeToString(sum[:]) || p.ContextToken == "" {
		t.Fatalf("context = %q %q %q", p.ContextURL, p.ContextSHA256, p.ContextToken)
	}
	if !consumedDuring {
		t.Fatal("the transfer token must be usable while the build runs")
	}
	if run.ImageDigest != "sha256:list" {
		t.Fatalf("digest = %q", run.ImageDigest)
	}
	text, _ := logbuf.snapshot()
	if !strings.Contains(text, "[linux/arm64]") {
		t.Fatalf("agent output must reach the run log:\n%s", text)
	}
	for _, secret := range []string{"push-pass-123", "pull-pass-456", "npm-secret-789"} {
		if strings.Contains(text, secret) {
			t.Fatalf("log carries %s:\n%s", secret, text)
		}
	}
}

func TestBuildMultiDropsTheTransferAfterTheRun(t *testing.T) {
	svc, _ := newTestService(t)
	target := &fakeTarget{isRemote: true, result: &coreagent.BuildxPayload{Success: true}}
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return target, nil }
	tarPath := writeTestTar(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	run := &Run{ID: "r1", ImageRefs: []string{"registry.example.com/team/app:latest"}}
	if err := svc.buildMulti(context.Background(), storedMulti(), run, &runLog{}, buildxJob{tarPath: tarPath, refs: run.ImageRefs}); err != nil {
		t.Fatal(err)
	}
	id := strings.TrimPrefix(target.got.ContextURL, contextTransferPath)
	if spend(t, svc.transfers, id, "Bearer "+target.got.ContextToken) {
		t.Fatal("a transfer must not outlive its run")
	}
}

func TestBuildMultiMapsEachAgentErrorCode(t *testing.T) {
	cases := map[string]error{
		coreagent.BuildxErrMissing:             ErrBuildxMissing,
		coreagent.BuildxErrPlatformUnsupported: ErrBuildxPlatformUnsupported,
		coreagent.BuildxErrContextRejected:     ErrBuildxContextRejected,
		coreagent.BuildxErrPushFailed:          ErrBuildxPushFailed,
		coreagent.BuildxErrBuilderFailed:       ErrBuildxBuilderFailed,
		"something-new":                        ErrBuildxBuilderFailed,
	}
	for code, want := range cases {
		svc, _ := newTestService(t)
		target := &fakeTarget{result: &coreagent.BuildxPayload{ErrorCode: code, Error: "cannot build linux/s390x"}}
		svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return target, nil }
		run := &Run{ID: "r1", ImageRefs: []string{"registry.example.com/team/app:latest"}}
		err := svc.buildMulti(context.Background(), storedMulti(), run, &runLog{},
			buildxJob{tarPath: writeTestTar(t, map[string]string{"Dockerfile": "FROM alpine\n"}), refs: run.ImageRefs})
		if !errors.Is(err, want) || !strings.Contains(err.Error(), "linux/s390x") {
			t.Errorf("%s: got %v, want %v naming the platform", code, err, want)
		}
	}
}

func TestBuildMultiRefusesBeforeRunningWhenTheBuilderIsNotReady(t *testing.T) {
	svc, _ := newTestService(t)
	target := &fakeTarget{readyErr: fmt.Errorf("%w: %w", ErrMultiPlatformUnsupported, coreagent.ErrBuildxMissing)}
	svc.buildxFor = func(context.Context, string) (buildxTarget, error) { return target, nil }
	run := &Run{ID: "r1", ImageRefs: []string{"registry.example.com/team/app:latest"}}
	err := svc.buildMulti(context.Background(), storedMulti(), run, &runLog{},
		buildxJob{tarPath: writeTestTar(t, map[string]string{"Dockerfile": "FROM alpine\n"}), refs: run.ImageRefs})
	if !errors.Is(err, ErrMultiPlatformUnsupported) || target.runs != 0 {
		t.Fatalf("err = %v, runs = %d", err, target.runs)
	}
}

// dockerCall is one invocation the fake docker CLI saw.
type dockerCall struct {
	args []string
	env  []string
}

// fakeDocker answers buildx probes, records each call and lets a test decide how the
// build itself ends.
type fakeDocker struct {
	calls      []dockerCall
	platforms  string
	onBuild    func(ctx context.Context, args, env []string, out io.Writer) error
	configSeen string
	// builder is "" for a running builder, "stopped" for one that only answers --bootstrap
	// (a plain inspect fails and the name is taken), or "missing" until it is created.
	builder string
	created bool
}

func (f *fakeDocker) run(ctx context.Context, args, env []string, _ io.Reader, out io.Writer) error {
	f.calls = append(f.calls, dockerCall{args: slices.Clone(args), env: slices.Clone(env)})
	switch {
	case slices.Equal(args, []string{"buildx", "version"}):
		return nil
	case f.builder == "stopped" && len(args) >= 2 && (args[1] == "create" || (args[1] == "inspect" && (len(args) < 3 || args[2] != "--bootstrap"))):
		return errors.New("exit status 1")
	case len(args) >= 2 && args[1] == "create":
		f.created = true
		return nil
	case f.builder == "missing" && !f.created && len(args) >= 3 && args[1] == "inspect":
		return errors.New("exit status 1")
	case len(args) >= 3 && args[1] == "inspect" && args[2] == "--bootstrap":
		_, err := fmt.Fprintf(out, "Name: mcharbor-builder\nPlatforms: %s\n", f.platforms)
		return err
	case len(args) >= 2 && args[1] == "inspect":
		return nil
	case len(args) >= 2 && args[1] == "build":
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, "DOCKER_CONFIG="); ok {
				f.configSeen = v
				raw, err := os.ReadFile(filepath.Join(v, "config.json")) //nolint:gosec // test path
				if err != nil {
					return err
				}
				if !bytes.Contains(raw, []byte(`"auth"`)) {
					return errors.New("config.json carries no login")
				}
			}
		}
		ctxDir := args[len(args)-1]
		if _, err := os.Stat(filepath.Join(ctxDir, "Dockerfile")); err != nil {
			return fmt.Errorf("context not extracted: %w", err)
		}
		return f.onBuild(ctx, args, env, out)
	}
	return fmt.Errorf("unexpected docker %v", args)
}

func localPayload() coreagent.BuildxPayload {
	return coreagent.BuildxPayload{
		Dockerfile: "Dockerfile", Platforms: []string{"linux/amd64", "linux/arm64"}, Push: true,
		Tags:      []string{"registry.example.com/team/app:latest"},
		BuildArgs: map[string]string{"NPM_TOKEN": "npm-secret-789"},
		Auths:     map[string]coreagent.BuildxAuth{"registry.example.com": {Username: "u", Password: "push-pass-123"}},
	}
}

func TestLocalBuildxKeepsSecretsOutOfArgvAndRemovesDockerConfig(t *testing.T) {
	tarPath := writeTestTar(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	outcomes := map[string]func(ctx context.Context, cancel context.CancelFunc, args []string, out io.Writer) error{
		"success": func(_ context.Context, _ context.CancelFunc, args []string, out io.Writer) error {
			meta := args[slices.Index(args, "--metadata-file")+1]
			if _, err := io.WriteString(out, "#5 pushing manifest list\n"); err != nil {
				return err
			}
			return os.WriteFile(meta, []byte(`{"containerimage.digest":"sha256:list"}`), 0o600)
		},
		"failure": func(context.Context, context.CancelFunc, []string, io.Writer) error {
			return errors.New("exit status 1")
		},
		"cancel": func(ctx context.Context, cancel context.CancelFunc, _ []string, _ io.Writer) error {
			cancel()
			<-ctx.Done()
			return ctx.Err()
		},
	}
	for name, outcome := range outcomes {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			docker := &fakeDocker{platforms: "linux/amd64*, linux/arm64, linux/arm/v7"}
			docker.onBuild = func(ctx context.Context, args, _ []string, out io.Writer) error {
				return outcome(ctx, cancel, args, out)
			}
			local := &localBuildx{dockerHost: "unix:///var/run/docker.sock", buildxConfig: t.TempDir(), tmpDir: t.TempDir(), docker: docker.run}
			var output strings.Builder
			res, err := local.run(ctx, localPayload(), tarPath, func(s string) { output.WriteString(s) })

			if docker.configSeen == "" {
				t.Fatal("the build never saw a DOCKER_CONFIG")
			}
			if _, statErr := os.Stat(docker.configSeen); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("DOCKER_CONFIG %s survived the %s path (%v)", docker.configSeen, name, statErr)
			}
			var build dockerCall
			for _, c := range docker.calls {
				if slices.Contains(c.args, "build") {
					build = c
				}
			}
			joined := strings.Join(build.args, " ")
			for _, secret := range []string{"npm-secret-789", "push-pass-123"} {
				if strings.Contains(joined, secret) {
					t.Fatalf("argv carries a secret: %s", joined)
				}
			}
			if !slices.Contains(build.args, "NPM_TOKEN") || !slices.Contains(build.env, "NPM_TOKEN=npm-secret-789") {
				t.Fatalf("build arg must be named in argv and valued in env: %v / %v", build.args, build.env)
			}
			if !slices.Contains(build.env, "DOCKER_HOST=unix:///var/run/docker.sock") {
				t.Fatalf("env lacks the builder's DOCKER_HOST: %v", build.env)
			}
			switch name {
			case "success":
				if err != nil || res == nil || !res.Success || res.Digest != "sha256:list" {
					t.Fatalf("res = %+v, err = %v", res, err)
				}
				if !strings.Contains(output.String(), "manifest list") {
					t.Fatalf("output not streamed: %q", output.String())
				}
			case "failure":
				if err != nil || res == nil || res.Success || res.ErrorCode != coreagent.BuildxErrBuilderFailed {
					t.Fatalf("res = %+v, err = %v", res, err)
				}
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("a cancelled build must return the context error, got %+v, %v", res, err)
				}
			}
		})
	}
}

func TestLocalBuildxRefusesAPlatformTheBuilderLacks(t *testing.T) {
	docker := &fakeDocker{platforms: "linux/amd64*, linux/386"}
	docker.onBuild = func(context.Context, []string, []string, io.Writer) error {
		t.Fatal("the build must not start")
		return nil
	}
	local := &localBuildx{dockerHost: "unix:///var/run/docker.sock", buildxConfig: t.TempDir(), tmpDir: t.TempDir(), docker: docker.run}
	res, err := local.run(context.Background(), localPayload(), writeTestTar(t, map[string]string{"Dockerfile": "FROM alpine\n"}), func(string) {})
	if err != nil || res == nil || res.ErrorCode != coreagent.BuildxErrPlatformUnsupported || !strings.Contains(res.Error, "linux/arm64") {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
}

// TestEnsureBuilderStartsAStoppedBuilder: a stopped shared builder fails a plain inspect and
// refuses a create because its name is taken; bootstrapping it is what makes the run work.
func TestEnsureBuilderStartsAStoppedBuilder(t *testing.T) {
	for _, state := range []string{"", "stopped", "missing"} {
		docker := &fakeDocker{platforms: "linux/amd64*, linux/arm64", builder: state}
		local := &localBuildx{dockerHost: "unix:///var/run/docker.sock", buildxConfig: t.TempDir(), tmpDir: t.TempDir(), docker: docker.run}
		platforms, err := local.ensureBuilder(context.Background(), nil)
		if err != nil || !slices.Equal(platforms, []string{"linux/amd64", "linux/arm64"}) {
			t.Fatalf("builder %q: platforms %v, err %v", state, platforms, err)
		}
		if docker.created != (state == "missing") {
			t.Fatalf("builder %q: created = %v; only a missing builder is created", state, docker.created)
		}
	}
}
