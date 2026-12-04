// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	dockerclient "github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/docker"
	plugin "github.com/therealmcsparrow/mcharbor/core/plugin"
)

// syftImage is Syft v1.57.2 pinned by digest, the same build scripts/development/build-plugin.sh
// uses for plugin SBOMs; bumping it is a toolchain change recorded in the dependency inventory.
const syftImage = "anchore/syft@sha256:e97e20b6e6d1699c60296b66ab337941724f9bd06ac279d893eda89601fc4b2a"

// SyftScanner is the scanner name an SPDX document generated here is stored under.
const SyftScanner = "syft"

const (
	syftWorkDir         = "/mcharbor-sbom"
	syftOutputName      = "sbom.spdx.json"
	syftRunnerLabel     = "com.mcharbor.sbom-runner"
	defaultSyftArchive  = int64(16) << 30
	defaultSyftTimeout  = 20 * time.Minute
	defaultSyftPoll     = 2 * time.Second
	syftStderrTailBytes = 4096
	maxSyftSBOMBytes    = plugin.MaxSBOMBytes
	syftArchivePattern  = "mcharbor-syft-*.tar"
	syftTmpfsOptions    = "rw,noexec,nosuid,size=64m"
)

// syftMemoryLimit and syftPidsLimit bound one Syft run, which parses an untrusted image; a run
// past the memory ceiling is reported as "syft ran out of memory" rather than starving the builder.
const (
	syftMemoryLimit = int64(2) << 30
	syftPidsLimit   = int64(256)
)

// ErrSyftArchiveTooLarge is returned when the image archive exceeds the runner's limit,
// which bounds the temporary file the archive passes through on this host.
var ErrSyftArchiveTooLarge = errors.New("scans: image archive exceeds the SPDX generator's size limit")

// syftDocker is the slice of the Docker client the runner needs. Every call is a plain
// request/response or a streamed body, so it travels the agent transport; nothing attaches.
type syftDocker interface {
	ImageInspect(ctx context.Context, ref string, opts ...dockerclient.ImageInspectOption) (dockerclient.ImageInspectResult, error)
	ImagePull(ctx context.Context, ref string, opts dockerclient.ImagePullOptions) (dockerclient.ImagePullResponse, error)
	ImageSave(ctx context.Context, ids []string, opts ...dockerclient.ImageSaveOption) (dockerclient.ImageSaveResult, error)
	ContainerCreate(ctx context.Context, opts dockerclient.ContainerCreateOptions) (dockerclient.ContainerCreateResult, error)
	CopyToContainer(ctx context.Context, id string, opts dockerclient.CopyToContainerOptions) (dockerclient.CopyToContainerResult, error)
	ContainerStart(ctx context.Context, id string, opts dockerclient.ContainerStartOptions) (dockerclient.ContainerStartResult, error)
	ContainerInspect(ctx context.Context, id string, opts dockerclient.ContainerInspectOptions) (dockerclient.ContainerInspectResult, error)
	ContainerLogs(ctx context.Context, id string, opts dockerclient.ContainerLogsOptions) (dockerclient.ContainerLogsResult, error)
	CopyFromContainer(ctx context.Context, id string, opts dockerclient.CopyFromContainerOptions) (dockerclient.CopyFromContainerResult, error)
	ContainerRemove(ctx context.Context, id string, opts dockerclient.ContainerRemoveOptions) (dockerclient.ContainerRemoveResult, error)
}

// syftRunner generates an SPDX document of an image on the daemon that holds it. The image
// is saved through the API and copied into a created Syft container with no network, no
// capabilities, a read-only root and no host mounts, so Syft never sees the Docker socket or a
// registry credential; it writes only to its own anonymous volume and a small /tmp tmpfs.
type syftRunner struct {
	image      string
	maxArchive int64
	timeout    time.Duration
	poll       time.Duration
	tempDir    string
}

func newSyftRunner() syftRunner {
	return syftRunner{image: syftImage, maxArchive: defaultSyftArchive, timeout: defaultSyftTimeout, poll: defaultSyftPoll}
}

// run returns the SPDX JSON of imageRef. The whole run is bounded by r.timeout, not by
// docker.CallTimeout, because the archive can be gigabytes over the agent transport.
func (r syftRunner) run(ctx context.Context, cli syftDocker, imageRef string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	if err := r.ensureImage(ctx, cli); err != nil {
		return nil, err
	}
	archive, size, err := r.saveImage(ctx, cli, imageRef)
	if err != nil {
		return nil, err
	}
	defer r.discard(archive)

	pids := syftPidsLimit
	created, err := cli.ContainerCreate(ctx, dockerclient.ContainerCreateOptions{
		Config: &container.Config{
			Image: r.image,
			Cmd: []string{"docker-archive:" + syftWorkDir + "/image.tar",
				"-o", "spdx-json=" + syftWorkDir + "/" + syftOutputName, "-q"},
			// Syft unpacks the image under TMPDIR; on the disk-backed work volume a large image
			// costs disk, where on the tmpfs it would count against the memory ceiling. The
			// cache goes to the tmpfs because the root filesystem is read-only.
			Env:     []string{"SYFT_CHECK_FOR_APP_UPDATE=false", "TMPDIR=" + syftWorkDir + "/tmp", "XDG_CACHE_HOME=/tmp/cache"},
			Labels:  map[string]string{syftRunnerLabel: "true"},
			Volumes: map[string]struct{}{syftWorkDir: {}},
		},
		HostConfig: &container.HostConfig{
			NetworkMode:    "none",
			CapDrop:        []string{"ALL"},
			SecurityOpt:    []string{"no-new-privileges"},
			ReadonlyRootfs: true,
			Tmpfs:          map[string]string{"/tmp": syftTmpfsOptions},
			Resources:      container.Resources{Memory: syftMemoryLimit, PidsLimit: &pids},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("creating the syft container: %w", err)
	}
	defer r.remove(ctx, cli, created.ID)

	if err := r.copyArchive(ctx, cli, created.ID, archive, size); err != nil {
		return nil, err
	}
	if _, err := cli.ContainerStart(ctx, created.ID, dockerclient.ContainerStartOptions{}); err != nil {
		return nil, fmt.Errorf("starting the syft container: %w", err)
	}
	code, err := r.wait(ctx, cli, created.ID)
	if err != nil {
		return nil, err
	}
	if code != 0 {
		return nil, fmt.Errorf("syft exited %d: %s", code, r.stderrTail(ctx, cli, created.ID))
	}
	return r.readOutput(ctx, cli, created.ID)
}

// ensureImage pulls the pinned image only when the daemon does not already hold it.
func (r syftRunner) ensureImage(ctx context.Context, cli syftDocker) error {
	callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	_, err := cli.ImageInspect(callCtx, r.image)
	cancel()
	if err == nil {
		return nil
	}
	if !cerrdefs.IsNotFound(err) {
		return fmt.Errorf("inspecting the syft image: %w", err)
	}
	resp, err := cli.ImagePull(ctx, r.image, dockerclient.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("pulling the syft image: %w", err)
	}
	defer func() {
		if cerr := resp.Close(); cerr != nil {
			slog.Warn("sbom: closing the syft pull stream failed", "error", cerr)
		}
	}()
	if err := resp.Wait(ctx); err != nil {
		return fmt.Errorf("pulling the syft image: %w", err)
	}
	return nil
}

// saveImage writes the image archive to a temporary file, because the copy into the
// container needs its size up front and the save stream does not carry one.
func (r syftRunner) saveImage(ctx context.Context, cli syftDocker, imageRef string) (*os.File, int64, error) {
	rc, err := cli.ImageSave(ctx, []string{imageRef})
	if err != nil {
		return nil, 0, fmt.Errorf("saving the image: %w", err)
	}
	defer func() {
		if cerr := rc.Close(); cerr != nil {
			slog.Warn("sbom: closing the image archive stream failed", "error", cerr)
		}
	}()
	f, err := os.CreateTemp(r.tempDir, syftArchivePattern)
	if err != nil {
		return nil, 0, fmt.Errorf("creating the archive file: %w", err)
	}
	n, err := io.Copy(f, io.LimitReader(rc, r.maxArchive+1))
	if err == nil && n > r.maxArchive {
		err = ErrSyftArchiveTooLarge
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		r.discard(f)
		return nil, 0, fmt.Errorf("saving the image: %w", err)
	}
	return f, n, nil
}

func (r syftRunner) discard(f *os.File) {
	name := f.Name()
	if err := f.Close(); err != nil {
		slog.Warn("sbom: closing the archive file failed", "error", err)
	}
	if err := os.Remove(name); err != nil {
		slog.Warn("sbom: removing the archive file failed", "error", err)
	}
}

// copyArchive streams the archive into the created container's work volume as image.tar,
// with the tmp directory TMPDIR names. The destination is the volume itself, because the
// daemon refuses a copy onto a read-only root filesystem.
func (r syftRunner) copyArchive(ctx context.Context, cli syftDocker, id string, archive *os.File, size int64) error {
	pr, pw := io.Pipe()
	done := make(chan struct{})
	// goroutine lifecycle: ends when the archive is written or the pipe is closed below; joined through done.
	go func() {
		defer close(done)
		if cerr := pw.CloseWithError(writeSyftInput(pw, archive, size)); cerr != nil {
			slog.Warn("sbom: closing the archive pipe failed", "error", cerr)
		}
	}()
	_, err := cli.CopyToContainer(ctx, id, dockerclient.CopyToContainerOptions{DestinationPath: syftWorkDir, Content: pr})
	// Closing the reader unblocks the writer when the daemon stopped reading early.
	if cerr := pr.CloseWithError(io.ErrClosedPipe); cerr != nil {
		slog.Warn("sbom: closing the archive pipe failed", "error", cerr)
	}
	<-done
	if err != nil {
		return fmt.Errorf("copying the image archive into the syft container: %w", err)
	}
	return nil
}

func writeSyftInput(w io.Writer, archive io.Reader, size int64) error {
	tw := tar.NewWriter(w)
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "tmp/", Mode: 0o700}); err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "image.tar", Mode: 0o400, Size: size}); err != nil {
		return err
	}
	if _, err := io.CopyN(tw, archive, size); err != nil {
		return err
	}
	return tw.Close()
}

// wait polls the container's state rather than calling ContainerWait, whose long-held
// request the agent transport answers no better than a short inspect every r.poll.
func (r syftRunner) wait(ctx context.Context, cli syftDocker, id string) (int, error) {
	for {
		callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
		res, err := cli.ContainerInspect(callCtx, id, dockerclient.ContainerInspectOptions{})
		cancel()
		if err != nil {
			return 0, fmt.Errorf("inspecting the syft container: %w", err)
		}
		if st := res.Container.State; st != nil && (st.Status == container.StateExited || st.Status == container.StateDead) {
			if st.OOMKilled {
				return 0, errors.New("syft ran out of memory")
			}
			return st.ExitCode, nil
		}
		select {
		case <-ctx.Done():
			return 0, fmt.Errorf("waiting for syft: %w", ctx.Err())
		case <-time.After(r.poll):
		}
	}
}

// stderrTail returns the end of Syft's stderr for the run's error, or a note that it could
// not be read; it never fails the caller, which is already reporting a failure.
func (r syftRunner) stderrTail(ctx context.Context, cli syftDocker, id string) string {
	callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	rc, err := cli.ContainerLogs(callCtx, id, dockerclient.ContainerLogsOptions{ShowStderr: true, Tail: "20"})
	if err != nil {
		return "stderr unavailable"
	}
	defer func() {
		if cerr := rc.Close(); cerr != nil {
			slog.Warn("sbom: closing the syft log stream failed", "error", cerr)
		}
	}()
	var stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(io.Discard, &stderr, io.LimitReader(rc, 64<<10)); err != nil && stderr.Len() == 0 {
		return "stderr unavailable"
	}
	out := strings.TrimSpace(stderr.String())
	if len(out) > syftStderrTailBytes {
		out = out[len(out)-syftStderrTailBytes:]
	}
	return out
}

// readOutput copies the SPDX document out of the stopped container.
func (r syftRunner) readOutput(ctx context.Context, cli syftDocker, id string) ([]byte, error) {
	callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	res, err := cli.CopyFromContainer(callCtx, id, dockerclient.CopyFromContainerOptions{SourcePath: syftWorkDir + "/" + syftOutputName})
	if err != nil {
		return nil, fmt.Errorf("reading the SPDX document: %w", err)
	}
	defer func() {
		if cerr := res.Content.Close(); cerr != nil {
			slog.Warn("sbom: closing the SPDX copy stream failed", "error", cerr)
		}
	}()
	tr := tar.NewReader(res.Content)
	h, err := tr.Next()
	if err != nil {
		return nil, fmt.Errorf("reading the SPDX document: %w", err)
	}
	if h.Typeflag != tar.TypeReg {
		return nil, errors.New("reading the SPDX document: not a regular file")
	}
	doc, err := io.ReadAll(io.LimitReader(tr, maxSyftSBOMBytes+1))
	if err != nil {
		return nil, fmt.Errorf("reading the SPDX document: %w", err)
	}
	if len(doc) > maxSyftSBOMBytes {
		return nil, ErrSBOMDocumentTooLarge
	}
	return doc, nil
}

// remove force-removes the runner's container and its work volume even when ctx has ended.
func (r syftRunner) remove(ctx context.Context, cli syftDocker, id string) {
	rmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), docker.CallTimeout)
	defer cancel()
	if _, err := cli.ContainerRemove(rmCtx, id, dockerclient.ContainerRemoveOptions{Force: true, RemoveVolumes: true}); err != nil {
		slog.Warn("sbom: removing the syft container failed", "container", id, "error", err)
	}
}
