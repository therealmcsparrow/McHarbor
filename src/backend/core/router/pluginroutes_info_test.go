// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestPluginRouteInfoReachesTheProtectedChain checks a gate on the plugin-route chain can
// read which plugin route is being served and the permission its manifest declared for it,
// which is how a module-owned gate (approvals) tells a plugin action from any other request.
func TestPluginRouteInfoReachesTheProtectedChain(t *testing.T) {
	var got PluginRouteInfo
	var seen bool
	probe := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got, seen = PluginRouteFrom(r.Context())
			next.ServeHTTP(w, r)
		})
	}
	p := NewPluginRouter(nil)
	p.SetChains(nil, nil, probe)
	p.Set("addon-x", []PluginRoute{{
		Method: http.MethodPost, Pattern: "/x/things/{id}/delete", AuthClass: PluginAuthProtected,
		Permission: "x.things.delete",
		Handler:    http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }),
	}})

	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/x/things/7/delete", nil))

	if rec.Code != http.StatusNoContent || !seen {
		t.Fatalf("status %d, info seen %v", rec.Code, seen)
	}
	want := PluginRouteInfo{Origin: "addon-x", Method: http.MethodPost, Pattern: "/x/things/{id}/delete", Permission: "x.things.delete"}
	if got != want {
		t.Fatalf("info = %+v, want %+v", got, want)
	}
	if _, ok := PluginRouteFrom(httptest.NewRequest(http.MethodGet, "/", nil).Context()); ok {
		t.Fatal("a request that is not a plugin route carries plugin route info")
	}
}
