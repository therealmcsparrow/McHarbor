// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// TestFakeDockerProcess is not a test: it is the fake `docker` binary the buildx and
// capability tests run, by re-executing this test binary with the docker argv after "--".
// FAKE_DOCKER_MODE picks a behaviour and FAKE_DOCKER_DIR receives what it saw.
func TestFakeDockerProcess(t *testing.T) {
	args := fakeDockerArgs()
	if args == nil {
		return
	}
	os.Exit(fakeDockerMain(args))
}

func fakeDockerArgs() []string {
	for i, arg := range os.Args {
		if arg == "--" && i+1 < len(os.Args) && os.Args[i+1] == "docker" {
			return os.Args[i+2:]
		}
	}
	return nil
}

func fakeDockerMain(args []string) int {
	mode := os.Getenv("FAKE_DOCKER_MODE")
	dir := os.Getenv("FAKE_DOCKER_DIR")
	record := func(name, line string) {
		if dir == "" {
			return
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		if _, err := fmt.Fprintln(f, line); err != nil {
			errlog.Log(err)
		}
		errlog.Log(f.Close())
	}
	record("argv.log", strings.Join(args, " "))
	joined := strings.Join(args, " ")
	switch {
	case joined == "compose version":
		if strings.Contains(mode, "nocompose") {
			return 1
		}
		// A compose installed only under $DOCKER_CONFIG/cli-plugins answers only when the
		// probe keeps the DOCKER_CONFIG the compose run itself uses.
		if strings.Contains(mode, "composeplugin") && os.Getenv("DOCKER_CONFIG") != os.Getenv("FAKE_DOCKER_WANT_CONFIG") {
			return 1
		}
		fmt.Println("Docker Compose version v2.30.0")
		return 0
	case joined == "buildx version":
		if strings.Contains(mode, "nobuildx") {
			return 1
		}
		fmt.Println("github.com/docker/buildx v0.19.0")
		return 0
	case strings.HasPrefix(joined, "buildx inspect --bootstrap") && strings.Contains(mode, "missingbuilder") && readLogFile(dir, "argv.log", "buildx create") == "":
		return 1
	case strings.HasPrefix(joined, "buildx inspect --bootstrap"):
		fmt.Println("Name:   mcharbor-builder\nDriver: docker-container\nNodes:\nName:      mcharbor-builder0\nPlatforms: linux/amd64*, linux/amd64/v2, linux/arm64,\n           linux/arm/v7")
		return 0
	case strings.Contains(mode, "stoppedbuilder") && (strings.HasPrefix(joined, "buildx inspect") || strings.HasPrefix(joined, "buildx create")):
		// A stopped builder: a plain inspect fails and the name is taken, so only --bootstrap works.
		return 1
	case strings.HasPrefix(joined, "buildx inspect"), strings.HasPrefix(joined, "buildx create"):
		return 0
	case strings.HasPrefix(joined, "buildx build"):
		for _, kv := range os.Environ() {
			if strings.HasPrefix(kv, "DOCKER_CONFIG=") || strings.HasPrefix(kv, "BUILDX_CONFIG=") || strings.HasPrefix(kv, "DOCKER_HOST=") || strings.HasPrefix(kv, "SECRET_ARG=") || strings.HasPrefix(kv, "BUILDKIT_SYNTAX=") {
				record("env.log", kv)
			}
		}
		if cfg, err := os.ReadFile(filepath.Join(os.Getenv("DOCKER_CONFIG"), "config.json")); err == nil {
			record("config.seen", string(cfg))
		}
		switch {
		case strings.Contains(mode, "slow"):
			fmt.Println("#1 [internal] load build definition")
			time.Sleep(60 * time.Second)
			return 0
		case strings.Contains(mode, "pushfail"):
			fmt.Fprintln(os.Stderr, "ERROR: failed to push registry.example/app:1: unauthorized")
			return 1
		}
		for i, arg := range args {
			if arg == "--metadata-file" && i+1 < len(args) {
				errlog.Log(os.WriteFile(args[i+1], []byte(`{"containerimage.digest":"sha256:feed"}`), 0o600))
			}
		}
		fmt.Println("#1 DONE 0.1s")
		return 0
	}
	return 2
}

// useFakeDocker points dockerCommand at TestFakeDockerProcess for the rest of the test.
func useFakeDocker(t *testing.T, mode string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FAKE_DOCKER_MODE", mode)
	t.Setenv("FAKE_DOCKER_DIR", dir)
	prev := dockerCommand
	dockerCommand = func(ctx context.Context, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestFakeDockerProcess$", "--", "docker"}, args...)...)
	}
	t.Cleanup(func() { dockerCommand = prev })
	return dir
}

func readLog(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func contextTar(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range files {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type contextServer struct {
	*httptest.Server
	hits atomic.Int32
}

func serveContext(t *testing.T, body []byte) *contextServer {
	t.Helper()
	cs := &contextServer{}
	cs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cs.hits.Add(1)
		if r.Header.Get("Authorization") != "Bearer one-shot" || r.URL.Path != "/api/builds/internal/agent-context/run-1" {
			http.NotFound(w, r)
			return
		}
		if _, err := w.Write(body); err != nil {
			t.Log(err)
		}
	}))
	t.Cleanup(cs.Close)
	return cs
}

func buildxAgent(t *testing.T, srvURL string) *Agent {
	t.Helper()
	a := testAgent(t, srvURL, &http.Client{Timeout: 10 * time.Second}, nil)
	a.cfg.DataDir = t.TempDir()
	a.cfg.DockerHost = "unix:///var/run/docker.sock"
	return a
}

func buildxRequest(body []byte) BuildxPayload {
	sum := sha256.Sum256(body)
	return BuildxPayload{
		ContextURL:    "/api/builds/internal/agent-context/run-1",
		ContextSHA256: hex.EncodeToString(sum[:]),
		ContextToken:  "one-shot",
		Dockerfile:    "Dockerfile",
		Platforms:     []string{"linux/amd64", "linux/arm64"},
		Tags:          []string{"registry.example/app:1"},
		Labels:        map[string]string{"org.opencontainers.image.source": "https://git.example/app"},
		BuildArgs:     map[string]string{"SECRET_ARG": "s3cr3t-value"},
		Auths:         map[string]BuildxAuth{"registry.example": {Username: "robot", Password: "pa55word"}},
		Push:          true,
	}
}

func envValue(envLog, key string) string {
	for _, line := range strings.Split(envLog, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), key+"="); ok {
			return v
		}
	}
	return ""
}

// TestBuildxBuildsAndPushesWithoutSecretsInArgv: the happy path pushes a manifest list and
// reports its digest; no build-arg value or password reaches argv, the values travel in
// the environment and DOCKER_CONFIG, and the per-run config directory is gone afterwards.
func TestBuildxBuildsAndPushesWithoutSecretsInArgv(t *testing.T) {
	dir := useFakeDocker(t, "")
	body := contextTar(t, map[string]string{"Dockerfile": "FROM alpine\n", "app/main.go": "package main\n"})
	srv := serveContext(t, body)
	a := buildxAgent(t, srv.URL)

	res := a.executeBuildx(context.Background(), buildxRequest(body), func(string) {})
	if !res.Success || res.Digest != "sha256:feed" {
		t.Fatalf("result = %+v", res)
	}
	argv := readLog(t, dir, "argv.log")
	for _, secret := range []string{"s3cr3t-value", "pa55word", "robot"} {
		if strings.Contains(argv, secret) {
			t.Fatalf("argv carries %q:\n%s", secret, argv)
		}
	}
	for _, want := range []string{"--platform linux/amd64,linux/arm64", "--push", "--build-arg SECRET_ARG ", "--builder mcharbor-builder", "--progress=plain", "-t registry.example/app:1"} {
		if !strings.Contains(argv, want) {
			t.Fatalf("argv lacks %q:\n%s", want, argv)
		}
	}
	envLog := readLog(t, dir, "env.log")
	if envValue(envLog, "SECRET_ARG") != "s3cr3t-value" {
		t.Fatalf("build-arg value not in the environment:\n%s", envLog)
	}
	if got := envValue(envLog, "BUILDX_CONFIG"); got != filepath.Join(a.cfg.DataDir, "buildx") {
		t.Fatalf("BUILDX_CONFIG = %q", got)
	}
	auth := base64.StdEncoding.EncodeToString([]byte("robot:pa55word"))
	if seen := readLog(t, dir, "config.seen"); !strings.Contains(seen, auth) || !strings.Contains(seen, `"registry.example"`) {
		t.Fatalf("DOCKER_CONFIG/config.json did not carry the login: %s", seen)
	}
	assertGone(t, envValue(envLog, "DOCKER_CONFIG"))
}

func assertGone(t *testing.T, path string) {
	t.Helper()
	if path == "" {
		t.Fatal("DOCKER_CONFIG was never set")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("per-run DOCKER_CONFIG %s still exists (err %v)", path, err)
	}
}

// TestBuildxRefusesBeforeBuilding covers every refusal that must stop the run before
// `buildx build` starts, each with the code the host maps.
func TestBuildxRefusesBeforeBuilding(t *testing.T) {
	body := contextTar(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	cases := []struct {
		name   string
		mode   string
		mutate func(*BuildxPayload)
		code   string
		hits   int32
		names  string
	}{
		{"checksum mismatch", "", func(p *BuildxPayload) { p.ContextSHA256 = strings.Repeat("0", 64) }, BuildxErrContextRejected, 1, ""},
		{"absolute context url", "", func(p *BuildxPayload) { p.ContextURL = "http://elsewhere.example/ctx" }, BuildxErrContextRejected, 0, ""},
		{"reserved build arg", "", func(p *BuildxPayload) { p.BuildArgs = map[string]string{"LD_PRELOAD": "/tmp/x.so"} }, BuildxErrContextRejected, 0, "LD_PRELOAD"},
		{"push off", "", func(p *BuildxPayload) { p.Push = false }, BuildxErrContextRejected, 0, ""},
		{"too many platforms", "", func(p *BuildxPayload) {
			p.Platforms = []string{"linux/a1", "linux/a2", "linux/a3", "linux/a4", "linux/a5", "linux/a6", "linux/a7", "linux/a8", "linux/a9"}
		}, BuildxErrContextRejected, 0, ""},
		{"dockerfile escapes", "", func(p *BuildxPayload) { p.Dockerfile = "../Dockerfile" }, BuildxErrContextRejected, 0, ""},
		{"buildx missing", "nobuildx", func(*BuildxPayload) {}, BuildxErrMissing, 0, ""},
		{"platform unsupported", "", func(p *BuildxPayload) { p.Platforms = []string{"linux/amd64", "linux/s390x"} }, BuildxErrPlatformUnsupported, 1, "linux/s390x"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := useFakeDocker(t, tc.mode)
			srv := serveContext(t, body)
			a := buildxAgent(t, srv.URL)
			req := buildxRequest(body)
			tc.mutate(&req)
			res := a.executeBuildx(context.Background(), req, func(string) {})
			if res.Success || res.ErrorCode != tc.code {
				t.Fatalf("result = %+v, want code %s", res, tc.code)
			}
			if tc.names != "" && !strings.Contains(res.Error, tc.names) {
				t.Fatalf("error %q does not name %s", res.Error, tc.names)
			}
			if got := srv.hits.Load(); got != tc.hits {
				t.Fatalf("context server hit %d times, want %d", got, tc.hits)
			}
			if argv := readLog(t, dir, "argv.log"); strings.Contains(argv, "buildx build") {
				t.Fatalf("a refused run still started the build:\n%s", argv)
			}
		})
	}
}

// TestBuildxPushFailureIsNamed: a push error is push_failed, not a generic builder error,
// and the per-run config directory is still removed.
func TestBuildxPushFailureIsNamed(t *testing.T) {
	dir := useFakeDocker(t, "pushfail")
	body := contextTar(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	a := buildxAgent(t, serveContext(t, body).URL)
	res := a.executeBuildx(context.Background(), buildxRequest(body), func(string) {})
	if res.Success || res.ErrorCode != BuildxErrPushFailed {
		t.Fatalf("result = %+v", res)
	}
	assertGone(t, envValue(readLog(t, dir, "env.log"), "DOCKER_CONFIG"))
}

// TestBuildxCancelKillsTheBuild: cancelling the run ends the docker process at once, the
// result says cancelled, and the per-run config directory is removed.
func TestBuildxCancelKillsTheBuild(t *testing.T) {
	dir := useFakeDocker(t, "slow")
	body := contextTar(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	a := buildxAgent(t, serveContext(t, body).URL)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var once sync.Once
	start := time.Now()
	res := a.executeBuildx(ctx, buildxRequest(body), func(chunk string) {
		if strings.Contains(chunk, "load build definition") {
			once.Do(cancel)
		}
	})
	if res.Success || res.ErrorCode != BuildxErrCancelled {
		t.Fatalf("result = %+v", res)
	}
	if elapsed := time.Since(start); elapsed > 20*time.Second {
		t.Fatalf("cancel took %s; the process was not killed", elapsed)
	}
	assertGone(t, envValue(readLog(t, dir, "env.log"), "DOCKER_CONFIG"))
}

// TestBuildxOutputFramesAreBoundedAndPaced: no frame exceeds the size cap, frames are
// spaced by at least the interval, and every byte written arrives in order.
func TestBuildxOutputFramesAreBoundedAndPaced(t *testing.T) {
	if buildxFrameBytes != 32*1024 || buildxFrameInterval != 250*time.Millisecond {
		t.Fatalf("frame cap %d / interval %s drifted from 32 KiB / 4 per second", buildxFrameBytes, buildxFrameInterval)
	}
	const frame, interval = 1024, 40 * time.Millisecond
	var mu sync.Mutex
	var got []string
	var at []time.Time
	out := newBuildxOutput(func(chunk string) {
		mu.Lock()
		got = append(got, chunk)
		at = append(at, time.Now())
		mu.Unlock()
	}, frame, interval, 1<<20)
	want := strings.Repeat("0123456789abcdef", 640) // 10 KiB
	for i := 0; i < len(want); i += 700 {
		end := min(i+700, len(want))
		if _, err := out.Write([]byte(want[i:end])); err != nil {
			t.Fatal(err)
		}
	}
	out.Close()
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(got, "") != want {
		t.Fatalf("frames reassemble to %d bytes, want %d", len(strings.Join(got, "")), len(want))
	}
	if len(got) < len(want)/frame {
		t.Fatalf("%d frames for %d bytes at %d per frame", len(got), len(want), frame)
	}
	for i, chunk := range got {
		if len(chunk) > frame {
			t.Fatalf("frame %d is %d bytes, cap %d", i, len(chunk), frame)
		}
		if i > 0 && at[i].Sub(at[i-1]) < interval*3/4 {
			t.Fatalf("frames %d and %d only %s apart, interval %s", i-1, i, at[i].Sub(at[i-1]), interval)
		}
	}
}

// TestExtractBuildContextRefusesEscapes: an entry outside the context directory, or a link
// pointing out of it, is refused and nothing lands outside.
func TestExtractBuildContextRefusesEscapes(t *testing.T) {
	for _, tc := range []struct {
		hdr *tar.Header
		why string
	}{
		{&tar.Header{Name: "../evil", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}, "leaves the context"},
		{&tar.Header{Name: "/abs/evil", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}, "leaves the context"},
		{&tar.Header{Name: "link", Linkname: "../../etc", Typeflag: tar.TypeSymlink}, "points outside the context"},
		{&tar.Header{Name: "hard", Linkname: "Dockerfile", Typeflag: tar.TypeLink}, "unsupported type"},
		{&tar.Header{Name: "dev", Typeflag: tar.TypeChar}, "unsupported type"},
	} {
		hdr := tc.hdr
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Size > 0 {
			if _, err := tw.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		root := t.TempDir()
		dest := filepath.Join(root, "ctx")
		if err := extractBuildContext(bytes.NewReader(buf.Bytes()), dest); err == nil || !strings.Contains(err.Error(), tc.why) {
			t.Fatalf("%s (%c): err = %v, want one naming %q", hdr.Name, hdr.Typeflag, err, tc.why)
		}
		if _, err := os.Stat(filepath.Join(root, "evil")); !os.IsNotExist(err) {
			t.Fatalf("%s wrote outside the context", hdr.Name)
		}
	}
}

// TestBuildxPayloadRoundTripsOnTheAgentSide mirrors the host's round trip: the agent copy
// of the struct decodes every field the host sends.
func TestBuildxPayloadRoundTripsOnTheAgentSide(t *testing.T) {
	in := WSMessage{Type: MsgBuildxResult, ID: "r1", Buildx: &BuildxPayload{
		ContextURL: "/c", ContextSHA256: "s", ContextToken: "t", Dockerfile: "D", Target: "T",
		Platforms: []string{"linux/amd64"}, Tags: []string{"x:1"}, Labels: map[string]string{"k": "v"},
		BuildArgs: map[string]string{"A": "b"}, Auths: map[string]BuildxAuth{"h": {Username: "u", Password: "p"}},
		NoCache: true, Push: true, DeadlineSeconds: 60, Output: "o", Success: true, Digest: "sha256:d",
		ErrorCode: BuildxErrCancelled, Error: "e",
	}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out WSMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip changed the payload: %s", raw)
	}
}

// chainTar builds a tar from headers in order; a regular entry carries one byte.
func chainTar(t *testing.T, hdrs ...*tar.Header) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, hdr := range hdrs {
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if hdr.Size > 0 {
			if _, err := tw.Write([]byte("x")); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestExtractBuildContextRefusesChainedLinks: each link passes the lexical check on its own
// (a/b -> .. stays inside, a/b/c -> .. resolves to a), but followed on disk the chain climbs
// out of the context. The extract is refused and nothing lands outside, whatever the order.
func TestExtractBuildContextRefusesChainedLinks(t *testing.T) {
	link := func(name, target string) *tar.Header {
		return &tar.Header{Name: name, Linkname: target, Typeflag: tar.TypeSymlink, Mode: 0o777}
	}
	file := func(name string) *tar.Header {
		return &tar.Header{Name: name, Mode: 0o644, Size: 1, Typeflag: tar.TypeReg}
	}
	for name, hdrs := range map[string][]*tar.Header{
		"chain":               {link("a/b", ".."), link("a/b/c", ".."), file("a/b/c/evil")},
		"file below a link":   {link("a/b", "."), file("a/b/evil")},
		"dir below a link":    {link("a/b", ".."), {Name: "a/b/d", Typeflag: tar.TypeDir, Mode: 0o755}},
		"link then same dir":  {link("a/b", ".."), {Name: "a/b", Typeflag: tar.TypeDir, Mode: 0o755}, file("a/b/evil")},
		"duplicate file name": {file("Dockerfile"), file("Dockerfile")},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dest := filepath.Join(root, "ctx")
			err := extractBuildContext(bytes.NewReader(chainTar(t, hdrs...)), dest)
			if err == nil {
				t.Fatal("the context was accepted")
			}
			for _, outside := range []string{filepath.Join(root, "evil"), filepath.Join(root, "c"), filepath.Join(filepath.Dir(root), "evil")} {
				if _, statErr := os.Lstat(outside); statErr == nil {
					t.Fatalf("%s was written outside the context (err %v)", outside, err)
				}
			}
		})
	}
}

// TestExtractBuildContextKeepsInternalLinks: a link that stays inside, with nothing below
// it, still extracts, so the refusal above is not a blanket ban on symlinks.
func TestExtractBuildContextKeepsInternalLinks(t *testing.T) {
	if err := os.Symlink(".", filepath.Join(t.TempDir(), "probe")); err != nil {
		t.Skipf("symlinks are not available here (%v); this runs on Linux", err)
	}
	dest := filepath.Join(t.TempDir(), "ctx")
	body := chainTar(t,
		&tar.Header{Name: "src/main.go", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg},
		&tar.Header{Name: "current", Linkname: "src", Typeflag: tar.TypeSymlink, Mode: 0o777},
	)
	if err := extractBuildContext(bytes.NewReader(body), dest); err != nil {
		t.Fatalf("an internal link was refused: %v", err)
	}
	if got, err := os.Readlink(filepath.Join(dest, "current")); err != nil || got != "src" {
		t.Fatalf("link = %q, %v", got, err)
	}
}

// failingTransport fails the test on any round trip: a refused context URL must be
// refused before the agent resolves or dials anything.
type failingTransport struct{ t *testing.T }

func (f failingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Errorf("a refused context URL reached the network: %s", r.URL)
	return nil, fmt.Errorf("network use is not allowed here")
}

// TestBuildContextURLIsRefusedBeforeAnyNetwork: both guards hold on their own. The payload
// check refuses anything but a server-relative path, and the fetch refuses a URL whose host
// is not the agent's McHarbor, with no request sent either way.
func TestBuildContextURLIsRefusedBeforeAnyNetwork(t *testing.T) {
	body := contextTar(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	for _, raw := range []string{"http://elsewhere.invalid/ctx", "//elsewhere.invalid/ctx", "ctx", "https://mcharbor.example.invalid@elsewhere.invalid/ctx"} {
		p := buildxRequest(body)
		p.ContextURL = raw
		if _, err := validateBuildx(p); err == nil {
			t.Errorf("validateBuildx accepted context URL %q", raw)
		}
	}
	a := testAgent(t, "wss://mcharbor.example.invalid", &http.Client{Transport: failingTransport{t}}, nil)
	for _, raw := range []string{"https://elsewhere.invalid/api/builds/internal/agent-context/run-1", "//elsewhere.invalid/api/builds/internal/agent-context/run-1"} {
		p := buildxRequest(body)
		p.ContextURL = raw
		work := t.TempDir()
		err := a.fetchBuildContext(context.Background(), p, work, filepath.Join(work, "context"))
		if err == nil || !strings.Contains(err.Error(), "not on McHarbor") {
			t.Errorf("fetchBuildContext(%q) = %v, want a refusal naming McHarbor", raw, err)
		}
	}
}

// TestBuildxReservesTelemetryAndSourcePolicyArgs: OTEL_* reroutes the CLI's traces and
// EXPERIMENTAL_BUILDKIT_SOURCE_POLICY swaps the image sources, so neither may be a build arg.
func TestBuildxReservesTelemetryAndSourcePolicyArgs(t *testing.T) {
	for _, name := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "otel_service_name", "EXPERIMENTAL_BUILDKIT_SOURCE_POLICY"} {
		if !buildxArgReserved(name) {
			t.Errorf("%s is not reserved", name)
		}
	}
	if buildxArgReserved("APP_VERSION") {
		t.Error("an ordinary build arg is reserved")
	}
}

func TestBuildxDockerConfigListsUserPluginDirs(t *testing.T) {
	home := t.TempDir()
	userPlugins := filepath.Join(home, ".docker", "cli-plugins")
	if err := os.MkdirAll(userPlugins, 0o755); err != nil {
		t.Fatal(err)
	}
	read := func(env []string) map[string]any {
		dir := filepath.Join(t.TempDir(), "cfg")
		auths := map[string]BuildxAuth{"ghcr.io": {Username: "u", Password: "p"}}
		if err := writeBuildxDockerConfig(dir, auths, buildxUserPluginDirs(env)); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
		if err != nil {
			t.Fatal(err)
		}
		var cfg map[string]any
		if err := json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg
	}

	cfg := read([]string{"HOME=" + home, "USERPROFILE=" + home})
	if got, _ := cfg["cliPluginsExtraDirs"].([]any); len(got) != 1 || got[0] != userPlugins {
		t.Fatalf("cliPluginsExtraDirs = %v, want [%s]", cfg["cliPluginsExtraDirs"], userPlugins)
	}
	if len(cfg) != 2 {
		t.Fatalf("config carries keys beyond auths and cliPluginsExtraDirs: %v", cfg)
	}
	if auths, _ := cfg["auths"].(map[string]any); len(auths) != 1 {
		t.Fatalf("auths = %v, want only the run's login", cfg["auths"])
	}

	cfgHome := t.TempDir()
	custom := filepath.Join(cfgHome, "cli-plugins")
	if err := os.MkdirAll(custom, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg = read([]string{"HOME=" + home, "USERPROFILE=" + home, "DOCKER_CONFIG=" + cfgHome})
	if got, _ := cfg["cliPluginsExtraDirs"].([]any); len(got) != 1 || got[0] != custom {
		t.Fatalf("DOCKER_CONFIG case = %v, want [%s]", cfg["cliPluginsExtraDirs"], custom)
	}

	empty := t.TempDir()
	cfg = read([]string{"HOME=" + empty, "USERPROFILE=" + empty})
	if _, present := cfg["cliPluginsExtraDirs"]; present {
		t.Fatalf("missing plugin dir must be omitted, got %v", cfg["cliPluginsExtraDirs"])
	}
}

// TestBuildxSyntaxAcceptsOnlyThePinnedRailpackFrontend: BUILDKIT_SYNTAX picks the image BuildKit
// runs as the frontend, so the agent lets through exactly one name with exactly one value; every
// near miss (another repo, a tag, another or differently cased digest, padding, another
// BUILDKIT_ name, a different spelling of the name) is still refused as reserved.
func TestBuildxSyntaxAcceptsOnlyThePinnedRailpackFrontend(t *testing.T) {
	body := contextTar(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	const repo = "ghcr.io/railwayapp/railpack-frontend"
	digest := strings.TrimPrefix(RailpackFrontendImage, repo+"@sha256:")
	if len(digest) != 64 {
		t.Fatalf("RailpackFrontendImage %q is not a digest-pinned %s reference", RailpackFrontendImage, repo)
	}
	refused := []struct{ name, value string }{
		{BuildxSyntaxArg, repo + ":latest"},
		{BuildxSyntaxArg, repo},
		{BuildxSyntaxArg, repo + "@sha256:" + strings.Repeat("0", 64)},
		{BuildxSyntaxArg, repo + "@sha256:" + strings.ToUpper(digest)},
		{BuildxSyntaxArg, "docker.io/evil/frontend@sha256:" + digest},
		{BuildxSyntaxArg, "ghcr.io/railwayapp/railpack-frontend-evil@sha256:" + digest},
		{BuildxSyntaxArg, "docker-image://" + RailpackFrontendImage},
		{BuildxSyntaxArg, RailpackFrontendImage + "\n"},
		{BuildxSyntaxArg, " " + RailpackFrontendImage},
		{BuildxSyntaxArg, RailpackFrontendImage + ",evil"},
		{BuildxSyntaxArg, ""},
		{"buildkit_syntax", RailpackFrontendImage},
		{"Buildkit_Syntax", RailpackFrontendImage},
		{"BUILDKIT_SYNTAX_X", RailpackFrontendImage},
		{"BUILDKIT_CONTEXT_KEEP_GIT_DIR", RailpackFrontendImage},
		{"BUILDKIT_INLINE_CACHE", "1"},
	}
	for _, tc := range refused {
		req := buildxRequest(body)
		req.BuildArgs = map[string]string{tc.name: tc.value}
		if _, err := validateBuildx(req); err == nil || !strings.Contains(err.Error(), "reserved") {
			t.Errorf("%s=%q: err = %v, want a reserved-arg refusal", tc.name, tc.value, err)
		}
	}
	req := buildxRequest(body)
	req.BuildArgs = map[string]string{BuildxSyntaxArg: RailpackFrontendImage, "APP": "1"}
	if _, err := validateBuildx(req); err != nil {
		t.Fatalf("the pinned Railpack frontend was refused: %v", err)
	}
}

// TestBuildxPassesThePinnedFrontendToDocker: the accepted BUILDKIT_SYNTAX reaches docker as a
// build arg whose value comes from the environment, the same way as every other argument.
func TestBuildxPassesThePinnedFrontendToDocker(t *testing.T) {
	dir := useFakeDocker(t, "")
	body := contextTar(t, map[string]string{"Dockerfile": "FROM alpine\n"})
	srv := serveContext(t, body)
	a := buildxAgent(t, srv.URL)
	req := buildxRequest(body)
	req.BuildArgs = map[string]string{BuildxSyntaxArg: RailpackFrontendImage}
	if res := a.executeBuildx(context.Background(), req, func(string) {}); !res.Success {
		t.Fatalf("result = %+v", res)
	}
	if argv := readLog(t, dir, "argv.log"); !strings.Contains(argv, "--build-arg "+BuildxSyntaxArg) {
		t.Fatalf("argv lacks the frontend argument:\n%s", argv)
	}
	if got := envValue(readLog(t, dir, "env.log"), BuildxSyntaxArg); got != RailpackFrontendImage {
		t.Fatalf("%s in the environment = %q", BuildxSyntaxArg, got)
	}
}

// readLogFile returns the lines of a fake-docker log that contain substr, for the fake itself.
func readLogFile(dir, name, substr string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	var hits []string
	for _, line := range strings.Split(string(b), "\n") {
		if strings.Contains(line, substr) {
			hits = append(hits, line)
		}
	}
	return strings.Join(hits, "\n")
}

// TestBuildxBootstrapsAStoppedBuilderInsteadOfCreatingIt: a stopped shared builder fails a
// plain inspect and refuses a create (the name is taken), so the run must bootstrap it.
func TestBuildxBootstrapsAStoppedBuilderInsteadOfCreatingIt(t *testing.T) {
	dir := useFakeDocker(t, "stoppedbuilder")
	platforms, err := ensureBuildxBuilder(context.Background(), os.Environ())
	if err != nil {
		t.Fatalf("a stopped builder was not started: %v", err)
	}
	if len(platforms) == 0 {
		t.Fatal("no platforms read from the bootstrap")
	}
	if argv := readLog(t, dir, "argv.log"); strings.Contains(argv, "buildx create") {
		t.Fatalf("a builder that bootstraps was created again:\n%s", argv)
	}
}

// TestBuildxCreatesAMissingBuilder: a builder that will not bootstrap is created, then
// bootstrapped.
func TestBuildxCreatesAMissingBuilder(t *testing.T) {
	dir := useFakeDocker(t, "missingbuilder")
	if _, err := ensureBuildxBuilder(context.Background(), os.Environ()); err != nil {
		t.Fatalf("a missing builder was not created: %v", err)
	}
	if argv := readLog(t, dir, "argv.log"); !strings.Contains(argv, "buildx create --name mcharbor-builder") {
		t.Fatalf("the missing builder was never created:\n%s", argv)
	}
}
