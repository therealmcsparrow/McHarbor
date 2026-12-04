// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package docker

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/moby/moby/api/types/system"
	"github.com/moby/moby/client"
)

// podmanVersionPayload is /version as recorded from a Podman 5.2 compat socket.
const podmanVersionPayload = `{"Platform":{"Name":"linux/amd64/fedora-40"},"Components":[{"Name":"Podman Engine","Version":"5.2.2","Details":{"APIVersion":"1.41","Arch":"amd64","BuildTime":"2024-08-14T02:00:00Z","Experimental":"false","GitCommit":"","GoVersion":"go1.22.5","KernelVersion":"6.10.6-200.fc40.x86_64","MinAPIVersion":"1.24","Os":"linux"}},{"Name":"Conmon","Version":"conmon version 2.1.12, commit: ","Details":{"Package":"conmon-2.1.12-2.fc40.x86_64"}},{"Name":"OCI Runtime (crun)","Version":"crun version 1.15","Details":{"Package":"crun-1.15-1.fc40.x86_64"}}],"Version":"5.2.2","ApiVersion":"1.41","MinAPIVersion":"1.24","GitCommit":"","GoVersion":"go1.22.5","Os":"linux","Arch":"amd64","KernelVersion":"6.10.6-200.fc40.x86_64","BuildTime":"2024-08-14T02:00:00Z"}`

const dockerVersionPayload = `{"Platform":{"Name":"Docker Engine - Community"},"Components":[{"Name":"Engine","Version":"27.1.1","Details":{"ApiVersion":"1.46"}},{"Name":"containerd","Version":"1.7.19"}],"Version":"27.1.1","ApiVersion":"1.46","Os":"linux","Arch":"amd64"}`

func decodeVersion(t *testing.T, payload string) client.ServerVersionResult {
	t.Helper()
	var v system.VersionResponse
	if err := json.Unmarshal([]byte(payload), &v); err != nil {
		t.Fatalf("decoding payload: %v", err)
	}
	return client.ServerVersionResult{Platform: client.PlatformInfo{Name: v.Platform.Name}, Version: v.Version, Components: v.Components}
}

func TestRuntimeFromVersionPodman(t *testing.T) {
	rt, ver := RuntimeFromVersion(decodeVersion(t, podmanVersionPayload))
	if rt != RuntimePodman || ver != "5.2.2" {
		t.Fatalf("got %q %q, want podman 5.2.2", rt, ver)
	}
}

func TestRuntimeFromVersionDockerUnchanged(t *testing.T) {
	rt, ver := RuntimeFromVersion(decodeVersion(t, dockerVersionPayload))
	if rt != RuntimeDocker || ver != "27.1.1" {
		t.Fatalf("got %q %q, want docker 27.1.1", rt, ver)
	}
}

func TestRootlessFromSecurityOptions(t *testing.T) {
	if !RootlessFromSecurityOptions([]string{"name=seccomp,profile=default", "name=rootless"}) {
		t.Fatal("rootless option not detected")
	}
	if RootlessFromSecurityOptions([]string{"name=seccomp,profile=builtin"}) {
		t.Fatal("rootful reported as rootless")
	}
}

func TestPodmanSocketCandidatesOrder(t *testing.T) {
	lookup := func(k string) string {
		if k == "XDG_RUNTIME_DIR" {
			return "/run/user/1000"
		}
		return ""
	}
	glob := func(string) ([]string, error) {
		return []string{"/run/user/1000/podman/podman.sock", "/run/user/1001/podman/podman.sock"}, nil
	}
	got := podmanSocketCandidates(lookup, 1000, glob)
	want := []string{
		"/run/podman/podman.sock", "/var/run/podman/podman.sock",
		"/run/user/1000/podman/podman.sock", "/run/user/1001/podman/podman.sock",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPodmanSocketCandidatesGlobFailureKeepsStaticPaths(t *testing.T) {
	got := podmanSocketCandidates(func(string) string { return "" }, -1, func(string) ([]string, error) { return nil, errors.New("boom") })
	if len(got) != 2 || got[0] != "/run/podman/podman.sock" {
		t.Fatalf("got %v", got)
	}
}

func TestCapabilitiesForRuntime(t *testing.T) {
	if c := CapabilitiesFor(RuntimePodman); c.Swarm || c.BuildCachePrune {
		t.Fatalf("podman must not offer swarm or build prune: %+v", c)
	}
	for _, rt := range []string{RuntimeDocker, "", "unknown"} {
		if c := CapabilitiesFor(rt); !c.Swarm || !c.BuildCachePrune {
			t.Fatalf("%q must keep every feature: %+v", rt, c)
		}
	}
}

func TestNormalizeRuntime(t *testing.T) {
	cases := map[string]struct {
		rt string
		ok bool
	}{"": {"", true}, "auto": {"", true}, "Podman": {RuntimePodman, true}, "DOCKER": {RuntimeDocker, true}, "lxc": {"", false}}
	for in, want := range cases {
		rt, ok := NormalizeRuntime(in)
		if rt != want.rt || ok != want.ok {
			t.Errorf("%q: got %q %v", in, rt, ok)
		}
	}
}
