// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

func withPodmanSockets(t *testing.T, paths ...string) {
	t.Helper()
	prev := podmanSocketPaths
	podmanSocketPaths = func() []string { return paths }
	t.Cleanup(func() { podmanSocketPaths = prev })
}

// TestRuntimeCapabilitiesReportWhatAnswered: compose_cli and buildx follow their probes,
// and the report marker is always present so an empty result still reads as "absent".
func TestRuntimeCapabilitiesReportWhatAnswered(t *testing.T) {
	withPodmanSockets(t, filepath.Join(t.TempDir(), "missing.sock"))
	cases := []struct {
		mode string
		want []string
	}{
		{"", []string{CapabilityReport, CapabilityComposeCLI, CapabilityBuildx}},
		{"nobuildx", []string{CapabilityReport, CapabilityComposeCLI}},
		{"nobuildx,nocompose", []string{CapabilityReport}},
	}
	for _, tc := range cases {
		dir := useFakeDocker(t, tc.mode)
		got := runtimeCapabilities(context.Background(), "unix:///var/run/docker.sock")
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("mode %q: capabilities = %v, want %v", tc.mode, got, tc.want)
		}
		if argv := readLog(t, dir, "argv.log"); !strings.Contains(argv, "compose version") || !strings.Contains(argv, "buildx version") {
			t.Errorf("mode %q: probes ran %q", tc.mode, argv)
		}
	}
}

// TestRuntimeCapabilitiesFindAPodmanSocket: a socket that answers /_ping is reported,
// one that does not exist is not.
func TestRuntimeCapabilitiesFindAPodmanSocket(t *testing.T) {
	useFakeDocker(t, "nobuildx,nocompose")
	dir, err := os.MkdirTemp("", "pd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { errlog.Log(os.RemoveAll(dir)) })
	sock := filepath.Join(dir, "podman.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("unix sockets unavailable here: %v", err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_ping" {
			http.NotFound(w, r)
			return
		}
		if _, err := w.Write([]byte("OK")); err != nil {
			t.Log(err)
		}
	})}
	// goroutine lifecycle: Serve returns when the cleanup below closes the server.
	go func() { errlog.Log(srv.Serve(ln)) }()
	t.Cleanup(func() { errlog.Log(srv.Close()) })

	withPodmanSockets(t, filepath.Join(dir, "absent.sock"), sock)
	got := runtimeCapabilities(context.Background(), "")
	if want := []string{CapabilityReport, CapabilityPodmanSocket}; !reflect.DeepEqual(got, want) {
		t.Fatalf("capabilities = %v, want %v", got, want)
	}
}

// TestComposeProbeKeepsDockerConfig: the compose run keeps the agent's DOCKER_CONFIG, so a
// compose plugin installed under it works; the probe must look in the same place or it
// reports compose missing on a host where stacks deploy fine.
func TestComposeProbeKeepsDockerConfig(t *testing.T) {
	withPodmanSockets(t, filepath.Join(t.TempDir(), "missing.sock"))
	useFakeDocker(t, "composeplugin")
	cfg := t.TempDir()
	t.Setenv("DOCKER_CONFIG", cfg)
	t.Setenv("FAKE_DOCKER_WANT_CONFIG", cfg)
	got := runtimeCapabilities(context.Background(), "unix:///var/run/docker.sock")
	if !slices.Contains(got, CapabilityComposeCLI) {
		t.Fatalf("capabilities = %v, want %s for a compose found through DOCKER_CONFIG", got, CapabilityComposeCLI)
	}
}
