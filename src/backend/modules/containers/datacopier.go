// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	"github.com/therealmcsparrow/mcharbor/core/helperctr"
)

// copyPurpose labels the helpers a data copy runs; no janitor sweeps it, because a copy may outlive one.
const copyPurpose = "env-copy"

// copyMountPoint is where a copy helper sees the volume or folder it reads or writes.
const copyMountPoint = "/data"

// measureScript prints the regular-file count and their total size, one per line.
const measureScript = `find /data -type f | wc -l; find /data -type f -exec stat -c %s {} + | awk '{s+=$1} END {print s+0}'`

// checksumScript prints one sha256 over every file's relative path and sha256, sorted by path.
const checksumScript = `cd /data && find . -type f -exec sha256sum {} + | sort -k 2 | sha256sum`

// dataCopier is the containers.DataCopier: helpers on both ends and the container move's transfer.
type dataCopier struct{ svc *Service }

// NewDataCopier returns the DataCopier over svc.
func NewDataCopier(svc *Service) containersc.DataCopier { return dataCopier{svc: svc} }

// copyHelperSpec mounts src at copyMountPoint: a volume, or an absolute host folder other than "/".
// The source end is read-only; only the target end of a copy may write.
func copyHelperSpec(img string, src containersc.Source, readOnly bool) (helperctr.Spec, error) {
	hasVolume, hasPath := src.Volume != "", src.Path != ""
	if hasVolume == hasPath {
		return helperctr.Spec{}, containersc.ErrInvalidSource
	}
	spec := helperctr.Spec{Purpose: copyPurpose, Image: img, Target: copyMountPoint, ReadOnly: readOnly}
	if hasVolume {
		spec.Volume = src.Volume
		return spec, nil
	}
	clean := path.Clean(src.Path)
	if !path.IsAbs(src.Path) || clean == "/" || strings.Contains(src.Path, "..") {
		return helperctr.Spec{}, containersc.ErrInvalidSource
	}
	spec.Binds = []helperctr.Bind{{Source: clean, Target: copyMountPoint, Writable: !readOnly}}
	return spec, nil
}

// Copy runs one copy through a read-only source helper and a writable target helper.
func (c dataCopier) Copy(ctx context.Context, spec containersc.CopySpec, progress func(containersc.Progress)) (containersc.CopyResult, error) {
	if _, err := copyHelperSpec("", spec.From, true); err != nil {
		return containersc.CopyResult{}, err
	}
	if _, err := copyHelperSpec("", spec.To, false); err != nil {
		return containersc.CopyResult{}, err
	}
	srcCli, err := c.svc.getClient(ctx, spec.SourceEnv)
	if err != nil {
		return containersc.CopyResult{}, err
	}
	dstCli, err := c.svc.getClient(ctx, spec.TargetEnv)
	if err != nil {
		return containersc.CopyResult{}, err
	}
	if err := refuseSealedSource(ctx, srcCli, spec.From); err != nil {
		return containersc.CopyResult{}, err
	}
	if err := refuseSealedSource(ctx, dstCli, spec.To); err != nil {
		return containersc.CopyResult{}, err
	}
	srcImg, err := helperctr.Resolve(ctx, srcCli)
	if err != nil {
		return containersc.CopyResult{}, err
	}
	dstImg, err := helperctr.Resolve(ctx, dstCli)
	if err != nil {
		return containersc.CopyResult{}, err
	}
	srcSpec, err := copyHelperSpec(srcImg, spec.From, true)
	if err != nil {
		return containersc.CopyResult{}, err
	}
	dstSpec, err := copyHelperSpec(dstImg, spec.To, false)
	if err != nil {
		return containersc.CopyResult{}, err
	}
	if spec.To.Path != "" {
		if err := helperctr.EnsureHostPaths(ctx, dstCli, []string{path.Clean(spec.To.Path)}); err != nil {
			return containersc.CopyResult{}, fmt.Errorf("preparing target folder %s: %w", spec.To.Path, err)
		}
	}
	result := containersc.CopyResult{Route: c.Route(ctx, spec.SourceEnv, spec.TargetEnv)}
	emit := func(e MoveContainerEvent) {
		if e.BytesTransferred > result.Bytes {
			result.Bytes = e.BytesTransferred
		}
		if progress != nil {
			progress(containersc.Progress{Bytes: e.BytesTransferred, Message: e.Message})
		}
	}
	label := firstNonEmpty(spec.Label, spec.From.Volume, spec.From.Path)
	lifetime := deadlineOr(ctx, moveOperationTimeout)
	err = helperctr.WithLifetime(ctx, srcCli, srcSpec, lifetime, func(ctx context.Context, srcID string) error {
		return helperctr.WithLifetime(ctx, dstCli, dstSpec, lifetime, func(ctx context.Context, dstID string) error {
			return c.svc.copyContainerPath(ctx, spec.SourceEnv, spec.TargetEnv, srcCli, dstCli, srcID, dstID, copyMountPoint, copyMountPoint, label, emit)
		})
	})
	if err != nil {
		return containersc.CopyResult{}, fmt.Errorf("copying %s: %w", label, err)
	}
	return result, nil
}

// deadlineOr is the time left on ctx when the caller set a deadline (a copy sized to its data),
// and fallback otherwise.
func deadlineOr(ctx context.Context, fallback time.Duration) time.Duration {
	if dl, ok := ctx.Deadline(); ok {
		if left := time.Until(dl); left > 0 {
			return left
		}
	}
	return fallback
}

// parseMeasure reads measureScript's two lines.
func parseMeasure(out string) (int64, int64, error) {
	fields := strings.Fields(out)
	if len(fields) != 2 {
		return 0, 0, fmt.Errorf("unexpected measure output %q", out)
	}
	files, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("reading the file count: %w", err)
	}
	bytes, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("reading the byte count: %w", err)
	}
	return files, bytes, nil
}

// run runs script in a read-only helper over src on envID and returns its output.
func (c dataCopier) run(ctx context.Context, envID string, src containersc.Source, script string) (string, error) {
	if _, err := copyHelperSpec("", src, true); err != nil {
		return "", err
	}
	cli, err := c.svc.getClient(ctx, envID)
	if err != nil {
		return "", err
	}
	if err := refuseSealedSource(ctx, cli, src); err != nil {
		return "", err
	}
	img, err := helperctr.Resolve(ctx, cli)
	if err != nil {
		return "", err
	}
	spec, err := copyHelperSpec(img, src, true)
	if err != nil {
		return "", err
	}
	code, out, err := helperctr.RunFor(ctx, cli, spec, []string{"sh", "-c", script}, deadlineOr(ctx, helperctr.RunTimeout))
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("helper exited %d: %s", code, strings.TrimSpace(out))
	}
	return out, nil
}

// Measure counts the regular files under src and their total size.
func (c dataCopier) Measure(ctx context.Context, envID string, src containersc.Source) (int64, int64, error) {
	out, err := c.run(ctx, envID, src, measureScript)
	if err != nil {
		return 0, 0, err
	}
	return parseMeasure(out)
}

// Checksum digests every file's relative path and content under src.
func (c dataCopier) Checksum(ctx context.Context, envID string, src containersc.Source) (string, error) {
	out, err := c.run(ctx, envID, src, checksumScript)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		return "", fmt.Errorf("unexpected checksum output %q", out)
	}
	return fields[0], nil
}

// Route names the transfer copyContainerPath will take between the two environments.
func (c dataCopier) Route(ctx context.Context, sourceEnv, targetEnv string) string {
	pool := c.svc.pool
	targetAgent := pool.IsAgentEnvContext(ctx, targetEnv) && pool.AgentAtLeastContext(ctx, targetEnv, moveAgentPullTransferMinVersion)
	switch {
	case targetAgent && pool.IsAgentEnvContext(ctx, sourceEnv) && pool.AgentAtLeastContext(ctx, sourceEnv, moveAgentPullTransferMinVersion):
		return containersc.RouteDirectAgent
	case targetAgent:
		return containersc.RouteTargetPull
	default:
		return containersc.RouteDockerCopy
	}
}

// TransferImage puts a local-only image onto the target through the container move's image routes.
func (c dataCopier) TransferImage(ctx context.Context, sourceEnv, targetEnv, ref string, progress func(containersc.Progress)) error {
	srcCli, err := c.svc.getClient(ctx, sourceEnv)
	if err != nil {
		return err
	}
	dstCli, err := c.svc.getClient(ctx, targetEnv)
	if err != nil {
		return err
	}
	emit := func(e MoveContainerEvent) {
		if progress != nil {
			progress(containersc.Progress{Bytes: e.BytesTransferred, Message: e.Message})
		}
	}
	return c.svc.transferImage(ctx, sourceEnv, targetEnv, srcCli, dstCli, ref, sourceImageSize(ctx, srcCli, ref, ""), emit)
}

// containerMover is the containers.ContainerMover over the existing container move.
type containerMover struct{ svc *Service }

// NewContainerMover returns the ContainerMover over svc.
func NewContainerMover(svc *Service) containersc.ContainerMover { return containerMover{svc: svc} }

// MoveWithProgress stops the source (kept), copies its volumes and starts the target.
func (m containerMover) MoveWithProgress(ctx context.Context, spec containersc.MoveSpec, progress func(containersc.Progress)) (string, error) {
	events := make(chan MoveContainerEvent, 16)
	done := make(chan struct{})
	// goroutine lifecycle: it drains events until MoveWithProgress closes the channel on return.
	go func() {
		defer close(done)
		for e := range events {
			if progress != nil {
				progress(containersc.Progress{Bytes: e.BytesTransferred, Message: e.Message})
			}
		}
	}()
	res, err := m.svc.MoveWithProgress(ctx, spec.SourceEnv, spec.ContainerID, MoveContainerRequest{
		TargetEnvID: spec.TargetEnv, TransferImage: true, CreateMissingNetworks: true, CreateMissingVolumes: true,
		CopyNamedVolumes: true, StartTarget: true, StopSource: true,
	}, events)
	<-done
	if err != nil {
		return "", err
	}
	return res.TargetContainerID, nil
}
