// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// The agent messages this plugin declares under agent-rpc send in plugin.yaml.
const (
	msgPodmanRequest  = "podman_request"
	msgQuadletRequest = "quadlet_request"
)

// The bridge codes this plugin branches on; the host's sentinels are not part of the plugin surface.
const (
	rpcAgentOutdated = "agent_outdated"
	rpcAgentOffline  = "agent_offline"
)

// The agent's own error codes in a reply (core/agent PodmanErr* and QuadletErr*).
const (
	agentErrSocketMissing = "podman_socket_missing"
	agentErrUnsupported   = "unsupported"
	agentErrInvalid       = "invalid"
	agentErrNotFound      = "not_found"
	agentErrShadowsUnit   = "shadows_host_unit"
)

// Agent errors, each mapped to its own i18n code by the handler.
var (
	ErrAgentOutdated = errors.New("podman: the agent is too old for Podman requests")
	ErrAgentNoSocket = errors.New("podman: the agent host has no Podman API socket")
	ErrAgentOffline  = errors.New("podman: the environment's agent is offline")
	ErrAgentRefused  = errors.New("podman: the agent refused the request")
)

// agentRPC is the host's agent-rpc bridge as this plugin sees it. Every type in it is
// builtin, so the plugin declares it here and asserts the host handle against it rather
// than linking a host interface whose change would stop the plugin loading.
type agentRPC interface {
	// Available reports whether envID can take agent calls, and what is missing when not.
	Available(ctx context.Context, envID string) (bool, string)
	// Call sends one message declared under agent-rpc send and returns the reply slot as JSON.
	Call(ctx context.Context, envID, msgType string, payload []byte, onProgress func(msgType string, frame []byte)) ([]byte, error)
	// Subscribe replaces this plugin's sink for the frames declared under agent-rpc observe.
	Subscribe(sink func(envID, msgType string, frame []byte))
}

// agentRPCCoder is how a bridge error names its class.
type agentRPCCoder interface {
	AgentRPCCode() string
}

// newAgentRPC asserts the host's handle; nil means no bridge (an older host, or no token).
func newAgentRPC(handle any) agentRPC {
	rpc, ok := handle.(agentRPC)
	if !ok {
		return nil
	}
	return rpc
}

// podmanWire is core/agent's PodmanPayload as this plugin sends and reads it.
type podmanWire struct {
	Operation   string            `json:"operation,omitempty"`
	Method      string            `json:"method,omitempty"`
	Path        string            `json:"path,omitempty"`
	Query       string            `json:"query,omitempty"`
	ContentType string            `json:"contentType,omitempty"`
	Body        []byte            `json:"body,omitempty"`
	Name        string            `json:"name,omitempty"`
	Content     string            `json:"content,omitempty"`
	AllowShadow bool              `json:"allowShadow,omitempty"`
	Status      int               `json:"status,omitempty"`
	APIVersion  string            `json:"apiVersion,omitempty"`
	Units       []quadletWireUnit `json:"units,omitempty"`
	Rootless    bool              `json:"rootless,omitempty"`
	Success     bool              `json:"success,omitempty"`
	ErrorCode   string            `json:"errorCode,omitempty"`
	Error       string            `json:"error,omitempty"`
}

// quadletWireUnit is core/agent's QuadletUnit.
type quadletWireUnit struct {
	Name        string `json:"name"`
	Service     string `json:"service"`
	Size        int64  `json:"size"`
	ModTime     string `json:"modTime,omitempty"`
	ActiveState string `json:"activeState,omitempty"`
}

// callAgent sends one podman or quadlet message and decodes the reply, which an agent
// refusal still carries beside the error. The error is classified onto this plugin's sentinels.
func callAgent(ctx context.Context, rpc agentRPC, envID, msgType string, req podmanWire) (podmanWire, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return podmanWire{}, fmt.Errorf("encoding %s: %w", msgType, err)
	}
	raw, callErr := rpc.Call(ctx, envID, msgType, payload, nil)
	var reply podmanWire
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &reply); err != nil && callErr == nil {
			return podmanWire{}, fmt.Errorf("decoding the %s reply: %w", msgType, err)
		}
	}
	if callErr != nil {
		return reply, classifyAgentErr(callErr, reply.ErrorCode)
	}
	return reply, nil
}

// classifyAgentErr names the failure from the bridge code and the agent's reply code. The
// host floor says "reports no podman_socket" when the handshake found none; the agent says
// podman_socket_missing when the socket has gone since.
func classifyAgentErr(err error, replyCode string) error {
	var coder agentRPCCoder
	code := ""
	if errors.As(err, &coder) {
		code = coder.AgentRPCCode()
	}
	switch {
	case replyCode == agentErrSocketMissing,
		code == rpcAgentOutdated && strings.Contains(err.Error(), "podman_socket"):
		return fmt.Errorf("%w: %w", ErrAgentNoSocket, err)
	case code == rpcAgentOutdated:
		return fmt.Errorf("%w: %w", ErrAgentOutdated, err)
	case code == rpcAgentOffline:
		return fmt.Errorf("%w: %w", ErrAgentOffline, err)
	}
	return fmt.Errorf("%w: %w", ErrAgentRefused, err)
}

// agentTransport carries libpod requests over the agent bridge, so the same libpodClient
// and every guard in front of it serve an agent environment unchanged.
type agentTransport struct {
	rpc   agentRPC
	envID string
}

// RoundTrip sends the request as one podman_request. The agent prepends the libpod prefix
// itself, so only the path below it crosses.
func (t *agentTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	path, ok := strings.CutPrefix(req.URL.Path, libpodPrefix)
	if !ok {
		return nil, fmt.Errorf("%w: %s is not a libpod path", ErrAgentRefused, req.URL.Path)
	}
	var body []byte
	if req.Body != nil {
		data, err := io.ReadAll(io.LimitReader(req.Body, maxKubeYAML+1))
		if cerr := req.Body.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return nil, fmt.Errorf("reading the libpod request body: %w", err)
		}
		body = data
	}
	reply, err := callAgent(req.Context(), t.rpc, t.envID, msgPodmanRequest, podmanWire{
		Method: req.Method, Path: path, Query: req.URL.RawQuery, Body: body,
	})
	if err != nil {
		return nil, err
	}
	header := http.Header{}
	if reply.APIVersion != "" {
		header.Set("Libpod-API-Version", reply.APIVersion)
	}
	if reply.ContentType != "" {
		header.Set("Content-Type", reply.ContentType)
	}
	return &http.Response{
		Status: http.StatusText(reply.Status), StatusCode: reply.Status, Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header: header, Body: io.NopCloser(bytes.NewReader(reply.Body)), ContentLength: int64(len(reply.Body)), Request: req,
	}, nil
}
