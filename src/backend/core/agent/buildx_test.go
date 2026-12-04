// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// buildxAgent is a fake agent that records every frame it receives and answers a
// buildx_run with whatever reply returns for it.
type buildxAgent struct {
	mu     sync.Mutex
	frames []WSMessage
	got    chan WSMessage
	reply  func(run WSMessage) []WSMessage
}

func (a *buildxAgent) received() []WSMessage {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]WSMessage(nil), a.frames...)
}

func dialBuildxAgent(t *testing.T, conn *AgentConnection, reply func(WSMessage) []WSMessage) (*AgentTransport, *buildxAgent) {
	t.Helper()
	fake := &buildxAgent{reply: reply, got: make(chan WSMessage, 16)}
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)
			return
		}
		defer closeIgnoring(ws)
		for {
			var msg WSMessage
			if err := ws.ReadJSON(&msg); err != nil {
				return
			}
			fake.mu.Lock()
			fake.frames = append(fake.frames, msg)
			fake.mu.Unlock()
			select {
			case fake.got <- msg:
			default:
			}
			if msg.Type != MsgBuildxRun || fake.reply == nil {
				continue
			}
			for _, out := range fake.reply(msg) {
				if err := ws.WriteJSON(out); err != nil {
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
	conn.EnvID = "env-1"
	conn.Conn = ws
	tr := NewAgentTransport(conn, nil, quietLogger())
	conn.Transport = tr
	go func() { ignoreErr(tr.ReadLoop()) }()
	return tr, fake
}

func buildxCapable() *AgentConnection {
	return &AgentConnection{
		Version:      BuildxMinVersion,
		Build:        BuildxMinBuild,
		Capabilities: []string{CapabilityReport, CapabilityBuildx},
	}
}

func sampleBuildx() BuildxPayload {
	return BuildxPayload{
		ContextURL:    "/api/builds/internal/agent-context/run-1",
		ContextSHA256: strings.Repeat("a", 64),
		ContextToken:  "one-shot",
		Platforms:     []string{"linux/amd64", "linux/arm64"},
		Tags:          []string{"registry.example/app:1"},
		Push:          true,
	}
}

// TestBuildxPayloadRoundTrips: every field survives the envelope, so neither side of the
// D-4 pair silently drops a request or a result field.
func TestBuildxPayloadRoundTrips(t *testing.T) {
	payload := filled[BuildxPayload]()
	in := WSMessage{Type: MsgBuildxRun, ID: "r1", Buildx: &payload}
	var zero []string
	walkZero(reflect.ValueOf(*in.Buildx), "BuildxPayload", &zero, 0)
	if len(zero) > 0 {
		t.Fatalf("fixture leaves fields zero: %v", zero)
	}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"buildx":{`) {
		t.Fatalf("payload is not under the buildx key: %s", raw)
	}
	var out WSMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	decoded := reflect.ValueOf(*out.Buildx)
	for i := range decoded.NumField() {
		if decoded.Field(i).IsZero() {
			t.Fatalf("BuildxPayload.%s did not survive the wire", decoded.Type().Field(i).Name)
		}
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip changed the message:\n in  %+v\n out %+v", *in.Buildx, *out.Buildx)
	}
}

// TestRunBuildxRefusesBeforeAnyWrite: an agent below the gate, or one that reported no
// buildx, is refused with a named error and nothing reaches the socket.
func TestRunBuildxRefusesBeforeAnyWrite(t *testing.T) {
	cases := []struct {
		name string
		conn *AgentConnection
		want error
	}{
		{"older version", &AgentConnection{Version: "2026.11.03", Build: "209912312359", Capabilities: []string{CapabilityReport, CapabilityBuildx}}, ErrBuildxUnsupported},
		{"same version, older build", &AgentConnection{Version: BuildxMinVersion, Build: "202612010000", Capabilities: []string{CapabilityReport, CapabilityBuildx}}, ErrBuildxUnsupported},
		{"same version, dev build", &AgentConnection{Version: BuildxMinVersion, Build: "dev"}, ErrBuildxUnsupported},
		{"no buildx on the host", &AgentConnection{Version: BuildxMinVersion, Build: BuildxMinBuild, Capabilities: []string{CapabilityReport}}, ErrBuildxMissing},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr, fake := dialBuildxAgent(t, tc.conn, nil)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, err := tr.RunBuildx(ctx, sampleBuildx(), nil)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if errors.Is(tc.want, ErrBuildxUnsupported) && !strings.Contains(err.Error(), BuildxMinVersion) {
				t.Fatalf("refusal %q does not name the version needed", err)
			}
			time.Sleep(50 * time.Millisecond)
			if got := fake.received(); len(got) != 0 {
				t.Fatalf("refused run still wrote %d frames: %+v", len(got), got)
			}
		})
	}
}

// TestRunBuildxDeliversOutputBeforeTheResult: every output frame the agent sent ahead of
// the result reaches onOutput, in order, before RunBuildx returns.
func TestRunBuildxDeliversOutputBeforeTheResult(t *testing.T) {
	tr, fake := dialBuildxAgent(t, buildxCapable(), func(run WSMessage) []WSMessage {
		return []WSMessage{
			{Type: MsgBuildxOutput, ID: run.ID, Buildx: &BuildxPayload{Output: "#1 load\n"}},
			{Type: MsgBuildxOutput, ID: "someone-else", Buildx: &BuildxPayload{Output: "foreign\n"}},
			{Type: MsgBuildxOutput, ID: run.ID, Buildx: &BuildxPayload{Output: "#2 build\n"}},
			{Type: MsgBuildxOutput, ID: run.ID, Buildx: &BuildxPayload{Output: "#3 push\n"}},
			{Type: MsgBuildxResult, ID: run.ID, Buildx: &BuildxPayload{Success: true, Digest: "sha256:abc"}},
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var out []string
	res, err := tr.RunBuildx(ctx, sampleBuildx(), func(chunk string) { out = append(out, chunk) })
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success || res.Digest != "sha256:abc" {
		t.Fatalf("result = %+v", res)
	}
	if want := []string{"#1 load\n", "#2 build\n", "#3 push\n"}; !reflect.DeepEqual(out, want) {
		t.Fatalf("output = %q, want %q", out, want)
	}
	frames := fake.received()
	if len(frames) != 1 || frames[0].Type != MsgBuildxRun || frames[0].Buildx == nil || frames[0].Buildx.ContextToken != "one-shot" {
		t.Fatalf("agent received %+v", frames)
	}
}

// TestRunBuildxCancelSendsBuildxCancel: when the run context ends the agent is told to
// stop under the same request id, and a result arriving afterwards is dropped.
func TestRunBuildxCancelSendsBuildxCancel(t *testing.T) {
	tr, fake := dialBuildxAgent(t, buildxCapable(), nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := tr.RunBuildx(ctx, sampleBuildx(), nil)
		done <- err
	}()
	var runID string
	select {
	case msg := <-fake.got:
		if msg.Type != MsgBuildxRun {
			t.Fatalf("first frame %s", msg.Type)
		}
		runID = msg.ID
	case <-time.After(5 * time.Second):
		t.Fatal("buildx_run never arrived")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunBuildx did not return on cancel")
	}
	select {
	case msg := <-fake.got:
		if msg.Type != MsgBuildxCancel || msg.ID != runID {
			t.Fatalf("after cancel the agent got %s %s, want %s %s", msg.Type, msg.ID, MsgBuildxCancel, runID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("buildx_cancel never arrived")
	}
	tr.mu.Lock()
	left := len(tr.buildxWaiters)
	tr.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d buildx waiters left after cancel", left)
	}
	tr.deliverBuildx(WSMessage{Type: MsgBuildxResult, ID: runID, Buildx: &BuildxPayload{Success: true}})
}

// TestRunBuildxWithoutAConnectionIsRefused: a transport whose connection is gone answers
// the gate's named refusal instead of panicking on the telemetry label.
func TestRunBuildxWithoutAConnectionIsRefused(t *testing.T) {
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("RunBuildx panicked with no connection: %v", r)
			}
		}()
		_, err = (&AgentTransport{}).RunBuildx(context.Background(), sampleBuildx(), nil)
	}()
	if !errors.Is(err, ErrBuildxUnsupported) {
		t.Fatalf("err = %v, want %v", err, ErrBuildxUnsupported)
	}
}
