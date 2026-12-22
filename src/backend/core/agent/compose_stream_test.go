// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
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

// composeAgent is a fake agent: it records every frame and answers compose_run and
// compose_cancel with whatever onRun and onCancel return.
type composeAgent struct {
	mu       sync.Mutex
	frames   []WSMessage
	onRun    func(run WSMessage) []WSMessage
	onCancel func(cancel WSMessage) []WSMessage
}

func (a *composeAgent) received() []WSMessage {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]WSMessage(nil), a.frames...)
}

func dialComposeAgent(t *testing.T, conn *AgentConnection, fake *composeAgent) *AgentTransport {
	t.Helper()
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
			var replies []WSMessage
			switch {
			case msg.Type == MsgComposeRun && fake.onRun != nil:
				replies = fake.onRun(msg)
			case msg.Type == MsgComposeCancel && fake.onCancel != nil:
				replies = fake.onCancel(msg)
			}
			for _, out := range replies {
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
	return tr
}

func streamingAgent() *AgentConnection {
	return &AgentConnection{Version: ComposeStreamMinVersion, Build: ComposeStreamMinBuild}
}

// TestRunComposeStreamDeliversOutputInOrderBeforeTheResult: a streaming agent is asked to stream,
// and every compose_output frame for the run reaches onOutput in order, before the result; a
// frame under another run's id is not mixed in.
func TestRunComposeStreamDeliversOutputInOrderBeforeTheResult(t *testing.T) {
	fake := &composeAgent{onRun: func(run WSMessage) []WSMessage {
		if run.Compose == nil || !run.Compose.Stream {
			return []WSMessage{{Type: MsgComposeResult, ID: run.ID, Compose: &ComposePayload{Error: "not asked to stream"}}}
		}
		return []WSMessage{
			{Type: MsgComposeOutput, ID: run.ID, Compose: &ComposePayload{Output: "Pulling web\n"}},
			{Type: MsgComposeOutput, ID: "someone-else", Compose: &ComposePayload{Output: "foreign\n"}},
			{Type: MsgComposeOutput, ID: run.ID, Compose: &ComposePayload{Output: "Creating web-1\n"}},
			{Type: MsgComposeOutput, ID: run.ID, Compose: &ComposePayload{Output: "Started web-1\n"}},
			{Type: MsgComposeResult, ID: run.ID, Compose: &ComposePayload{Success: true, Output: "all of it"}},
		}
	}}
	tr := dialComposeAgent(t, streamingAgent(), fake)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var out []string
	res, err := tr.RunComposeStream(ctx, ComposePayload{ProjectName: "web", Args: []string{"up", "-d"}}, func(c string) { out = append(out, c) })
	if err != nil {
		t.Fatal(err)
	}
	if !res.Success || res.Output != "all of it" {
		t.Fatalf("result = %+v", res)
	}
	if want := []string{"Pulling web\n", "Creating web-1\n", "Started web-1\n"}; !reflect.DeepEqual(out, want) {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

// TestRunComposeStreamDoesNotAskAnOlderAgentToStream: an agent below the floor, a dev build at
// the floor version included, is sent no Stream flag, so it answers with the result alone.
func TestRunComposeStreamDoesNotAskAnOlderAgentToStream(t *testing.T) {
	for name, conn := range map[string]*AgentConnection{
		"older version":      {Version: "2026.12.02", Build: "202612301200"},
		"older build":        {Version: ComposeStreamMinVersion, Build: "202612190114"},
		"dev build at floor": {Version: ComposeStreamMinVersion, Build: "dev"},
	} {
		t.Run(name, func(t *testing.T) {
			fake := &composeAgent{onRun: func(run WSMessage) []WSMessage {
				return []WSMessage{{Type: MsgComposeResult, ID: run.ID, Compose: &ComposePayload{Success: true, Output: "done"}}}
			}}
			tr := dialComposeAgent(t, conn, fake)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			called := false
			res, err := tr.RunComposeStream(ctx, ComposePayload{ProjectName: "web", Args: []string{"up"}}, func(string) { called = true })
			if err != nil || !res.Success || res.Output != "done" || called {
				t.Fatalf("res %+v err %v called %v", res, err, called)
			}
			if frames := fake.received(); len(frames) != 1 || frames[0].Compose == nil || frames[0].Compose.Stream {
				t.Fatalf("an older agent must not be asked to stream: %+v", frames)
			}
			if SupportsComposeStream(conn.Version, conn.Build) {
				t.Fatal("SupportsComposeStream disagrees with the transport")
			}
		})
	}
	if !SupportsComposeStream(ComposeStreamMinVersion, ComposeStreamMinBuild) || !SupportsComposeStream("2026.12.04", "") {
		t.Fatal("the floor itself and any later version stream")
	}
}

// TestRunComposeStreamCancelSendsComposeCancelAndWaitsForTheAgent: when the deploy is cancelled
// the agent is told under the run's id, the output it sends while stopping still arrives, and the
// call returns once the agent confirms with its result, leaving no waiter behind.
func TestRunComposeStreamCancelSendsComposeCancelAndWaitsForTheAgent(t *testing.T) {
	runIDs := make(chan string, 1)
	fake := &composeAgent{
		onRun: func(run WSMessage) []WSMessage {
			runIDs <- run.ID
			return []WSMessage{{Type: MsgComposeOutput, ID: run.ID, Compose: &ComposePayload{Output: "Pulling web\n"}}}
		},
		onCancel: func(c WSMessage) []WSMessage {
			return []WSMessage{
				{Type: MsgComposeOutput, ID: c.ID, Compose: &ComposePayload{Output: "Gracefully stopping...\n"}},
				{Type: MsgComposeResult, ID: c.ID, Compose: &ComposePayload{Error: "compose was cancelled: signal: terminated"}},
			}
		},
	}
	tr := dialComposeAgent(t, streamingAgent(), fake)
	ctx, cancel := context.WithCancel(context.Background())
	var mu sync.Mutex
	var out []string
	done := make(chan error, 1)
	go func() {
		_, err := tr.RunComposeStream(ctx, ComposePayload{ProjectName: "web", Args: []string{"up"}}, func(c string) {
			mu.Lock()
			out = append(out, c)
			mu.Unlock()
		})
		done <- err
	}()
	var runID string
	select {
	case runID = <-runIDs:
	case <-time.After(5 * time.Second):
		t.Fatal("compose_run never arrived")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(out)
		mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the first output frame never arrived")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(ComposeCancelWait):
		t.Fatal("RunComposeStream did not return once the agent confirmed the cancel")
	}
	frames := fake.received()
	if len(frames) != 2 || frames[1].Type != MsgComposeCancel || frames[1].ID != runID {
		t.Fatalf("agent received %+v, want compose_run then compose_cancel for %s", frames, runID)
	}
	mu.Lock()
	defer mu.Unlock()
	if want := []string{"Pulling web\n", "Gracefully stopping...\n"}; !reflect.DeepEqual(out, want) {
		t.Fatalf("output = %q, want %q", out, want)
	}
	tr.mu.Lock()
	left := len(tr.composeWaiters)
	tr.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d compose waiters left after cancel", left)
	}
}

// TestCancelledComposeKeepsOutputQueuedBeforeTheResult guards the last lines of a cancelled deploy: with
// output and the result both waiting, which one is picked first is random, and neither order may lose a line.
func TestCancelledComposeKeepsOutputQueuedBeforeTheResult(t *testing.T) {
	tr := &AgentTransport{done: make(chan struct{})}
	for range 200 {
		w := &composeWaiter{output: make(chan string, composeOutputBuffer), result: make(chan *WSMessage, 1)}
		w.output <- "one"
		w.output <- "two"
		w.result <- &WSMessage{}
		var out []string
		tr.awaitCancelledCompose(w, func(c string) { out = append(out, c) })
		if want := []string{"one", "two"}; !reflect.DeepEqual(out, want) {
			t.Fatalf("output = %q, want %q", out, want)
		}
	}
}
