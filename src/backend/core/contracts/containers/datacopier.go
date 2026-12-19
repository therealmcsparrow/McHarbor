// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// Transfer routes a copy can take, fastest first; Route names the one both ends support.
const (
	RouteDirectAgent = "direct_agent"
	RouteTargetPull  = "target_pull"
	RouteDockerCopy  = "docker_copy"
)

// Source names what a copy reads or writes: a named volume, or an absolute host folder.
// Exactly one of the two is set.
type Source struct {
	Volume string `json:"volume,omitempty"`
	Path   string `json:"path,omitempty"`
}

// CopySpec is one copy between environments. The source is mounted read-only; the target volume
// or folder must already exist, and the copier never creates or empties it.
type CopySpec struct {
	SourceEnv string
	TargetEnv string
	From      Source
	To        Source
	// Label names the copy in progress messages (a volume name or a folder path).
	Label string
}

// Progress is one progress report of a running copy; Bytes counts what has been sent so far.
type Progress struct {
	Bytes   int64
	Message string
}

// CopyResult is a finished copy: the route it took and the bytes it reported.
type CopyResult struct {
	Route string
	Bytes int64
}

// ErrInvalidSource is returned for a Source that names neither or both of a volume and a path,
// or a path that is not absolute.
var ErrInvalidSource = errors.New("containers: a copy source names exactly one volume or absolute folder")

// DataCopier copies one volume or data-root folder between environments through the fastest transfer
// both ends support (direct agent, target pull, Docker copy); the source is mounted read-only.
type DataCopier interface {
	// Copy runs one copy; progress may be nil.
	Copy(ctx context.Context, c CopySpec, progress func(Progress)) (CopyResult, error)
	// Measure counts the regular files under src and their total size in bytes.
	Measure(ctx context.Context, envID string, src Source) (files, bytes int64, err error)
	// Checksum digests every file's relative path and sha256 under src, for the optional deep check.
	Checksum(ctx context.Context, envID string, src Source) (string, error)
	// Route names the transfer a copy from sourceEnv to targetEnv will take, without copying.
	Route(ctx context.Context, sourceEnv, targetEnv string) string
	// TransferImage puts a local-only image from sourceEnv onto targetEnv through the same routes.
	TransferImage(ctx context.Context, sourceEnv, targetEnv, ref string, progress func(Progress)) error
}

// DataCopierKey names the data copier in a module plan; the containers module provides it.
var DataCopierKey = module.NewKey[DataCopier]("containers.data_copier")

// MoveSpec asks for one standalone container to move: the source is stopped and kept, the target
// is created with its volumes copied and started.
type MoveSpec struct {
	SourceEnv   string
	TargetEnv   string
	ContainerID string
}

// ContainerMover exposes the container move for standalone containers, so a caller moves one
// without importing the containers module.
type ContainerMover interface {
	// MoveWithProgress moves one container and returns the target container's id; progress may be nil.
	MoveWithProgress(ctx context.Context, m MoveSpec, progress func(Progress)) (string, error)
}

// ContainerMoverKey names the container mover in a module plan; the containers module provides it.
var ContainerMoverKey = module.NewKey[ContainerMover]("containers.mover")
