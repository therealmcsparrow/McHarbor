// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package docker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/moby/moby/client"
)

const (
	// RuntimeDocker is the default container runtime of an environment.
	RuntimeDocker = "docker"
	// RuntimePodman marks an environment whose socket speaks Podman's Docker-compatible API.
	RuntimePodman = "podman"
)

// RuntimeInfo is what a probe learned about the daemon behind an environment.
type RuntimeInfo struct {
	Runtime  string
	Version  string
	Rootless bool
}

// RuntimeCapabilities are the features an environment's runtime can serve. The frontend reads them
// instead of branching on the runtime name, so a runtime that gains a feature changes one table.
type RuntimeCapabilities struct {
	Swarm           bool `json:"swarm"`
	BuildCachePrune bool `json:"buildCachePrune"`
}

// NormalizeRuntime maps a request value to a stored runtime; empty and "auto" mean "detect" and
// return ok with an empty runtime, anything unknown is refused.
func NormalizeRuntime(value string) (runtime string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto":
		return "", true
	case RuntimeDocker:
		return RuntimeDocker, true
	case RuntimePodman:
		return RuntimePodman, true
	}
	return "", false
}

// CapabilitiesFor returns the feature set of a runtime. An unknown runtime gets Docker's, so a new
// row or an older client can never lose a feature by accident. Podman has no Swarm API by design
// and its compat layer has no BuildKit cache, so /build/prune is not offered.
func CapabilitiesFor(runtime string) RuntimeCapabilities {
	if runtime == RuntimePodman {
		return RuntimeCapabilities{}
	}
	return RuntimeCapabilities{Swarm: true, BuildCachePrune: true}
}

// RuntimeFromVersion reads the runtime out of a /version response. Podman's compat layer lists a
// "Podman Engine" component where Docker lists "Engine", which is the only reliable discriminator
// because both answer to the same API version.
func RuntimeFromVersion(v client.ServerVersionResult) (runtime, version string) {
	for _, c := range v.Components {
		if strings.Contains(strings.ToLower(c.Name), "podman") {
			return RuntimePodman, firstNonEmpty(c.Version, v.Version)
		}
	}
	if strings.Contains(strings.ToLower(v.Platform.Name), "podman") {
		return RuntimePodman, v.Version
	}
	return RuntimeDocker, v.Version
}

// RootlessFromSecurityOptions reports whether /info lists the rootless security option, which both
// Podman and rootless Docker publish.
func RootlessFromSecurityOptions(options []string) bool {
	for _, o := range options {
		if strings.Contains(o, "name=rootless") {
			return true
		}
	}
	return false
}

// ProbeRuntime asks the daemon who it is. A failed /info only loses the rootless flag, because the
// runtime answer already came from /version.
func ProbeRuntime(ctx context.Context, cli *client.Client) (RuntimeInfo, error) {
	verCtx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	v, err := cli.ServerVersion(verCtx, client.ServerVersionOptions{})
	if err != nil {
		return RuntimeInfo{}, fmt.Errorf("reading /version: %w", err)
	}
	info := RuntimeInfo{}
	info.Runtime, info.Version = RuntimeFromVersion(v)

	infoCtx, cancelInfo := context.WithTimeout(ctx, CallTimeout)
	defer cancelInfo()
	if res, infoErr := cli.Info(infoCtx, client.InfoOptions{}); infoErr == nil {
		info.Rootless = RootlessFromSecurityOptions(res.Info.SecurityOptions)
	}
	return info, nil
}

// podmanSocketCandidates lists where a Podman API socket usually lives, rootful first. The rootless
// path is searched under every /run/user/* because McHarbor typically runs as a container user, not
// as the login user that owns the socket.
func podmanSocketCandidates(lookup func(string) string, uid int, glob func(string) ([]string, error)) []string {
	out := []string{"/run/podman/podman.sock", "/var/run/podman/podman.sock"}
	if xdg := lookup("XDG_RUNTIME_DIR"); xdg != "" {
		out = append(out, filepath.ToSlash(filepath.Join(xdg, "podman", "podman.sock")))
	}
	if uid >= 0 {
		out = append(out, "/run/user/"+strconv.Itoa(uid)+"/podman/podman.sock")
	}
	if matches, err := glob("/run/user/*/podman/podman.sock"); err == nil {
		out = append(out, matches...)
	}
	return dedupe(out)
}

// PodmanSocketCandidates returns the candidate Podman socket paths for the current process.
func PodmanSocketCandidates() []string {
	return podmanSocketCandidates(os.Getenv, os.Getuid(), filepath.Glob)
}

// DetectPodmanSocket returns the first existing Podman socket, or "" when none is mounted.
func DetectPodmanSocket() string {
	for _, p := range PodmanSocketCandidates() {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func dedupe(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
