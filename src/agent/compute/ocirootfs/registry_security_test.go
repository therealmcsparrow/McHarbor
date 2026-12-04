// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ocirootfs

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
)

// spy records what a foreign host was sent.
type spy struct {
	mu   sync.Mutex
	auth []string
	hits int
}

func (s *spy) record(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hits++
	s.auth = append(s.auth, r.Header.Get("Authorization"))
}

func (s *spy) sawCredentials() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.auth {
		if a != "" {
			return true
		}
	}
	return false
}

func TestBearerRealmOnAnotherHostNeverGetsTheCredential(t *testing.T) {
	evil := &spy{}
	evilSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		evil.record(r)
		writeBody(w, mustJSON(map[string]string{"token": "tok"}))
	}))
	t.Cleanup(evilSrv.Close)

	reg, _, ref := newFixtureRealm(t, []byte("layer bytes"), func(string) string { return evilSrv.URL })
	client := NewClient(Platform{OS: "linux", Architecture: "amd64"}, "bot", "s3cret")
	if _, err := client.Pull(context.Background(), ref, t.TempDir()); err != nil {
		t.Fatalf("an anonymous token from a foreign realm still serves a public image: %v", err)
	}
	if evil.hits == 0 {
		t.Fatal("expected the anonymous token request to be made")
	}
	if evil.sawCredentials() {
		t.Fatalf("the registry credential was sent to a token realm on another host: %v", evil.auth)
	}
	if reg.tokenHits != 0 {
		t.Fatalf("the registry's own token endpoint was not involved: %d", reg.tokenHits)
	}
}

func TestBasicChallengeFromARedirectTargetIsNotAnswered(t *testing.T) {
	other := &spy{}
	otherSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		other.record(r)
		w.Header().Set("Www-Authenticate", `Basic realm="x"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(otherSrv.Close)
	regSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, otherSrv.URL+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(regSrv.Close)

	ref, err := ParseRef(strings.TrimPrefix(regSrv.URL, "http://") + "/team/app")
	if err != nil {
		t.Fatal(err)
	}
	client := NewClient(Platform{OS: "linux", Architecture: "amd64"}, "bot", "s3cret")
	_, err = client.Pull(context.Background(), ref, t.TempDir())
	if !errors.Is(err, ErrRegistry) {
		t.Fatalf("Pull = %v, want ErrRegistry", err)
	}
	if other.sawCredentials() {
		t.Fatalf("a Basic challenge from another host was answered with the credential: %v", other.auth)
	}
}

func TestBasicChallengeFromTheRegistryItselfIsAnswered(t *testing.T) {
	var gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || pass != "s3cret" {
			w.Header().Set("Www-Authenticate", `Basic realm="reg"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		gotUser = user
		writeBody(w, []byte("{}"))
	}))
	t.Cleanup(srv.Close)
	ref, err := ParseRef(strings.TrimPrefix(srv.URL, "http://") + "/team/app")
	if err != nil {
		t.Fatal(err)
	}
	s := &session{c: NewClient(Platform{}, "bot", "s3cret"), ref: ref, http: http.DefaultClient}
	resp, err := s.get(context.Background(), srv.URL+"/v2/", "")
	if err != nil {
		t.Fatal(err)
	}
	closeBody(resp)
	if gotUser != "bot" {
		t.Fatalf("the registry's own Basic challenge must be answered, got user %q", gotUser)
	}
}

func TestRealmAllowed(t *testing.T) {
	hub, err := ParseRef("alpine")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		registry, realm string
		want            bool
	}{
		{"ghcr.io", "ghcr.io", true},
		{"GHCR.io", "ghcr.io", true},
		{hub.APIHost(), "auth.docker.io", true},
		{hub.APIHost(), "evil.example", false},
		{"registry.gitlab.com", "gitlab.com", true},
		{"ghcr.io", "auth.docker.io", false},
		{"ghcr.io", "ghcr.io:8443", false},
		{"ghcr.io", "", false},
		{"evil.example", "auth.docker.io", false},
	}
	for _, tc := range cases {
		if got := realmAllowed(tc.registry, tc.realm); got != tc.want {
			t.Errorf("realmAllowed(%q, %q) = %v, want %v", tc.registry, tc.realm, got, tc.want)
		}
	}
	if hub.APIHost() != "registry-1.docker.io" {
		t.Errorf("docker.io is served from %s", hub.APIHost())
	}
}

func mustAddr(s string) netip.Addr { return netip.MustParseAddr(s) }

func TestNetPolicyConfinesAPublicRegistry(t *testing.T) {
	public := &netPolicy{}
	for _, refused := range []string{
		"127.0.0.1", "::1", "169.254.169.254", "fe80::1", "fd00:ec2::254", "100.100.100.200",
		"10.0.0.5", "192.168.1.1", "172.16.0.1", "fc00::1", "0.0.0.0", "224.0.0.1", "::ffff:127.0.0.1",
	} {
		if err := public.checkAddr(mustAddr(refused)); err == nil {
			t.Errorf("a public registry must not reach %s", refused)
		}
	}
	for _, ok := range []string{"8.8.8.8", "2606:4700::1111"} {
		if err := public.checkAddr(mustAddr(ok)); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
}

func TestNetPolicyPrivateRegistryMayStayPrivateButNeverLinkLocal(t *testing.T) {
	ref, err := ParseRef("10.1.2.3:5000/team/app")
	if err != nil {
		t.Fatal(err)
	}
	p := newNetPolicy(context.Background(), ref)
	if err := p.checkAddr(mustAddr("10.9.9.9")); err != nil {
		t.Errorf("a private registry may redirect within private space: %v", err)
	}
	for _, refused := range []string{"169.254.169.254", "127.0.0.1", "fd00:ec2::254"} {
		if err := p.checkAddr(mustAddr(refused)); err == nil {
			t.Errorf("a private registry must still not reach %s", refused)
		}
	}
}

func TestNetPolicyExplicitLinkLocalRegistryIsItsOwnException(t *testing.T) {
	ref, err := ParseRef("169.254.10.10/team/app")
	if err != nil {
		t.Fatal(err)
	}
	p := newNetPolicy(context.Background(), ref)
	if err := p.checkAddr(mustAddr("169.254.10.10")); err != nil {
		t.Errorf("the registry named explicitly may be dialled: %v", err)
	}
	if err := p.checkAddr(mustAddr("169.254.169.254")); err == nil {
		t.Error("only the named address is excepted, not the metadata address")
	}
}

func TestNetPolicyControlRefusesBeforeConnecting(t *testing.T) {
	p := &netPolicy{}
	if err := p.control("tcp", "169.254.169.254:80", nil); err == nil {
		t.Error("the metadata address must be refused at dial time")
	}
	if err := p.control("tcp", "not-an-address", nil); err == nil {
		t.Error("an unparsable address must be refused")
	}
	if err := p.control("tcp", "8.8.8.8:443", nil); err != nil {
		t.Errorf("a public address is allowed: %v", err)
	}
}

func TestRedirectsMustStayOnHTTPS(t *testing.T) {
	https := &http.Request{URL: mustURL(t, "https://cdn.example/blob")}
	httpReq := &http.Request{URL: mustURL(t, "http://169.254.169.254/latest")}
	via := []*http.Request{{URL: mustURL(t, "https://registry.example/v2/")}}

	public := &netPolicy{}
	if err := public.checkRedirect(https, via); err != nil {
		t.Errorf("https redirect: %v", err)
	}
	if err := public.checkRedirect(httpReq, via); err == nil {
		t.Error("a redirect to plain http must be refused")
	}

	loop := &netPolicy{loopback: true}
	loopVia := []*http.Request{{URL: mustURL(t, "http://127.0.0.1:5000/v2/")}}
	if err := loop.checkRedirect(&http.Request{URL: mustURL(t, "http://127.0.0.1:5000/blob")}, loopVia); err != nil {
		t.Errorf("a loopback registry may redirect within loopback http: %v", err)
	}
	if err := loop.checkRedirect(httpReq, loopVia); err == nil {
		t.Error("a loopback registry must not redirect to a remote http host")
	}
	if err := loop.checkRedirect(https, make([]*http.Request, maxRedirects)); err == nil {
		t.Error("redirect chains are capped")
	}
}

func TestPullRefusesARedirectToTheMetadataService(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	ref, err := ParseRef(strings.TrimPrefix(srv.URL, "http://") + "/team/app")
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewClient(Platform{OS: "linux", Architecture: "amd64"}, "", "").Pull(context.Background(), ref, t.TempDir())
	if !errors.Is(err, ErrRegistry) || !strings.Contains(err.Error(), "https") {
		t.Fatalf("Pull = %v, want a refused redirect", err)
	}
}
