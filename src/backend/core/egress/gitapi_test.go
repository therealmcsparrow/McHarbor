// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package egress

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// connectProxy is a minimal CONNECT proxy that records each tunnel target it was asked for.
type connectProxy struct {
	ln      net.Listener
	mu      sync.Mutex
	targets []string
	hits    atomic.Int32
}

func newConnectProxy(t *testing.T) *connectProxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &connectProxy{ln: ln}
	t.Cleanup(func() {
		if err := ln.Close(); err != nil {
			t.Log(err)
		}
	})
	go func() { // goroutine lifecycle: ends when the listener closes at cleanup
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			p.hits.Add(1)
			go p.serve(conn) // goroutine lifecycle: ends when either side of the tunnel closes
		}
	}()
	return p
}

func (p *connectProxy) serve(client net.Conn) {
	defer closeQuietly(client)
	req, err := http.ReadRequest(bufio.NewReader(client))
	if err != nil || req.Method != http.MethodConnect {
		return
	}
	p.mu.Lock()
	p.targets = append(p.targets, req.Host)
	p.mu.Unlock()
	upstream, err := net.Dial("tcp", req.Host)
	if err != nil {
		if _, werr := io.WriteString(client, "HTTP/1.1 502 Bad Gateway\r\n\r\n"); werr != nil {
			return
		}
		return
	}
	defer closeQuietly(upstream)
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) {
		// A copy ends in an error whenever the test client hangs up; that is the normal end.
		if _, err := io.Copy(dst, src); err != nil {
			done <- struct{}{}
			return
		}
		done <- struct{}{}
	}
	go pipe(upstream, client) // goroutine lifecycle: ends when either side of the tunnel closes
	go pipe(client, upstream) // goroutine lifecycle: ends when either side of the tunnel closes
	<-done
}

func (p *connectProxy) url() *url.URL { return &url.URL{Scheme: "http", Host: p.ln.Addr().String()} }

func (p *connectProxy) seen() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.targets...)
}

func forgeBackend(t *testing.T) (string, string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := io.WriteString(w, "pong"); err != nil {
			t.Log(err)
		}
	}))
	t.Cleanup(srv.Close)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return srv.URL, port
}

// resolverFor is the Git policy over a stub DNS, with loopback opted in the way an operator
// would through MCHARBOR_GIT_EGRESS_ALLOW.
func resolverFor(names gitStubResolver, allow string) func(context.Context, string) ([]netip.Addr, error) {
	return func(ctx context.Context, host string) ([]netip.Addr, error) {
		return resolveGitHost(ctx, host, names, allow)
	}
}

// TestGitAPIProxiedCallTunnelsToTheCheckedAddress: through a proxy, the CONNECT target is the
// literal the policy checked, never the name, so the proxy has nothing left to resolve.
func TestGitAPIProxiedCallTunnelsToTheCheckedAddress(t *testing.T) {
	_, port := forgeBackend(t)
	proxy := newConnectProxy(t)
	client := newGitAPIClient(5*time.Second,
		resolverFor(gitStubResolver{"forge.test": {"127.0.0.1"}}, "127.0.0.1"),
		func(*http.Request) (*url.URL, error) { return proxy.url(), nil })

	resp, err := client.Get("http://forge.test:" + port + "/api/v4/projects")
	if err != nil {
		t.Fatalf("proxied forge call: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if cerr := resp.Body.Close(); cerr != nil {
		t.Log(cerr)
	}
	if err != nil || string(body) != "pong" {
		t.Fatalf("body %q err %v", body, err)
	}
	if got := proxy.seen(); len(got) != 1 || got[0] != "127.0.0.1:"+port {
		t.Fatalf("CONNECT targets %v, want only the checked literal 127.0.0.1:%s", got, port)
	}
}

// TestGitAPIRefusesBeforeAnyConnection: a forge name resolving to the metadata address, or to
// loopback without the opt-in, is refused before the proxy or the host is contacted.
func TestGitAPIRefusesBeforeAnyConnection(t *testing.T) {
	proxy := newConnectProxy(t)
	names := gitStubResolver{"meta.test": {"169.254.169.254"}, "local.test": {"127.0.0.1"}}
	client := newGitAPIClient(5*time.Second, resolverFor(names, ""),
		func(*http.Request) (*url.URL, error) { return proxy.url(), nil })
	for _, target := range []string{"https://meta.test/api/v3/repos/a/b/pulls", "http://local.test:8080/api"} {
		resp, err := client.Get(target)
		if err == nil {
			if cerr := resp.Body.Close(); cerr != nil {
				t.Log(cerr)
			}
		}
		if !errors.Is(err, ErrDestinationRefused) {
			t.Fatalf("%s: err = %v, want ErrDestinationRefused", target, err)
		}
	}
	if n := proxy.hits.Load(); n != 0 {
		t.Fatalf("the proxy was contacted %d times for refused destinations", n)
	}
}

// TestGitAPIDirectCallAndRedirectScope: without a proxy the call dials the checked literal,
// and a redirect to another host is refused rather than followed.
func TestGitAPIDirectCallAndRedirectScope(t *testing.T) {
	_, port := forgeBackend(t)
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://other.test:"+port+"/", http.StatusFound)
	}))
	t.Cleanup(redirector.Close)
	_, redirPort, err := net.SplitHostPort(redirector.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	names := gitStubResolver{"forge.test": {"127.0.0.1"}, "other.test": {"127.0.0.1"}}
	client := newGitAPIClient(5*time.Second, resolverFor(names, "127.0.0.1"),
		func(*http.Request) (*url.URL, error) { return nil, nil })

	resp, err := client.Get("http://forge.test:" + port + "/")
	if err != nil {
		t.Fatalf("direct forge call: %v", err)
	}
	if cerr := resp.Body.Close(); cerr != nil {
		t.Log(cerr)
	}
	resp, err = client.Get("http://forge.test:" + redirPort + "/")
	if err == nil {
		if cerr := resp.Body.Close(); cerr != nil {
			t.Log(cerr)
		}
	}
	if !errors.Is(err, ErrDestinationRefused) {
		t.Fatalf("cross-host redirect: err = %v, want ErrDestinationRefused", err)
	}
}
