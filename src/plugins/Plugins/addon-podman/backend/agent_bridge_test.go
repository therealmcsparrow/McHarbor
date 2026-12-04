// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// codedErr is a bridge error as the host's agentrpc.Error presents it.
type codedErr struct{ code, msg string }

func (e *codedErr) Error() string        { return e.msg }
func (e *codedErr) AgentRPCCode() string { return e.code }

// fakeRPC is the host's agent bridge. podman_request is served by a fakeLibpod through a
// recorder, the way the agent proxies it to the socket; quadlet_request by quadletReply.
type fakeRPC struct {
	mu       sync.Mutex
	sent     []podmanWire
	types    []string
	lib      *fakeLibpod
	err      error
	reply    *podmanWire
	quadlets func(podmanWire) (podmanWire, error)
}

func (f *fakeRPC) Available(context.Context, string) (bool, string)    { return true, "" }
func (f *fakeRPC) Subscribe(func(envID, msgType string, frame []byte)) {}

func (f *fakeRPC) Call(_ context.Context, _, msgType string, payload []byte, _ func(string, []byte)) ([]byte, error) {
	var req podmanWire
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, err
	}
	f.mu.Lock()
	f.sent = append(f.sent, req)
	f.types = append(f.types, msgType)
	f.mu.Unlock()
	if !slices.Contains([]string{msgPodmanRequest, msgQuadletRequest}, msgType) {
		return nil, &codedErr{code: "refused", msg: "undeclared " + msgType}
	}
	if f.reply != nil || f.err != nil {
		if f.reply == nil {
			return nil, f.err
		}
		raw, err := json.Marshal(f.reply)
		return raw, errors.Join(f.err, err)
	}
	if msgType == msgQuadletRequest {
		out, err := f.quadlets(req)
		raw, mErr := json.Marshal(out)
		if mErr != nil {
			return nil, mErr
		}
		return raw, err
	}
	target := libpodPrefix + req.Path
	if req.Query != "" {
		target += "?" + req.Query
	}
	hr := httptest.NewRequest(req.Method, target, bytes.NewReader(req.Body))
	rec := httptest.NewRecorder()
	f.lib.ServeHTTP(rec, hr)
	out := podmanWire{Success: true, Status: rec.Code, Body: rec.Body.Bytes(),
		APIVersion: rec.Header().Get("Libpod-API-Version"), ContentType: rec.Header().Get("Content-Type")}
	return json.Marshal(out)
}

func (f *fakeRPC) calls() []podmanWire {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]podmanWire(nil), f.sent...)
}

func agentResolver(rpc agentRPC) *poolResolver {
	r := newPoolResolver(&fakePool{agent: true, host: "unix:///var/run/docker.sock"})
	r.rpc = rpc
	return r
}

func newAgentRig(t *testing.T, rpc *fakeRPC) *rig {
	t.Helper()
	return newRig(t, rpc.lib, agentResolver(rpc))
}

func TestAgentEnvironmentRoutesThroughTheAgent(t *testing.T) {
	rpc := &fakeRPC{lib: &fakeLibpod{}}
	pool := &fakePool{agent: true, host: "unix:///var/run/docker.sock"}
	res := newPoolResolver(pool)
	res.rpc = rpc
	r := newRig(t, rpc.lib, res)

	code, body := r.do(t, http.MethodGet, "/api/podman/pods?env=e1", "")
	if code != http.StatusOK || len(body["data"].([]any)) != 1 {
		t.Fatalf("pods through the agent: %d %v", code, body)
	}
	if pool.gets != 0 {
		t.Fatal("the pool was asked for a client of an agent environment")
	}
	sent := rpc.calls()
	if len(sent) != 2 || sent[0].Path != "/_ping" || sent[1].Path != "/pods/json" || sent[1].Method != http.MethodGet {
		t.Fatalf("agent saw %+v", sent)
	}
	code, body = r.do(t, http.MethodGet, "/api/podman/status?env=e1", "")
	if code != http.StatusOK || body["data"].(map[string]any)["apiVersion"] != "5.2.0" {
		t.Fatalf("status through the agent: %d %v", code, body)
	}
}

func TestAgentPodActionsAndKubeKeepTheirShape(t *testing.T) {
	rpc := &fakeRPC{lib: &fakeLibpod{}}
	r := newAgentRig(t, rpc)
	if code, body := r.do(t, http.MethodDelete, "/api/podman/pods/web?env=e1&force=true", ""); code != http.StatusOK {
		t.Fatalf("remove: %d %v", code, body)
	}
	yaml, err := json.Marshal(map[string]any{"yaml": "apiVersion: v1\nkind: Pod\nmetadata:\n  name: web\n", "replace": true})
	if err != nil {
		t.Fatal(err)
	}
	if code, body := r.do(t, http.MethodPost, "/api/podman/kube/play?env=e1", string(yaml)); code != http.StatusOK {
		t.Fatalf("play: %d %v", code, body)
	}
	var paths []string
	for _, c := range rpc.calls() {
		paths = append(paths, c.Method+" "+c.Path+"?"+c.Query)
	}
	want := []string{"GET /_ping?", "DELETE /pods/web?force=true", "GET /_ping?", "POST /play/kube?replace=true&start=true"}
	if strings.Join(paths, "|") != strings.Join(want, "|") {
		t.Fatalf("agent saw %q, want %q", paths, want)
	}
	if last := rpc.calls()[3]; !strings.Contains(string(last.Body), "kind: Pod") {
		t.Fatalf("play body %q", last.Body)
	}
}

// The host-access guard runs before the agent is asked anything, exactly as on a socket.
func TestAgentKubePlayKeepsTheHostAccessGuard(t *testing.T) {
	rpc := &fakeRPC{lib: &fakeLibpod{}}
	r := newAgentRig(t, rpc)
	r.handler.perms = &fakePerms{}
	body := playBody(t, privilegedPod)
	code, out := r.do(t, http.MethodPost, "/api/podman/kube/play?env=e1", string(body))
	if code != http.StatusForbidden || out["code"] != "podman.host_access_required" {
		t.Fatalf("want 403, got %d %v", code, out)
	}
	if n := len(rpc.calls()); n != 0 {
		t.Fatalf("%d agent calls for a refused play", n)
	}
}

func TestAgentGenerateIsRedacted(t *testing.T) {
	rpc := &fakeRPC{lib: &fakeLibpod{kubeYAML: "kind: Pod\nspec:\n  containers:\n  - name: a\n    env:\n    - name: TOKEN\n      value: hunter2\n"}}
	r := newAgentRig(t, rpc)
	r.handler.perms = &fakePerms{}
	code, out := r.do(t, http.MethodGet, "/api/podman/kube/generate/web?env=e1", "")
	data := out["data"].(map[string]any)
	if code != http.StatusOK || strings.Contains(data["yaml"].(string), "hunter2") || data["redacted"] != true {
		t.Fatalf("generate through the agent: %d %v", code, out)
	}
}

func TestAgentRefusalsHaveTheirOwnCodes(t *testing.T) {
	cases := []struct {
		name string
		rpc  *fakeRPC
		code string
	}{
		{"outdated", &fakeRPC{err: &codedErr{"agent_outdated", "podman_request needs agent 2026.12.01 build 202612050000 or newer"}}, "podman.agent_outdated"},
		{"no socket reported", &fakeRPC{err: &codedErr{"agent_outdated", "podman_request: this agent reports no podman_socket"}}, "podman.agent_no_socket"},
		{"no socket found", &fakeRPC{err: &codedErr{"refused", "agent refused the podman_request: no Podman API socket"},
			reply: &podmanWire{ErrorCode: "podman_socket_missing"}}, "podman.agent_no_socket"},
		{"offline", &fakeRPC{err: &codedErr{"agent_offline", "no agent is connected"}}, "podman.agent_offline"},
	}
	for _, tc := range cases {
		r := newAgentRig(t, tc.rpc)
		code, body := r.do(t, http.MethodGet, "/api/podman/pods?env=e1", "")
		if code != http.StatusConflict || body["code"] != tc.code {
			t.Errorf("%s: pods want 409 %s, got %d %v", tc.name, tc.code, code, body)
		}
		code, body = r.do(t, http.MethodGet, "/api/podman/status?env=e1", "")
		if code != http.StatusOK || body["data"].(map[string]any)["reason"] != tc.code {
			t.Errorf("%s: status want reason %s, got %d %v", tc.name, tc.code, code, body)
		}
	}
	r := newAgentRig(t, &fakeRPC{err: &codedErr{"refused", "agent refused the podman_request: libpod: dial unix"},
		reply: &podmanWire{ErrorCode: "unreachable"}})
	if code, body := r.do(t, http.MethodGet, "/api/podman/pods?env=e1", ""); code != http.StatusBadGateway || body["code"] != "podman.agent_refused" {
		t.Errorf("agent refusal: %d %v", code, body)
	}
}

// Without the bridge (an old host, or no agent.rpc token) an agent environment is refused
// before the pool is asked, so the local socket is never dialled by mistake.
func TestAgentEnvironmentWithoutTheBridgeIsRefused(t *testing.T) {
	pool := &fakePool{agent: true, host: "unix:///var/run/docker.sock"}
	if _, err := newPoolResolver(pool).Resolve("e1"); !errors.Is(err, ErrAgentTransport) || pool.gets != 0 {
		t.Fatalf("got %v after %d gets", err, pool.gets)
	}
	if newAgentRPC(nil) != nil || newAgentRPC(struct{}{}) != nil || newAgentRPC(&fakeRPC{}) == nil {
		t.Fatal("newAgentRPC asserts the wrong shape")
	}
}

// The local wire struct must carry every field core/agent's PodmanPayload has, so a reply
// field the plugin reads is never silently dropped.
func TestPodmanWireMatchesTheAgentFixture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "agentwire", "slots", "podman.json"))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var w podmanWire
	if err := dec.Decode(&w); err != nil {
		t.Fatalf("podmanWire lacks a field of the agent's PodmanPayload: %v", err)
	}
	back, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var a, b map[string]any
	if json.Unmarshal(raw, &a) != nil || json.Unmarshal(back, &b) != nil || fmt.Sprint(a) != fmt.Sprint(b) {
		t.Fatalf("round trip differs:\n%s\n%s", raw, back)
	}
}

func TestManifestDeclaresTheAgentMessages(t *testing.T) {
	raw, err := os.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := readManifest(t)
	if !slices.Contains(m.Permissions, "agent.rpc") {
		t.Error("plugin.yaml lacks the agent.rpc token")
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.Contains(text, "    - kind: agent-rpc\n      send:\n        - podman_request\n        - quadlet_request\n") {
		t.Error("plugin.yaml does not declare agent-rpc send [podman_request, quadlet_request]")
	}
}
