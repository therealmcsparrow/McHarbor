// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package httpx

import (
	"net/http"
	"os"
	"strings"
	"sync/atomic"
)

// EnvTrustedProxies is the variable config.TrustedProxyCIDRs is read from; the default
// resolver reads the same value, so the two can never disagree.
const EnvTrustedProxies = "MCHARBOR_TRUSTED_PROXY_CIDRS"

type parsedResolver struct {
	raw      string
	resolver *ClientAddressResolver
}

var defaultResolverCache atomic.Pointer[parsedResolver]

// defaultResolver is the resolver for EnvTrustedProxies as the process environment holds it,
// parsed once per distinct value. A malformed value trusts nothing (peer only); main refuses
// to start on one, so a running server never sees it.
func defaultResolver() *ClientAddressResolver {
	raw := os.Getenv(EnvTrustedProxies)
	if p := defaultResolverCache.Load(); p != nil && p.raw == raw {
		return p.resolver
	}
	r, err := NewClientAddressResolver(strings.Split(raw, ","))
	if err != nil {
		r = nil
	}
	defaultResolverCache.Store(&parsedResolver{raw: raw, resolver: r})
	return r
}

// ClientIP is the origin address for logs, audit rows and login throttling. It
// believes forwarding headers only from a trusted proxy, so a client cannot pick
// its own address to dodge a per-IP lockout or forge an audit trail.
func ClientIP(r *http.Request) string {
	return defaultResolver().Resolve(r).ClientIP
}

// IsTrustedProxy reports whether ip lies inside the default resolver's trusted
// proxy CIDRs. Per-address lockout uses it to refuse to count a proxy, because a
// proxy address only reaches it when attribution failed and locking it locks everyone.
func IsTrustedProxy(ip string) bool {
	return defaultResolver().TrustsAddress(ip)
}
