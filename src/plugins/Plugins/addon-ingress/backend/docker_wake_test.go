// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/moby/moby/client"
)

var apiVersionPrefix = regexp.MustCompile(`^/v[0-9]+\.[0-9]+`)

// fakeDaemon answers the few Docker calls the wake network setup makes and records the mutating ones.
type fakeDaemon struct {
	mu       sync.Mutex
	exists   bool
	internal bool
	members  []string
	calls    []string
}

func (d *fakeDaemon) log() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.calls...)
}

// reply writes one JSON answer; a failed write only shows up as a failing test on the client side.
func reply(w http.ResponseWriter, code int, body string) {
	w.WriteHeader(code)
	if body == "" {
		return
	}
	if _, err := io.WriteString(w, body); err != nil {
		slog.Debug("fake daemon: writing a reply failed", "error", err)
	}
}

func (d *fakeDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.mu.Lock()
	defer d.mu.Unlock()
	path := apiVersionPrefix.ReplaceAllString(r.URL.Path, "")
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && path == "/networks/"+wakeNetwork:
		if !d.exists {
			reply(w, http.StatusNotFound, `{"message":"network not found"}`)
			return
		}
		containers := map[string]any{}
		for i, name := range d.members {
			containers[strings.Repeat(string(rune('a'+i)), 64)] = map[string]any{"Name": name}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Name": wakeNetwork, "Id": "net1", "Internal": d.internal, "Containers": containers})
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/disconnect"):
		var body struct{ Container string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		d.calls = append(d.calls, "disconnect "+body.Container)
		reply(w, http.StatusOK, `{}`)
	case r.Method == http.MethodDelete && path == "/networks/"+wakeNetwork:
		d.calls = append(d.calls, "remove")
		d.exists = false
		reply(w, http.StatusNoContent, "")
	case r.Method == http.MethodPost && path == "/networks/create":
		var body struct{ Internal bool }
		_ = json.NewDecoder(r.Body).Decode(&body)
		d.calls = append(d.calls, "create internal="+map[bool]string{true: "true", false: "false"}[body.Internal])
		d.exists, d.internal, d.members = true, body.Internal, nil
		reply(w, http.StatusCreated, `{"Id":"net2"}`)
	default:
		reply(w, http.StatusNotFound, `{"message":"unexpected `+r.Method+` `+path+`"}`)
	}
}

func daemonClient(t *testing.T, d *fakeDaemon) *client.Client {
	t.Helper()
	srv := httptest.NewServer(d)
	t.Cleanup(srv.Close)
	cli, err := client.New(client.WithHost("tcp://"+strings.TrimPrefix(srv.URL, "http://")), client.WithAPIVersion("1.45"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cli.Close() })
	return cli
}

func TestAWakeNetworkWithoutTheInternalFlagIsRecreatedWhenOnlyTheProxyAndHostAreOnIt(t *testing.T) {
	d := &fakeDaemon{exists: true, internal: false, members: []string{controllerContainer, "mcharbor"}}
	if err := ensureWakeNetwork(t.Context(), daemonClient(t, d), "mcharbor"); err != nil {
		t.Fatalf("ensureWakeNetwork: %v", err)
	}
	got := strings.Join(d.log(), ",")
	if !strings.Contains(got, "remove") || !strings.HasSuffix(got, "create internal=true") {
		t.Fatalf("calls = %q, want the network removed then created internal", got)
	}
}

func TestAWakeNetworkWithoutTheInternalFlagIsRefusedWhenAStackIsOnIt(t *testing.T) {
	d := &fakeDaemon{exists: true, internal: false, members: []string{controllerContainer, "shop-web-1"}}
	err := ensureWakeNetwork(t.Context(), daemonClient(t, d), "mcharbor")
	if !errors.Is(err, ErrWakeNetworkNotInternal) {
		t.Fatalf("err = %v, want ErrWakeNetworkNotInternal", err)
	}
	if got := d.log(); len(got) != 0 {
		t.Fatalf("the network was changed despite the refusal: %v", got)
	}
}

func TestAnInternalWakeNetworkIsLeftAlone(t *testing.T) {
	d := &fakeDaemon{exists: true, internal: true, members: []string{controllerContainer, "shop-web-1"}}
	if err := ensureWakeNetwork(t.Context(), daemonClient(t, d), "mcharbor"); err != nil || len(d.log()) != 0 {
		t.Fatalf("err = %v, calls = %v", err, d.log())
	}
}

func TestAMissingWakeNetworkIsCreatedInternal(t *testing.T) {
	d := &fakeDaemon{}
	if err := ensureWakeNetwork(t.Context(), daemonClient(t, d), "mcharbor"); err != nil {
		t.Fatal(err)
	}
	if got := d.log(); len(got) != 1 || got[0] != "create internal=true" {
		t.Fatalf("calls = %v", got)
	}
}
