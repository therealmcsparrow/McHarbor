// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/response"
)

// dnsCheckTimeout bounds the lookup so a dead resolver cannot hold the dialog open.
const dnsCheckTimeout = 5 * time.Second

// DNS check outcomes. Only unresolved and private warrant a warning; the check never refuses a binding.
const (
	DNSResolved   = "resolved"
	DNSUnresolved = "unresolved"
	DNSPrivate    = "private"
	DNSUnknown    = "unknown"
)

// DNSCheck is what a hostname currently resolves to, so the operator can see a wrong record
// before waiting on a certificate that cannot issue.
type DNSCheck struct {
	Hostname  string   `json:"hostname"`
	Status    string   `json:"status"`
	Addresses []string `json:"addresses"`
	// PointsHere is true when a resolved address is configured on one of this server's own interfaces.
	PointsHere bool `json:"pointsHere"`
}

// ipResolver is the one DNS call the check makes; it is never a connection to the hostname.
type ipResolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// localAddrs lists this server's interface addresses; swapped in tests.
var localAddrs = func() []netip.Addr {
	var out []netip.Addr
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			out = append(out, p.Addr())
		}
	}
	return out
}

// CheckHostnameDNS resolves hostname (DNS only, no connection to it) and classifies the answer.
// The lookup is bounded, so a hostile name can cost at most dnsCheckTimeout of one request.
func (s *Service) CheckHostnameDNS(ctx context.Context, hostname string) (DNSCheck, error) {
	hostname = normalizeHostname(hostname)
	if !ValidHostname(hostname) {
		return DNSCheck{}, ErrInvalidHostname
	}
	var res ipResolver = net.DefaultResolver
	if s.dns != nil {
		res = s.dns
	}
	ctx, cancel := context.WithTimeout(ctx, dnsCheckTimeout)
	defer cancel()
	out := DNSCheck{Hostname: hostname, Addresses: []string{}}
	addrs, err := res.LookupNetIP(ctx, "ip", hostname)
	if err != nil {
		var de *net.DNSError
		if errors.As(err, &de) && de.IsNotFound {
			out.Status = DNSUnresolved
		} else {
			out.Status = DNSUnknown
		}
		return out, nil
	}
	if len(addrs) == 0 {
		out.Status = DNSUnresolved
		return out, nil
	}
	local := localAddrs()
	allPrivate := true
	for _, a := range addrs {
		a = a.Unmap()
		out.Addresses = append(out.Addresses, a.String())
		if !a.IsPrivate() && !a.IsLoopback() && !a.IsLinkLocalUnicast() && !a.IsUnspecified() {
			allPrivate = false
		}
		for _, l := range local {
			if l.Unmap() == a {
				out.PointsHere = true
			}
		}
	}
	sort.Strings(out.Addresses)
	out.Status = DNSResolved
	if allPrivate {
		out.Status = DNSPrivate
	}
	return out, nil
}

// HandleHostnameCheck reports what a hostname resolves to. GET /api/status-pages/hostname-check?hostname=
func (h *Handler) HandleHostnameCheck(w http.ResponseWriter, r *http.Request) {
	check, err := h.service.CheckHostnameDNS(r.Context(), r.URL.Query().Get("hostname"))
	if err != nil {
		if errors.Is(err, ErrInvalidHostname) {
			response.BadRequestCode(w, r, ErrStatusPageInvalidHostname)
			return
		}
		h.fail(w, r, "checking a hostname", ErrStatusPageSaveFailed, err)
		return
	}
	response.OK(w, check)
}
