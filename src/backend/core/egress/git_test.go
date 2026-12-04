// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package egress

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/storage/memory"
)

type gitStubResolver map[string][]string

func (s gitStubResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	var out []netip.Addr
	for _, a := range s[host] {
		out = append(out, netip.MustParseAddr(a))
	}
	return out, nil
}

func policyOf(t *testing.T, ctx context.Context) Policy {
	t.Helper()
	pol, ok := ctx.Value(gitPolicyKey{}).(Policy)
	if !ok {
		t.Fatal("no policy on the context")
	}
	return pol
}

func TestGitPolicyRefusesLoopbackLinkLocalAndMetadataHosts(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "[::1]", "169.254.169.254", "100.100.100.200", "evil.example"} {
		resolver := gitStubResolver{"evil.example": {"169.254.169.254"}}
		_, err := withGitPolicy(context.Background(), "http://"+host+"/r.git", resolver, "")
		if !errors.Is(err, ErrDestinationRefused) {
			t.Errorf("%s: err = %v, want a refusal", host, err)
		}
	}
}

func TestGitPolicyAllowsPrivateOnlyWhenTheRepoHostIsPrivate(t *testing.T) {
	resolver := gitStubResolver{"git.lan": {"10.0.0.5"}, "git.pub": {"93.184.216.34"}}
	lan, err := withGitPolicy(context.Background(), "https://git.lan/r.git", resolver, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckIP(netip.MustParseAddr("192.168.1.9"), policyOf(t, lan)); err != nil {
		t.Errorf("private repo host: a private address was refused: %v", err)
	}
	if err := CheckIP(netip.MustParseAddr("169.254.169.254"), policyOf(t, lan)); err == nil {
		t.Error("private repo host: metadata must stay refused")
	}
	pub, err := withGitPolicy(context.Background(), "https://git.pub/r.git", resolver, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckIP(netip.MustParseAddr("192.168.1.9"), policyOf(t, pub)); err == nil {
		t.Error("public repo host: a private address was allowed")
	}
}

func TestGitPolicyAllowListIsExplicit(t *testing.T) {
	resolver := gitStubResolver{"git.local": {"127.0.0.1"}}
	ctx, err := withGitPolicy(context.Background(), "http://git.local/r.git", resolver, "git.local, 10.9.0.0/16")
	if err != nil {
		t.Fatalf("an allow-listed loopback host was refused: %v", err)
	}
	if err := CheckIP(netip.MustParseAddr("127.0.0.1"), policyOf(t, ctx)); err != nil {
		t.Errorf("allow-listed address refused: %v", err)
	}
}

func TestGitFetchRefusesARedirectToMetadata(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	ctx, err := WithGitPolicyWithAllow(context.Background(), srv.URL+"/r.git", strings.Split(host, ":")[0])
	if err != nil {
		t.Fatal(err)
	}
	remote := gogit.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: "origin", URLs: []string{srv.URL + "/r.git"}})
	_, err = remote.ListContext(ctx, &gogit.ListOptions{})
	if err == nil || !strings.Contains(err.Error(), "egress: destination is not an allowed address") {
		t.Fatalf("err = %v, want the redirect to metadata refused at dial time", err)
	}
}

func TestGitFetchWithoutPolicyIsUnrestricted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }))
	defer srv.Close()
	if _, err := withGitPolicy(context.Background(), srv.URL, gitStubResolver{}, ""); err == nil {
		t.Fatal("a loopback repository without an allow list must be refused by the policy")
	}
	remote := gogit.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: "origin", URLs: []string{srv.URL + "/r.git"}})
	_, err := remote.ListContext(context.Background(), &gogit.ListOptions{})
	if err != nil && strings.Contains(err.Error(), "egress:") {
		t.Fatalf("an unguarded caller was refused: %v", err)
	}
}
