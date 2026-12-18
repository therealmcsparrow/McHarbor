// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// fakeDocker answers container list and inspect from memory; every other call panics through
// the nil embedded interface, which proves a scan never creates, starts or removes anything.
type fakeDocker struct {
	DockerAPI
	items   []container.Summary
	inspect map[string]container.InspectResponse
}

func (f *fakeDocker) ContainerList(_ context.Context, opts client.ContainerListOptions) (client.ContainerListResult, error) {
	var out []container.Summary
	for _, c := range f.items {
		if opts.All || c.State == container.StateRunning {
			out = append(out, c)
		}
	}
	return client.ContainerListResult{Items: out}, nil
}

func (f *fakeDocker) ContainerInspect(_ context.Context, id string, _ client.ContainerInspectOptions) (client.ContainerInspectResult, error) {
	c, ok := f.inspect[id]
	if !ok {
		return client.ContainerInspectResult{}, errors.New("no such container")
	}
	return client.ContainerInspectResult{Container: c}, nil
}

// fakeFolder serves files from memory keyed by host root, honouring the depth and the name list
// the way find does.
type fakeFolder struct {
	files map[string]map[string]string
	sizes map[string]int64
	reads []string
}

func (f *fakeFolder) Walk(_ context.Context, root string, maxDepth int, names []string, fn func([]string, func(string) ([]byte, error)) error) error {
	tree, ok := f.files[root]
	if !ok {
		return fmt.Errorf("%w: %s could not be listed", ErrPathRefused, root)
	}
	allowed := map[string]bool{}
	for _, n := range names {
		allowed[n] = true
	}
	var list []string
	for p := range tree {
		if strings.Count(p, "/")+1 <= maxDepth && allowed[path.Base(p)] {
			list = append(list, p)
		}
	}
	sort.Strings(list)
	return fn(list, func(rel string) ([]byte, error) {
		f.reads = append(f.reads, rel)
		v, ok := tree[rel]
		if !ok {
			return nil, fmt.Errorf("%w: %s", ErrPathRefused, rel)
		}
		return []byte(v), nil
	})
}

func (f *fakeFolder) Sizes(_ context.Context, paths []string) map[string]int64 {
	out := map[string]int64{}
	for _, p := range paths {
		if n, ok := f.sizes[p]; ok {
			out[p] = n
		}
	}
	return out
}

func toolEnv(kind, image string, env []string, mounts []container.MountPoint, running bool) *fakeDocker {
	state := container.StateExited
	if running {
		state = container.StateRunning
	}
	return &fakeDocker{
		items: []container.Summary{
			{ID: "other", Image: "nginx:1", State: container.StateRunning, Labels: map[string]string{"com.docker.compose.project": "web"}},
			{ID: "tool", Image: image, Names: []string{"/" + kind}, State: state},
		},
		inspect: map[string]container.InspectResponse{"tool": {
			Config: &container.Config{Env: env},
			State:  &container.State{Running: running},
			Mounts: mounts,
		}},
	}
}

func source(kind string, d *fakeDocker, fr FolderReader) folderSource {
	return folderSource{kind: kind,
		docker: func(context.Context, string) (DockerAPI, error) { return d, nil },
		reader: func(DockerAPI) FolderReader { return fr }}
}

// TestDockgeScanReadsStacksAndGlobalEnv: the stacks folder comes from DOCKGE_STACKS_DIR and the
// mount, global.env is merged under each stack's .env, and the stack's own value wins.
func TestDockgeScanReadsStacksAndGlobalEnv(t *testing.T) {
	d := toolEnv("dockge", "louislam/dockge:1", []string{"DOCKGE_STACKS_DIR=/opt/stacks"},
		[]container.MountPoint{{Source: "/srv/stacks", Destination: "/opt/stacks"}}, true)
	fr := &fakeFolder{files: map[string]map[string]string{"/srv/stacks": {
		"global.env":            "TZ=UTC\nSHARED=1\n",
		"web/compose.yaml":      "services:\n  web:\n    image: nginx\n",
		"web/.env":              "SHARED=2\nPASSWORD=hunter2\n",
		"db/docker-compose.yml": "services:\n  db:\n    image: postgres\n",
		"deep/a/compose.yaml":   "services: {}\n",
	}}}
	st, err := source(SourceDockge, d, fr).Scan(context.Background(), ScanInput{EnvironmentID: "e1"})
	if err != nil {
		t.Fatal(err)
	}
	if st.Version != "1" || !st.ToolRunning {
		t.Fatalf("version/running: %+v", st)
	}
	if len(st.Items) != 2 {
		t.Fatalf("two stacks at depth one, got %+v", st.Items)
	}
	web := st.Items[1]
	if web.Name != "web" || web.OriginalDir != "/srv/stacks/web" {
		t.Fatalf("web: %+v", web)
	}
	if !strings.Contains(web.Env, "TZ=UTC") || strings.Contains(web.Env, "SHARED=1") || !strings.Contains(web.Env, "SHARED=2") {
		t.Fatalf("global.env must merge under the stack's own .env: %q", web.Env)
	}
	if len(web.GlobalEnvKeys) != 1 || web.GlobalEnvKeys[0] != "TZ" {
		t.Fatalf("shared keys: %v", web.GlobalEnvKeys)
	}
	if codes(web.Notes)["in_use"] != 1 {
		t.Fatalf("usage note missing: %v", web.Notes)
	}
}

// TestArcaneScanHonoursRootsDepthOverridesAndComposeFile: both variable generations, extra
// roots, the scan depth, override files and COMPOSE_FILE are all read.
func TestArcaneScanHonoursRootsDepthOverridesAndComposeFile(t *testing.T) {
	for _, env := range [][]string{
		{"ARCANE_PROJECTS_DIRECTORY=/data/projects", "ARCANE_PROJECTS_DIRECTORIES=/data/more", "ARCANE_PROJECT_SCAN_MAX_DEPTH=2"},
		{"PROJECTS_DIRECTORY=/data/projects", "ARCANE_PROJECTS_DIRECTORIES=/data/more", "ARCANE_PROJECT_SCAN_MAX_DEPTH=2"},
	} {
		d := toolEnv("arcane", "ghcr.io/getarcaneapp/manager:latest", env,
			[]container.MountPoint{{Source: "/data/projects", Destination: "/data/projects"}, {Source: "/data/more", Destination: "/data/more"}}, true)
		fr := &fakeFolder{files: map[string]map[string]string{
			"/data/projects": {
				"app/compose.yaml":          "services:\n  app:\n    image: a:1\n",
				"app/compose.override.yml":  "services:\n  app:\n    image: a:2\n",
				"team/svc/compose.yaml":     "services:\n  svc:\n    image: s\n",
				"multi/.env":                "COMPOSE_FILE=base.yml:extra.yml\n",
				"multi/compose.yaml":        "services:\n  wrong:\n    image: w\n",
				"multi/base.yml":            "services:\n  m:\n    image: m:1\n",
				"multi/extra.yml":           "services:\n  m:\n    image: m:2\n",
				"too/deep/here/compose.yml": "services: {}\n",
			},
			"/data/more": {"x/docker-compose.yaml": "services:\n  x:\n    image: x\n"},
		}}
		st, err := source(SourceArcane, d, fr).Scan(context.Background(), ScanInput{EnvironmentID: "e1"})
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]StagedItem{}
		for _, it := range st.Items {
			names[it.Name] = it
		}
		for _, want := range []string{"app", "svc", "multi", "x"} {
			if _, ok := names[want]; !ok {
				t.Fatalf("%v: stack %s missing from %v", env, want, names)
			}
		}
		if _, ok := names["here"]; ok {
			t.Fatalf("a project below the scan depth must not be read")
		}
		if !strings.Contains(names["app"].Compose, "a:2") || codes(names["app"].Notes)["override_merged"] != 1 {
			t.Fatalf("override not merged: %+v", names["app"])
		}
		if !strings.Contains(names["multi"].Compose, "m:2") || strings.Contains(names["multi"].Compose, "wrong") {
			t.Fatalf("COMPOSE_FILE must take precedence: %q", names["multi"].Compose)
		}
		if st.Version != "3.x" && st.Version != "2.x" {
			t.Fatalf("version from variable names: %q", st.Version)
		}
	}
}

// TestUnsupportedVersionsAreRefused: a stated major version the import does not know stops the
// scan with ErrUnsupportedVersion before anything is read.
func TestUnsupportedVersionsAreRefused(t *testing.T) {
	cases := []struct{ kind, image string }{
		{SourceDockge, "louislam/dockge:2.0.0"},
		{SourceArcane, "ghcr.io/getarcaneapp/arcane:v1.4.0"},
		{SourceArcane, "getarcaneapp/manager:4"},
	}
	for _, c := range cases {
		d := toolEnv(c.kind, c.image, nil, []container.MountPoint{{Source: "/opt/stacks", Destination: "/opt/stacks"}, {Source: "/p", Destination: "/app/data/projects"}}, true)
		fr := &fakeFolder{files: map[string]map[string]string{}}
		_, err := source(c.kind, d, fr).Scan(context.Background(), ScanInput{EnvironmentID: "e1"})
		if !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("%s: want ErrUnsupportedVersion, got %v", c.image, err)
		}
		if len(fr.reads) != 0 {
			t.Fatalf("%s: nothing may be read from an unsupported tool", c.image)
		}
	}
}

// TestHostFolderPathsAreChecked: the root, system folders and relative paths are refused.
func TestHostFolderPathsAreChecked(t *testing.T) {
	d := &fakeDocker{}
	tree := map[string]string{"s/compose.yaml": "services: {}\n"}
	fr := &fakeFolder{files: map[string]map[string]string{"/": tree, "/etc": tree, "/etc/x": tree, "/proc": tree, "/sys/fs": tree, "/dev": tree}}
	for _, bad := range []string{"/", "/etc", "/etc/x", "/opt/../proc", "relative", "/sys/fs", "/dev"} {
		_, err := source(SourceDockge, d, fr).Scan(context.Background(), ScanInput{EnvironmentID: "e", HostFolder: true, Roots: []string{bad}})
		if !errors.Is(err, ErrPathRefused) {
			t.Fatalf("%q must be refused, got %v", bad, err)
		}
	}
}

// TestFolderScanCapsStacksAndBytes: more than 500 stacks, or more than 64 MiB in all, stops.
func TestFolderScanCapsStacksAndBytes(t *testing.T) {
	tree := map[string]string{}
	for i := 0; i <= maxStacks; i++ {
		tree[fmt.Sprintf("s%04d/compose.yaml", i)] = "services: {}\n"
	}
	fr := &fakeFolder{files: map[string]map[string]string{"/srv": tree}}
	_, err := source(SourceDockge, &fakeDocker{}, fr).Scan(context.Background(), ScanInput{HostFolder: true, Roots: []string{"/srv"}})
	if !errors.Is(err, ErrTooManyStacks) {
		t.Fatalf("stack cap: %v", err)
	}
	big := strings.Repeat("#", maxStackFileBytes)
	tree = map[string]string{}
	for i := 0; i < 70; i++ {
		tree[fmt.Sprintf("s%02d/compose.yaml", i)] = big
	}
	fr = &fakeFolder{files: map[string]map[string]string{"/srv": tree}}
	_, err = source(SourceDockge, &fakeDocker{}, fr).Scan(context.Background(), ScanInput{HostFolder: true, Roots: []string{"/srv"}})
	if !errors.Is(err, ErrSourceTooLarge) {
		t.Fatalf("byte cap: %v", err)
	}
}

// TestImageMatchingAndVersions covers the pure helpers detection relies on.
func TestImageMatchingAndVersions(t *testing.T) {
	for ref, want := range map[string]string{
		"louislam/dockge:1":                       "louislam/dockge",
		"docker.io/louislam/dockge@sha256:abc":    "louislam/dockge",
		"ghcr.io/getarcaneapp/manager:v3.1.0":     "getarcaneapp/manager",
		"registry.local:5000/getarcaneapp/arcane": "getarcaneapp/arcane",
		"localhost/louislam/dockge:nightly":       "louislam/dockge",
	} {
		if got := imageRepo(ref); got != want {
			t.Fatalf("imageRepo(%q) = %q, want %q", ref, got, want)
		}
	}
	if majorOf("v3.1.0") != 3 || majorOf("1") != 1 || majorOf("latest") != -1 {
		t.Fatal("majorOf")
	}
	if hp := hostPathOf("/opt/stacks/x", []container.MountPoint{{Source: "/a", Destination: "/opt"}, {Source: "/b", Destination: "/opt/stacks"}}); hp != "/b/x" {
		t.Fatalf("the longest mount wins: %q", hp)
	}
}
