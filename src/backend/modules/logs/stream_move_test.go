// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/client"
)

// fakeLogDaemon answers each /containers/{id}/logs poll from a script: a string is the body,
// an empty entry is a failure, as the forwarded hop answers while an agent moves between
// nodes, and a "!" prefix sends the body and then cuts the stream short, a mid-read failure.
// It records the since value of every poll.
type fakeLogDaemon struct {
	mu     sync.Mutex
	script []string
	polls  int
	since  []string
}

func (d *fakeLogDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, "/logs") {
		http.NotFound(w, r)
		return
	}
	d.mu.Lock()
	i := d.polls
	d.polls++
	d.since = append(d.since, r.URL.Query().Get("since"))
	body := ""
	if i < len(d.script) {
		body = d.script[i]
	}
	failing := i < len(d.script) && body == ""
	d.mu.Unlock()
	if failing {
		http.Error(w, `{"message":"nodelink: no node holds this agent connection"}`, http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.docker.raw-stream")
	if cut, ok := strings.CutPrefix(body, "!"); ok {
		// A declared length the body never reaches makes the client read fail after the lines.
		body = cut
		w.Header().Set("Content-Length", strconv.Itoa(len(body)+64))
	}
	if _, err := fmt.Fprint(w, body); err != nil {
		d.mu.Lock()
		d.since = append(d.since, "write failed: "+err.Error())
		d.mu.Unlock()
	}
}

func (d *fakeLogDaemon) sinceOf(poll int) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if poll >= len(d.since) {
		return ""
	}
	return d.since[poll]
}

// TestAgentLogFollowSurvivesAnAgentMove: polls that fail while the agent moves between nodes
// do not end the stream; it resumes from the last record's timestamp once the agent answers.
func TestAgentLogFollowSurvivesAnAgentMove(t *testing.T) {
	prevPoll, prevWindow := agentPollInterval, agentReopenWindow
	agentPollInterval, agentReopenWindow = 5*time.Millisecond, 5*time.Second
	t.Cleanup(func() { agentPollInterval, agentReopenWindow = prevPoll, prevWindow })

	daemon := &fakeLogDaemon{script: []string{
		"2026-12-04T06:00:00.000000001Z first\n2026-12-04T06:00:01.000000002Z second\n",
		"", "", "",
		"2026-12-04T06:00:01.000000002Z second\n2026-12-04T06:00:02.000000003Z third\n",
	}}
	srv := httptest.NewServer(daemon)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://" + strings.TrimPrefix(srv.URL, "http://")))
	if err != nil {
		t.Fatal(err)
	}
	stream := &logStream{cli: cli, containerID: "c1", tty: true, agent: true,
		query: streamQuery{Tail: 10, Follow: true, ShowStdout: true, ShowStderr: true}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := stream.openReader(ctx, streamCursor{}, true); err != nil {
		t.Fatal(err)
	}

	var got []string
	reason, runErr := stream.run(ctx, func(record logRecord) error {
		got = append(got, record.Message)
		if len(got) == 3 {
			cancel()
		}
		return nil
	})
	if strings.Join(got, ",") != "first,second,third" {
		t.Fatalf("records = %v (reason %q, err %v): the stream must carry on past the move, once each", got, reason, runErr)
	}
	if reason == "failed" {
		t.Fatalf("the stream ended as failed while the agent was only moving: %v", runErr)
	}
	if since := daemon.sinceOf(4); !strings.HasPrefix(since, "1796364001.") {
		t.Fatalf("the poll after the move must resume from the last record's time, since=%q", since)
	}
}

// TestAgentLogFollowGivesUpAfterTheMoveWindow: an agent that never comes back ends the
// stream as failed, which the browser treats as retryable, rather than polling forever.
func TestAgentLogFollowGivesUpAfterTheMoveWindow(t *testing.T) {
	prevPoll, prevWindow := agentPollInterval, agentReopenWindow
	agentPollInterval, agentReopenWindow = 5*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { agentPollInterval, agentReopenWindow = prevPoll, prevWindow })

	script := []string{"2026-12-04T06:00:00.000000001Z first\n"}
	for i := 0; i < 1000; i++ {
		script = append(script, "")
	}
	srv := httptest.NewServer(&fakeLogDaemon{script: script})
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://" + strings.TrimPrefix(srv.URL, "http://")))
	if err != nil {
		t.Fatal(err)
	}
	stream := &logStream{cli: cli, containerID: "c1", tty: true, agent: true,
		query: streamQuery{Tail: 10, Follow: true, ShowStdout: true, ShowStderr: true}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := stream.openReader(ctx, streamCursor{}, true); err != nil {
		t.Fatal(err)
	}
	reason, runErr := stream.run(ctx, func(logRecord) error { return nil })
	if reason != "failed" || runErr == nil || ctx.Err() != nil {
		t.Fatalf("reason=%q err=%v ctxErr=%v: want failed with the cause, before the test deadline", reason, runErr, ctx.Err())
	}
}

// TestAgentLogFollowRetriesAfterAMidReadFailure: a read that fails after some records, as a
// poll cut off by the agent moving, does not end the stream; the next poll resumes from the
// last record's timestamp, and the records already sent are not repeated.
func TestAgentLogFollowRetriesAfterAMidReadFailure(t *testing.T) {
	prevPoll, prevWindow := agentPollInterval, agentReopenWindow
	agentPollInterval, agentReopenWindow = 5*time.Millisecond, 5*time.Second
	t.Cleanup(func() { agentPollInterval, agentReopenWindow = prevPoll, prevWindow })

	daemon := &fakeLogDaemon{script: []string{
		"!2026-12-04T06:00:00.000000001Z first\n2026-12-04T06:00:01.000000002Z second\n",
		"2026-12-04T06:00:01.000000002Z second\n2026-12-04T06:00:02.000000003Z third\n",
	}}
	srv := httptest.NewServer(daemon)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://" + strings.TrimPrefix(srv.URL, "http://")))
	if err != nil {
		t.Fatal(err)
	}
	stream := &logStream{cli: cli, containerID: "c1", tty: true, agent: true,
		query: streamQuery{Tail: 10, Follow: true, ShowStdout: true, ShowStderr: true}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := stream.openReader(ctx, streamCursor{}, true); err != nil {
		t.Fatal(err)
	}

	var got []string
	reason, runErr := stream.run(ctx, func(record logRecord) error {
		got = append(got, record.Message)
		if len(got) == 3 {
			cancel()
		}
		return nil
	})
	if strings.Join(got, ",") != "first,second,third" {
		t.Fatalf("records = %v (reason %q, err %v): a cut-off read must be retried, each record once", got, reason, runErr)
	}
	if since := daemon.sinceOf(1); !strings.HasPrefix(since, "1796364001.") {
		t.Fatalf("the retry must reopen from the last record's time, since=%q", since)
	}
}
