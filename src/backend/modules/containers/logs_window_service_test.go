// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/client"

	coredocker "github.com/therealmcsparrow/mcharbor/core/docker"
)

// logsDaemon is a fake Docker daemon serving one TTY container whose log lists stdout lines, then
// stderr lines, out of timestamp order, and recording the query of the logs call.
type logsDaemon struct {
	mu    sync.Mutex
	query map[string]string
}

func (d *logsDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/json"):
		w.Header().Set("Content-Type", "application/json")
		mustWrite(w, `{"Id":"web","Name":"/web","State":{"Status":"running","Running":true},"Config":{"Tty":true},"HostConfig":{},"NetworkSettings":{"Networks":{}}}`)
	case strings.HasSuffix(r.URL.Path, "/logs"):
		d.mu.Lock()
		d.query = map[string]string{"tail": r.URL.Query().Get("tail"), "until": r.URL.Query().Get("until")}
		d.mu.Unlock()
		mustWrite(w, "2026-12-19T10:00:00.000000000Z out-1\n2026-12-19T10:00:02.000000000Z out-3\n2026-12-19T10:00:01.000000000Z err-2\n")
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// TestServiceLogsWindowsThroughWindowLogLines: a read with an until bound goes through
// windowLogLines (the stdout and stderr lines come back in timestamp order) and asks Docker for
// every line, while a read without one is returned exactly as Docker sent it.
func TestServiceLogsWindowsThroughWindowLogLines(t *testing.T) {
	d := &logsDaemon{}
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.47"))
	if err != nil {
		t.Fatal(err)
	}
	pool := coredocker.NewClientPool(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pool.SetClient("envA", cli)
	svc := NewService(pool, nil, t.TempDir(), nil)

	windowed, err := svc.Logs(t.Context(), "envA", "web", LogsQuery{Since: "2026-12-19T10:00:00Z", Until: "2026-12-19T10:00:05Z"})
	if err != nil {
		t.Fatal(err)
	}
	i1, i2, i3 := strings.Index(windowed, "out-1"), strings.Index(windowed, "err-2"), strings.Index(windowed, "out-3")
	if i1 < 0 || i2 < i1 || i3 < i2 {
		t.Fatalf("windowed log = %q, want the lines in timestamp order", windowed)
	}
	if d.query["tail"] != "" || d.query["until"] == "" {
		t.Fatalf("logs call = %v, want no tail (all lines) and the until bound", d.query)
	}

	plain, err := svc.Logs(t.Context(), "envA", "web", LogsQuery{Tail: "50"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(plain, "err-2") < strings.Index(plain, "out-3") {
		t.Fatalf("a read without until was reordered: %q", plain)
	}
	if d.query["tail"] != "50" {
		t.Fatalf("plain logs call = %v, want tail=50", d.query)
	}
}
