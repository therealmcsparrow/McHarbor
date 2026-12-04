// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

const (
	// podmanLibpodPrefix pins the libpod API version, as addon-podman does: 4.0.0 is the
	// oldest version Podman 5 and 6 still serve.
	podmanLibpodPrefix = "/v4.0.0/libpod"
	// podmanCallTimeout bounds every libpod call but kube play and down.
	podmanCallTimeout = 30 * time.Second
	// podmanKubeTimeout covers kube play pulling every image the YAML names.
	podmanKubeTimeout = 10 * time.Minute
	// podmanRootfulSocket is where a rootful Podman serves its API; any other socket found is
	// the agent user's rootless one.
	podmanRootfulSocket = "/run/podman/podman.sock"
	// podmanMaxReplyBody caps what is read back from libpod, so the reply stays well inside
	// the host's 17 MiB frame limit once base64-encoded.
	podmanMaxReplyBody = 8 << 20
)

// podmanRefPattern, podmanPodActions and podmanAllowed are the host's allow-list
// (src/backend/core/agent/podman.go). The agent re-checks so a patched server alone cannot
// reach the rest of a socket that is root on this host.
var podmanRefPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

var podmanPodActions = []string{"start", "stop", "restart", "pause", "unpause", "kill"}

func podmanAllowed(method, path string) (queryKeys []string, body, ok bool) {
	segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if !strings.HasPrefix(path, "/") || slices.Contains(segs, "") {
		return nil, false, false
	}
	switch {
	case method == "GET" && path == "/_ping", method == "GET" && path == "/pods/json":
		return nil, false, true
	case method == "GET" && path == "/generate/kube":
		return []string{"names"}, false, true
	case (method == "POST" || method == "DELETE") && path == "/play/kube":
		if method == "POST" {
			return []string{"start", "replace"}, true, true
		}
		return []string{"force"}, true, true
	case len(segs) == 3 && segs[0] == "pods" && podmanRefPattern.MatchString(segs[1]):
		if method == "GET" && segs[2] == "json" {
			return nil, false, true
		}
		if method == "POST" && slices.Contains(podmanPodActions, segs[2]) {
			return nil, false, true
		}
	case len(segs) == 2 && segs[0] == "pods" && method == "DELETE" && podmanRefPattern.MatchString(segs[1]):
		return []string{"force"}, false, true
	}
	return nil, false, false
}

// errPodmanNotAllowed is any podman_request outside the allow-list.
var errPodmanNotAllowed = errors.New("not an allowed libpod call")

// podmanCheck applies the allow-list, the query grammar and the body limit.
func podmanCheck(p PodmanPayload) error {
	keys, body, ok := podmanAllowed(p.Method, p.Path)
	if !ok {
		return fmt.Errorf("%w: %s %s", errPodmanNotAllowed, p.Method, p.Path)
	}
	if (len(p.Body) > 0 && !body) || len(p.Body) > PodmanMaxRequestBody {
		return fmt.Errorf("%w: body not accepted on %s %s", errPodmanNotAllowed, p.Method, p.Path)
	}
	q, err := url.ParseQuery(p.Query)
	if err != nil {
		return fmt.Errorf("%w: query: %w", errPodmanNotAllowed, err)
	}
	for k, vals := range q {
		if !slices.Contains(keys, k) || len(vals) != 1 {
			return fmt.Errorf("%w: parameter %q", errPodmanNotAllowed, k)
		}
		valid := vals[0] == "true" || vals[0] == "false"
		if k == "names" {
			valid = podmanRefPattern.MatchString(vals[0])
		}
		if !valid {
			return fmt.Errorf("%w: %s=%q", errPodmanNotAllowed, k, vals[0])
		}
	}
	if p.Path == "/generate/kube" && q.Get("names") == "" {
		return fmt.Errorf("%w: generate/kube needs a pod name", errPodmanNotAllowed)
	}
	return nil
}

// firstPodmanSocket returns the first of paths that is a socket: rootful before rootless,
// the order the handshake probe uses.
func firstPodmanSocket(paths []string) (string, bool) {
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil && info.Mode()&os.ModeSocket != 0 {
			return p, true
		}
	}
	return "", false
}

// podmanClient dials sock for every request; keep-alives are off because each request is
// one round trip on its own goroutine.
func podmanClient(sock string) *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
		DisableKeepAlives: true,
	}}
}

// podmanDo sends one checked call to base under the libpod prefix. Any libpod status is a
// successful round trip; Success false means the agent refused or could not reach libpod.
func podmanDo(ctx context.Context, client *http.Client, base string, req PodmanPayload) *PodmanPayload {
	if err := podmanCheck(req); err != nil {
		return &PodmanPayload{ErrorCode: PodmanErrNotAllowed, Error: err.Error()}
	}
	timeout := podmanCallTimeout
	if req.Path == "/play/kube" {
		timeout = podmanKubeTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	target := base + podmanLibpodPrefix + req.Path
	if req.Query != "" {
		target += "?" + req.Query
	}
	var body io.Reader
	if len(req.Body) > 0 {
		body = bytes.NewReader(req.Body)
	}
	hreq, err := http.NewRequestWithContext(ctx, req.Method, target, body)
	if err != nil {
		return &PodmanPayload{ErrorCode: PodmanErrNotAllowed, Error: err.Error()}
	}
	if body != nil {
		hreq.Header.Set("Content-Type", "application/yaml")
	}
	resp, err := client.Do(hreq)
	if err != nil {
		return &PodmanPayload{ErrorCode: PodmanErrUnreachable, Error: "libpod: " + err.Error()}
	}
	defer func() { errlog.Log(resp.Body.Close()) }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, podmanMaxReplyBody+1))
	if err != nil {
		return &PodmanPayload{ErrorCode: PodmanErrUnreachable, Error: "libpod: reading the answer: " + err.Error()}
	}
	if len(data) > podmanMaxReplyBody {
		return &PodmanPayload{ErrorCode: PodmanErrUnreachable, Error: fmt.Sprintf("libpod answered more than %d bytes", podmanMaxReplyBody)}
	}
	return &PodmanPayload{
		Success: true, Status: resp.StatusCode, Body: data,
		APIVersion: resp.Header.Get("Libpod-API-Version"), ContentType: resp.Header.Get("Content-Type"),
	}
}

// handlePodmanRequest answers one podman_request against this host's Podman socket.
func (a *Agent) handlePodmanRequest(ctx context.Context, conn *websocket.Conn, reqID string, req PodmanPayload) {
	var reply *PodmanPayload
	sock, ok := firstPodmanSocket(podmanSocketPaths())
	if !ok {
		reply = &PodmanPayload{ErrorCode: PodmanErrSocketMissing, Error: "no Podman API socket on this host"}
	} else {
		reply = podmanDo(ctx, podmanClient(sock), "http://podman", req)
		reply.Rootless = sock != podmanRootfulSocket
	}
	reply.Operation = req.Operation
	writeMu.Lock()
	err := conn.WriteJSON(WSMessage{Type: MsgPodmanResponse, ID: reqID, Podman: reply})
	writeMu.Unlock()
	if err != nil {
		a.logger.Warn("podman: sending the reply failed", "path", req.Path, "error", err)
	}
}
