// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package egress

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// countingResolver is a stub DNS that records how often each name was asked for.
type countingResolver struct {
	names gitStubResolver
	mu    sync.Mutex
	asked map[string]int
}

func (c *countingResolver) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	c.mu.Lock()
	if c.asked == nil {
		c.asked = map[string]int{}
	}
	c.asked[host]++
	c.mu.Unlock()
	return c.names.LookupNetIP(ctx, network, host)
}

func (c *countingResolver) count(host string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.asked[host]
}

func gitGet(t *testing.T, tr *http.Transport, ctx context.Context, target string) (string, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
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

func loopbackAllowed() Policy {
	return Policy{RefusePrivate: true, Allow: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}
}

// TestGitProxiedFetchTunnelsToTheCheckedLiteral: through HTTP(S)_PROXY the proxy is asked for
// the literal the policy checked, never the name, and the name is resolved exactly once.
func TestGitProxiedFetchTunnelsToTheCheckedLiteral(t *testing.T) {
	_, port := forgeBackend(t)
	proxy := newConnectProxy(t)
	dns := &countingResolver{names: gitStubResolver{"git.test": {"127.0.0.1"}}}
	tr := newGitTransport(dns, func(*http.Request) (*url.URL, error) { return proxy.url(), nil })

	body, err := gitGet(t, tr, withGitDialPolicy(context.Background(), loopbackAllowed()), "http://git.test:"+port+"/r.git/info/refs")
	if err != nil || body != "pong" {
		t.Fatalf("proxied fetch: body %q err %v", body, err)
	}
	if got := proxy.seen(); len(got) != 1 || got[0] != "127.0.0.1:"+port {
		t.Fatalf("CONNECT targets %v, want only the checked literal 127.0.0.1:%s", got, port)
	}
	if n := dns.count("git.test"); n != 1 {
		t.Fatalf("the target was resolved %d times, want exactly one resolution that the dial then uses", n)
	}
}

// TestGitProxyAtADeniedAddressIsRefused: a proxy setting pointing at the metadata service is
// refused on the proxy's own connect, before a byte is sent.
func TestGitProxyAtADeniedAddressIsRefused(t *testing.T) {
	_, port := forgeBackend(t)
	dns := gitStubResolver{"git.test": {"127.0.0.1"}}
	for _, p := range []string{"http://169.254.169.254:3128", "http://[fe80::1]:3128", "http://100.100.100.200:3128"} {
		proxyURL, err := url.Parse(p)
		if err != nil {
			t.Fatal(err)
		}
		tr := newGitTransport(dns, func(*http.Request) (*url.URL, error) { return proxyURL, nil })
		_, err = gitGet(t, tr, withGitDialPolicy(context.Background(), loopbackAllowed()), "http://git.test:"+port+"/r.git")
		if !errors.Is(err, ErrDestinationRefused) {
			t.Fatalf("proxy %s: err = %v, want ErrDestinationRefused", p, err)
		}
	}
}

// TestGitTargetResolvingToADeniedAddressIsRefusedAtDial: a name that resolves to loopback or
// metadata is refused at the dial, and neither the proxy nor the address is contacted.
func TestGitTargetResolvingToADeniedAddressIsRefusedAtDial(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)
	port := srv.URL[len("http://127.0.0.1:"):]
	proxy := newConnectProxy(t)
	dns := gitStubResolver{"local.test": {"127.0.0.1"}, "meta.test": {"169.254.169.254"}}
	strict := Policy{RefusePrivate: true}

	for _, viaProxy := range []bool{false, true} {
		pick := func(*http.Request) (*url.URL, error) { return nil, nil }
		if viaProxy {
			pick = func(*http.Request) (*url.URL, error) { return proxy.url(), nil }
		}
		tr := newGitTransport(dns, pick)
		for _, target := range []string{"http://local.test:" + port + "/r.git", "http://meta.test/latest/meta-data/"} {
			_, err := gitGet(t, tr, withGitDialPolicy(context.Background(), strict), target)
			if !errors.Is(err, ErrDestinationRefused) {
				t.Fatalf("proxy=%v %s: err = %v, want ErrDestinationRefused", viaProxy, target, err)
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

// TestGitGuardedDialWithoutAPlanIsRefused: a policy that arrives without its proxy plan fails
// closed rather than dialling directly behind an operator's proxy.
func TestGitGuardedDialWithoutAPlanIsRefused(t *testing.T) {
	_, port := forgeBackend(t)
	tr := newGitTransport(gitStubResolver{"git.test": {"127.0.0.1"}}, func(*http.Request) (*url.URL, error) { return nil, nil })
	ctx := context.WithValue(context.Background(), gitPolicyKey{}, loopbackAllowed())
	if _, err := gitGet(t, tr, ctx, "http://git.test:"+port+"/r.git"); !errors.Is(err, ErrDestinationRefused) {
		t.Fatalf("err = %v, want ErrDestinationRefused", err)
	}
}
