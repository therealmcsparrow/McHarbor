// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package statuspages

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeProvider struct {
	available bool
	requested []string
	released  []string
	fail      error
}

func (f *fakeProvider) Available() bool { return f.available }

func (f *fakeProvider) Request(_ context.Context, hostname string) (HostnameState, error) {
	if f.fail != nil {
		return HostnameState{}, f.fail
	}
	f.requested = append(f.requested, hostname)
	return HostnameState{Plugin: "p", EnvironmentID: "env-1", Status: HostnamePending}, nil
}

func (f *fakeProvider) Status(_ context.Context, held HostnameState, _ string) (HostnameState, error) {
	held.Status = HostnameActive
	return held, nil
}

func (f *fakeProvider) Release(_ context.Context, _ HostnameState, hostname string) error {
	f.released = append(f.released, hostname)
	return nil
}

func gateFixture(t *testing.T) (*Service, *fakeProvider, http.Handler) {
	t.Helper()
	svc, _ := newTestService(t)
	fp := &fakeProvider{available: true}
	svc.SetHostnameProvider(fp, nil)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	notFound := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }
	return svc, fp, svc.HostGate(notFound)(next)
}

func mustCreate(t *testing.T, svc *Service, slug string, published bool) *Page {
	t.Helper()
	p, err := svc.Create(context.Background(), input(slug, published), "x", "u1")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func serve(h http.Handler, host, target string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Host = host
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestValidHostnameRefusesWhatIsNotAnFQDN(t *testing.T) {
	for _, h := range []string{"", "localhost", "10.0.0.1", "a.b", "-x.example.com", "x.example.com:8080", "*.example.com", "ex ample.com", "a.example.c0m"} {
		if ValidHostname(h) {
			t.Errorf("%q must be refused", h)
		}
	}
	if !ValidHostname("status.example.com") {
		t.Error("a plain FQDN must pass")
	}
}

func TestHostGateServesOnlyPublishedPages(t *testing.T) {
	svc, _, h := gateFixture(t)
	ctx := context.Background()
	live, err := svc.Create(ctx, input("live", true), "a", "u1")
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := svc.Create(ctx, input("hidden", false), "a", "u1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetHostname(ctx, live.ID, "Status.Example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetHostname(ctx, hidden.ID, "draft.example.com"); err != nil {
		t.Fatal(err)
	}

	if rec := serve(h, "status.example.com:443", "/", nil); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/status/live" {
		t.Fatalf("root must redirect to the page, got %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := serve(h, "status.example.com", "/api/public/status/live", nil); rec.Code != http.StatusTeapot {
		t.Fatalf("the page data route must pass through, got %d", rec.Code)
	}
	if rec := serve(h, "status.example.com", "/assets/app.js", nil); rec.Code != http.StatusTeapot {
		t.Fatalf("static files must pass through, got %d", rec.Code)
	}
	for _, p := range []string{"/", "/status/hidden", "/api/public/status/hidden"} {
		if rec := serve(h, "draft.example.com", p, nil); rec.Code != http.StatusNotFound {
			t.Fatalf("unpublished page on %s must be a 404, got %d", p, rec.Code)
		}
	}
	if rec := serve(h, "other.example.org", "/login", nil); rec.Code != http.StatusTeapot {
		t.Fatalf("an unbound host must behave normally, got %d", rec.Code)
	}
}

func TestHostGateExposesNothingElse(t *testing.T) {
	svc, _, h := gateFixture(t)
	ctx := context.Background()
	p := mustCreate(t, svc, "live", true)
	if _, err := svc.SetHostname(ctx, p.ID, "status.example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, input("other", true), "a", "u1"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/login", "/api/auth/login", "/api/containers", "/api/openapi.json", "/status/other.js", "/api/public/status/other", "/status/other", "/api/../login", "/settings"} {
		if rec := serve(h, "status.example.com", path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s on a bound host must be a 404, got %d", path, rec.Code)
		}
	}
	post := httptest.NewRequest(http.MethodPost, "/api/public/status/live", nil)
	post.Host = "status.example.com"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, post)
	if rec.Code != http.StatusNotFound {
		t.Errorf("a write on a bound host must be a 404, got %d", rec.Code)
	}
	if rec := serve(h, "app.example.com", "/login", map[string]string{"X-Forwarded-Host": "status.example.com"}); rec.Code != http.StatusTeapot {
		t.Errorf("X-Forwarded-Host must never select a page, got %d", rec.Code)
	}
}

func TestUnpublishingTakesEffectAtOnce(t *testing.T) {
	svc, _, h := gateFixture(t)
	ctx := context.Background()
	p := mustCreate(t, svc, "live", true)
	if _, err := svc.SetHostname(ctx, p.ID, "status.example.com"); err != nil {
		t.Fatal(err)
	}
	if rec := serve(h, "status.example.com", "/status/live", nil); rec.Code != http.StatusTeapot {
		t.Fatalf("published page passes, got %d", rec.Code)
	}
	if _, err := svc.SetPublished(ctx, p.ID, false); err != nil {
		t.Fatal(err)
	}
	if rec := serve(h, "status.example.com", "/status/live", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("withdrawn page must be a 404 at once, got %d", rec.Code)
	}
}

func TestSetHostnameRules(t *testing.T) {
	svc, fp, _ := gateFixture(t)
	ctx := context.Background()
	a := mustCreate(t, svc, "a", true)
	b := mustCreate(t, svc, "b", true)
	if _, err := svc.SetHostname(ctx, a.ID, "not a host"); !errors.Is(err, ErrInvalidHostname) {
		t.Fatalf("want ErrInvalidHostname, got %v", err)
	}
	if _, err := svc.SetHostname(ctx, a.ID, "status.example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetHostname(ctx, b.ID, "status.example.com"); !errors.Is(err, ErrHostnameTaken) {
		t.Fatalf("want ErrHostnameTaken, got %v", err)
	}
	if _, err := svc.SetHostname(ctx, a.ID, "other.example.com"); err != nil {
		t.Fatal(err)
	}
	if len(fp.released) != 1 || fp.released[0] != "status.example.com" {
		t.Fatalf("changing the hostname must release the old one, released %v", fp.released)
	}
	fp.available = false
	if _, err := svc.SetHostname(ctx, b.ID, "new.example.com"); !errors.Is(err, ErrHostnameUnavailable) {
		t.Fatalf("want ErrHostnameUnavailable without a provider, got %v", err)
	}
	fp.available, fp.fail = true, &ProviderError{Message: "refused"}
	var pe *ProviderError
	if _, err := svc.SetHostname(ctx, b.ID, "new.example.com"); !errors.As(err, &pe) {
		t.Fatalf("a provider refusal must reach the caller, got %v", err)
	}
	got, err := svc.store.Get(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CustomHostname != "" {
		t.Fatal("a refused request must not store a hostname")
	}
}

func TestRemovalReleasesTheHostname(t *testing.T) {
	svc, fp, _ := gateFixture(t)
	ctx := context.Background()
	a := mustCreate(t, svc, "a", true)
	b := mustCreate(t, svc, "b", true)
	for _, p := range []*Page{a, b} {
		if _, err := svc.SetHostname(ctx, p.ID, p.Slug+".example.com"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.ClearHostname(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Delete(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if len(fp.released) != 2 || fp.released[0] != "a.example.com" || fp.released[1] != "b.example.com" {
		t.Fatalf("clear and delete must each release, got %v", fp.released)
	}
	got, err := svc.store.Get(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CustomHostname != "" || got.HostnameStatus != "" {
		t.Fatalf("clear must drop the binding, got %+v", got)
	}
}

func TestRefreshHostnameStoresStatus(t *testing.T) {
	svc, _, _ := gateFixture(t)
	ctx := context.Background()
	a := mustCreate(t, svc, "a", true)
	if _, err := svc.SetHostname(ctx, a.ID, "a.example.com"); err != nil {
		t.Fatal(err)
	}
	p, err := svc.RefreshHostname(ctx, a.ID)
	if err != nil || p.HostnameStatus != HostnameActive {
		t.Fatalf("want active, got %+v %v", p, err)
	}
}
