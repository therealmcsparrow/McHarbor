// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package egress

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport"
	gogitclient "github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"golang.org/x/net/idna"
)

// GitAllowEnv names hosts, IPs or CIDRs (comma separated) that Git fetches may reach even when
// they are loopback, link-local or private; it is the operator's explicit opt-in.
const GitAllowEnv = "MCHARBOR_GIT_EGRESS_ALLOW"

type gitPolicyKey struct{}

var installGit sync.Once

// WithGitPolicy returns ctx carrying the egress policy for fetching repoURL and installs the
// guarded go-git http(s) client once. Loopback, link-local and metadata addresses are refused at
// dial time, redirects and HTTP(S)_PROXY included (the proxy is sent a checked IP literal, never
// the name); private ranges are reachable only when the repository's own host resolves private.
// A caller that never calls this keeps go-git's unrestricted default.
func WithGitPolicy(ctx context.Context, repoURL string) (context.Context, error) {
	return withGitPolicy(ctx, repoURL, net.DefaultResolver, os.Getenv(GitAllowEnv))
}

func withGitPolicy(ctx context.Context, repoURL string, resolver lookuper, allowList string) (context.Context, error) {
	installGit.Do(installGitClient)
	if ep, epErr := transport.NewEndpoint(repoURL); epErr == nil && ep.Protocol == "ssh" {
		// The guarded ssh transport checks again at dial time; this answers early with the same rule.
		if _, sshErr := resolveGitHost(ctx, ep.Host, resolver, allowList); errors.Is(sshErr, ErrDestinationRefused) {
			return ctx, sshErr
		}
		return ctx, nil
	}
	u, err := url.Parse(repoURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ctx, nil //nolint:nilerr // a URL go-git cannot use fails there; only http(s) is guarded here
	}
	allow := resolveAllowList(ctx, resolver, allowList)
	pol := Policy{Allow: allow, RefusePrivate: true}
	addrs, err := lookupHost(ctx, resolver, u.Hostname())
	if err != nil {
		return withGitDialPolicy(ctx, pol), nil //nolint:nilerr // an unresolvable host cannot be dialled either; the strict policy stays attached
	}
	for _, a := range addrs {
		if IsPrivate(a) {
			pol.RefusePrivate = false
		}
	}
	for _, a := range addrs {
		if cerr := CheckIP(a, pol); cerr != nil {
			return ctx, fmt.Errorf("%w: the repository host resolves to an address Git fetches may not reach", ErrDestinationRefused)
		}
	}
	return withGitDialPolicy(ctx, pol), nil
}

func lookupHost(ctx context.Context, resolver lookuper, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, proxyResolveTimeout)
	defer cancel()
	return resolver.LookupNetIP(ctx, "ip", host)
}

func resolveAllowList(ctx context.Context, resolver lookuper, list string) []netip.Prefix {
	var out []netip.Prefix
	for _, entry := range strings.Split(list, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if p, err := netip.ParsePrefix(entry); err == nil {
			out = append(out, p)
			continue
		}
		addrs, err := lookupHost(ctx, resolver, entry)
		if err != nil {
			continue
		}
		for _, a := range addrs {
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
		}
	}
	return out
}

func installGitClient() {
	c := githttp.NewClient(&http.Client{
		Transport:     newGitTransport(net.DefaultResolver, http.ProxyFromEnvironment),
		CheckRedirect: gitRedirect,
	})
	gogitclient.InstallProtocol("http", c)
	gogitclient.InstallProtocol("https", c)
}

// gitProxyPlanKey carries a guarded fetch's proxy choices from the transport's Proxy hook, which
// sees the request, to the dial, which sees only "host:port".
type gitProxyPlanKey struct{}

// gitProxyPlan records, per dial address, the proxy the request chose (nil for a direct dial).
type gitProxyPlan struct {
	mu     sync.Mutex
	byAddr map[string]*url.URL
}

func (p *gitProxyPlan) set(addr string, proxy *url.URL) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.byAddr[addr] = proxy
}

func (p *gitProxyPlan) take(addr string) (*url.URL, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	proxy, ok := p.byAddr[addr]
	delete(p.byAddr, addr)
	return proxy, ok
}

// withGitDialPolicy attaches pol and an empty proxy plan; both must travel together, because
// a guarded dial without a plan refuses rather than guessing whether a proxy was meant.
func withGitDialPolicy(ctx context.Context, pol Policy) context.Context {
	ctx = context.WithValue(ctx, gitPolicyKey{}, pol)
	return context.WithValue(ctx, gitProxyPlanKey{}, &gitProxyPlan{byAddr: map[string]*url.URL{}})
}

// newGitTransport is the go-git http(s) transport. A request without a policy keeps the stock
// behaviour. A guarded request never lets the proxy resolve: the dial resolves the target once,
// checks every address, and connects to a checked literal, directly or through a CONNECT
// tunnel whose target is that literal; the proxy's own address is checked at its connect.
func newGitTransport(resolver lookuper, proxy func(*http.Request) (*url.URL, error)) *http.Transport {
	base := &http.Transport{
		TLSHandshakeTimeout: 10 * time.Second,
		// A pooled connection dialled by an unguarded caller must never serve a guarded request.
		DisableKeepAlives: true,
	}
	base.Proxy = func(req *http.Request) (*url.URL, error) {
		if _, ok := req.Context().Value(gitPolicyKey{}).(Policy); !ok {
			return proxy(req)
		}
		chosen, err := proxy(req)
		if err != nil {
			return nil, fmt.Errorf("egress: choosing a proxy: %w", err)
		}
		plan, ok := req.Context().Value(gitProxyPlanKey{}).(*gitProxyPlan)
		if !ok {
			return nil, fmt.Errorf("%w: no proxy plan for a guarded request", ErrDestinationRefused)
		}
		plan.set(dialAddress(req.URL), chosen)
		// The transport must not proxy on its own: it would send the name and let the proxy resolve it.
		return nil, nil
	}
	base.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		pol, ok := ctx.Value(gitPolicyKey{}).(Policy)
		if !ok {
			d := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
			return d.DialContext(ctx, network, address)
		}
		plan, _ := ctx.Value(gitProxyPlanKey{}).(*gitProxyPlan)
		return dialGuardedGit(ctx, pol, resolver, plan, network, address)
	}
	return base
}

// dialAddress is the "host:port" http.Transport hands its dialer for u, punycode included, so
// the proxy plan is keyed exactly as the dial will ask for it.
func dialAddress(u *url.URL) string {
	host := u.Hostname()
	for i := 0; i < len(host); i++ {
		if host[i] >= 0x80 {
			if ascii, err := idna.Lookup.ToASCII(host); err == nil {
				host = ascii
			}
			break
		}
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	return net.JoinHostPort(host, port)
}

// dialGuardedGit takes the proxy choice the request recorded for address and hands the dial to
// dialGuarded; a missing plan or decision refuses rather than guessing whether a proxy was meant.
func dialGuardedGit(ctx context.Context, pol Policy, resolver lookuper, plan *gitProxyPlan, network, address string) (net.Conn, error) {
	if plan == nil {
		return nil, fmt.Errorf("%w: no proxy plan for a guarded request", ErrDestinationRefused)
	}
	proxyURL, ok := plan.take(address)
	if !ok {
		return nil, fmt.Errorf("%w: no proxy decision for this address", ErrDestinationRefused)
	}
	return dialGuarded(ctx, pol, resolver, proxyURL, network, address)
}

// dialGuarded resolves the target once, refuses it when any address breaks pol, and connects
// only to those literals, so neither a rebinding name nor the proxy can move the destination.
func dialGuarded(ctx context.Context, pol Policy, resolver lookuper, proxyURL *url.URL, network, address string) (net.Conn, error) {
	if strings.HasPrefix(network, "unix") {
		return nil, ErrDestinationRefused
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("%w: unparseable address", ErrDestinationRefused)
	}
	addrs, err := lookupHost(ctx, resolver, host)
	if err != nil {
		return nil, fmt.Errorf("egress: resolving the host: %w", err)
	}
	if len(addrs) == 0 {
		return nil, errors.New("egress: the host has no address")
	}
	for _, a := range addrs {
		if CheckIP(a, pol) != nil {
			return nil, fmt.Errorf("%w: the host resolves to an address this fetch may not reach", ErrDestinationRefused)
		}
	}
	var last error
	for _, a := range addrs {
		target := net.JoinHostPort(a.Unmap().String(), port)
		var conn net.Conn
		if proxyURL == nil {
			conn, err = dialChecked(ctx, target, pol)
		} else {
			conn, err = connectThrough(ctx, proxyURL, target, proxyPolicy(pol.Allow))
		}
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

// dialChecked connects to a literal with the policy re-applied on the socket itself.
func dialChecked(ctx context.Context, target string, pol Policy) (net.Conn, error) {
	d := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, Control: controlFor(pol)}
	conn, err := d.DialContext(ctx, "tcp", target)
	if err != nil {
		return nil, fmt.Errorf("egress: connecting to the host: %w", err)
	}
	return conn, nil
}

// proxyPolicy is the rule for the proxy's own address: loopback and private ranges are where
// proxies live, but a metadata, link-local or multicast proxy is refused unless allow-listed.
func proxyPolicy(allow []netip.Prefix) Policy {
	return Policy{AllowLoopback: true, Allow: allow}
}

// controlFor checks the address a socket is about to connect to, after the dialer resolved it.
func controlFor(pol Policy) func(network, address string, _ syscall.RawConn) error {
	return func(network, address string, _ syscall.RawConn) error {
		if strings.HasPrefix(network, "unix") {
			return ErrDestinationRefused
		}
		return CheckAddress(address, pol)
	}
}

func gitRedirect(req *http.Request, via []*http.Request) error {
	if _, ok := req.Context().Value(gitPolicyKey{}).(Policy); !ok {
		if len(via) >= 10 {
			return fmt.Errorf("stopped after %d redirects", 10)
		}
		return nil
	}
	return CheckRedirect(req, via)
}

// WithGitPolicyWithAllow is WithGitPolicy with an explicit allow list instead of the
// environment, for callers that carry the operator's setting themselves.
func WithGitPolicyWithAllow(ctx context.Context, repoURL, allowList string) (context.Context, error) {
	return withGitPolicy(ctx, repoURL, net.DefaultResolver, allowList)
}
