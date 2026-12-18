// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginhostnames

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/hostnames"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

type seenCall struct {
	method, path, env, hostname, user string
	body                              map[string]any
}

// fakeRouter answers like two plugins' hostname routes and records what reached it.
type fakeRouter struct {
	t      *testing.T
	mu     sync.Mutex
	calls  []seenCall
	refuse string
	reply  string
}

func (f *fakeRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	call := seenCall{method: r.Method, path: r.URL.Path, env: r.URL.Query().Get("env"), hostname: r.URL.Query().Get("hostname")}
	if u := auth.UserFromContext(r.Context()); u != nil {
		call.user = u.ID
	}
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		f.t.Errorf("reading the body: %v", err)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &call.body); err != nil {
			f.t.Errorf("decoding the body: %v", err)
		}
	}
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()
	if f.refuse != "" {
		w.WriteHeader(http.StatusForbidden)
		f.write(w, `{"success":false,"error":"`+f.refuse+`"}`)
		return
	}
	reply := f.reply
	if reply == "" {
		reply = `{"hostname":"` + call.hostname + `","status":"active"}`
	}
	f.write(w, `{"success":true,"data":`+reply+`}`)
}

func (f *fakeRouter) write(w http.ResponseWriter, body string) {
	if _, err := w.Write([]byte(body)); err != nil {
		f.t.Errorf("writing the reply: %v", err)
	}
}

func (f *fakeRouter) last() seenCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[len(f.calls)-1]
}

func twoProviders() *plugincaps.Registry {
	reg := plugincaps.NewRegistry()
	for _, slug := range []string{"zeta-proxy", "alpha-proxy"} {
		prefix := "/api/" + strings.TrimSuffix(slug, "-proxy") + "/hostnames"
		reg.Set(slug, []plugincaps.Capability{{
			Kind:   plugincaps.KindHostnameProvider,
			Routes: map[string]string{"request": prefix, "status": prefix, "release": prefix},
		}})
	}
	return reg
}

func ctxAs(id string) context.Context {
	return context.WithValue(context.Background(), auth.UserContextKey, &auth.User{ID: id})
}

func TestProvidersListsEveryDeclaringPluginSorted(t *testing.T) {
	c := New(&fakeRouter{t: t}, twoProviders().HostnameProviders)
	got := c.Providers()
	if len(got) != 2 || got[0].Plugin != "alpha-proxy" || got[1].Plugin != "zeta-proxy" {
		t.Fatalf("providers = %+v, want both declared plugins sorted", got)
	}
}

func TestRequestReachesTheChosenProviderAsTheNamedUser(t *testing.T) {
	r := &fakeRouter{t: t}
	c := New(r, twoProviders().HostnameProviders)
	l, err := c.Request(context.Background(), "owner-1", "zeta-proxy", "env-1", "pr-7.example.com", hostnames.Upstream{Target: "web", Port: 8080})
	if err != nil {
		t.Fatal(err)
	}
	got := r.last()
	if got.method != http.MethodPost || got.path != "/api/zeta/hostnames" || got.env != "env-1" || got.user != "owner-1" {
		t.Fatalf("call = %+v", got)
	}
	up, _ := got.body["upstream"].(map[string]any)
	if got.body["hostname"] != "pr-7.example.com" || up["target"] != "web" || up["port"] != float64(8080) {
		t.Fatalf("body = %+v", got.body)
	}
	if l.Plugin != "zeta-proxy" || l.URL != "https://pr-7.example.com" || l.Status != hostnames.StatusActive {
		t.Fatalf("lease = %+v", l)
	}
}

func TestRequestUsesTheURLTheProviderAnswersWith(t *testing.T) {
	r := &fakeRouter{t: t, reply: `{"hostname":"pr-7.example.com","url":"https://tunnel.example.net/pr-7","status":"pending"}`}
	c := New(r, twoProviders().HostnameProviders)
	l, err := c.Request(context.Background(), "u", "alpha-proxy", "e", "pr-7.example.com", hostnames.Upstream{Target: "web", Port: 80})
	if err != nil {
		t.Fatal(err)
	}
	if l.URL != "https://tunnel.example.net/pr-7" || l.Status != hostnames.StatusPending {
		t.Fatalf("lease = %+v", l)
	}
}

func TestUnknownProviderIsUnavailableAndNothingIsCalled(t *testing.T) {
	r := &fakeRouter{t: t}
	c := New(r, twoProviders().HostnameProviders)
	_, err := c.Request(context.Background(), "u", "gone-proxy", "e", "h.example.com", hostnames.Upstream{Target: "web", Port: 80})
	if !errors.Is(err, hostnames.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if err := c.Release(context.Background(), "u", hostnames.Lease{Plugin: "gone-proxy", Hostname: "h.example.com"}); !errors.Is(err, hostnames.ErrUnavailable) {
		t.Fatalf("release err = %v, want ErrUnavailable", err)
	}
	if len(r.calls) != 0 {
		t.Fatalf("%d calls reached the router", len(r.calls))
	}
}

func TestRefusalCarriesTheProvidersOwnMessage(t *testing.T) {
	c := New(&fakeRouter{t: t, refuse: "route conflicts with an existing host"}, twoProviders().HostnameProviders)
	_, err := c.Request(context.Background(), "u", "alpha-proxy", "e", "h.example.com", hostnames.Upstream{Target: "web", Port: 80})
	var re *hostnames.RefusalError
	if !errors.As(err, &re) || !strings.Contains(re.Message, "route conflicts") {
		t.Fatalf("err = %v, want the provider's refusal", err)
	}
}

func TestStatusAndReleaseUseTheHoldingPluginAndEnvironment(t *testing.T) {
	r := &fakeRouter{t: t}
	c := New(r, twoProviders().HostnameProviders)
	held := hostnames.Lease{Plugin: "zeta-proxy", EnvironmentID: "env-9", Hostname: "pr-1.example.com"}
	if _, err := c.Status(ctxAs("owner-2"), "owner-2", held); err != nil {
		t.Fatal(err)
	}
	if got := r.last(); got.method != http.MethodGet || got.env != "env-9" || got.hostname != "pr-1.example.com" || got.path != "/api/zeta/hostnames" {
		t.Fatalf("status call = %+v", got)
	}
	if err := c.Release(context.Background(), "owner-2", held); err != nil {
		t.Fatal(err)
	}
	if got := r.last(); got.method != http.MethodDelete || got.env != "env-9" || got.hostname != "pr-1.example.com" || got.user != "owner-2" {
		t.Fatalf("release call = %+v", got)
	}
}

func TestACallWithoutAUserIsRefused(t *testing.T) {
	r := &fakeRouter{t: t}
	c := New(r, twoProviders().HostnameProviders)
	if err := c.Release(context.Background(), "", hostnames.Lease{Plugin: "zeta-proxy", Hostname: "h.example.com"}); err == nil {
		t.Fatal("a release with no operator was served")
	}
	if len(r.calls) != 0 {
		t.Fatal("the router was reached with no identity")
	}
}
