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

// dataRootAgent is a fake agent that records every frame and answers a data_root_request
// (other than a cancel) with whatever reply returns for it.
type dataRootAgent struct {
	mu     sync.Mutex
	frames []WSMessage
	got    chan WSMessage
	reply  func(req WSMessage) []WSMessage
}

func (a *dataRootAgent) received() []WSMessage {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]WSMessage(nil), a.frames...)
}

func dialDataRootAgent(t *testing.T, conn *AgentConnection, reply func(WSMessage) []WSMessage) (*AgentTransport, *dataRootAgent) {
	t.Helper()
	fake := &dataRootAgent{reply: reply, got: make(chan WSMessage, 64)}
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
			if msg.Type != MsgDataRootRequest || fake.reply == nil || (msg.DataRoot != nil && msg.DataRoot.Op == DataRootOpCancel) {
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

func dataRootCapable() *AgentConnection {
	return &AgentConnection{
		OS:           "linux",
		Version:      DataRootMinVersion,
		Build:        DataRootMinBuild,
		Capabilities: []string{CapabilityReport, CapabilityDataRoot},
	}
}

// TestDataRootWireNames pins every new protocol name, so the D-4 twin in src/agent and the
// modules/dataroot wire structs agree on the JSON both sides read.
func TestDataRootWireNames(t *testing.T) {
	names := map[string]string{
		MsgDataRootRequest:     "data_root_request",
		MsgDataRootProgress:    "data_root_progress",
		MsgDataRootResponse:    "data_root_response",
		CapabilityDataRoot:     "data_root",
		CapabilityDataRootMove: "data_root_move",
		DataRootOpCancel:       "cancel",
	}
	for got, want := range names {
		if got != want {
			t.Fatalf("wire name %q, want %q", got, want)
		}
	}
	checks := []struct {
		v    any
		want string
	}{
		{WSMessage{Type: MsgDataRootRequest, DataRoot: &DataRootPayload{Op: "validate"}}, `"dataRoot":{"op":"validate"}`},
		{AuthPayload{DataRootHello: json.RawMessage(`{"active":"/srv"}`)}, `"dataRootHello":{"active":"/srv"}`},
		{ComposePayload{ProjectDirectory: "/srv/data/web"}, `"projectDirectory":"/srv/data/web"`},
		{ComputeMigrate{KeepSource: true}, `"keepSource":true`},
	}
	for _, c := range checks {
		raw, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), c.want) {
			t.Fatalf("%T marshals to %s, want it to contain %s", c.v, raw, c.want)
		}
	}
	// Absent means absent: an older peer must see byte-identical frames for the old fields.
	for _, v := range []any{AuthPayload{}, ComposePayload{}, ComputeMigrate{}, WSMessage{Type: MsgPing}} {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"dataRoot", "projectDirectory", "keepSource"} {
			if strings.Contains(string(raw), `"`+k) {
				t.Fatalf("zero %T still emits %q: %s", v, k, raw)
			}
		}
	}
}

// TestDataRootPayloadRoundTrips: every field survives the envelope.
func TestDataRootPayloadRoundTrips(t *testing.T) {
	payload := DataRootPayload{Op: "plan", Body: json.RawMessage(`{"from":"/a","to":"/b"}`), ErrorCode: "no_space", Error: "only 1 GiB free"}
	in := WSMessage{Type: MsgDataRootResponse, ID: "r1", DataRoot: &payload}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out WSMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip changed the message:\n in  %+v\n out %+v", *in.DataRoot, *out.DataRoot)
	}
}

// TestSupportsDataRootFloor: version and build both, dev and empty builds refused at the
// floor version, and the published 2026.12.01 release build (which predates the handler)
// refused whatever stamp devops finally sets.
func TestSupportsDataRootFloor(t *testing.T) {
	cases := []struct {
		name           string
		version, build string
		want           bool
	}{
		{"older version", "2026.11.03", "209912312359", false},
		{"prerelease of the floor", DataRootMinVersion + "-rc.1", "209912312359", false},
		{"floor, empty build", DataRootMinVersion, "", false},
		{"floor, dev build", DataRootMinVersion, "dev", false},
		{"floor, whitespace build", DataRootMinVersion, "  ", false},
		{"floor, release build before the handler", DataRootMinVersion, "202612050958", false},
		{"floor, the delivery build", DataRootMinVersion, DataRootMinBuild, true},
		{"floor with v prefix, the delivery build", "v" + DataRootMinVersion, DataRootMinBuild, true},
		{"newer version, dev build", "2027.01.01", "dev", true},
		{"newer prerelease", "2027.01.01-rc.1", "", true},
		{"empty version", "", DataRootMinBuild, false},
	}
	for _, tc := range cases {
		if got := SupportsDataRoot(tc.version, tc.build); got != tc.want {
			t.Errorf("%s: SupportsDataRoot(%q, %q) = %v, want %v", tc.name, tc.version, tc.build, got, tc.want)
		}
	}
}

// TestDataRootRefusesBeforeAnyWrite: an agent below the floor, a non-Linux agent and one that
// reported capabilities without data_root are refused at once, and nothing reaches the socket.
func TestDataRootRefusesBeforeAnyWrite(t *testing.T) {
	cases := []struct {
		name string
		conn *AgentConnection
	}{
		{"older version", &AgentConnection{OS: "linux", Version: "2026.11.03", Build: "209912312359", Capabilities: []string{CapabilityReport, CapabilityDataRoot}}},
		{"floor, dev build", &AgentConnection{OS: "linux", Version: DataRootMinVersion, Build: "dev", Capabilities: []string{CapabilityReport, CapabilityDataRoot}}},
		{"windows agent", &AgentConnection{OS: "windows", Version: DataRootMinVersion, Build: DataRootMinBuild, Capabilities: []string{CapabilityReport, CapabilityDataRoot}}},
		{"reported, no data_root", &AgentConnection{OS: "linux", Version: DataRootMinVersion, Build: DataRootMinBuild, Capabilities: []string{CapabilityReport}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr, fake := dialDataRootAgent(t, tc.conn, nil)
			start := time.Now()
			_, err := tr.DataRoot(context.Background(), "validate", []byte(`{"path":"/srv"}`), time.Minute, nil)
			if !errors.Is(err, ErrDataRootUnsupported) {
				t.Fatalf("err = %v, want ErrDataRootUnsupported", err)
			}
			if time.Since(start) > time.Second {
				t.Fatalf("refusal took %v; it must not wait for the agent", time.Since(start))
			}
			time.Sleep(50 * time.Millisecond)
			if got := fake.received(); len(got) != 0 {
				t.Fatalf("refused call still wrote %d frames: %+v", len(got), got)
			}
		})
	}
}

// TestDataRootRefusesTheReservedCancelOp: cancel is the transport's own frame, never a caller's op.
func TestDataRootRefusesTheReservedCancelOp(t *testing.T) {
	tr, fake := dialDataRootAgent(t, dataRootCapable(), nil)
	for _, op := range []string{"", DataRootOpCancel} {
		if _, err := tr.DataRoot(context.Background(), op, nil, time.Second, nil); err == nil {
			t.Fatalf("op %q was accepted", op)
		}
	}
	time.Sleep(50 * time.Millisecond)
	if got := fake.received(); len(got) != 0 {
		t.Fatalf("refused op still wrote %d frames", len(got))
	}
}

// TestDataRootKeepsProgressThatArrivesBeforeTheCallWakes pins the ReadLoop ordering rule for
// this family: the waiter exists before the request is written, so a burst of progress and
// the response sent back to back is delivered whole and in order, every round.
func TestDataRootKeepsProgressThatArrivesBeforeTheCallWakes(t *testing.T) {
	tr, fake := dialDataRootAgent(t, dataRootCapable(), func(req WSMessage) []WSMessage {
		return []WSMessage{
			{Type: MsgDataRootProgress, ID: req.ID, DataRoot: &DataRootPayload{Body: json.RawMessage(`{"bytes":1}`)}},
			{Type: MsgDataRootProgress, ID: "someone-else", DataRoot: &DataRootPayload{Body: json.RawMessage(`{"bytes":99}`)}},
			{Type: MsgDataRootProgress, ID: req.ID, DataRoot: &DataRootPayload{Body: json.RawMessage(`{"bytes":2}`)}},
			{Type: MsgDataRootProgress, ID: req.ID, DataRoot: &DataRootPayload{Body: json.RawMessage(`{"bytes":3}`)}},
			{Type: MsgDataRootResponse, ID: req.ID, DataRoot: &DataRootPayload{Op: req.DataRoot.Op, Body: json.RawMessage(`{"ok":true}`)}},
		}
	})
	for i := 0; i < 25; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var progress []string
		body, err := tr.DataRoot(ctx, "copy", []byte(`{"moveId":"m1"}`), time.Minute, func(p []byte) { progress = append(progress, string(p)) })
		cancel()
		if err != nil {
			t.Fatalf("round %d: %v", i, err)
		}
		if string(body) != `{"ok":true}` {
			t.Fatalf("round %d: body = %s", i, body)
		}
		if want := []string{`{"bytes":1}`, `{"bytes":2}`, `{"bytes":3}`}; !reflect.DeepEqual(progress, want) {
			t.Fatalf("round %d: progress = %q, want %q (frames before the call woke were dropped)", i, progress, want)
		}
	}
	frames := fake.received()
	if len(frames) != 25 || frames[0].DataRoot == nil || frames[0].DataRoot.Op != "copy" || string(frames[0].DataRoot.Body) != `{"moveId":"m1"}` {
		t.Fatalf("agent received %d frames, first %+v", len(frames), frames[0])
	}
}

// TestDataRootAgentErrorCodeIsTyped: an agent refusal comes back as a *DataRootError carrying
// the closed-set code, never as a string the caller has to parse.
func TestDataRootAgentErrorCodeIsTyped(t *testing.T) {
	tr, _ := dialDataRootAgent(t, dataRootCapable(), func(req WSMessage) []WSMessage {
		return []WSMessage{{Type: MsgDataRootResponse, ID: req.ID, DataRoot: &DataRootPayload{ErrorCode: "denied_path", Error: "/etc is a system path"}}}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := tr.DataRoot(ctx, "validate", []byte(`{"path":"/etc"}`), 0, nil)
	var de *DataRootError
	if !errors.As(err, &de) || de.Code != "denied_path" || de.Message != "/etc is a system path" {
		t.Fatalf("err = %#v, want *DataRootError{denied_path}", err)
	}
}

// TestDataRootCancelSendsCancelFrame: when ctx ends, or the caller's timeout passes, the agent
// is told to stop under the same request id.
func TestDataRootCancelSendsCancelFrame(t *testing.T) {
	for _, viaTimeout := range []bool{false, true} {
		tr, fake := dialDataRootAgent(t, dataRootCapable(), func(WSMessage) []WSMessage { return nil })
		ctx, cancel := context.WithCancel(context.Background())
		timeout := time.Minute
		if viaTimeout {
			timeout = 100 * time.Millisecond
		}
		done := make(chan error, 1)
		go func() {
			_, err := tr.DataRoot(ctx, "copy", []byte(`{}`), timeout, nil)
			done <- err
		}()
		var reqID string
		select {
		case m := <-fake.got:
			reqID = m.ID
		case <-time.After(5 * time.Second):
			t.Fatal("request never reached the agent")
		}
		if !viaTimeout {
			cancel()
		}
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("cancelled call returned no error")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("call did not return after cancel")
		}
		cancel()
		select {
		case m := <-fake.got:
			if m.Type != MsgDataRootRequest || m.ID != reqID || m.DataRoot == nil || m.DataRoot.Op != DataRootOpCancel {
				t.Fatalf("viaTimeout=%v: second frame = %+v, want a cancel for %s", viaTimeout, m, reqID)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("viaTimeout=%v: no cancel frame reached the agent", viaTimeout)
		}
	}
}

// TestDataRootTimeoutIsCappedAtTwelveHours: a caller cannot hold a waiter longer than the
// longest move, and no timeout means the short default rather than forever.
func TestDataRootTimeoutIsCappedAtTwelveHours(t *testing.T) {
	cases := map[time.Duration]time.Duration{
		0:                      DataRootDefaultTimeout,
		-time.Second:           DataRootDefaultTimeout,
		5 * time.Minute:        5 * time.Minute,
		12 * time.Hour:         12 * time.Hour,
		48 * time.Hour:         12 * time.Hour,
		DataRootMaxTimeout + 1: DataRootMaxTimeout,
	}
	for in, want := range cases {
		if got := dataRootTimeout(in); got != want {
			t.Errorf("dataRootTimeout(%v) = %v, want %v", in, got, want)
		}
	}
	if DataRootMaxTimeout != 12*time.Hour {
		t.Fatalf("DataRootMaxTimeout = %v, want 12h", DataRootMaxTimeout)
	}
}
