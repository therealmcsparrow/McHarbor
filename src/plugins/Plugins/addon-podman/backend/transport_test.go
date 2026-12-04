// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeDaemon struct{ host string }

func (f fakeDaemon) DaemonHost() string { return f.host }

type fakePool struct {
	agent bool
	host  string
	gets  int
}

func (f *fakePool) Get(string) (any, error) { f.gets++; return fakeDaemon{host: f.host}, nil }
func (f *fakePool) IsAgentEnv(string) bool  { return f.agent }

// An agent environment's SDK client still reports the default local socket as
// its host; dialling it would send the request to McHarbor's own engine.
func TestAgentEnvironmentNeverResolvesToALocalSocket(t *testing.T) {
	pool := &fakePool{agent: true, host: "unix:///var/run/docker.sock"}
	_, err := newPoolResolver(pool).Resolve("e1")
	if !errors.Is(err, ErrAgentTransport) {
		t.Fatalf("want ErrAgentTransport, got %v", err)
	}
	if pool.gets != 0 {
		t.Fatal("the pool was asked for a client of an agent environment")
	}
}

func TestResolverMapsDaemonHosts(t *testing.T) {
	cases := []struct {
		host string
		base string
		err  error
	}{
		{"unix:///run/podman/podman.sock", "http://podman", nil},
		{"tcp://10.0.0.5:8888", "http://10.0.0.5:8888", nil},
		{"ssh://core@host:22", "", ErrTransportUnsupported},
		{"npipe:////./pipe/docker_engine", "", ErrTransportUnsupported},
		{"", "", ErrTransportUnsupported},
	}
	for _, c := range cases {
		cl, err := newPoolResolver(&fakePool{host: c.host}).Resolve("e1")
		if c.err != nil {
			if !errors.Is(err, c.err) {
				t.Errorf("%q: want %v, got %v", c.host, c.err, err)
			}
			continue
		}
		if err != nil || cl.base != c.base {
			t.Errorf("%q: got %+v, %v", c.host, cl, err)
		}
	}
}

func TestNoPoolIsANamedError(t *testing.T) {
	if _, err := newPoolResolver(nil).Resolve("e1"); !errors.Is(err, ErrNoPool) {
		t.Fatalf("got %v", err)
	}
}

// The unix transport dials the socket path whatever the URL host says.
func TestUnixTransportDialsTheSocket(t *testing.T) {
	dir, err := os.MkdirTemp("", "pdm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Log(err)
		}
	})
	sock := filepath.Join(dir, "p.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("unix sockets unavailable here: %v", err)
	}
	srv := &http.Server{Handler: &fakeLibpod{}, ReadHeaderTimeout: time.Second}
	served := make(chan error, 1)
	// goroutine lifecycle: Serve returns when the cleanup closes the server, and the cleanup waits for it.
	go func() { served <- srv.Serve(ln) }()
	t.Cleanup(func() {
		if err := srv.Close(); err != nil {
			t.Log(err)
		}
		if err := <-served; err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Log(err)
		}
	})
	cl, err := newPoolResolver(&fakePool{host: "unix://" + filepath.ToSlash(sock)}).Resolve("e1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cl.ping(t.Context()); err != nil {
		t.Fatalf("ping over the unix socket: %v", err)
	}
}
