// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package egress

import (
	"context"
	"errors"
	"net/netip"
	"testing"

	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
)

type pinnedStub struct{}

func (pinnedStub) Name() string         { return "stub" }
func (pinnedStub) String() string       { return "stub" }
func (pinnedStub) PinnedHostKeys() bool { return true }

// TestSSHGitHostUsesTheGitPolicy: SSH hosts get the same rule as HTTP Git hosts.
func TestSSHGitHostUsesTheGitPolicy(t *testing.T) {
	resolver := gitStubResolver{
		"evil.example":  {"169.254.169.254"},
		"mixed.example": {"93.184.216.34", "10.0.0.5"},
		"git.lan":       {"10.0.0.5"},
		"git.pub":       {"93.184.216.34"},
	}
	for _, host := range []string{"169.254.169.254", "127.0.0.1", "evil.example", "fe80::1"} {
		if _, err := resolveGitHost(context.Background(), host, resolver, ""); !errors.Is(err, ErrDestinationRefused) {
			t.Errorf("%s: err = %v, want a refusal", host, err)
		}
	}
	for _, host := range []string{"git.lan", "git.pub", "mixed.example"} {
		if _, err := resolveGitHost(context.Background(), host, resolver, ""); err != nil {
			t.Errorf("%s: err = %v, want allowed", host, err)
		}
	}
	if _, err := resolveGitHost(context.Background(), "127.0.0.1", resolver, "127.0.0.1"); err != nil {
		t.Errorf("an allow-listed loopback host was refused: %v", err)
	}
	for _, u := range []string{"ssh://git@evil.example/r.git", "git@evil.example:r.git"} {
		if _, err := withGitPolicy(context.Background(), u, resolver, ""); !errors.Is(err, ErrDestinationRefused) {
			t.Errorf("withGitPolicy(%s): err = %v, want a refusal", u, err)
		}
	}
}

// TestGuardedSSHDialsTheCheckedAddress: the endpoint go-git dials is the literal the policy
// checked, so a name that rebinds after the check is never resolved again; unpinned auth and
// proxies are refused before any lookup.
func TestGuardedSSHDialsTheCheckedAddress(t *testing.T) {
	lookups := 0
	g := guardedSSH{resolve: func(ctx context.Context, host string) ([]netip.Addr, error) {
		lookups++
		return resolveGitHost(ctx, host, gitStubResolver{"git.pub": {"93.184.216.34"}, "evil.example": {"169.254.169.254"}}, "")
	}}
	ep, err := transport.NewEndpoint("git@git.pub:team/app.git")
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := g.pin(ep, pinnedStub{})
	if err != nil || pinned.Host != "93.184.216.34" || ep.Host != "git.pub" {
		t.Fatalf("pin = %+v, %v; want the checked literal on a copy", pinned, err)
	}
	evil, err := transport.NewEndpoint("ssh://git@evil.example/r.git")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.pin(evil, pinnedStub{}); !errors.Is(err, ErrDestinationRefused) {
		t.Fatalf("metadata host: err = %v, want a refusal", err)
	}
	before := lookups
	for name, auth := range map[string]transport.AuthMethod{"nil": nil, "basic": &githttp.BasicAuth{Username: "u", Password: "p"}} {
		if _, err := g.pin(ep, auth); !errors.Is(err, ErrSSHNotPinned) {
			t.Fatalf("%s auth: err = %v, want ErrSSHNotPinned", name, err)
		}
	}
	proxied := *ep
	proxied.Proxy.URL = "socks5://proxy:1080"
	if _, err := g.pin(&proxied, pinnedStub{}); !errors.Is(err, ErrDestinationRefused) {
		t.Fatalf("proxied endpoint: err = %v, want a refusal", err)
	}
	if lookups != before {
		t.Fatal("a refused session still resolved the host")
	}
}
