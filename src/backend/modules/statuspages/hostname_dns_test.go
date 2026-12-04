// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
)

type fakeResolver struct {
	addrs []netip.Addr
	err   error
	asked []string
}

func (f *fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	f.asked = append(f.asked, host)
	return f.addrs, f.err
}

func TestCheckHostnameDNSClassifiesTheAnswer(t *testing.T) {
	localAddrs = func() []netip.Addr { return []netip.Addr{netip.MustParseAddr("203.0.113.9")} }
	cases := map[string]struct {
		res    *fakeResolver
		status string
		here   bool
	}{
		"public":    {&fakeResolver{addrs: []netip.Addr{netip.MustParseAddr("198.51.100.4")}}, DNSResolved, false},
		"this host": {&fakeResolver{addrs: []netip.Addr{netip.MustParseAddr("203.0.113.9")}}, DNSResolved, true},
		"private":   {&fakeResolver{addrs: []netip.Addr{netip.MustParseAddr("10.0.0.5")}}, DNSPrivate, false},
		"nxdomain":  {&fakeResolver{err: &net.DNSError{IsNotFound: true}}, DNSUnresolved, false},
		"empty":     {&fakeResolver{}, DNSUnresolved, false},
		"resolver":  {&fakeResolver{err: errors.New("timeout")}, DNSUnknown, false},
	}
	for name, c := range cases {
		svc := &Service{dns: c.res}
		out, err := svc.CheckHostnameDNS(context.Background(), "Status.Example.com.")
		if err != nil || out.Status != c.status || out.PointsHere != c.here {
			t.Fatalf("%s: %+v %v", name, out, err)
		}
		if len(c.res.asked) != 1 || c.res.asked[0] != "status.example.com" {
			t.Fatalf("%s: asked %v", name, c.res.asked)
		}
	}
}

func TestCheckHostnameDNSNeverResolvesAnInvalidName(t *testing.T) {
	res := &fakeResolver{}
	svc := &Service{dns: res}
	for _, h := range []string{"10.0.0.1", "localhost", "a b.example.com", "http://x.example.com"} {
		if _, err := svc.CheckHostnameDNS(context.Background(), h); !errors.Is(err, ErrInvalidHostname) {
			t.Fatalf("%q: %v", h, err)
		}
	}
	if len(res.asked) != 0 {
		t.Fatal("an invalid name must not reach the resolver")
	}
}
