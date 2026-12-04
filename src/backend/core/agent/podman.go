// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// podmanKubeTimeout bounds a kube play or down, which pulls every image the YAML names; every
// other libpod call takes the quick budget. The agent applies the same two bounds on its side.
const podmanKubeTimeout = 10 * time.Minute

// podmanRefPattern is Podman's own name grammar, bounded at 128, so a reference is one path
// segment that needs no escaping. src/agent/podman.go holds the same pattern.
var podmanRefPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

// quadletNamePattern admits a .container, .pod or .kube file name and nothing with a path
// separator, so a name can never leave the quadlet directory it is joined onto.
var quadletNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}\.(container|pod|kube)$`)

// quadletOperations is the closed verb set of a quadlet_request.
var quadletOperations = []string{"list", "read", "write", "remove", "reload", "start", "stop"}

// podmanPodActions are the pod lifecycle verbs addon-podman forwards.
var podmanPodActions = []string{"start", "stop", "restart", "pause", "unpause", "kill"}

// podmanBoolValues are the only values a libpod boolean query parameter may take here.
var podmanBoolValues = []string{"true", "false"}

// podmanAllowed reports whether method and path name one of the libpod calls addon-podman
// makes, and which query keys that call may carry. Anything else, including every container,
// exec, image and system endpoint, is refused: the socket is root on the agent host.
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

// podmanAPIRequest checks one podman_request against the allow-list and returns it with
// only the request fields set, so no reply or quadlet field reaches the agent.
func podmanAPIRequest(in PodmanPayload) (PodmanPayload, error) {
	method := strings.ToUpper(in.Method)
	keys, body, ok := podmanAllowed(method, in.Path)
	if !ok {
		return PodmanPayload{}, fmt.Errorf("%w: %s %q is not an allowed libpod call", ErrNotPluginRoutable, method, in.Path)
	}
	if len(in.Body) > 0 && !body {
		return PodmanPayload{}, fmt.Errorf("%w: %s %s takes no body", ErrNotPluginRoutable, method, in.Path)
	}
	if len(in.Body) > PodmanMaxRequestBody {
		return PodmanPayload{}, fmt.Errorf("%w: the libpod body is over %d bytes", ErrNotPluginRoutable, PodmanMaxRequestBody)
	}
	if err := podmanQueryAllowed(in.Path, in.Query, keys); err != nil {
		return PodmanPayload{}, err
	}
	out := PodmanPayload{Operation: "api", Method: method, Path: in.Path, Query: in.Query, Body: in.Body}
	if body {
		out.ContentType = "application/yaml"
	}
	return out, nil
}

// podmanQueryAllowed holds every key to the call's list and every value to its grammar:
// names takes one pod reference, everything else a boolean.
func podmanQueryAllowed(path, raw string, keys []string) error {
	q, err := url.ParseQuery(raw)
	if err != nil {
		return fmt.Errorf("%w: the libpod query does not parse: %w", ErrNotPluginRoutable, err)
	}
	for k, vals := range q {
		if !slices.Contains(keys, k) || len(vals) != 1 {
			return fmt.Errorf("%w: %s takes no %q parameter", ErrNotPluginRoutable, path, k)
		}
		valid := slices.Contains(podmanBoolValues, vals[0])
		if k == "names" {
			valid = podmanRefPattern.MatchString(vals[0])
		}
		if !valid {
			return fmt.Errorf("%w: %s=%q is not allowed", ErrNotPluginRoutable, k, vals[0])
		}
	}
	if path == "/generate/kube" && q.Get("names") == "" {
		return fmt.Errorf("%w: generate/kube needs one pod name", ErrNotPluginRoutable)
	}
	return nil
}

// quadletRequest checks one quadlet_request's verb, unit name and content, and returns it
// with only the request fields set.
func quadletRequest(in PodmanPayload) (PodmanPayload, error) {
	if !slices.Contains(quadletOperations, in.Operation) {
		return PodmanPayload{}, fmt.Errorf("%w: %q is not a quadlet operation", ErrNotPluginRoutable, in.Operation)
	}
	out := PodmanPayload{Operation: in.Operation}
	if in.Operation == "list" || in.Operation == "reload" {
		return out, nil
	}
	if !quadletNamePattern.MatchString(in.Name) {
		return PodmanPayload{}, fmt.Errorf("%w: %q is not a quadlet unit name", ErrNotPluginRoutable, in.Name)
	}
	out.Name = in.Name
	if in.Operation == "write" {
		if len(in.Content) > QuadletMaxContent || !utf8.ValidString(in.Content) || strings.ContainsRune(in.Content, 0) {
			return PodmanPayload{}, fmt.Errorf("%w: quadlet content is over %d bytes or not text", ErrNotPluginRoutable, QuadletMaxContent)
		}
		out.Content = in.Content
		out.AllowShadow = in.AllowShadow
	}
	return out, nil
}

// podmanFloor refuses an agent below PodmanAgentMinBuild, and one whose handshake report
// says it found no Podman socket. A connection with no report (relayed) is let through: the
// agent itself answers podman_socket_missing then.
func podmanFloor(conn *AgentConnection, msgType string) error {
	if conn == nil || !clearsBuildFloor(conn, CapsReportMinVersion, PodmanAgentMinBuild) {
		return fmt.Errorf("%w: %s needs agent %s build %s or newer",
			ErrComputeUnsupported, msgType, CapsReportMinVersion, PodmanAgentMinBuild)
	}
	caps := conn.Capabilities
	if slices.Contains(caps, CapabilityReport) && !slices.Contains(caps, CapabilityPodmanSocket) {
		return fmt.Errorf("%w: %s: this agent reports no %s", ErrComputeUnsupported, msgType, CapabilityPodmanSocket)
	}
	return nil
}

// quadletFloor refuses only an agent below PodmanAgentMinBuild. A host whose Podman socket
// is down still runs its quadlets, and one without systemd is refused by the agent itself.
func quadletFloor(conn *AgentConnection, msgType string) error {
	if conn == nil || !clearsBuildFloor(conn, CapsReportMinVersion, PodmanAgentMinBuild) {
		return fmt.Errorf("%w: %s needs agent %s build %s or newer",
			ErrComputeUnsupported, msgType, CapsReportMinVersion, PodmanAgentMinBuild)
	}
	return nil
}

// podmanTimeout is a podman_request's budget: kube play and down may pull images, the rest
// answer from libpod's own state.
func podmanTimeout(p *PodmanPayload) time.Duration {
	if p != nil && p.Path == "/play/kube" {
		return podmanKubeTimeout
	}
	return computeTimeout
}

// podmanReplyErr judges a podman or quadlet reply. A libpod answer of any status is a
// successful round trip; only the agent's own refusal is an error, worded from its message.
func podmanReplyErr(msgType string, p *PodmanPayload) error {
	if p == nil {
		return fmt.Errorf("agent returned no %s reply", msgType)
	}
	if !p.Success {
		msg := strings.TrimSpace(p.Error)
		if msg == "" {
			msg = p.ErrorCode
		}
		return fmt.Errorf("agent refused the %s: %s", msgType, msg)
	}
	return nil
}
