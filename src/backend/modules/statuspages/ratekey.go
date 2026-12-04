// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"net"
	"net/netip"
)

// limiterKey identifies a client for the public rate limit. An IPv6 address is
// reduced to its /64, because one subscriber typically controls the whole prefix
// and could otherwise mint a fresh bucket per request. fallback is the socket peer
// ("host:port"), used when the resolver gave no address.
func limiterKey(key, fallback string) string {
	if key == "" {
		if host, _, err := net.SplitHostPort(fallback); err == nil {
			key = host
		} else {
			key = fallback
		}
	}
	addr, err := netip.ParseAddr(key)
	if err != nil || addr.Is4() || addr.Is4In6() {
		return key
	}
	prefix, err := addr.Prefix(64)
	if err != nil {
		return key
	}
	return prefix.String()
}
