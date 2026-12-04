// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ocirootfs

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

const (
	maxRedirects          = 10
	responseHeaderTimeout = 60 * time.Second
	dialTimeout           = 30 * time.Second
	resolveTimeout        = 10 * time.Second
)

// tokenRealmPairs are the registries whose token service legitimately lives on a
// different host. Any other realm must be the registry's own host, because a
// challenge is attacker-controlled input and the realm is where the password goes.
var tokenRealmPairs = map[string]string{
	"registry-1.docker.io": "auth.docker.io",
	"registry.gitlab.com":  "gitlab.com",
}

// cgnat is the shared address space (RFC 6598) clouds use for internal services,
// Alibaba's metadata address among them.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// metadataAddrs are cloud instance-metadata endpoints that are not link-local.
var metadataAddrs = []netip.Addr{
	netip.MustParseAddr("fd00:ec2::254"),
	netip.MustParseAddr("100.100.100.200"),
}

// realmAllowed reports whether a Bearer realm on realmHost may receive the
// operator's credentials for a registry served from registryHost.
func realmAllowed(registryHost, realmHost string) bool {
	registry, realm := strings.ToLower(registryHost), strings.ToLower(realmHost)
	if realm == "" {
		return false
	}
	return registry == realm || tokenRealmPairs[registry] == realm
}

// netPolicy confines where one pull may connect. A public registry must not be
// able to pivot the agent, which runs on the operator's network as root, onto
// loopback, link-local or metadata addresses, or onto private ranges.
type netPolicy struct {
	loopback bool       // the ref's own registry is loopback
	private  bool       // the ref's own registry is on a private range
	explicit netip.Addr // the registry host when it is an IP literal
	viaProxy bool       // an egress proxy is configured and is the policy point
}

// newNetPolicy classifies the ref's own registry host once, before any request, so
// the private-range allowance cannot be flipped by a later DNS answer.
func newNetPolicy(ctx context.Context, ref Ref) *netPolicy {
	host := ref.APIHost()
	p := &netPolicy{loopback: isLoopbackHost(ref.Registry)}
	name := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		name = h
	}
	if base, err := url.Parse(ref.BaseURL()); err == nil {
		if proxy, perr := http.ProxyFromEnvironment(&http.Request{URL: base}); perr == nil && proxy != nil {
			p.viaProxy = true
		}
	}
	if addr, err := netip.ParseAddr(name); err == nil {
		p.explicit = addr.Unmap()
		p.private = isPrivateAddr(p.explicit) || p.explicit.IsLoopback()
		return p
	}
	if p.loopback {
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", name)
	if err != nil {
		return p
	}
	for _, addr := range addrs {
		if isPrivateAddr(addr.Unmap()) {
			p.private = true
		}
	}
	return p
}

func isPrivateAddr(a netip.Addr) bool {
	return a.IsPrivate() || cgnat.Contains(a)
}

// checkAddr decides whether the agent may dial a.
func (p *netPolicy) checkAddr(a netip.Addr) error {
	a = a.Unmap()
	switch {
	case a.IsUnspecified() || a.IsMulticast():
		return fmt.Errorf("refusing to connect to %s", a)
	case a.IsLinkLocalUnicast() || isMetadataAddr(a):
		if p.explicit == a {
			return nil
		}
		return fmt.Errorf("refusing to connect to the link-local or metadata address %s", a)
	case a.IsLoopback():
		if p.loopback {
			return nil
		}
		return fmt.Errorf("refusing to connect to the loopback address %s", a)
	case isPrivateAddr(a):
		if p.private {
			return nil
		}
		return fmt.Errorf("refusing to connect to the private address %s from a public registry", a)
	}
	return nil
}

func isMetadataAddr(a netip.Addr) bool {
	for _, m := range metadataAddrs {
		if a == m {
			return true
		}
	}
	return false
}

// control is the net.Dialer hook; it sees every resolved address, redirects and
// token services included, so one check covers every connection a pull makes.
func (p *netPolicy) control(_, address string, _ syscall.RawConn) error {
	if p.viaProxy {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("refusing to connect to %q", address)
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("refusing to connect to %q", address)
	}
	return p.checkAddr(addr)
}

// checkRedirect keeps every hop on https. The one exception is a loopback registry
// served over http, whose redirects may stay on loopback http.
func (p *netPolicy) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("stopped after too many redirects")
	}
	if req.URL.Scheme == "https" {
		return nil
	}
	if req.URL.Scheme == "http" && p.loopback && len(via) > 0 &&
		via[0].URL.Scheme == "http" && isLoopbackHost(req.URL.Host) {
		return nil
	}
	return errors.New("refusing a redirect that is not served over https")
}

// newPolicyClient is the HTTP client a pull uses unless a test supplies its own.
func newPolicyClient(ctx context.Context, ref Ref) *http.Client {
	policy := newNetPolicy(ctx, ref)
	transport := &http.Transport{}
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = base.Clone()
	}
	transport.DialContext = (&net.Dialer{
		Timeout: dialTimeout, KeepAlive: dialTimeout, Control: policy.control,
	}).DialContext
	transport.ResponseHeaderTimeout = responseHeaderTimeout
	return &http.Client{Transport: transport, CheckRedirect: policy.checkRedirect}
}
