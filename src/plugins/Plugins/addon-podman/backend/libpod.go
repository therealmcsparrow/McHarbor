// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// libpodPrefix pins the libpod API version in the path. 4.0.0 is the oldest
// version Podman 5 and 6 still serve, so one prefix covers 4.x through 6.x.
const libpodPrefix = "/v4.0.0/libpod"

// maxLibpodBody caps what is read back from Podman, so a runaway report cannot
// exhaust the host's memory.
const maxLibpodBody = 8 << 20

// Transport errors, each mapped to its own i18n code by the handler.
var (
	ErrNoPool               = errors.New("podman: the host handed out no docker pool")
	ErrAgentTransport       = errors.New("podman: this host hands the plugin no agent bridge, so an agent environment cannot be reached")
	ErrTransportUnsupported = errors.New("podman: the environment's connection type cannot reach the libpod API")
	ErrUnreachable          = errors.New("podman: the libpod API could not be reached")
	ErrNotPodman            = errors.New("podman: the environment does not serve the libpod API")
)

// LibpodError is a non-2xx answer from libpod, carrying Podman's own message.
type LibpodError struct {
	Status  int
	Message string
}

// Error returns Podman's message with the HTTP status, which is what the
// operator needs to see behind the plugin's own summary.
func (e *LibpodError) Error() string {
	return fmt.Sprintf("libpod answered %d: %s", e.Status, e.Message)
}

// poolAccessor is the slice of the host's DockerPoolAccessor this plugin uses,
// declared here so the plugin never imports the docker SDK for one string.
type poolAccessor interface {
	Get(envID string) (any, error)
	IsAgentEnv(envID string) bool
}

// daemonHoster is the one method of the SDK client the plugin needs: where the
// engine of the environment lives.
type daemonHoster interface {
	DaemonHost() string
}

// endpointResolver turns an environment into a libpod client; tests swap it for a fixture server.
type endpointResolver interface {
	Resolve(envID string) (*libpodClient, error)
}

// libpodClient talks to one Podman API endpoint.
type libpodClient struct {
	http *http.Client
	base string
}

// poolResolver resolves through the host's docker pool and caches one client
// per engine address, so idle connections are reused instead of leaked. An agent
// environment goes through rpc instead, the host's agent bridge.
type poolResolver struct {
	pool    poolAccessor
	rpc     agentRPC
	mu      sync.Mutex
	clients map[string]*libpodClient
}

func newPoolResolver(pool poolAccessor) *poolResolver {
	return &poolResolver{pool: pool, clients: map[string]*libpodClient{}}
}

// Resolve sends an agent environment over the agent bridge and never asks the pool
// for its client: that client reports the default local socket, and dialling it
// would reach McHarbor's own engine instead of the remote host.
func (p *poolResolver) Resolve(envID string) (*libpodClient, error) {
	if p == nil || p.pool == nil {
		return nil, ErrNoPool
	}
	if p.pool.IsAgentEnv(envID) {
		if p.rpc == nil {
			return nil, ErrAgentTransport
		}
		return &libpodClient{http: &http.Client{Transport: &agentTransport{rpc: p.rpc, envID: envID}}, base: "http://podman"}, nil
	}
	raw, err := p.pool.Get(envID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	dh, ok := raw.(daemonHoster)
	if !ok {
		return nil, ErrTransportUnsupported
	}
	host := dh.DaemonHost()
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.clients[host]; ok {
		return c, nil
	}
	c, err := clientForHost(host)
	if err != nil {
		return nil, err
	}
	p.clients[host] = c
	return c, nil
}

// clientForHost builds a client for a unix socket or a plain TCP engine. TLS
// and SSH engines are refused: the host keeps their credentials to itself.
func clientForHost(host string) (*libpodClient, error) {
	u, err := url.Parse(host)
	if err != nil || host == "" {
		return nil, ErrTransportUnsupported
	}
	tr := &http.Transport{MaxIdleConnsPerHost: 4, IdleConnTimeout: 90 * time.Second}
	switch u.Scheme {
	case "unix":
		// The address is everything after the scheme, as the SDK reads it, so a
		// Windows drive letter is not mistaken for a URL host.
		sock := strings.TrimPrefix(host, "unix://")
		if sock == "" {
			return nil, ErrTransportUnsupported
		}
		dialer := &net.Dialer{Timeout: 10 * time.Second}
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", sock)
		}
		return &libpodClient{http: &http.Client{Transport: tr}, base: "http://podman"}, nil
	case "tcp":
		if u.Host == "" {
			return nil, ErrTransportUnsupported
		}
		return &libpodClient{http: &http.Client{Transport: tr}, base: "http://" + u.Host}, nil
	default:
		return nil, ErrTransportUnsupported
	}
}

// libpodReply is one libpod answer, read in full.
type libpodReply struct {
	status int
	header http.Header
	body   []byte
}

// do sends one request under the libpod prefix. A 304 is success: libpod uses
// it for "already in that state", which an operator treats as done.
func (c *libpodClient) do(ctx context.Context, method, path string, q url.Values, body io.Reader, ctype string) (*libpodReply, error) {
	target := c.base + libpodPrefix + path
	if len(q) > 0 {
		target += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("building libpod request: %w", err)
	}
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	defer func() {
		// The body was read in full or the read error is returned below; a close
		// failure after that changes nothing the caller can act on.
		if cerr := resp.Body.Close(); cerr != nil {
			return
		}
	}()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxLibpodBody))
	if err != nil {
		return nil, fmt.Errorf("%w: reading the answer: %w", ErrUnreachable, err)
	}
	out := &libpodReply{status: resp.StatusCode, header: resp.Header, body: data}
	if resp.StatusCode == http.StatusNotModified || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return out, nil
	}
	return out, &LibpodError{Status: resp.StatusCode, Message: libpodMessage(data)}
}

// libpodMessage reads Podman's error body, {"cause","message","response"}, and
// falls back to the raw text so nothing the operator needs is dropped.
func libpodMessage(data []byte) string {
	var e struct {
		Message string `json:"message"`
		Cause   string `json:"cause"`
	}
	if err := json.Unmarshal(data, &e); err == nil && e.Message != "" {
		return e.Message
	}
	return strings.TrimSpace(string(data))
}

// ping answers whether the endpoint is Podman. Docker serves no libpod path,
// so a 404 here is the one reliable "not Podman" signal. On an agent the host
// checks the podman_socket capability before the ping is sent at all.
func (c *libpodClient) ping(ctx context.Context) (string, error) {
	resp, err := c.do(ctx, http.MethodGet, "/_ping", nil, nil, "")
	var le *LibpodError
	switch {
	case errors.As(err, &le) && le.Status == http.StatusNotFound:
		return "", ErrNotPodman
	case err != nil:
		return "", err
	}
	return resp.header.Get("Libpod-API-Version"), nil
}

// decode reads a JSON body into v, naming the endpoint on failure.
func decode(resp *libpodReply, what string, v any) error {
	if err := json.Unmarshal(resp.body, v); err != nil {
		return fmt.Errorf("decoding libpod %s: %w", what, err)
	}
	return nil
}
