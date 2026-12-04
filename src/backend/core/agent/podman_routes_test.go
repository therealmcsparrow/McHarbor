// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestPodmanRoutesAreInTheCeiling(t *testing.T) {
	api, ok := PluginRouteFor(MsgPodmanRequest)
	if !ok || api.Slot != SlotPodman || api.Floor != FloorPodman || api.Operation != "api" || api.Budget != BudgetLong {
		t.Fatalf("podman_request route = %+v, %v", api, ok)
	}
	q, ok := PluginRouteFor(MsgQuadletRequest)
	if !ok || q.Slot != SlotPodman || q.Floor != FloorQuadlet || q.Operation != "" || q.Budget != BudgetQuick {
		t.Fatalf("quadlet_request route = %+v, %v", q, ok)
	}
}

func TestPodmanFloorNeedsTheBuildAndTheSocket(t *testing.T) {
	withCaps := func(version, build string, caps ...string) *AgentConnection {
		return &AgentConnection{Version: version, Build: build, Capabilities: caps}
	}
	cases := []struct {
		name    string
		conn    *AgentConnection
		refused string
	}{
		{"no connection", nil, "needs agent"},
		{"an older version", withCaps("2026.11.03", "209912312359", CapabilityReport, CapabilityPodmanSocket), "needs agent " + CapsReportMinVersion + " build " + PodmanAgentMinBuild},
		{"the buildx build of the same version", withCaps(CapsReportMinVersion, BuildxMinBuild, CapabilityReport, CapabilityPodmanSocket), "needs agent"},
		{"a dev build", withCaps(CapsReportMinVersion, "dev", CapabilityReport, CapabilityPodmanSocket), "needs agent"},
		{"no socket reported", withCaps(CapsReportMinVersion, PodmanAgentMinBuild, CapabilityReport, CapabilityBuildx), "reports no podman_socket"},
		{"socket reported", withCaps(CapsReportMinVersion, PodmanAgentMinBuild, CapabilityReport, CapabilityPodmanSocket), ""},
		{"a relayed connection without a report", withCaps(CapsReportMinVersion, PodmanAgentMinBuild), ""},
		{"a newer version with the socket", withCaps("2026.12.02", "202612100000", CapabilityReport, CapabilityPodmanSocket), ""},
	}
	for _, tc := range cases {
		for _, msg := range []string{MsgPodmanRequest} {
			err := FloorPodman.Check(tc.conn, msg, nil)
			if tc.refused == "" {
				if err != nil {
					t.Errorf("%s %s: refused with %v", tc.name, msg, err)
				}
				continue
			}
			if err == nil || !errors.Is(err, ErrComputeUnsupported) || !strings.Contains(err.Error(), tc.refused) {
				t.Errorf("%s %s: got %v, want ErrComputeUnsupported containing %q", tc.name, msg, err, tc.refused)
			}
		}
	}
}

// Quadlets are files and systemctl on the host, not the libpod socket: a host with systemd and
// no Podman socket yet must still reach them, so only the build floor applies.
func TestQuadletFloorNeedsTheBuildOnly(t *testing.T) {
	withCaps := func(version, build string, caps ...string) *AgentConnection {
		return &AgentConnection{Version: version, Build: build, Capabilities: caps}
	}
	for _, conn := range []*AgentConnection{nil, withCaps("2026.11.03", "209912312359", CapabilityReport), withCaps(CapsReportMinVersion, "dev", CapabilityReport)} {
		if err := FloorQuadlet.Check(conn, MsgQuadletRequest, nil); !errors.Is(err, ErrComputeUnsupported) || !strings.Contains(err.Error(), "needs agent") {
			t.Errorf("%+v: got %v, want needs agent", conn, err)
		}
	}
	for _, conn := range []*AgentConnection{
		withCaps(CapsReportMinVersion, PodmanAgentMinBuild, CapabilityReport),
		withCaps(CapsReportMinVersion, PodmanAgentMinBuild, CapabilityReport, CapabilityPodmanSocket),
		withCaps(CapsReportMinVersion, PodmanAgentMinBuild),
	} {
		if err := FloorQuadlet.Check(conn, MsgQuadletRequest, nil); err != nil {
			t.Errorf("%+v: refused with %v", conn, err)
		}
	}
}

// The placeholder must fail closed: until the Lead sets the delivery stamp, no agent of the
// floor version clears it, however recent its build.
func TestPodmanAgentMinBuildFailsClosedUntilSet(t *testing.T) {
	if PodmanAgentMinBuild <= BuildxMinBuild {
		t.Fatalf("PodmanAgentMinBuild %q is not after the buildx delivery %q", PodmanAgentMinBuild, BuildxMinBuild)
	}
}

func TestPodmanAPIAllowList(t *testing.T) {
	ok := []PodmanPayload{
		{Method: "GET", Path: "/_ping"},
		{Method: "GET", Path: "/pods/json"},
		{Method: "GET", Path: "/pods/web-1/json"},
		{Method: "POST", Path: "/pods/web/start"},
		{Method: "POST", Path: "/pods/web/kill"},
		{Method: "DELETE", Path: "/pods/web"},
		{Method: "DELETE", Path: "/pods/web", Query: "force=true"},
		{Method: "GET", Path: "/generate/kube", Query: "names=web"},
		{Method: "POST", Path: "/play/kube", Query: "replace=true&start=true", ContentType: "application/yaml", Body: []byte("kind: Pod\n")},
		{Method: "DELETE", Path: "/play/kube", Query: "force=true", ContentType: "application/yaml", Body: []byte("kind: Pod\n")},
	}
	for _, in := range ok {
		if _, err := podmanAPIRequest(in); err != nil {
			t.Errorf("%s %s?%s refused: %v", in.Method, in.Path, in.Query, err)
		}
	}
	refused := []PodmanPayload{
		{Method: "POST", Path: "/_ping"},
		{Method: "GET", Path: "/containers/json"},
		{Method: "POST", Path: "/containers/create"},
		{Method: "POST", Path: "/pods/web/exec"},
		{Method: "GET", Path: "/pods/../containers/json"},
		{Method: "GET", Path: "/pods/web%2F..%2Fx/json"},
		{Method: "GET", Path: "/pods/-web/json"},
		{Method: "DELETE", Path: "/pods/web", Query: "force=maybe"},
		{Method: "DELETE", Path: "/pods/web", Query: "volumes=true"},
		{Method: "GET", Path: "/generate/kube", Query: "names=web&service=true"},
		{Method: "GET", Path: "/generate/kube", Query: "names=../x"},
		{Method: "GET", Path: "/generate/kube"},
		{Method: "POST", Path: "/play/kube", Query: "network=host", Body: []byte("x")},
		{Method: "POST", Path: "/play/kube", Body: make([]byte, PodmanMaxRequestBody+1)},
		{Method: "GET", Path: "/pods/json", Body: []byte("x")},
		{Method: "GET", Path: "pods/json"},
		{Method: "GET", Path: "/v4.0.0/libpod/pods/json"},
	}
	for _, in := range refused {
		if _, err := podmanAPIRequest(in); !errors.Is(err, ErrNotPluginRoutable) {
			t.Errorf("%s %s?%s: got %v, want ErrNotPluginRoutable", in.Method, in.Path, in.Query, err)
		}
	}
	got, err := podmanAPIRequest(PodmanPayload{Method: "get", Path: "/pods/json", Status: 200, Success: true,
		Error: "x", ErrorCode: "y", Units: []QuadletUnit{{Name: "a.container"}}, Name: "n", Content: "c"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != 0 || got.Success || got.Error != "" || got.ErrorCode != "" || got.Units != nil ||
		got.Name != "" || got.Content != "" || got.Method != "GET" || got.Operation != "api" {
		t.Fatalf("request kept reply or quadlet fields: %+v", got)
	}
}

func TestQuadletRequestVocabulary(t *testing.T) {
	ok := []PodmanPayload{
		{Operation: "list"},
		{Operation: "reload"},
		{Operation: "read", Name: "web.container"},
		{Operation: "write", Name: "web.pod", Content: "[Pod]\n"},
		{Operation: "remove", Name: "app.kube"},
		{Operation: "start", Name: "web.container"},
		{Operation: "stop", Name: "web.container"},
	}
	for _, in := range ok {
		if _, err := quadletRequest(in); err != nil {
			t.Errorf("%+v refused: %v", in, err)
		}
	}
	refused := []PodmanPayload{
		{Operation: "exec"},
		{Operation: "enable", Name: "web.container"},
		{Operation: "read", Name: "../web.container"},
		{Operation: "read", Name: "web.service"},
		{Operation: "read", Name: "web.volume"},
		{Operation: "write", Name: "-web.container", Content: "x"},
		{Operation: "write", Name: "web.container", Content: strings.Repeat("x", QuadletMaxContent+1)},
		{Operation: "write", Name: "web.container", Content: "a\x00b"},
		{Operation: "start", Name: ""},
	}
	for _, in := range refused {
		if _, err := quadletRequest(in); !errors.Is(err, ErrNotPluginRoutable) {
			t.Errorf("%+v: got %v, want ErrNotPluginRoutable", in, err)
		}
	}
}

// AllowShadow is the plugin's word that the caller holds host_self.manage; it reaches the
// agent on a write and is dropped from every other verb.
func TestQuadletRequestCarriesAllowShadowOnWriteOnly(t *testing.T) {
	out, err := quadletRequest(PodmanPayload{Operation: "write", Name: "sshd.container", Content: "[Container]\n", AllowShadow: true})
	if err != nil || !out.AllowShadow {
		t.Fatalf("write: %+v %v", out, err)
	}
	for _, op := range []string{"read", "remove", "start", "stop"} {
		out, err := quadletRequest(PodmanPayload{Operation: op, Name: "sshd.container", AllowShadow: true})
		if err != nil || out.AllowShadow {
			t.Errorf("%s kept AllowShadow: %+v %v", op, out, err)
		}
	}
}

func TestPodmanRouteTimeout(t *testing.T) {
	route, _ := PluginRouteFor(MsgPodmanRequest)
	play := func(msg *WSMessage) { msg.Podman = &PodmanPayload{Method: "POST", Path: "/play/kube"} }
	list := func(msg *WSMessage) { msg.Podman = &PodmanPayload{Method: "GET", Path: "/pods/json"} }
	if got := routeTimeout(route, play); got != podmanKubeTimeout {
		t.Errorf("kube play budget %v, want %v", got, podmanKubeTimeout)
	}
	if got := routeTimeout(route, list); got != computeTimeout {
		t.Errorf("pod list budget %v, want %v", got, computeTimeout)
	}
}

// podmanAgent records every frame and answers podman_request and quadlet_request with the
// reply fn builds.
type podmanAgent struct {
	mu     sync.Mutex
	frames []WSMessage
	reply  func(WSMessage) *WSMessage
}

func (a *podmanAgent) seen() []WSMessage {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]WSMessage(nil), a.frames...)
}

func dialPodmanAgent(t *testing.T, a *podmanAgent) *AgentTransport {
	t.Helper()
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer closeIgnoring(conn)
		for {
			var msg WSMessage
			if err := conn.ReadJSON(&msg); err != nil {
				return
			}
			a.mu.Lock()
			a.frames = append(a.frames, msg)
			a.mu.Unlock()
			if out := a.reply(msg); out != nil {
				if err := conn.WriteJSON(out); err != nil {
					return
				}
			}
		}
	}))
	t.Cleanup(srv.Close)
	ws, _, err := dialWS("ws" + strings.TrimPrefix(srv.URL, "http"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeIgnoring(ws) })
	conn := &AgentConnection{EnvID: "env-1", Version: CapsReportMinVersion, Build: PodmanAgentMinBuild, Conn: ws,
		Capabilities: []string{CapabilityReport, CapabilityPodmanSocket}}
	tr := NewAgentTransport(conn, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	conn.Transport = tr
	go func() { ignoreErr(tr.ReadLoop()) }()
	return tr
}

func TestCallSendsOnlyTheSanitisedPodmanRequest(t *testing.T) {
	a := &podmanAgent{reply: func(msg WSMessage) *WSMessage {
		return &WSMessage{Type: MsgPodmanResponse, ID: msg.ID, Podman: &PodmanPayload{
			Success: true, Status: 200, APIVersion: "5.2.0", ContentType: "application/json", Body: []byte(`[]`)}}
	}}
	tr := dialPodmanAgent(t, a)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	payload, err := json.Marshal(map[string]any{"operation": "quadlet_write", "method": "GET", "path": "/pods/json",
		"name": "x.container", "content": "[Service]\nExecStart=/bin/sh\n", "status": 500, "success": true})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := tr.Call(ctx, "env-1", MsgPodmanRequest, payload, nil)
	if err != nil {
		t.Fatal(err)
	}
	var reply PodmanPayload
	if err := json.Unmarshal(raw, &reply); err != nil || reply.Status != 200 || string(reply.Body) != "[]" || reply.APIVersion != "5.2.0" {
		t.Fatalf("reply %s, %v", raw, err)
	}
	sent := a.seen()
	if len(sent) != 1 || sent[0].Podman == nil {
		t.Fatalf("sent %+v", sent)
	}
	p := sent[0].Podman
	if p.Operation != "api" || p.Method != "GET" || p.Path != "/pods/json" || p.Name != "" || p.Content != "" || p.Status != 0 || p.Success {
		t.Fatalf("the agent received %+v", p)
	}
}

func TestCallRefusesAnUnlistedLibpodPathBeforeWriting(t *testing.T) {
	a := &podmanAgent{reply: func(WSMessage) *WSMessage { return nil }}
	tr := dialPodmanAgent(t, a)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	payload := []byte(`{"method":"POST","path":"/containers/create","body":"e30="}`)
	if _, err := tr.Call(ctx, "env-1", MsgPodmanRequest, payload, nil); !errors.Is(err, ErrNotPluginRoutable) {
		t.Fatalf("got %v", err)
	}
	if _, err := tr.Call(ctx, "env-1", MsgQuadletRequest, []byte(`{"operation":"read","name":"../../etc/shadow"}`), nil); !errors.Is(err, ErrNotPluginRoutable) {
		t.Fatalf("got %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(a.seen()); n != 0 {
		t.Fatalf("%d frames reached the agent", n)
	}
}

// An agent-side refusal comes back as an error with the reply slot beside it, so the plugin
// can read the agent's errorCode instead of parsing a sentence.
func TestCallReturnsTheQuadletRefusalWithItsCode(t *testing.T) {
	a := &podmanAgent{reply: func(msg WSMessage) *WSMessage {
		return &WSMessage{Type: MsgQuadletResponse, ID: msg.ID, Podman: &PodmanPayload{
			Operation: msg.Podman.Operation, ErrorCode: QuadletErrUnsupported, Error: "quadlets need a native agent"}}
	}}
	tr := dialPodmanAgent(t, a)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := tr.Call(ctx, "env-1", MsgQuadletRequest, []byte(`{"operation":"list"}`), nil)
	if err == nil || !strings.Contains(err.Error(), "quadlets need a native agent") {
		t.Fatalf("got %v", err)
	}
	var reply PodmanPayload
	if json.Unmarshal(raw, &reply) != nil || reply.ErrorCode != QuadletErrUnsupported {
		t.Fatalf("reply %s", raw)
	}
}

func TestCallRefusesPodmanOnAnAgentWithoutTheSocket(t *testing.T) {
	a := &podmanAgent{reply: func(WSMessage) *WSMessage { return nil }}
	tr := dialPodmanAgent(t, a)
	tr.conn.Capabilities = []string{CapabilityReport}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := tr.Call(ctx, "env-1", MsgPodmanRequest, []byte(`{"method":"GET","path":"/_ping"}`), nil)
	if !errors.Is(err, ErrComputeUnsupported) || !strings.Contains(err.Error(), CapabilityPodmanSocket) {
		t.Fatalf("got %v", err)
	}
}

// A host with systemd but no Podman socket reachable at handshake still gets its quadlet
// operations to the agent, which answers unsupported itself when there is no systemd.
func TestCallSendsQuadletsToAnAgentWithoutTheSocket(t *testing.T) {
	a := &podmanAgent{reply: func(msg WSMessage) *WSMessage {
		return &WSMessage{Type: MsgQuadletResponse, ID: msg.ID, Podman: &PodmanPayload{Operation: "list", Success: true}}
	}}
	tr := dialPodmanAgent(t, a)
	tr.conn.Capabilities = []string{CapabilityReport}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := tr.Call(ctx, "env-1", MsgQuadletRequest, []byte(`{"operation":"list"}`), nil); err != nil {
		t.Fatalf("got %v", err)
	}
	if n := len(a.seen()); n != 1 {
		t.Fatalf("%d frames reached the agent", n)
	}
}
