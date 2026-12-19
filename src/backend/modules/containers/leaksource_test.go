// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
)

type fakeLeakDocker struct {
	mu       sync.Mutex
	envs     []leakEnv
	list     map[string][]leakContainer
	vars     map[string][]string
	logText  string
	logCut   bool
	logCalls []string
	failEnv  string
	gone     map[string]bool
}

func (f *fakeLeakDocker) environments(context.Context) ([]leakEnv, error) { return f.envs, nil }

func (f *fakeLeakDocker) containers(_ context.Context, env string) ([]leakContainer, error) {
	if env == f.failEnv {
		return nil, errors.New("unreachable")
	}
	return f.list[env], nil
}

func (f *fakeLeakDocker) env(_ context.Context, _, id string) ([]string, error) {
	if f.gone[id] {
		return nil, errLeakContainerGone
	}
	return f.vars[id], nil
}

func (f *fakeLeakDocker) logs(_ context.Context, env, id, since string, _ int64) (logRead, error) {
	f.mu.Lock()
	f.logCalls = append(f.logCalls, env+"/"+id+"@"+since)
	f.mu.Unlock()
	return logRead{stdout: []byte(f.logText), truncated: f.logCut}, nil
}

// frame builds one multiplexed log frame, as the daemon sends a non-tty container's log.
func frame(stream byte, text string) []byte {
	head := []byte{stream, 0, 0, 0, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(head[4:], uint32(len(text))) //nolint:gosec // G115: test frames are tiny
	return append(head, text...)
}

// TestReadLogStreamDetectsACutMultiplexedLog: a non-tty log longer than the limit is reported cut,
// although demultiplexing leaves fewer bytes than the limit; a log within it is complete.
func TestReadLogStreamDetectsACutMultiplexedLog(t *testing.T) {
	var raw []byte
	for i := 0; i < 50; i++ {
		raw = append(raw, frame(1, "2026-12-19T10:00:00Z line\n")...)
	}
	read, err := readLogStream(bytes.NewReader(raw), int64(len(raw)/2), false)
	if err != nil {
		t.Fatal(err)
	}
	if !read.truncated {
		t.Fatal("a log cut at half its length was read as complete")
	}
	if int64(len(read.stdout)) >= int64(len(raw)/2) {
		t.Fatalf("the demuxed text is %d bytes; the test needs it under the limit", len(read.stdout))
	}
	whole, err := readLogStream(bytes.NewReader(raw), int64(len(raw)), false)
	if err != nil || whole.truncated {
		t.Fatalf("a log exactly at the limit was read as cut: %v %v", whole.truncated, err)
	}
}

// TestCutContainerLogResumesFromTheLastLineRead: after a cut read the cursor moves only to the newest
// line read, not to when the read started, so the unread rest is scanned next run.
func TestCutContainerLogResumesFromTheLastLineRead(t *testing.T) {
	d := &fakeLeakDocker{
		envs:    []leakEnv{{id: "local"}},
		list:    map[string][]leakContainer{"local": {{id: "a", name: "web", running: true}}},
		logText: "2026-12-19T10:00:00Z one\n2026-12-19T10:00:05.5Z two\n",
		logCut:  true,
	}
	cursors := map[string]string{}
	scope := leakscanc.Scope{SetCursor: func(_ context.Context, k, v string) error { cursors[k] = v; return nil }}
	src := containerLogLeakSource{docker: d, now: func() time.Time { return time.Date(2026, 12, 19, 11, 0, 0, 0, time.UTC) }}
	if _, err := collect(t, src, scope); err != nil {
		t.Fatal(err)
	}
	if got := cursors["local/web"]; got != "2026-12-19T10:00:05.5Z" {
		t.Fatalf("cursor after a cut read = %q, want the newest line read", got)
	}
}

// TestRemovedContainerDoesNotFailTheSource: a container removed between list and inspect is skipped.
func TestRemovedContainerDoesNotFailTheSource(t *testing.T) {
	d := &fakeLeakDocker{
		envs: []leakEnv{{id: "local"}},
		list: map[string][]leakContainer{"local": {{id: "a", name: "a"}, {id: "b", name: "b"}}},
		vars: map[string][]string{"b": {"K=v"}},
		gone: map[string]bool{"a": true},
	}
	chunks, err := collect(t, containerEnvLeakSource{docker: d}, leakscanc.Scope{})
	if err != nil {
		t.Fatalf("a removed container failed the source: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("chunks = %+v", chunks)
	}
}

// collect runs a source and returns its chunks.
func collect(t *testing.T, src leakscanc.Source, scope leakscanc.Scope) ([]leakscanc.Chunk, error) {
	t.Helper()
	var mu sync.Mutex
	var out []leakscanc.Chunk
	err := src.Scan(context.Background(), scope, func(c leakscanc.Chunk) error {
		mu.Lock()
		defer mu.Unlock()
		out = append(out, c)
		return nil
	})
	return out, err
}

// TestContainerLogsOverAgentsAreOptIn: with the default switch a local environment's logs are read
// and an agent environment's are not; container env is read in both.
func TestContainerLogsOverAgentsAreOptIn(t *testing.T) {
	d := &fakeLeakDocker{
		envs:    []leakEnv{{id: "local"}, {id: "remote", agent: true}},
		list:    map[string][]leakContainer{"local": {{id: "a", name: "a", running: true}}, "remote": {{id: "b", name: "b", running: true}}},
		vars:    map[string][]string{"a": {"K=v1"}, "b": {"K=v2"}},
		logText: "2026-12-19T10:00:00Z hello\n",
	}
	defaultLogs := leakscanc.Scope{Enabled: func(_ string, agent bool) bool { return !agent }}
	chunks, err := collect(t, containerLogLeakSource{docker: d, now: time.Now}, defaultLogs)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 1 || chunks[0].EnvironmentID != "local" || !chunks[0].History || !chunks[0].Timestamps {
		t.Fatalf("log chunks = %+v", chunks)
	}
	envChunks, err := collect(t, containerEnvLeakSource{docker: d}, leakscanc.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if len(envChunks) != 2 || envChunks[0].Field != "K" {
		t.Fatalf("env chunks = %+v", envChunks)
	}
}

// TestContainerLogCursorAdvances: the next run asks the daemon only for lines after the newest
// one it read.
func TestContainerLogCursorAdvances(t *testing.T) {
	d := &fakeLeakDocker{
		envs:    []leakEnv{{id: "local"}},
		list:    map[string][]leakContainer{"local": {{id: "a", name: "web", running: true}, {id: "z", name: "stopped"}}},
		logText: "2026-12-19T10:00:00Z one\n2026-12-19T10:00:05.5Z two\n",
	}
	cursors := map[string]string{}
	scope := leakscanc.Scope{
		Cursor:    func(_ context.Context, k string) string { return cursors[k] },
		SetCursor: func(_ context.Context, k, v string) error { cursors[k] = v; return nil },
	}
	src := containerLogLeakSource{docker: d, now: func() time.Time { return time.Date(2026, 12, 19, 11, 0, 0, 0, time.UTC) }}
	if _, err := collect(t, src, scope); err != nil {
		t.Fatal(err)
	}
	if _, err := collect(t, src, scope); err != nil {
		t.Fatal(err)
	}
	if len(d.logCalls) != 2 || d.logCalls[0] != "local/a@" || !strings.HasPrefix(d.logCalls[1], "local/a@2026-12-19T11:00:00") {
		t.Fatalf("log calls = %v", d.logCalls)
	}
}

// TestUnreachableEnvironmentDoesNotHideTheRest: one environment that cannot be listed is reported,
// and the others are still read.
func TestUnreachableEnvironmentDoesNotHideTheRest(t *testing.T) {
	d := &fakeLeakDocker{
		envs:    []leakEnv{{id: "down"}, {id: "up"}},
		failEnv: "down",
		list:    map[string][]leakContainer{"up": {{id: "a", name: "a"}}},
		vars:    map[string][]string{"a": {"K=v"}},
	}
	chunks, err := collect(t, containerEnvLeakSource{docker: d}, leakscanc.Scope{})
	if err == nil {
		t.Fatal("the unreachable environment was not reported")
	}
	if len(chunks) != 1 || chunks[0].EnvironmentID != "up" {
		t.Fatalf("chunks = %+v", chunks)
	}
}
