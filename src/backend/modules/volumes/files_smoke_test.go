// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
)

// The only Docker resources the smoke test creates. Everything else it touches is a helper it
// made itself, found by its exact label and this volume.
const (
	smokeVol       = "mcharbor-smoke-vol"
	smokeBystander = "mcharbor-smoke-bystander"
	smokeLeftover  = "mcharbor-smoke-leftover"
)

// smokeEnv turns the smoke test on; it needs a real Docker daemon and changes it.
const smokeEnv = "MCHARBOR_SMOKE_DOCKER"

type smokeRun struct {
	t     *testing.T
	ctx   context.Context
	cli   *client.Client
	image string
	srv   *httptest.Server
	hc    *http.Client
	files *FileService
}

// TestSmokeDocker runs the file browser end to end against the local Docker daemon: the real
// client, helperctr, service, handler, Recovery middleware, an HTTP/2 TLS server and the CLI.
// It is skipped unless MCHARBOR_SMOKE_DOCKER=1.
func TestSmokeDocker(t *testing.T) {
	if os.Getenv(smokeEnv) != "1" {
		t.Skipf("set %s=1 to run against the local Docker daemon", smokeEnv)
	}
	ctx := context.Background()
	cli, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	s := &smokeRun{t: t, ctx: ctx, cli: cli}
	s.refuseExisting()
	if _, err := cli.VolumeCreate(ctx, client.VolumeCreateOptions{Name: smokeVol, Labels: map[string]string{"com.mcharbor.smoke": "true"}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.cleanup)
	if s.image, err = helperctr.Resolve(ctx, cli); err != nil {
		t.Fatalf("resolving the helper image: %v", err)
	}
	t.Logf("helper image: %s", s.image)

	f := newFilesFixture(t)
	f.files.docker = func(context.Context, string) (fileDocker, error) { return cli, nil }
	s.files = f.files
	asWriter := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(context.WithValue(r.Context(), auth.UserContextKey, &auth.User{ID: uWriter, Username: uWriter}))
		f.router.ServeHTTP(w, r)
	})
	s.srv = httptest.NewUnstartedServer(middleware.Recovery(slog.New(slog.NewTextHandler(f.logs, nil)))(asWriter))
	s.srv.EnableHTTP2 = true
	s.srv.StartTLS()
	t.Cleanup(s.srv.Close)
	s.hc = s.srv.Client()

	t.Run("1 copy out and in, read-only and read-write helpers", s.copyOutIn)
	t.Run("2 list download upload edit mkdir rename delete", s.operations)
	t.Run("3 over-cap folder download aborts over HTTP/2", s.overCap)
	t.Run("4 cancelled download removes its helper", s.cancelled)
	t.Run("5 janitor spares an unrelated container", s.janitor)
	t.Run("6 offline image found without a pull", s.offlineImage)
}

func (s *smokeRun) refuseExisting() {
	if _, err := s.cli.VolumeInspect(s.ctx, smokeVol, client.VolumeInspectOptions{}); err == nil {
		s.t.Fatalf("volume %s already exists; remove it by hand first", smokeVol)
	}
	for _, name := range []string{smokeBystander, smokeLeftover} {
		if _, err := s.cli.ContainerInspect(s.ctx, name, client.ContainerInspectOptions{}); err == nil {
			s.t.Fatalf("container %s already exists; remove it by hand first", name)
		}
	}
}

// helpers lists the file browser's helpers on the smoke volume, by exact label and volume.
func (s *smokeRun) helpers() []container.Summary {
	res, err := s.cli.ContainerList(s.ctx, client.ContainerListOptions{All: true,
		Filters: make(client.Filters).Add("label", helperctr.Label+"="+helperPurpose).Add("volume", smokeVol)})
	if err != nil {
		s.t.Fatal(err)
	}
	return res.Items
}

// noHelpers waits up to limit for the smoke volume's helpers to be gone.
func (s *smokeRun) noHelpers(what string, limit time.Duration) {
	s.t.Helper()
	deadline := time.Now().Add(limit)
	for {
		left := s.helpers()
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("%s: %d helper(s) still there after %v", what, len(left), limit)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func (s *smokeRun) removeContainer(name string) {
	if _, err := s.cli.ContainerRemove(context.WithoutCancel(s.ctx), name, client.ContainerRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
		s.t.Errorf("removing %s: %v", name, err)
	}
}

// imageInUse reports whether any container on the daemon runs the helper image; read only.
func (s *smokeRun) imageInUse(id string) []string {
	res, err := s.cli.ContainerList(s.ctx, client.ContainerListOptions{All: true})
	if err != nil {
		s.t.Fatal(err)
	}
	var users []string
	for _, c := range res.Items {
		if c.ImageID == id || c.Image == helperctr.Image || c.Image == id {
			users = append(users, strings.Join(c.Names, ","))
		}
	}
	return users
}

func (s *smokeRun) cleanup() {
	s.removeContainer(smokeLeftover)
	s.removeContainer(smokeBystander)
	for _, c := range s.helpers() {
		s.removeContainer(c.ID)
	}
	if _, err := s.cli.VolumeRemove(context.WithoutCancel(s.ctx), smokeVol, client.VolumeRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
		s.t.Errorf("removing volume %s: %v", smokeVol, err)
	}
	// The helper image was not on this machine before the run, so it goes too, under whichever
	// pinned reference or ID it now has (a docker load changes it), unless something uses it.
	for _, ref := range append([]string{helperctr.Image}, helperctr.ImageIDs...) {
		img, err := s.cli.ImageInspect(s.ctx, ref)
		if err != nil {
			continue
		}
		if users := s.imageInUse(img.ID); len(users) > 0 {
			s.t.Logf("cleanup: leaving %s, used by %v", img.ID, users)
			continue
		}
		if _, err := s.cli.ImageRemove(context.WithoutCancel(s.ctx), img.ID, client.ImageRemoveOptions{}); err != nil {
			s.t.Logf("cleanup: removing the helper image %s: %v", img.ID, err)
		}
	}
}

func (s *smokeRun) spec(readOnly bool) helperctr.Spec {
	return helperctr.Spec{Purpose: helperPurpose, Volume: smokeVol, Target: helperMount, ReadOnly: readOnly, Image: s.image}
}

// header reads the archive header of rel straight from the daemon.
func (s *smokeRun) header(rel string) *tar.Header {
	s.t.Helper()
	var h *tar.Header
	err := helperctr.With(s.ctx, s.cli, s.spec(true), func(ctx context.Context, id string) error {
		res, err := s.cli.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: containerPath(rel)})
		if err != nil {
			return err
		}
		defer closeQuietly(res.Content)
		h, err = tar.NewReader(res.Content).Next()
		return err
	})
	if err != nil {
		s.t.Fatalf("header of %s: %v", rel, err)
	}
	return h
}

func smokeTar(t *testing.T, entries ...*tar.Header) io.Reader {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, h := range entries {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := tw.Write(bytes.Repeat([]byte("s"), int(h.Size))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf
}

// copyOutIn is item 1: a never-started read-write helper takes an archive, a never-started
// read-only one refuses it, and archives come back rebased on the path's base name.
func (s *smokeRun) copyOutIn(t *testing.T) {
	now := time.Now()
	seed := smokeTar(t,
		&tar.Header{Name: "a.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 5, ModTime: now},
		&tar.Header{Name: "owned/", Typeflag: tar.TypeDir, Mode: 0o750, Uid: 1234, Gid: 1234, ModTime: now},
		&tar.Header{Name: "owned/old.cfg", Typeflag: tar.TypeReg, Mode: 0o600, Uid: 4321, Gid: 4321, Size: 3, ModTime: now},
	)
	err := helperctr.With(s.ctx, s.cli, s.spec(false), func(ctx context.Context, id string) error {
		insp, err := s.cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err != nil {
			return err
		}
		if insp.Container.State.Status != container.StateCreated {
			t.Errorf("a write helper for copying is %q, want created and never started", insp.Container.State.Status)
		}
		_, err = s.cli.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: helperMount, Content: seed})
		return err
	})
	if err != nil {
		t.Fatalf("copy into a read-write helper: %v", err)
	}
	s.noHelpers("copy in", 5*time.Second)

	err = helperctr.With(s.ctx, s.cli, s.spec(true), func(ctx context.Context, id string) error {
		insp, err := s.cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
		if err != nil {
			return err
		}
		if insp.Container.State.Status != container.StateCreated {
			t.Errorf("a read helper is %q, want created and never started", insp.Container.State.Status)
		}
		for _, m := range insp.Container.Mounts {
			if m.Type == mount.TypeVolume && m.Name == smokeVol && m.RW {
				t.Error("the read helper mounted the volume read-write")
			}
		}
		if _, err := s.cli.CopyToContainer(ctx, id, client.CopyToContainerOptions{DestinationPath: helperMount,
			Content: smokeTar(t, &tar.Header{Name: "nope", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})}); err == nil {
			t.Error("a read-only helper accepted a copy into the volume")
		} else {
			t.Logf("read-only helper refused the copy: %v", err)
		}
		res, err := s.cli.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: helperMount})
		if err != nil {
			return err
		}
		defer closeQuietly(res.Content)
		var names []string
		tr := tar.NewReader(res.Content)
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return err
			}
			names = append(names, h.Name)
		}
		t.Logf("archive of %s: %v", helperMount, names)
		for _, want := range []string{"v/", "v/a.txt", "v/owned/", "v/owned/old.cfg"} {
			if !slices.Contains(names, want) {
				t.Errorf("the archive of %s lacks %q (Docker's layout is not what listTar expects): %v", helperMount, want, names)
			}
		}
		file, err := s.cli.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: helperMount + "/a.txt"})
		if err != nil {
			return err
		}
		defer closeQuietly(file.Content)
		h, err := tar.NewReader(file.Content).Next()
		if err != nil {
			return err
		}
		if h.Name != "a.txt" || h.Size != 5 {
			t.Errorf("a single file's archive starts with %q (%d bytes), want a.txt", h.Name, h.Size)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read helper: %v", err)
	}
	s.noHelpers("copy out", 5*time.Second)
}

func (s *smokeRun) url(suffix string, q url.Values) string {
	if q == nil {
		q = url.Values{}
	}
	q.Set("env", "e1")
	return s.srv.URL + "/api/volumes/" + smokeVol + "/files" + suffix + "?" + q.Encode()
}

func (s *smokeRun) do(ctx context.Context, method, target string, body io.Reader, ct string) *http.Response {
	s.t.Helper()
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		s.t.Fatal(err)
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v", method, target, err)
	}
	return resp
}

// call runs one request, reads the whole body and wants status.
func (s *smokeRun) call(method, suffix string, q url.Values, body io.Reader, ct string, status int) []byte {
	s.t.Helper()
	resp := s.do(s.ctx, method, s.url(suffix, q), body, ct)
	defer closeQuietly(resp.Body)
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		s.t.Fatalf("%s %s: reading the body: %v", method, suffix, err)
	}
	if resp.StatusCode != status {
		s.t.Fatalf("%s %s: HTTP %d, want %d: %s", method, suffix, resp.StatusCode, status, b)
	}
	if resp.ProtoMajor != 2 {
		s.t.Fatalf("%s %s: answered over HTTP/%d, want HTTP/2", method, suffix, resp.ProtoMajor)
	}
	return b
}

func (s *smokeRun) list(dir string) map[string]FileEntry {
	s.t.Helper()
	var out struct {
		Data FileListing `json:"data"`
	}
	if err := json.Unmarshal(s.call(http.MethodGet, "/", url.Values{"path": {dir}}, nil, "", http.StatusOK), &out); err != nil {
		s.t.Fatal(err)
	}
	m := map[string]FileEntry{}
	for _, e := range out.Data.Entries {
		m[e.Name] = e
	}
	return m
}

func jsonBody(t *testing.T, v any) io.Reader {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(b)
}

// operations is item 2: every route against the real daemon, with ownership checked in the
// volume itself.
func (s *smokeRun) operations(t *testing.T) {
	root := s.list("")
	if root["a.txt"].Type != FileTypeFile || root["owned"].Type != FileTypeDir {
		t.Fatalf("root listing = %+v", root)
	}
	if got := s.call(http.MethodGet, "/download", url.Values{"path": {"a.txt"}}, nil, "", http.StatusOK); string(got) != "sssss" {
		t.Fatalf("download a.txt = %q", got)
	}
	s.noHelpers("list and download", 5*time.Second)

	big := strings.Repeat("B", 20<<20)
	body, ct := multipartBody(t, map[string]string{"big.bin": big})
	s.call(http.MethodPost, "/upload", url.Values{"path": {"owned"}}, body, ct, http.StatusOK)
	if h := s.header("owned/big.bin"); h.Size != int64(len(big)) || h.Uid != 1234 || h.Gid != 1234 || h.Mode&0o7777 != 0o644 {
		t.Fatalf("a new 20 MiB upload = size %d uid %d gid %d mode %o; want 20 MiB, 1234:1234, 0644", h.Size, h.Uid, h.Gid, h.Mode&0o7777)
	}
	body, ct = multipartBody(t, map[string]string{"old.cfg": "new"})
	s.call(http.MethodPost, "/upload", url.Values{"path": {"owned"}, "overwrite": {"true"}}, body, ct, http.StatusOK)
	if h := s.header("owned/old.cfg"); h.Size != 3 || h.Uid != 4321 || h.Gid != 4321 || h.Mode&0o7777 != 0o600 {
		t.Fatalf("a replaced file = size %d uid %d gid %d mode %o; want 4321:4321, 0600", h.Size, h.Uid, h.Gid, h.Mode&0o7777)
	}

	var text struct {
		Data TextFile `json:"data"`
	}
	if err := json.Unmarshal(s.call(http.MethodGet, "/content", url.Values{"path": {"a.txt"}}, nil, "", http.StatusOK), &text); err != nil || text.Data.Content != "sssss" {
		t.Fatalf("open a.txt = %+v, %v", text.Data, err)
	}
	s.call(http.MethodPut, "/content", nil, jsonBody(t, FileWriteRequest{Path: "a.txt", Content: "edited\n"}), "application/json", http.StatusNoContent)
	if got := s.call(http.MethodGet, "/download", url.Values{"path": {"a.txt"}}, nil, "", http.StatusOK); string(got) != "edited\n" {
		t.Fatalf("a.txt after the edit = %q", got)
	}

	s.call(http.MethodPost, "/folders", nil, jsonBody(t, FilePathRequest{Path: "owned/newdir"}), "application/json", http.StatusNoContent)
	if h := s.header("owned/newdir"); h.Typeflag != tar.TypeDir || h.Uid != 1234 || h.Mode&0o7777 != 0o755 {
		t.Fatalf("a new folder = type %c uid %d mode %o; want a folder, 1234, 0755", h.Typeflag, h.Uid, h.Mode&0o7777)
	}

	s.call(http.MethodPost, "/rename", nil, jsonBody(t, FileRenameRequest{Path: "a.txt", NewName: "b.txt"}), "application/json", http.StatusNoContent)
	root = s.list("")
	if _, ok := root["a.txt"]; ok || root["b.txt"].Type != FileTypeFile {
		t.Fatalf("after rename: %+v", root)
	}
	s.call(http.MethodPost, "/rename", nil, jsonBody(t, FileRenameRequest{Path: "b.txt", NewName: "owned"}), "application/json", http.StatusConflict)

	s.call(http.MethodDelete, "/", url.Values{"path": {"owned/newdir"}}, nil, "", http.StatusNoContent)
	if _, ok := s.list("owned")["newdir"]; ok {
		t.Fatal("owned/newdir survived the delete")
	}
	s.noHelpers("writes", 5*time.Second)
}

// buildCLI compiles the mcharbor CLI from this tree once.
func buildCLI(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "mcharbor-cli")
	if os.PathSeparator == '\\' {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = filepath.Join("..", "..", "..", "cli")
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=auto", "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the CLI: %v\n%s", err, out)
	}
	return bin
}

func (s *smokeRun) runCLI(t *testing.T, bin string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(),
		"MCHARBOR_URL="+s.srv.URL, "MCHARBOR_API_KEY=mch_smoke000000000000000", "MCHARBOR_INSECURE=true",
		"MCHARBOR_CONFIG_DIR="+t.TempDir(), "MCHARBOR_NO_KEYRING=1", "MCHARBOR_CONTEXT=", "MCHARBOR_ENV=")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), string(out)
	}
	if err != nil {
		t.Fatalf("running the CLI: %v", err)
	}
	return 0, string(out)
}

// overCap is item 3: with the cap lowered, a folder that passes it mid-stream reaches an HTTP/2
// client as an error, and the CLI refuses the short tar; a folder under the cap still works.
func (s *smokeRun) overCap(t *testing.T) {
	s.call(http.MethodPost, "/folders", nil, jsonBody(t, FilePathRequest{Path: "cap"}), "application/json", http.StatusNoContent)
	chunk := strings.Repeat("c", 800<<10)
	body, ct := multipartBody(t, map[string]string{"one.bin": chunk, "two.bin": chunk})
	s.call(http.MethodPost, "/upload", url.Values{"path": {"cap"}}, body, ct, http.StatusOK)
	s.call(http.MethodPost, "/folders", nil, jsonBody(t, FilePathRequest{Path: "small"}), "application/json", http.StatusNoContent)
	body, ct = multipartBody(t, map[string]string{"tiny.txt": "tiny"})
	s.call(http.MethodPost, "/upload", url.Values{"path": {"small"}}, body, ct, http.StatusOK)

	old := s.files.limits.download
	s.files.limits.download = 1 << 20
	t.Cleanup(func() { s.files.limits.download = old })

	resp := s.do(s.ctx, http.MethodGet, s.url("/download", url.Values{"path": {"cap"}}), nil, "")
	n, readErr := io.Copy(io.Discard, resp.Body)
	if err := resp.Body.Close(); err != nil {
		t.Logf("closing the aborted body: %v", err)
	}
	t.Logf("over-cap download: HTTP/%d %d, %d bytes, read error %v", resp.ProtoMajor, resp.StatusCode, n, readErr)
	if resp.StatusCode != http.StatusOK || resp.ProtoMajor != 2 {
		t.Fatalf("over-cap download began with HTTP/%d %d, want an HTTP/2 200 that is then cut", resp.ProtoMajor, resp.StatusCode)
	}
	if readErr == nil {
		t.Fatal("the over-cap download ended with a clean EOF; the client cannot tell it is short")
	}

	bin := buildCLI(t)
	dir := t.TempDir()
	short := filepath.Join(dir, "cap.tar")
	code, out := s.runCLI(t, bin, "volume", "files", "get", smokeVol+":cap", "--env", "e1", "--output-file", short)
	t.Logf("CLI over cap: exit %d: %s", code, strings.TrimSpace(out))
	if code == 0 {
		t.Fatal("the CLI accepted the over-cap folder download")
	}
	if _, err := os.Stat(short); !os.IsNotExist(err) {
		t.Fatalf("the CLI left the partial download: %v", err)
	}
	whole := filepath.Join(dir, "small.tar")
	if code, out := s.runCLI(t, bin, "volume", "files", "get", smokeVol+":small", "--env", "e1", "--output-file", whole); code != 0 {
		t.Fatalf("the CLI refused a folder under the cap: exit %d: %s", code, out)
	}
	s.noHelpers("over-cap download", 5*time.Second)
}

// cancelled is item 4: a client that goes away mid-download leaves no helper behind.
func (s *smokeRun) cancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(s.ctx)
	resp := s.do(ctx, http.MethodGet, s.url("/download", url.Values{"path": {"owned/big.bin"}}), nil, "")
	buf := make([]byte, 64<<10)
	if _, err := io.ReadFull(resp.Body, buf); err != nil {
		t.Fatalf("reading the start of the download: %v", err)
	}
	if len(s.helpers()) == 0 {
		t.Log("note: the helper was already gone before the cancel")
	}
	cancel()
	if err := resp.Body.Close(); err != nil {
		t.Logf("closing the cancelled body: %v", err)
	}
	start := time.Now()
	s.noHelpers("cancelled download", 5*time.Second)
	t.Logf("helper gone %v after the cancel", time.Since(start).Round(10*time.Millisecond))
}

// janitor is item 5: Sweep removes a labelled leftover and leaves an unrelated running container.
func (s *smokeRun) janitor(t *testing.T) {
	if _, err := s.cli.ContainerCreate(s.ctx, client.ContainerCreateOptions{Name: smokeBystander,
		Config: &container.Config{Image: s.image, Cmd: []string{"sleep", "300"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.cli.ContainerStart(s.ctx, smokeBystander, client.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.cli.ContainerCreate(s.ctx, client.ContainerCreateOptions{Name: smokeLeftover,
		Config:     &container.Config{Image: s.image, Entrypoint: []string{"/nonexistent-mcharbor-helper"}, Labels: map[string]string{helperctr.Label: helperPurpose}},
		HostConfig: &container.HostConfig{Mounts: []mount.Mount{{Type: mount.TypeVolume, Source: smokeVol, Target: helperMount, ReadOnly: true}}}}); err != nil {
		t.Fatal(err)
	}
	all, err := s.cli.ContainerList(s.ctx, client.ContainerListOptions{All: true, Filters: make(client.Filters).Add("label", helperctr.Label+"="+helperPurpose)})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range all.Items {
		if !slices.Contains(c.Names, "/"+smokeLeftover) {
			t.Skipf("another %s helper exists (%v); not sweeping someone else's", helperPurpose, c.Names)
		}
	}
	n, err := helperctr.Sweep(s.ctx, s.cli, helperPurpose, 0, time.Now().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.cli.ContainerInspect(s.ctx, smokeLeftover, client.ContainerInspectOptions{}); !cerrdefs.IsNotFound(err) {
		t.Fatalf("the labelled leftover survived the sweep (removed %d): %v", n, err)
	}
	by, err := s.cli.ContainerInspect(s.ctx, smokeBystander, client.ContainerInspectOptions{})
	if err != nil || !by.Container.State.Running {
		t.Fatalf("the bystander did not survive the sweep: %v", err)
	}
	t.Logf("sweep removed %d; %s still running", n, smokeBystander)
	s.removeContainer(smokeBystander)
}

// noPull is the real client with pulling switched off, so Resolve can only use what is local.
type noPull struct {
	*client.Client
	pulls int
}

func (n *noPull) ImagePull(context.Context, string, client.ImagePullOptions) (client.ImagePullResponse, error) {
	n.pulls++
	return nil, errors.New("smoke: a pull was attempted")
}

// offlineImage is item 6: the pinned image saved, removed and loaded back is found without a pull.
func (s *smokeRun) offlineImage(t *testing.T) {
	img, err := s.cli.ImageInspect(s.ctx, s.image)
	if err != nil {
		t.Fatal(err)
	}
	if users := s.imageInUse(img.ID); len(users) > 0 {
		t.Skipf("the helper image %s is used by %v; not removing it", img.ID, users)
	}
	saved, err := s.cli.ImageSave(s.ctx, []string{s.image}, client.ImageSaveWithPlatforms(ocispec.Platform{OS: "linux", Architecture: img.Architecture}))
	if err != nil {
		t.Fatal(err)
	}
	archive, err := io.ReadAll(saved)
	closeQuietly(saved)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.cli.ImageRemove(s.ctx, img.ID, client.ImageRemoveOptions{}); err != nil {
		t.Fatalf("removing the helper image: %v", err)
	}
	for _, ref := range append([]string{helperctr.Image}, helperctr.ImageIDs...) {
		if _, err := s.cli.ImageInspect(s.ctx, ref); !cerrdefs.IsNotFound(err) {
			t.Fatalf("the helper image is still there as %s after removal: %v", ref, err)
		}
	}
	loaded, err := s.cli.ImageLoad(s.ctx, bytes.NewReader(archive), client.ImageLoadWithQuiet(true))
	if err != nil {
		t.Fatal(err)
	}
	msg, err := io.ReadAll(loaded)
	closeQuietly(loaded)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("docker load: %s", strings.TrimSpace(string(msg)))
	_, byDigest := s.cli.ImageInspect(s.ctx, helperctr.Image)
	t.Logf("after load, the pinned digest reference resolves: %v", byDigest == nil)

	np := &noPull{Client: s.cli}
	ref, err := helperctr.Resolve(s.ctx, np)
	if err != nil || np.pulls != 0 {
		t.Fatalf("Resolve after docker load = %q, %v with %d pull(s); want the loaded image and no pull", ref, err, np.pulls)
	}
	if ref != helperctr.Image && !slices.Contains(helperctr.ImageIDs, ref) {
		t.Fatalf("Resolve returned %q, neither the pinned reference nor a pinned ID", ref)
	}
	t.Logf("Resolve found the loaded image as %s", ref)
	if _, err := s.files.List(s.ctx, "e1", smokeVol, ""); err != nil {
		t.Fatalf("a listing with the loaded image: %v", err)
	}
}
