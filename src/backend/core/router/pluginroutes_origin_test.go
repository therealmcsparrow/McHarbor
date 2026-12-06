// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package router

import (
	"net/http"
	"testing"
)

// TestOriginOfNamesThePluginThatActuallyServesAPath: the answer is the plugin the live table
// dispatches to, so a pattern two plugins claim belongs to the one registered first, a path no
// route matches has no owner, and an empty or nil router owns nothing.
func TestOriginOfNamesThePluginThatActuallyServesAPath(t *testing.T) {
	var nilRouter *PluginRouter
	if _, ok := nilRouter.OriginOf(http.MethodGet, "/x/list"); ok {
		t.Fatal("a nil router claimed a route")
	}
	p := NewPluginRouter(nil)
	if _, ok := p.OriginOf(http.MethodGet, "/x/list"); ok {
		t.Fatal("an empty router claimed a route")
	}
	h := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	p.Set("addon-first", []PluginRoute{{Method: http.MethodGet, Pattern: "/x/list", Handler: h}})
	p.Set("addon-x", []PluginRoute{
		{Method: http.MethodGet, Pattern: "/x/list", Handler: h},
		{Method: http.MethodPost, Pattern: "/x/{id}/stop", Handler: h},
	})
	cases := []struct {
		method, path, want string
		ok                 bool
	}{
		{http.MethodGet, "/x/list", "addon-first", true},
		{http.MethodPost, "/x/42/stop", "addon-x", true},
		{http.MethodGet, "/x/42/stop", "", false},
		{http.MethodGet, "/y/list", "", false},
	}
	for _, c := range cases {
		got, ok := p.OriginOf(c.method, c.path)
		if got != c.want || ok != c.ok {
			t.Fatalf("OriginOf(%s %s) = %q, %v; want %q, %v", c.method, c.path, got, ok, c.want, c.ok)
		}
	}
	p.Remove("addon-first")
	if got, _ := p.OriginOf(http.MethodGet, "/x/list"); got != "addon-x" {
		t.Fatalf("after the first owner left, OriginOf = %q, want addon-x", got)
	}
}
