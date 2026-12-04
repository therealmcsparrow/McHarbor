// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package router

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
)

// TestNodeStatePhaseGatesEveryAPIRouteBeforeAuth checks a PhaseNodeState gate (the cluster
// module's standby gate) runs on public, protected and plugin routes alike, before the
// session: it refuses a protected route without the request reaching authentication. The
// gate used to be hard-wired as middleware.Standby() in the same position.
func TestNodeStatePhaseGatesEveryAPIRouteBeforeAuth(t *testing.T) {
	app := minimalAppDeps(t)
	var seen []string
	if err := app.UseProtected(ProtectedGate{Name: "standby", Phase: PhaseNodeState, Middleware: func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			seen = append(seen, r.URL.Path)
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			next.ServeHTTP(w, r)
		})
	}}); err != nil {
		t.Fatal(err)
	}
	app.RegisterPublicRoutes(func(r *apispec.Router) {
		r.Get("/ping", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }, apispec.Exempt("probe: test"))
	})
	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Post("/thing", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }, apispec.Exempt("self-service: test"))
	})
	app.PluginRoutes = NewPluginRouter(app.Logger)
	app.PluginRoutes.Set("p", []PluginRoute{{Method: http.MethodGet, Pattern: "/p/x", AuthClass: PluginAuthPublic,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })}})
	h := New(app)

	if code := serveChainOrderMethod(h, http.MethodGet, "/api/ping"); code != http.StatusOK {
		t.Fatalf("public GET: %d", code)
	}
	if code := serveChainOrderMethod(h, http.MethodPost, "/api/thing"); code != http.StatusServiceUnavailable {
		t.Fatalf("protected POST reached past the node-state gate: %d (a 401 means auth ran first)", code)
	}
	if code := serveChainOrderMethod(h, http.MethodGet, "/api/p/x"); code != http.StatusOK {
		t.Fatalf("plugin GET: %d", code)
	}
	if want := []string{"/api/ping", "/api/thing", "/api/p/x"}; !slices.Equal(seen, want) {
		t.Fatalf("gate saw %v, want %v", seen, want)
	}
	if got := chainNames(protectedChain(app, false)); slices.Contains(got, "standby") {
		t.Fatalf("a node-state gate leaked into the protected chain: %v", got)
	}
}

func serveChainOrderMethod(h http.Handler, method, path string) int {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec.Code
}
