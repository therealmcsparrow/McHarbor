// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package egress

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func clientGet(t *testing.T, client *http.Client, target string) (string, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(fetchCtx(t), http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			t.Log(cerr)
		}
	}()
	body, err := io.ReadAll(resp.Body)
	return string(body), err
}

func fixedProxy(u *url.URL) func(*http.Request) (*url.URL, error) {
	return func(*http.Request) (*url.URL, error) { return u, nil }
}

func noProxy(*http.Request) (*url.URL, error) { return nil, nil }

// TestClientProxiedFetchTunnelsToTheCheckedLiteral: behind HTTP(S)_PROXY the proxy is asked for
// the literal the policy checked, never the name, and the name is resolved exactly once.
func TestClientProxiedFetchTunnelsToTheCheckedLiteral(t *testing.T) {
	_, port := forgeBackend(t)
	proxy := newConnectProxy(t)
	dns := &countingResolver{names: gitStubResolver{"catalog.test": {"127.0.0.1"}}}
	client := newClient(Options{Timeout: 5 * time.Second, Policy: Policy{AllowLoopback: true}}, dns, fixedProxy(proxy.url()))

	body, err := clientGet(t, client, "http://catalog.test:"+port+"/index.json")
	if err != nil || body != "pong" {
		t.Fatalf("proxied fetch: body %q err %v", body, err)
	}
	if got := proxy.seen(); len(got) != 1 || got[0] != "127.0.0.1:"+port {
		t.Fatalf("CONNECT targets %v, want only the checked literal 127.0.0.1:%s", got, port)
	}
	if n := dns.count("catalog.test"); n != 1 {
		t.Fatalf("the target was resolved %d times, want exactly one resolution the dial then uses", n)
	}
}

// TestClientProxyAtADeniedAddressIsRefused: a proxy setting aimed at the metadata service,
// link-local or Alibaba's metadata address is refused at the proxy's own connect.
func TestClientProxyAtADeniedAddressIsRefused(t *testing.T) {
	_, port := forgeBackend(t)
	dns := gitStubResolver{"catalog.test": {"127.0.0.1"}}
	for _, p := range []string{"http://169.254.169.254:3128", "http://[fe80::1]:3128", "http://100.100.100.200:3128"} {
		client := newClient(Options{Timeout: 5 * time.Second, Policy: Policy{AllowLoopback: true}}, dns, fixedProxy(mustURL(t, p)))
		if _, err := clientGet(t, client, "http://catalog.test:"+port+"/index.json"); !errors.Is(err, ErrDestinationRefused) {
			t.Fatalf("proxy %s: err = %v, want ErrDestinationRefused", p, err)
		}
	}
}

// TestClientTargetResolvingToADeniedAddressIsRefusedAtDial: a name resolving to loopback or
// metadata is refused at the dial, directly and through a proxy, and neither is contacted.
func TestClientTargetResolvingToADeniedAddressIsRefusedAtDial(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)
	port := srv.URL[len("http://127.0.0.1:"):]
	proxy := newConnectProxy(t)
	dns := gitStubResolver{"local.test": {"127.0.0.1"}, "meta.test": {"169.254.169.254"}, "mixed.test": {"93.184.216.34", "169.254.169.254"}}

	for name, pick := range map[string]func(*http.Request) (*url.URL, error){"direct": noProxy, "proxy": fixedProxy(proxy.url())} {
		client := newClient(Options{Timeout: 5 * time.Second}, dns, pick)
		for _, target := range []string{"http://local.test:" + port + "/index.json", "http://meta.test/latest/meta-data/", "https://mixed.test/index.json"} {
			if _, err := clientGet(t, client, target); !errors.Is(err, ErrDestinationRefused) {
				t.Fatalf("%s %s: err = %v, want ErrDestinationRefused", name, target, err)
			}
		}
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("the loopback server was reached %d times", n)
	}
	if n := proxy.hits.Load(); n != 0 {
		t.Fatalf("the proxy was contacted %d times for refused destinations", n)
	}
}

// TestClientWithoutAProxyKeepsItsPolicy: a caller with no proxy dials the host directly under
// its own policy, so AllowLoopback still reaches a local mirror and the default still refuses it.
func TestClientWithoutAProxyKeepsItsPolicy(t *testing.T) {
	_, port := forgeBackend(t)
	dns := gitStubResolver{"mirror.test": {"127.0.0.1"}}
	target := "http://mirror.test:" + port + "/index.json"

	open := newClient(Options{Timeout: 5 * time.Second, Policy: Policy{AllowLoopback: true}}, dns, noProxy)
	if body, err := clientGet(t, open, target); err != nil || body != "pong" {
		t.Fatalf("AllowLoopback without a proxy: body %q err %v", body, err)
	}
	strict := newClient(Options{Timeout: 5 * time.Second}, dns, noProxy)
	if _, err := clientGet(t, strict, target); !errors.Is(err, ErrDestinationRefused) {
		t.Fatalf("default policy without a proxy: err = %v, want ErrDestinationRefused", err)
	}
}
