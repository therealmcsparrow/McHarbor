// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/helperctr"
)

// DockerAPI is the slice of the Docker client a folder import needs. Every call is a plain
// request or a streamed body, so it travels the remote-agent transport unchanged.
type DockerAPI interface {
	helperctr.Docker
	ContainerInspect(ctx context.Context, id string, opts client.ContainerInspectOptions) (client.ContainerInspectResult, error)
	CopyFromContainer(ctx context.Context, id string, opts client.CopyFromContainerOptions) (client.CopyFromContainerResult, error)
}

// toolImages are the image repositories each tool is published under, registry prefix removed.
// Arcane moved from getarcaneapp/arcane to getarcaneapp/manager; both are matched.
var toolImages = map[string][]string{
	SourceDockge: {"louislam/dockge"},
	SourceArcane: {"getarcaneapp/manager", "getarcaneapp/arcane"},
}

// supportedMajors are the major versions each tool is imported from.
var supportedMajors = map[string][]int{
	SourceDockge: {1},
	SourceArcane: {2, 3},
}

// imageRepo strips the registry host, the tag and the digest from an image reference.
func imageRepo(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	if i := strings.LastIndexByte(ref, ':'); i > strings.LastIndexByte(ref, '/') {
		ref = ref[:i]
	}
	parts := strings.Split(ref, "/")
	if len(parts) > 1 && (strings.ContainsAny(parts[0], ".:") || parts[0] == "localhost") {
		parts = parts[1:]
	}
	return strings.Join(parts, "/")
}

// imageTag returns the tag of an image reference, "" when it has none.
func imageTag(ref string) string {
	ref, _, _ = strings.Cut(ref, "@")
	if i := strings.LastIndexByte(ref, ':'); i > strings.LastIndexByte(ref, '/') {
		return ref[i+1:]
	}
	return ""
}

var versionPattern = regexp.MustCompile(`^v?(\d+)(\.(\d+|x)){0,2}([-+ ].*)?$`)

// majorOf returns the major version a tag or label states, or -1 when it states none.
func majorOf(v string) int {
	m := versionPattern.FindStringSubmatch(strings.TrimSpace(v))
	if m == nil {
		return -1
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return -1
	}
	return n
}

// toolVersion reads a tool's version from its image tag, then the OCI version label. Dockge's
// images carry no label, so only its tag states a version; Arcane's carry
// org.opencontainers.image.version (GoReleaser, v3.4.1). Arcane's variable names tell 3.x
// (ARCANE_ prefix) from 2.x when neither states a version.
func toolVersion(kind, image string, labels map[string]string, env map[string]string) (string, int) {
	if tag := imageTag(image); majorOf(tag) >= 0 {
		return strings.TrimPrefix(tag, "v"), majorOf(tag)
	}
	if v := labels["org.opencontainers.image.version"]; majorOf(v) >= 0 {
		return strings.TrimPrefix(v, "v"), majorOf(v)
	}
	if kind == SourceArcane {
		for k := range env {
			if strings.HasPrefix(k, "ARCANE_") {
				return "3.x", 3
			}
		}
		if _, ok := env["PROJECTS_DIRECTORY"]; ok {
			return "2.x", 2
		}
	}
	return "", -1
}

// envMap turns KEY=VALUE pairs into a map.
func envMap(env []string) map[string]string {
	out := make(map[string]string, len(env))
	for _, e := range env {
		if k, v, ok := strings.Cut(e, "="); ok {
			out[k] = v
		}
	}
	return out
}

// containerRoots are the stacks folders inside the tool's container, with the scan depth.
func containerRoots(kind string, cfg *container.Config, args []string) ([]string, int) {
	env := map[string]string{}
	var cmd []string
	if cfg != nil {
		env = envMap(cfg.Env)
		cmd = append(append(cmd, cfg.Entrypoint...), cfg.Cmd...)
	}
	cmd = append(cmd, args...)
	switch kind {
	case SourceDockge:
		for i, a := range cmd {
			if v, ok := strings.CutPrefix(a, "--stacksDir="); ok && v != "" {
				return []string{v}, 1
			}
			if a == "--stacksDir" && i+1 < len(cmd) {
				return []string{cmd[i+1]}, 1
			}
		}
		if v := env["DOCKGE_STACKS_DIR"]; v != "" {
			return []string{v}, 1
		}
		return []string{"/opt/stacks"}, 1
	default:
		var roots []string
		switch {
		case env["ARCANE_PROJECTS_DIRECTORY"] != "":
			roots = append(roots, env["ARCANE_PROJECTS_DIRECTORY"])
		case env["PROJECTS_DIRECTORY"] != "":
			roots = append(roots, env["PROJECTS_DIRECTORY"])
		default:
			roots = append(roots, "/app/data/projects")
		}
		for _, extra := range strings.FieldsFunc(env["ARCANE_PROJECTS_DIRECTORIES"], func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
			if extra = strings.TrimSpace(extra); extra != "" {
				roots = append(roots, extra)
			}
		}
		depth := defaultArcaneDepth
		if d, err := strconv.Atoi(env["ARCANE_PROJECT_SCAN_MAX_DEPTH"]); err == nil && d > 0 {
			depth = min(d, maxArcaneScanDepth)
		}
		return dedupe(roots), depth
	}
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// hostPathOf maps a path inside the container to the host folder its mount comes from, or ""
// when the path is not on a mount (it then lives in the container's own layer).
func hostPathOf(p string, mounts []container.MountPoint) string {
	p = path.Clean(p)
	best, bestLen := "", -1
	for _, m := range mounts {
		dst := path.Clean(m.Destination)
		if (p == dst || strings.HasPrefix(p, dst+"/")) && len(dst) > bestLen && m.Source != "" {
			best = path.Join(m.Source, strings.TrimPrefix(p, dst))
			bestLen = len(dst)
		}
	}
	return best
}

// toolContainer is the tool's container as detection found it.
type toolContainer struct {
	Detection
	containerRoots []string
}

// detectTool finds the tool's container on an environment, reads its version and maps its
// stacks folders to host folders. An unsupported version is reported, not hidden.
func detectTool(ctx context.Context, d DockerAPI, kind string) (*toolContainer, error) {
	listCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
	defer cancel()
	res, err := d.ContainerList(listCtx, client.ContainerListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}
	var match *container.Summary
	for i := range res.Items {
		c := res.Items[i]
		for _, repo := range toolImages[kind] {
			if imageRepo(c.Image) == repo {
				if match == nil || (c.State == container.StateRunning && match.State != container.StateRunning) {
					match = &res.Items[i]
				}
			}
		}
	}
	out := &toolContainer{Detection: Detection{Roots: []string{}}}
	if match == nil {
		return out, nil
	}
	inspCtx, cancelInsp := context.WithTimeout(ctx, helperctr.CallTimeout)
	defer cancelInsp()
	insp, err := d.ContainerInspect(inspCtx, match.ID, client.ContainerInspectOptions{})
	if err != nil {
		return nil, fmt.Errorf("inspecting the %s container: %w", kind, err)
	}
	ic := insp.Container
	var env, labels map[string]string
	if ic.Config != nil {
		env, labels = envMap(ic.Config.Env), ic.Config.Labels
	}
	version, major := toolVersion(kind, match.Image, labels, env)
	out.Found = true
	out.Container = strings.TrimPrefix(firstName(match.Names), "/")
	out.Image = match.Image
	out.Version = version
	out.Running = ic.State != nil && ic.State.Running
	if major >= 0 && !containsInt(supportedMajors[kind], major) {
		out.Unsupported = version
	}
	roots, depth := containerRoots(kind, ic.Config, ic.Args)
	out.containerRoots = roots
	out.Depth = depth
	for _, r := range roots {
		if hp := hostPathOf(r, ic.Mounts); hp != "" {
			out.Roots = append(out.Roots, hp)
		}
	}
	return out, nil
}

func firstName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// projectUsage counts the running containers of each compose project on the environment.
func projectUsage(ctx context.Context, d DockerAPI) (map[string]int, error) {
	listCtx, cancel := context.WithTimeout(ctx, helperctr.CallTimeout)
	defer cancel()
	res, err := d.ContainerList(listCtx, client.ContainerListOptions{All: false})
	if err != nil {
		return nil, fmt.Errorf("listing running containers: %w", err)
	}
	out := map[string]int{}
	for _, c := range res.Items {
		if p := c.Labels["com.docker.compose.project"]; p != "" {
			out[p]++
		}
	}
	return out, nil
}
