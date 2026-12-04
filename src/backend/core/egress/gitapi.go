// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package egress

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"time"
)

// gitAPIDialKey carries the addresses one forge request was checked against, from RoundTrip to
// the dial, so the dial connects to exactly those literals.
type gitAPIDialKey struct{}

type gitAPIDial struct {
	addrs []netip.Addr
	proxy *url.URL
}

// gitAPIProxyTimeout bounds the CONNECT exchange with a proxy.
const gitAPIProxyTimeout = 10 * time.Second

// NewGitAPIClient returns the client for a Git forge's REST API (pull requests, merges, preview
// comments). The forge host passes the same rule as a Git fetch from it, and the connection,
// through HTTP(S)_PROXY too, goes to the checked address, so a rebinding name cannot move it.
func NewGitAPIClient(timeout time.Duration) *http.Client {
	resolve := func(ctx context.Context, host string) ([]netip.Addr, error) {
		return resolveGitHost(ctx, host, net.DefaultResolver, os.Getenv(GitAllowEnv))
	}
	return newGitAPIClient(timeout, resolve, http.ProxyFromEnvironment)
}

func newGitAPIClient(
	timeout time.Duration,
	resolve func(ctx context.Context, host string) ([]netip.Addr, error),
	proxy func(*http.Request) (*url.URL, error),
) *http.Client {
	base := &http.Transport{
		DialContext:         dialGitAPI,
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: 10 * time.Second,
		// Each request is pinned to the addresses its own check returned; a pooled connection
		// from an earlier resolution must not serve it.
		DisableKeepAlives: true,
	}
	return &http.Client{
		Transport:     gitAPITransport{base: base, resolve: resolve, proxy: proxy},
		Timeout:       timeout,
		CheckRedirect: sameHostRedirect,
	}
}

// gitAPITransport resolves and checks the forge host once per request and hands the result to
// the dial; the base transport's own proxy support is off, because it would resolve again.
type gitAPITransport struct {
	base    *http.Transport
	resolve func(ctx context.Context, host string) ([]netip.Addr, error)
	proxy   func(*http.Request) (*url.URL, error)
}

// RoundTrip checks the destination before anything is dialled.
func (t gitAPITransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" && req.URL.Scheme != "http" {
		return nil, fmt.Errorf("%w: scheme %q", ErrDestinationRefused, req.URL.Scheme)
	}
	addrs, err := t.resolve(req.Context(), req.URL.Hostname())
	if err != nil {
		return nil, err
	}
	proxyURL, err := t.proxy(req)
	if err != nil {
		return nil, fmt.Errorf("egress: choosing a proxy: %w", err)
	}
	ctx := context.WithValue(req.Context(), gitAPIDialKey{}, gitAPIDial{addrs: addrs, proxy: proxyURL})
	return t.base.RoundTrip(req.WithContext(ctx))
}

// sameHostRedirect keeps a forge call on the host that was checked: forge APIs redirect within
// themselves (a renamed repository), never to a second host.
func sameHostRedirect(req *http.Request, via []*http.Request) error {
	if err := CheckRedirect(req, via); err != nil {
		return err
	}
	if len(via) > 0 && req.URL.Host != via[0].URL.Host {
		return fmt.Errorf("%w: redirect to another host", ErrDestinationRefused)
	}
	return nil
}

// dialGitAPI connects to one of the checked literals, directly or through a CONNECT tunnel
// whose target is that literal rather than the name.
func dialGitAPI(ctx context.Context, _, address string) (net.Conn, error) {
	plan, ok := ctx.Value(gitAPIDialKey{}).(gitAPIDial)
	if !ok || len(plan.addrs) == 0 {
		return nil, fmt.Errorf("%w: no checked address for this request", ErrDestinationRefused)
	}
	_, portText, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("%w: unparseable address", ErrDestinationRefused)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return nil, fmt.Errorf("%w: unparseable port", ErrDestinationRefused)
	}
	if plan.proxy == nil {
		return dialAddrs(ctx, plan.addrs, port)
	}
	var last error
	for _, a := range plan.addrs {
		conn, err := connectThrough(ctx, plan.proxy, net.JoinHostPort(a.Unmap().String(), portText), proxyPolicy(nil))
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

// connectThrough opens a CONNECT tunnel to target, an IP literal and port, through proxy. The
// proxy's own address passes pol at connect time, so a proxy setting cannot aim at metadata.
func connectThrough(ctx context.Context, proxy *url.URL, target string, pol Policy) (net.Conn, error) {
	proxyAddr := proxy.Host
	if proxy.Port() == "" {
		switch proxy.Scheme {
		case "https":
			proxyAddr = net.JoinHostPort(proxy.Hostname(), "443")
		case "http", "":
			proxyAddr = net.JoinHostPort(proxy.Hostname(), "80")
		}
	}
	if proxy.Scheme != "http" && proxy.Scheme != "https" && proxy.Scheme != "" {
		return nil, fmt.Errorf("egress: proxy scheme %q is not supported", proxy.Scheme)
	}
	d := &net.Dialer{Timeout: gitAPIProxyTimeout, Control: controlFor(pol)}
	conn, err := d.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("egress: connecting to the proxy: %w", err)
	}
	if proxy.Scheme == "https" {
		tlsConn := tls.Client(conn, &tls.Config{ServerName: proxy.Hostname(), MinVersion: tls.VersionTLS12})
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			closeQuietly(conn)
			return nil, fmt.Errorf("egress: TLS to the proxy: %w", err)
		}
		conn = tlsConn
	}
	if err := conn.SetDeadline(time.Now().Add(gitAPIProxyTimeout)); err != nil {
		closeQuietly(conn)
		return nil, fmt.Errorf("egress: arming the proxy deadline: %w", err)
	}
	req := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Opaque: target},
		Host:   target,
		Header: http.Header{},
	}
	if proxy.User != nil {
		pass, _ := proxy.User.Password()
		req.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(proxy.User.Username()+":"+pass)))
	}
	if err := req.Write(conn); err != nil {
		closeQuietly(conn)
		return nil, fmt.Errorf("egress: writing CONNECT: %w", err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		closeQuietly(conn)
		return nil, fmt.Errorf("egress: reading the CONNECT answer: %w", err)
	}
	// A CONNECT answer carries no body the tunnel needs; closing it never touches the conn.
	if cerr := resp.Body.Close(); cerr != nil {
		slog.Debug("egress: closing the CONNECT answer body", "error", cerr)
	}
	if resp.StatusCode != http.StatusOK {
		closeQuietly(conn)
		return nil, fmt.Errorf("egress: the proxy answered CONNECT with %d", resp.StatusCode)
	}
	if br.Buffered() > 0 {
		closeQuietly(conn)
		return nil, errors.New("egress: the proxy sent data before the tunnel was used")
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		closeQuietly(conn)
		return nil, fmt.Errorf("egress: clearing the proxy deadline: %w", err)
	}
	return conn, nil
}

// closeQuietly drops a tunnel that failed; the failure itself is what the caller returns.
func closeQuietly(conn net.Conn) {
	if err := conn.Close(); err != nil {
		slog.Debug("egress: closing a failed proxy tunnel", "error", err)
	}
}
