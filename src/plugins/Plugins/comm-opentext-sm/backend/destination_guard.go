// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

// errDestinationRefused marks a dial to an address the operator-set instance URL may never reach:
// cloud metadata, link-local, unspecified, multicast and broadcast.
var errDestinationRefused = errors.New("comm-opentext-sm: the instance address is not an allowed destination")

var refusedDestinations = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("100.100.100.200/32"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("255.255.255.255/32"),
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
	netip.MustParsePrefix("fd00:ec2::/32"),
}

// IPv6 prefixes that carry an IPv4 address a gateway on the path may forward to.
var (
	nat64WellKnown = netip.MustParsePrefix("64:ff9b::/96")
	nat64Local     = netip.MustParsePrefix("64:ff9b:1::/48")
	sixToFour      = netip.MustParsePrefix("2002::/16")
	teredo         = netip.MustParsePrefix("2001::/32")
	ipv4Compatible = netip.MustParsePrefix("::/96")
)

// checkDestination refuses a resolved "ip:port" the policy forbids. It runs on the address the
// socket is about to connect to, so a name that rebinds to a refused IP is caught like a literal.
func checkDestination(address string) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return errDestinationRefused
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return errDestinationRefused
	}
	ip = ip.Unmap().WithZone("")
	for _, cand := range append([]netip.Addr{ip}, embeddedIPv4s(ip)...) {
		for _, p := range refusedDestinations {
			if p.Contains(cand) {
				return errDestinationRefused
			}
		}
	}
	return nil
}

// embeddedIPv4s lists the IPv4 addresses an IPv6 address encodes for a translator or tunnel; a
// false positive costs one unusual address, a miss hands out the credentials.
func embeddedIPv4s(ip netip.Addr) []netip.Addr {
	if !ip.Is6() {
		return nil
	}
	b := ip.As16()
	at := func(i int) netip.Addr { return netip.AddrFrom4([4]byte{b[i], b[i+1], b[i+2], b[i+3]}) }
	var out []netip.Addr
	switch {
	case nat64WellKnown.Contains(ip):
		out = append(out, at(12))
	case ipv4Compatible.Contains(ip):
		if ip != netip.IPv6Unspecified() && ip != netip.IPv6Loopback() {
			out = append(out, at(12))
		}
	case nat64Local.Contains(ip):
		out = append(out, at(12), at(9), netip.AddrFrom4([4]byte{b[7], b[9], b[10], b[11]}), netip.AddrFrom4([4]byte{b[6], b[7], b[9], b[10]}))
	case sixToFour.Contains(ip):
		out = append(out, at(2))
	case teredo.Contains(ip):
		out = append(out, at(4), netip.AddrFrom4([4]byte{b[12] ^ 0xff, b[13] ^ 0xff, b[14] ^ 0xff, b[15] ^ 0xff}))
	}
	if b[8]&^0x03 == 0 && b[9] == 0 && b[10] == 0x5e && b[11] == 0xfe {
		out = append(out, at(12))
	}
	return out
}

// guardedTransport dials only through checkDestination and drops the proxy, because a proxy
// address would be dialed instead of the target and bypass the check.
func guardedTransport() *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	d := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			if !strings.HasPrefix(network, "tcp") {
				return errDestinationRefused
			}
			return checkDestination(address)
		},
	}
	tr.DialContext = d.DialContext
	tr.Proxy = nil
	return tr
}
