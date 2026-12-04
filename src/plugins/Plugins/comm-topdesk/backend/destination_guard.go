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

// errDestinationRefused marks a dial to an address the operator-set TOPdesk URL may never reach:
// cloud metadata, link-local, unspecified, multicast and broadcast. On-premises TOPdesk usually
// sits on a private address, so private and loopback ranges stay allowed.
var errDestinationRefused = errors.New("comm-topdesk: the TOPdesk address is not an allowed destination")

var refusedRanges = []netip.Prefix{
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

// tunnelRange says where inside an IPv6 prefix a translator or tunnel hides the IPv4 address
// the packet is forwarded to.
type tunnelRange struct {
	prefix netip.Prefix
	offset int
	xor    byte
}

var tunnelRanges = []tunnelRange{
	{netip.MustParsePrefix("64:ff9b::/96"), 12, 0},
	{netip.MustParsePrefix("64:ff9b:1::/48"), 12, 0},
	{netip.MustParsePrefix("2002::/16"), 2, 0},
	{netip.MustParsePrefix("2001::/32"), 4, 0},
	{netip.MustParsePrefix("2001::/32"), 12, 0xff},
	{netip.MustParsePrefix("::/96"), 12, 0},
}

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
	for _, cand := range append([]netip.Addr{ip}, tunnelledIPv4(ip)...) {
		for _, p := range refusedRanges {
			if p.Contains(cand) {
				return errDestinationRefused
			}
		}
	}
	return nil
}

// tunnelledIPv4 lists every IPv4 address an IPv6 address encodes for NAT64, 6to4, Teredo or
// ISATAP; a false positive costs one unusual address, a miss hands out the credential.
func tunnelledIPv4(ip netip.Addr) []netip.Addr {
	if !ip.Is6() || ip == netip.IPv6Unspecified() || ip == netip.IPv6Loopback() {
		return nil
	}
	b := ip.As16()
	var out []netip.Addr
	for _, r := range tunnelRanges {
		if r.prefix.Contains(ip) {
			out = append(out, netip.AddrFrom4([4]byte{b[r.offset] ^ r.xor, b[r.offset+1] ^ r.xor, b[r.offset+2] ^ r.xor, b[r.offset+3] ^ r.xor}))
		}
	}
	if b[8]&^0x03 == 0 && b[9] == 0 && b[10] == 0x5e && b[11] == 0xfe {
		out = append(out, netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}))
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
