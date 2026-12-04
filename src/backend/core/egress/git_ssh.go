// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package egress

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"time"

	"github.com/go-git/go-git/v5/plumbing/transport"
	gogitclient "github.com/go-git/go-git/v5/plumbing/transport/client"
	gogitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
)

// ErrSSHNotPinned refuses an SSH Git session whose auth does not carry operator-pinned host
// keys, so no SSH dial can fall back to the agent, ~/.ssh/known_hosts or trust-on-first-use.
var ErrSSHNotPinned = errors.New("egress: SSH Git access requires a pinned host key")

// sshDialTimeout bounds one TCP connect to an SSH Git host.
const sshDialTimeout = 30 * time.Second

// PinnedSSHAuth is implemented by an SSH auth method whose host-key check is built only from
// keys the operator pinned. The guarded ssh transport refuses every other auth method.
type PinnedSSHAuth interface {
	transport.AuthMethod
	PinnedHostKeys() bool
}

func init() {
	// The ssh transport is replaced eagerly rather than on first use: a lazy install would
	// leave a window in which go-git's default (agent auth, user known_hosts) still answers.
	gogitssh.DefaultSSHConfig = nil
	gogitclient.InstallProtocol("ssh", guardedSSH{inner: gogitssh.NewClient(nil), resolve: ResolveGitHost})
}

// ResolveGitHost resolves a Git host once and returns its addresses when the Git policy allows
// every one of them; the caller dials one of these literals, so a rebinding name cannot swap
// the address between the check and the connect.
func ResolveGitHost(ctx context.Context, host string) ([]netip.Addr, error) {
	return resolveGitHost(ctx, host, net.DefaultResolver, os.Getenv(GitAllowEnv))
}

func resolveGitHost(ctx context.Context, host string, resolver lookuper, allowList string) ([]netip.Addr, error) {
	if host == "" {
		return nil, fmt.Errorf("%w: no host", ErrDestinationRefused)
	}
	addrs, err := lookupHost(ctx, resolver, host)
	if err != nil {
		return nil, fmt.Errorf("egress: resolving the Git host: %w", err)
	}
	if len(addrs) == 0 {
		return nil, errors.New("egress: the Git host has no address")
	}
	pol := Policy{Allow: resolveAllowList(ctx, resolver, allowList), RefusePrivate: true}
	for _, a := range addrs {
		if IsPrivate(a) {
			pol.RefusePrivate = false
		}
	}
	for _, a := range addrs {
		if CheckIP(a, pol) != nil {
			return nil, fmt.Errorf("%w: the repository host resolves to an address Git fetches may not reach", ErrDestinationRefused)
		}
	}
	return addrs, nil
}

// DialGitSSH connects to an SSH Git host through the Git egress policy, dialling only the
// literal addresses ResolveGitHost checked. It is what the host-key fetch uses.
func DialGitSSH(ctx context.Context, host string, port int) (net.Conn, error) {
	addrs, err := ResolveGitHost(ctx, host)
	if err != nil {
		return nil, err
	}
	return dialAddrs(ctx, addrs, port)
}

func dialAddrs(ctx context.Context, addrs []netip.Addr, port int) (net.Conn, error) {
	if port <= 0 {
		port = 22
	}
	d := &net.Dialer{Timeout: sshDialTimeout}
	var last error
	for _, a := range addrs {
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(a.Unmap().String(), strconv.Itoa(port)))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, fmt.Errorf("egress: connecting to the Git host: %w", last)
}

// guardedSSH wraps go-git's ssh transport. It refuses unpinned auth and rewrites the endpoint
// host to the address the policy checked, so go-git's own dial cannot re-resolve the name.
type guardedSSH struct {
	inner   transport.Transport
	resolve func(ctx context.Context, host string) ([]netip.Addr, error)
}

// NewUploadPackSession checks the endpoint and auth before go-git opens a fetch session.
func (g guardedSSH) NewUploadPackSession(ep *transport.Endpoint, auth transport.AuthMethod) (transport.UploadPackSession, error) {
	pinned, err := g.pin(ep, auth)
	if err != nil {
		return nil, err
	}
	return g.inner.NewUploadPackSession(pinned, auth)
}

// NewReceivePackSession checks the endpoint and auth before go-git opens a push session.
func (g guardedSSH) NewReceivePackSession(ep *transport.Endpoint, auth transport.AuthMethod) (transport.ReceivePackSession, error) {
	pinned, err := g.pin(ep, auth)
	if err != nil {
		return nil, err
	}
	return g.inner.NewReceivePackSession(pinned, auth)
}

func (g guardedSSH) pin(ep *transport.Endpoint, auth transport.AuthMethod) (*transport.Endpoint, error) {
	if ep == nil {
		return nil, fmt.Errorf("%w: no endpoint", ErrDestinationRefused)
	}
	p, ok := auth.(PinnedSSHAuth)
	if !ok || !p.PinnedHostKeys() {
		return nil, ErrSSHNotPinned
	}
	if ep.Proxy.URL != "" {
		return nil, fmt.Errorf("%w: SSH Git access through a proxy is not supported", ErrDestinationRefused)
	}
	ctx, cancel := context.WithTimeout(context.Background(), proxyResolveTimeout)
	defer cancel()
	addrs, err := g.resolve(ctx, ep.Host)
	if err != nil {
		return nil, err
	}
	cp := *ep
	cp.Host = addrs[0].Unmap().String()
	return &cp, nil
}
