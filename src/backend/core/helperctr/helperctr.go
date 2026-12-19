// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package helperctr creates the short-lived helper containers that reach inside a Docker volume
// through the Docker API alone, so a remote agent needs no new message and no host path is read.
// It was copied from core/docker's helper code rather than added there, because core/docker is
// plugin-linked and an edit to it unloads every built plugin.
//
// Layer: platform.
package helperctr

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
)

// Image is busybox 1.37.0 pinned by its index (manifest list) digest, so every helper runs the
// same bytes; a bump changes this constant, Tag and ImageIDs together.
const Image = "busybox@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028"

// Tag is the tag the pinned index is published under. A host loaded with `docker load` knows the
// image only by this tag and its ID, so Resolve accepts the tag when the ID is one of ImageIDs.
const Tag = "busybox:1.37.0"

// ImageIDs are the IDs the pinned image can have once on a daemon; docker load keeps the ID and
// drops RepoDigests. The classic image store uses the config digest. The containerd image store
// uses the digest of what was loaded: the index, or the platform manifest when the archive held
// one platform (seen in the Docker Desktop smoke test). Platforms: linux/amd64, arm64, arm/v7.
var ImageIDs = []string{
	// config digests (classic store)
	"sha256:6829467b9c16a1c6e24da47133fdfd63f0a297a39d39e3d642c3454b2d03ceb2",
	"sha256:a820ce839666adbdb54a031b78aee98577c9156cafbe011c8fd0589b12ead7f5",
	"sha256:5380bb59e74e283513b17ba997af1c9c6cde25bf672a3092064e5cf48b122527",
	// platform manifest digests (containerd store, single-platform archive)
	"sha256:aa0fa572d0630601cc88d8f42cd617c4703cef2448bef4a1dbfdcd7c64c39e8a",
	"sha256:049bef498eca568213ceea298e0548f7c0fdf95aa5fd4e5e69688b8fc4b723a4",
	"sha256:d61849a69f8765969a0ba964166b8f0d9dc3f01e59f67b42b0649a42988150c1",
	// index digest (containerd store, whole index)
	"sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028",
}

// Label is the key core/docker's self-protection reads as "a McHarbor helper"; its value names the
// purpose, which is what Sweep filters on.
const Label = "com.mcharbor.helper"

// CallTimeout bounds one plain request to the daemon, matching core/docker.CallTimeout.
const CallTimeout = 30 * time.Second

// RunTimeout bounds a started helper from start to exit; deleting a large tree takes a while.
const RunTimeout = 10 * time.Minute

// MaxLifetime bounds everything done with one With helper, so no live helper reaches JanitorAge.
const MaxLifetime = 30 * time.Minute

// JanitorAge is how old a helper must be before Sweep treats it as a leftover.
const JanitorAge = time.Hour

// maxOutputBytes caps what Run returns of a helper's output.
const maxOutputBytes = 4096

// ErrImageUnavailable is returned when the helper image is missing and the pull failed, which on
// an offline host means the operator has to load the image by hand.
var ErrImageUnavailable = errors.New("helperctr: helper image is not present and could not be pulled")

// Docker is the slice of the Docker client a helper needs. Every call is a plain request or a
// streamed body, so it travels the remote-agent transport unchanged.
type Docker interface {
	ImageInspect(ctx context.Context, ref string, opts ...client.ImageInspectOption) (client.ImageInspectResult, error)
	ImagePull(ctx context.Context, ref string, opts client.ImagePullOptions) (client.ImagePullResponse, error)
	ContainerCreate(ctx context.Context, opts client.ContainerCreateOptions) (client.ContainerCreateResult, error)
	ContainerStart(ctx context.Context, id string, opts client.ContainerStartOptions) (client.ContainerStartResult, error)
	ContainerWait(ctx context.Context, id string, opts client.ContainerWaitOptions) client.ContainerWaitResult
	ContainerLogs(ctx context.Context, id string, opts client.ContainerLogsOptions) (client.ContainerLogsResult, error)
	ContainerRemove(ctx context.Context, id string, opts client.ContainerRemoveOptions) (client.ContainerRemoveResult, error)
	ContainerList(ctx context.Context, opts client.ContainerListOptions) (client.ContainerListResult, error)
}

// Spec describes one helper: which volume it mounts where, and whether it may write.
type Spec struct {
	Purpose  string
	Volume   string
	Target   string
	ReadOnly bool
	// Image is the reference Resolve returned; empty means the pinned Image.
	Image string
	// CapAdd is granted on top of an empty capability set; only a started helper uses it.
	CapAdd []string
	// Network, MemoryBytes, PidsLimit, Entrypoint, Env and WorkingDir are for a tool helper (a
	// buildpack CLI) that needs more than a volume browser; the zero values keep the browse
	// profile: no network, 64 MiB, 16 pids, the image's own entrypoint.
	Network     string
	MemoryBytes int64
	PidsLimit   int64
	Entrypoint  []string
	Env         []string
	WorkingDir  string
	// OutputBytes raises how much of a started helper's output Run returns above the 4 KiB default.
	OutputBytes int64
	// Tmpfs mounts memory-backed folders (path -> options) over a read-only root, for a tool that
	// insists on writing below /tmp.
	Tmpfs map[string]string
	// Binds mounts host folders, for the importer reading a stacks folder whose tool is gone and
	// copying a stack's data; Volume may then be empty. Only a bind marked Writable is read-write.
	Binds []Bind
}

// Bind is one host folder a helper mounts.
type Bind struct {
	Source   string
	Target   string
	Writable bool
}

// mounts returns the volume mount, when Spec names one, followed by every host bind.
func (spec Spec) mounts() []mount.Mount {
	var out []mount.Mount
	if spec.Volume != "" {
		out = append(out, mount.Mount{
			Type:          mount.TypeVolume,
			Source:        spec.Volume,
			Target:        spec.Target,
			ReadOnly:      spec.ReadOnly,
			VolumeOptions: &mount.VolumeOptions{NoCopy: true},
		})
	}
	for _, b := range spec.Binds {
		out = append(out, mount.Mount{Type: mount.TypeBind, Source: b.Source, Target: b.Target, ReadOnly: !b.Writable})
	}
	return out
}

// EnsureImage makes sure ref (a digest-pinned reference) is on the daemon, pulling it when it is
// not; an offline host fails with ErrImageUnavailable and the operator loads the image by hand.
func EnsureImage(ctx context.Context, d Docker, ref string) error {
	id, err := inspectID(ctx, d, ref)
	if err != nil || id != "" {
		return err
	}
	resp, err := d.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrImageUnavailable, err)
	}
	defer func() {
		if cerr := resp.Close(); cerr != nil {
			slog.Debug("helperctr: closing the pull stream failed", "error", cerr)
		}
	}()
	if err := resp.Wait(ctx); err != nil {
		return fmt.Errorf("%w: %w", ErrImageUnavailable, err)
	}
	return nil
}

// inspectID reports the ID the daemon has for ref, or "" when it has no such image.
func inspectID(ctx context.Context, d Docker, ref string) (string, error) {
	callCtx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	res, err := d.ImageInspect(callCtx, ref)
	if cerrdefs.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("inspecting %s: %w", ref, err)
	}
	if res.ID == "" {
		return ref, nil
	}
	return res.ID, nil
}

// Resolve returns the reference to create helpers from: the pinned digest when the daemon knows
// it, else a pinned image ID (an image brought in with docker load), else the tag when its ID is
// pinned, and only then a pull of the pinned digest.
func Resolve(ctx context.Context, d Docker) (string, error) {
	if id, err := inspectID(ctx, d, Image); err != nil || id != "" {
		return Image, err
	}
	for _, want := range ImageIDs {
		if id, err := inspectID(ctx, d, want); err != nil || id != "" {
			return want, err
		}
	}
	if id, err := inspectID(ctx, d, Tag); err != nil {
		return "", err
	} else if slices.Contains(ImageIDs, id) {
		return id, nil
	}
	resp, err := d.ImagePull(ctx, Image, client.ImagePullOptions{})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrImageUnavailable, err)
	}
	defer func() {
		if cerr := resp.Close(); cerr != nil {
			slog.Debug("helperctr: closing the pull stream failed", "error", cerr)
		}
	}()
	if err := resp.Wait(ctx); err != nil {
		return "", fmt.Errorf("%w: %w", ErrImageUnavailable, err)
	}
	return Image, nil
}

func createOptions(spec Spec, cmd []string) client.ContainerCreateOptions {
	pids := int64(16)
	if spec.PidsLimit > 0 {
		pids = spec.PidsLimit
	}
	memory := int64(64 << 20)
	if spec.MemoryBytes > 0 {
		memory = spec.MemoryBytes
	}
	network := "none"
	if spec.Network != "" {
		network = spec.Network
	}
	img := spec.Image
	if img == "" {
		img = Image
	}
	cfg := &container.Config{
		Image:      img,
		Labels:     map[string]string{Label: spec.Purpose},
		Env:        spec.Env,
		WorkingDir: spec.WorkingDir,
	}
	if len(cmd) == 0 {
		// Never started, so the entrypoint is irrelevant; an explicit one avoids inheriting a shell.
		cfg.Entrypoint = []string{"/nonexistent-mcharbor-helper"}
	} else {
		// The pinned busybox has no entrypoint, so Cmd is the argv as given: no shell parses it.
		cfg.Cmd = cmd
		cfg.Entrypoint = spec.Entrypoint
	}
	return client.ContainerCreateOptions{
		Config: cfg,
		HostConfig: &container.HostConfig{
			Mounts:         spec.mounts(),
			NetworkMode:    container.NetworkMode(network),
			ReadonlyRootfs: true,
			Tmpfs:          spec.Tmpfs,
			CapDrop:        []string{"ALL"},
			CapAdd:         spec.CapAdd,
			SecurityOpt:    []string{"no-new-privileges"},
			Resources:      container.Resources{Memory: memory, PidsLimit: &pids},
		},
	}
}

// remove force-removes id on a context the caller's cancel cannot reach, so a cancelled request
// or a panic unwinding through the caller still cleans up.
func remove(ctx context.Context, d Docker, id string) {
	rmCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), CallTimeout)
	defer cancel()
	if _, err := d.ContainerRemove(rmCtx, id, client.ContainerRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
		slog.Warn("helperctr: removing a helper failed; the janitor will retry", "container", id, "error", err)
	}
}

// With creates a never-started helper and hands fn a context bounded by MaxLifetime and the
// helper's id; the helper is removed on every path out, including a panic in fn.
func With(ctx context.Context, d Docker, spec Spec, fn func(ctx context.Context, id string) error) error {
	return WithLifetime(ctx, d, spec, MaxLifetime, fn)
}

// WithLifetime is With bounded by lifetime instead of MaxLifetime, for a copy of a large volume that
// outlasts it; its purpose must never be swept by a janitor younger than lifetime.
func WithLifetime(ctx context.Context, d Docker, spec Spec, lifetime time.Duration, fn func(ctx context.Context, id string) error) error {
	ctx, cancel := context.WithTimeout(ctx, lifetime)
	defer cancel()
	createCtx, createCancel := context.WithTimeout(ctx, CallTimeout)
	created, err := d.ContainerCreate(createCtx, createOptions(spec, nil))
	createCancel()
	if err != nil {
		return fmt.Errorf("creating the helper: %w", err)
	}
	defer remove(ctx, d, created.ID)
	return fn(ctx, created.ID)
}

// Run creates a helper running cmd (argv, no shell), waits for it to exit and removes it. It
// returns the exit code and up to 4 KiB of its output.
func Run(ctx context.Context, d Docker, spec Spec, cmd []string) (int64, string, error) {
	return RunFor(ctx, d, spec, cmd, RunTimeout)
}

// RunFor is Run bounded by timeout instead of RunTimeout, for a helper that walks a large volume.
func RunFor(ctx context.Context, d Docker, spec Spec, cmd []string, timeout time.Duration) (int64, string, error) {
	if len(cmd) == 0 {
		return 0, "", errors.New("helperctr: empty command")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	created, err := d.ContainerCreate(ctx, createOptions(spec, cmd))
	if err != nil {
		return 0, "", fmt.Errorf("creating the helper: %w", err)
	}
	defer remove(ctx, d, created.ID)
	if _, err := d.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		return 0, "", fmt.Errorf("starting the helper: %w", err)
	}
	wait := d.ContainerWait(ctx, created.ID, client.ContainerWaitOptions{Condition: container.WaitConditionNotRunning})
	var code int64
	select {
	case res := <-wait.Result:
		code = res.StatusCode
	case err := <-wait.Error:
		return 0, "", fmt.Errorf("waiting for the helper: %w", err)
	case <-ctx.Done():
		return 0, "", fmt.Errorf("waiting for the helper: %w", ctx.Err())
	}
	limit := int64(maxOutputBytes)
	if spec.OutputBytes > limit {
		limit = spec.OutputBytes
	}
	return code, logs(ctx, d, created.ID, limit), nil
}

func logs(ctx context.Context, d Docker, id string, limit int64) string {
	logCtx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	r, err := d.ContainerLogs(logCtx, id, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true})
	if err != nil {
		return ""
	}
	defer func() {
		if cerr := r.Close(); cerr != nil {
			slog.Debug("helperctr: closing helper logs failed", "error", cerr)
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil {
		return ""
	}
	return strings.ToValidUTF8(string(demux(raw)), "")
}

// demux strips the 8-byte stream headers Docker puts on the logs of a container without a TTY.
// Input that does not parse as frames is returned as it came.
func demux(raw []byte) []byte {
	var out bytes.Buffer
	for rest := raw; len(rest) > 0; {
		if len(rest) < 8 || rest[0] > 2 || rest[1] != 0 || rest[2] != 0 || rest[3] != 0 {
			return raw
		}
		n := int(binary.BigEndian.Uint32(rest[4:8]))
		rest = rest[8:]
		if n > len(rest) {
			n = len(rest)
		}
		out.Write(rest[:n])
		rest = rest[n:]
	}
	return out.Bytes()
}

// Sweep is the janitor: it removes every helper of purpose created more than maxAge before now,
// the ones a crashed process or a lost removal left behind. It returns how many it removed.
func Sweep(ctx context.Context, d Docker, purpose string, maxAge time.Duration, now time.Time) (int, error) {
	listCtx, cancel := context.WithTimeout(ctx, CallTimeout)
	res, err := d.ContainerList(listCtx, client.ContainerListOptions{
		All:     true,
		Filters: make(client.Filters).Add("label", Label+"="+purpose),
	})
	cancel()
	if err != nil {
		return 0, fmt.Errorf("listing helpers: %w", err)
	}
	removed := 0
	for _, c := range res.Items {
		if c.Labels[Label] != purpose || now.Sub(time.Unix(c.Created, 0)) < maxAge {
			continue
		}
		remove(ctx, d, c.ID)
		removed++
	}
	return removed, nil
}
