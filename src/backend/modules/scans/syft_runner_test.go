// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"iter"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/jsonstream"
	dockerclient "github.com/moby/moby/client"

	plugin "github.com/therealmcsparrow/mcharbor/core/plugin"
)

const syftSPDXFixture = `{"spdxVersion":"SPDX-2.3","SPDXID":"SPDXRef-DOCUMENT","name":"/mcharbor-sbom/image.tar",
"packages":[{"name":"github.com/rhysd/actionlint","versionInfo":"v1.7.7","SPDXID":"SPDXRef-Package-go-module-1",
"externalRefs":[{"referenceCategory":"PACKAGE-MANAGER","referenceType":"purl","referenceLocator":"pkg:golang/github.com/rhysd/actionlint@v1.7.7"}]}]}`

// fakeSyftDocker records what the runner asks of the builder's daemon.
type fakeSyftDocker struct {
	haveSyft   bool
	pulled     []string
	saved      []byte
	created    *dockerclient.ContainerCreateOptions
	copiedIn   map[string][]byte
	started    bool
	exitCode   int
	sbom       []byte
	stderr     string
	removed    []string
	rmVolumes  bool
	inspectHit int
}

func (f *fakeSyftDocker) ImageInspect(_ context.Context, ref string, _ ...dockerclient.ImageInspectOption) (dockerclient.ImageInspectResult, error) {
	if ref == syftImage && !f.haveSyft {
		return dockerclient.ImageInspectResult{}, cerrdefs.ErrNotFound
	}
	return dockerclient.ImageInspectResult{}, nil
}

type pullResult struct{ io.ReadCloser }

func (pullResult) Wait(context.Context) error { return nil }

func (pullResult) JSONMessages(context.Context) iter.Seq2[jsonstream.Message, error] {
	return func(func(jsonstream.Message, error) bool) {}
}

func (f *fakeSyftDocker) ImagePull(_ context.Context, ref string, _ dockerclient.ImagePullOptions) (dockerclient.ImagePullResponse, error) {
	f.pulled = append(f.pulled, ref)
	return pullResult{io.NopCloser(strings.NewReader(`{"status":"done"}`))}, nil
}

func (f *fakeSyftDocker) ImageSave(_ context.Context, ids []string, _ ...dockerclient.ImageSaveOption) (dockerclient.ImageSaveResult, error) {
	return io.NopCloser(bytes.NewReader(f.saved)), nil
}

func (f *fakeSyftDocker) ContainerCreate(_ context.Context, o dockerclient.ContainerCreateOptions) (dockerclient.ContainerCreateResult, error) {
	f.created = &o
	return dockerclient.ContainerCreateResult{ID: "c-syft"}, nil
}

func (f *fakeSyftDocker) CopyToContainer(_ context.Context, _ string, o dockerclient.CopyToContainerOptions) (dockerclient.CopyToContainerResult, error) {
	f.copiedIn = map[string][]byte{}
	tr := tar.NewReader(o.Content)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return dockerclient.CopyToContainerResult{}, err
		}
		b, err := io.ReadAll(tr)
		if err != nil {
			return dockerclient.CopyToContainerResult{}, err
		}
		f.copiedIn[path.Join(o.DestinationPath, h.Name)] = b
	}
	return dockerclient.CopyToContainerResult{}, nil
}

func (f *fakeSyftDocker) ContainerStart(context.Context, string, dockerclient.ContainerStartOptions) (dockerclient.ContainerStartResult, error) {
	f.started = true
	return dockerclient.ContainerStartResult{}, nil
}

func (f *fakeSyftDocker) ContainerInspect(context.Context, string, dockerclient.ContainerInspectOptions) (dockerclient.ContainerInspectResult, error) {
	f.inspectHit++
	st := &container.State{Status: container.StateRunning, Running: true}
	if f.inspectHit > 1 {
		st = &container.State{Status: container.StateExited, ExitCode: f.exitCode}
	}
	return dockerclient.ContainerInspectResult{Container: container.InspectResponse{State: st}}, nil
}

func (f *fakeSyftDocker) ContainerLogs(context.Context, string, dockerclient.ContainerLogsOptions) (dockerclient.ContainerLogsResult, error) {
	// One multiplexed stderr frame: stream byte, three zero bytes, big-endian length.
	frame := []byte{byte(stdcopy.Stderr), 0, 0, 0, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(frame[4:], uint32(len(f.stderr)))
	return io.NopCloser(bytes.NewReader(append(frame, f.stderr...))), nil
}

func (f *fakeSyftDocker) CopyFromContainer(_ context.Context, _ string, o dockerclient.CopyFromContainerOptions) (dockerclient.CopyFromContainerResult, error) {
	if o.SourcePath != syftWorkDir+"/"+syftOutputName {
		return dockerclient.CopyFromContainerResult{}, cerrdefs.ErrNotFound
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: syftOutputName, Mode: 0o644, Size: int64(len(f.sbom))}); err != nil {
		return dockerclient.CopyFromContainerResult{}, err
	}
	if _, err := tw.Write(f.sbom); err != nil {
		return dockerclient.CopyFromContainerResult{}, err
	}
	if err := tw.Close(); err != nil {
		return dockerclient.CopyFromContainerResult{}, err
	}
	return dockerclient.CopyFromContainerResult{Content: io.NopCloser(&buf)}, nil
}

func (f *fakeSyftDocker) ContainerRemove(_ context.Context, id string, o dockerclient.ContainerRemoveOptions) (dockerclient.ContainerRemoveResult, error) {
	if o.Force {
		f.removed = append(f.removed, id)
		f.rmVolumes = o.RemoveVolumes
	}
	return dockerclient.ContainerRemoveResult{}, nil
}

func testRunner(t *testing.T) syftRunner {
	r := newSyftRunner()
	r.poll = time.Millisecond
	r.tempDir = t.TempDir()
	return r
}

// TestSyftRunnerScansTheSavedImageOfflineWithThePinnedImage guards the SPDX path: the
// pinned Syft image runs on the builder with no network and no capabilities, reads the
// image only from the archive copied in (never the socket, never an attached stream),
// and the document is copied out and the container removed.
func TestSyftRunnerScansTheSavedImageOfflineWithThePinnedImage(t *testing.T) {
	f := &fakeSyftDocker{saved: []byte("IMAGE-ARCHIVE"), sbom: []byte(syftSPDXFixture)}
	doc, err := testRunner(t).run(context.Background(), f, "reg.example/team/app:1.4.0")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if string(doc) != syftSPDXFixture {
		t.Fatalf("doc = %q", doc)
	}
	if !slices.Equal(f.pulled, []string{syftImage}) || !strings.Contains(syftImage, "@sha256:e97e20b6e6d1699c60296b66ab337941724f9bd06ac279d893eda89601fc4b2a") {
		t.Fatalf("pulled %v, want only the digest-pinned syft image", f.pulled)
	}
	c := f.created
	if c == nil || c.Config.Image != syftImage {
		t.Fatalf("created %+v, want the pinned image", c)
	}
	hc := c.HostConfig
	if hc.NetworkMode != "none" || !slices.Equal(hc.CapDrop, []string{"ALL"}) || !slices.Contains(hc.SecurityOpt, "no-new-privileges") ||
		len(hc.Mounts) != 0 || len(hc.Binds) != 0 || hc.Privileged {
		t.Fatalf("host config %+v must be offline, unprivileged and mount nothing", hc)
	}
	if c.Config.AttachStdin || c.Config.OpenStdin || c.Config.Tty {
		t.Fatalf("config %+v must not attach a stream", c.Config)
	}
	if !slices.Contains(c.Config.Cmd, "docker-archive:"+syftWorkDir+"/image.tar") || !slices.Contains(c.Config.Cmd, "spdx-json="+syftWorkDir+"/"+syftOutputName) {
		t.Fatalf("cmd %v must read the copied archive and write SPDX", c.Config.Cmd)
	}
	if got := f.copiedIn["/mcharbor-sbom/image.tar"]; string(got) != "IMAGE-ARCHIVE" {
		t.Fatalf("copied in %v, want the saved archive at /mcharbor-sbom/image.tar", f.copiedIn)
	}
	if !f.started || !slices.Equal(f.removed, []string{"c-syft"}) {
		t.Fatalf("started=%v removed=%v", f.started, f.removed)
	}
}

func TestSyftRunnerReportsAFailedRunAndCleansUp(t *testing.T) {
	f := &fakeSyftDocker{haveSyft: true, saved: []byte("x"), exitCode: 1, stderr: "could not read image archive: unexpected EOF"}
	_, err := testRunner(t).run(context.Background(), f, "app:1")
	if err == nil || !strings.Contains(err.Error(), "unexpected EOF") || !strings.Contains(err.Error(), "exited 1") {
		t.Fatalf("err = %v, want the exit code and syft's stderr", err)
	}
	if len(f.pulled) != 0 {
		t.Fatalf("pulled %v although the pinned image was present", f.pulled)
	}
	if !slices.Equal(f.removed, []string{"c-syft"}) {
		t.Fatalf("removed %v, want the container removed on failure", f.removed)
	}
}

func TestSyftRunnerRefusesOversizedInputAndOutput(t *testing.T) {
	r := testRunner(t)
	r.maxArchive = 4
	f := &fakeSyftDocker{haveSyft: true, saved: []byte("too large")}
	if _, err := r.run(context.Background(), f, "app:1"); !errors.Is(err, ErrSyftArchiveTooLarge) {
		t.Fatalf("archive err = %v, want ErrSyftArchiveTooLarge", err)
	}
	if f.created != nil {
		t.Fatal("an oversized archive must stop before a container is created")
	}

	f = &fakeSyftDocker{haveSyft: true, saved: []byte("x"), sbom: bytes.Repeat([]byte("a"), maxSyftSBOMBytes+1)}
	if _, err := testRunner(t).run(context.Background(), f, "app:1"); !errors.Is(err, ErrSBOMDocumentTooLarge) {
		t.Fatalf("sbom err = %v, want ErrSBOMDocumentTooLarge", err)
	}
	if !slices.Equal(f.removed, []string{"c-syft"}) {
		t.Fatalf("removed %v", f.removed)
	}
}

func TestSyftSPDXParsesIntoPackages(t *testing.T) {
	pkgs, err := ParseSBOM(plugin.SBOMFormatSPDX, []byte(syftSPDXFixture))
	if err != nil || len(pkgs) != 1 || pkgs[0].Name != "github.com/rhysd/actionlint" {
		t.Fatalf("ParseSBOM = %+v, %v", pkgs, err)
	}
}
