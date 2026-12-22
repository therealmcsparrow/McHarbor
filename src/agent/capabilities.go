// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

// capabilityProbeTimeout bounds each handshake probe; they run concurrently, so a host
// with nothing installed delays the connect by this much at most.
const capabilityProbeTimeout = 5 * time.Second

// podmanSocketPaths lists where a Podman API socket is looked for: rootful first, then the
// rootless one under the agent user's runtime directory.
var podmanSocketPaths = func() []string {
	paths := []string{podmanRootfulSocket}
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		paths = append(paths, filepath.Join(dir, "podman", "podman.sock"))
	}
	return paths
}

// runtimeCapabilities probes compose, buildx and a Podman socket for AuthPayload.Capabilities.
// CapabilityReport always comes first so an all-absent host still reads as a report, and each
// probe runs in its real command's environment: compose keeps DOCKER_CONFIG and its cli-plugins.
func runtimeCapabilities(ctx context.Context, dockerHost string) []string {
	composeEnv := composeCommandEnv(scrubAgentSecrets(os.Environ()), nil, dockerHost)
	buildxEnv := buildxBaseEnv(scrubAgentSecrets(os.Environ()), dockerHost)
	var compose, buildx, podman bool
	var wg sync.WaitGroup
	wg.Add(3)
	// goroutine lifecycle: each probe is bounded by capabilityProbeTimeout and joined below.
	go func() { defer wg.Done(); compose = runProbe(ctx, composeEnv, "compose", "version") }()
	go func() { defer wg.Done(); buildx = runProbe(ctx, buildxEnv, "buildx", "version") }()
	go func() { defer wg.Done(); podman = podmanSocketAnswers(ctx, podmanSocketPaths()) }()
	wg.Wait()

	caps := []string{CapabilityReport}
	if compose {
		caps = append(caps, CapabilityComposeCLI)
	}
	if buildx {
		caps = append(caps, CapabilityBuildx)
	}
	if podman {
		caps = append(caps, CapabilityPodmanSocket)
	}
	return caps
}

func runProbe(ctx context.Context, env []string, args ...string) bool {
	probeCtx, cancel := context.WithTimeout(ctx, capabilityProbeTimeout)
	defer cancel()
	cmd := dockerCommand(probeCtx, args...)
	cmd.Env = env
	cmd.WaitDelay = time.Second
	return cmd.Run() == nil
}

// podmanSocketAnswers reports whether any of paths is a socket that answers GET /_ping.
func podmanSocketAnswers(ctx context.Context, paths []string) bool {
	for _, sock := range paths {
		if _, err := os.Stat(sock); err != nil {
			continue
		}
		if pingUnixSocket(ctx, sock) {
			return true
		}
	}
	return false
}

func pingUnixSocket(ctx context.Context, sock string) bool {
	probeCtx, cancel := context.WithTimeout(ctx, capabilityProbeTimeout)
	defer cancel()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
		DisableKeepAlives: true,
	}}
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, "http://podman/_ping", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { errlog.Log(resp.Body.Close()) }()
	return resp.StatusCode == http.StatusOK
}
