// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package helperctr

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"
)

// PurposeBindPath and PurposeBindCleanup label the helpers that create and empty bind-mount
// sources on the Docker host; the values are the ones the core/docker original used.
const (
	PurposeBindPath    = "bind-path"
	PurposeBindCleanup = "bind-cleanup"
)

// hostPathTimeout bounds creating bind sources, as the core/docker original did.
const hostPathTimeout = 2 * time.Minute

// hostRoot is where EnsureHostPaths mounts the host's root filesystem.
const hostRoot = "/host"

// hostPathCaps lets the helper's root user create and empty folders other users own, which the
// privileged container it replaces could do; nothing else is granted.
var hostPathCaps = []string{"DAC_OVERRIDE", "FOWNER"}

// systemPaths are never created or emptied, whatever a container's binds say.
var systemPaths = []string{
	"/", "/bin", "/boot", "/dev", "/etc", "/home", "/lib", "/lib64",
	"/media", "/mnt", "/opt", "/proc", "/root", "/run", "/sbin",
	"/snap", "/srv", "/sys", "/tmp", "/usr", "/var",
	"/var/run/docker.sock",
}

// cleanHostPaths keeps the absolute, non-system paths of paths, cleaned and without duplicates.
func cleanHostPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	clean := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || !strings.HasPrefix(p, "/") {
			continue
		}
		p = path.Clean(p)
		if seen[p] || isSystemPath(p) {
			continue
		}
		seen[p] = true
		clean = append(clean, p)
	}
	return clean
}

func isSystemPath(p string) bool {
	for _, s := range systemPaths {
		if p == s {
			return true
		}
	}
	return false
}

// EnsureHostPaths creates the missing bind-mount sources among paths on the Docker host. McHarbor
// runs in a container and the host may be remote, so a helper with the host root mounted does it.
func EnsureHostPaths(ctx context.Context, d Docker, paths []string) error {
	clean := cleanHostPaths(paths)
	if len(clean) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, hostPathTimeout)
	defer cancel()
	img, err := Resolve(ctx, d)
	if err != nil {
		return err
	}
	cmd := []string{"mkdir", "-p", "--"}
	for _, p := range clean {
		cmd = append(cmd, hostRoot+p)
	}
	spec := Spec{
		Purpose: PurposeBindPath,
		Image:   img,
		CapAdd:  hostPathCaps,
		Binds:   []Bind{{Source: "/", Target: hostRoot, Writable: true}},
	}
	code, out, err := RunFor(ctx, d, spec, cmd, hostPathTimeout)
	if err != nil {
		return fmt.Errorf("creating bind paths: %w", err)
	}
	if code != 0 {
		return fmt.Errorf("bind path helper exited with status %d: %s", code, strings.TrimSpace(out))
	}
	return nil
}

// RemoveHostPaths empties the bind-mount sources among paths on the Docker host, mounting each
// into one helper. The script names only the helper's own mount points, never a host path.
func RemoveHostPaths(ctx context.Context, d Docker, paths []string) error {
	clean := cleanHostPaths(paths)
	if len(clean) == 0 {
		return nil
	}
	img, err := Resolve(ctx, d)
	if err != nil {
		return err
	}
	binds := make([]Bind, 0, len(clean))
	cmds := make([]string, 0, 2*len(clean))
	for i, p := range clean {
		target := "/mnt/cleanup_" + strconv.Itoa(i)
		binds = append(binds, Bind{Source: p, Target: target, Writable: true})
		cmds = append(cmds, "rm -rf "+target+"/*", "rm -rf "+target)
	}
	spec := Spec{Purpose: PurposeBindCleanup, Image: img, CapAdd: hostPathCaps, Binds: binds}
	if _, _, err := Run(ctx, d, spec, []string{"sh", "-c", strings.Join(cmds, " ; ")}); err != nil {
		return fmt.Errorf("removing bind paths: %w", err)
	}
	return nil
}
