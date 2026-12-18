// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"math/rand"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// caddyMatcher is the path matcher renderRoute writes for a route: none for an empty prefix, otherwise
// the prefix without its trailing slash and a `*`.
func caddyMatcher(r Route) string {
	if r.PathPrefix == "" {
		return ""
	}
	return strings.TrimRight(r.PathPrefix, "/") + "*"
}

// caddyRoute models how Caddy picks the handle block for a request. The blocks are in the order
// renderCaddyfile writes them; Caddy's adapter then stable-sorts them by matcher length, longest first, with
// no matcher last; the first block whose matcher matches serves the request. The path matcher decodes the
// path once, cleans it (doubled slashes merged, dot segments resolved, a trailing slash kept) and compares
// case-insensitively. ok is false when nothing matches or the path does not decode.
func caddyRoute(routes []Route, raw string) (Route, bool) {
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		return Route{}, false
	}
	p := strings.ToLower(cleanKeepSlash(decoded))
	order := append([]Route(nil), routes...)
	sort.SliceStable(order, func(i, j int) bool {
		if len(order[i].PathPrefix) != len(order[j].PathPrefix) {
			return len(order[i].PathPrefix) > len(order[j].PathPrefix)
		}
		return order[i].PathPrefix < order[j].PathPrefix
	})
	sort.SliceStable(order, func(i, j int) bool { return len(caddyMatcher(order[i])) > len(caddyMatcher(order[j])) })
	for _, r := range order {
		m := caddyMatcher(r)
		if m == "" || strings.HasPrefix(p, strings.ToLower(strings.TrimSuffix(m, "*"))) {
			return r, true
		}
	}
	return Route{}, false
}

func cleanKeepSlash(p string) string {
	if p == "" {
		return "/"
	}
	c := path.Clean("/" + strings.TrimLeft(p, "/"))
	if strings.HasSuffix(p, "/") && c != "/" {
		c += "/"
	}
	return c
}

var (
	reEngine    = regexp.MustCompile(`^SecRuleEngine (\S+)$`)
	reSetRoute  = regexp.MustCompile(`^SecAction "id:\d+,phase:1,pass,nolog,setvar:'tx\.mcharbor_route=([^']*)'"$`)
	reTagRoute  = regexp.MustCompile(`^SecRule REQUEST_FILENAME "@(beginsWith|contains) ([^"]*)" "id:\d+,phase:1,pass,nolog,((?:t:[A-Za-z]+,)*)setvar:'tx\.mcharbor_route=([^']*)'"$`)
	reModeRule  = regexp.MustCompile(`^SecRule TX:MCHARBOR_ROUTE "@streq ([^"]+)" "id:\d+,phase:1,pass,nolog,ctl:ruleEngine=(\S+)"$`)
	engineModes = map[string]WAFMode{"Off": WAFOff, "DetectionOnly": WAFDetect, "On": WAFBlock}
)

// corazaMode interprets the phase-1 route selection of one site's rendered directives for a
// REQUEST_FILENAME value and returns the rule engine mode the request ends up with. It refuses any
// directive or transformation it does not model, so the test cannot silently pass a new shape.
func corazaMode(t *testing.T, directives []string, filename string) WAFMode {
	t.Helper()
	mode, route := WAFOff, ""
	for _, d := range directives {
		switch {
		case reEngine.MatchString(d):
			mode = engineModes[reEngine.FindStringSubmatch(d)[1]]
		case reSetRoute.MatchString(d):
			route = reSetRoute.FindStringSubmatch(d)[1]
		case reTagRoute.MatchString(d):
			m := reTagRoute.FindStringSubmatch(d)
			v := filename
			for _, tr := range strings.Split(strings.TrimSuffix(m[3], ","), ",") {
				switch strings.TrimPrefix(tr, "t:") {
				case "", "none":
				case "lowercase":
					v = strings.ToLower(v)
				case "normalizePath":
					v = cleanKeepSlash(v)
				default:
					t.Fatalf("unmodelled transformation %q in %q", tr, d)
				}
			}
			if (m[1] == "beginsWith" && strings.HasPrefix(v, m[2])) || (m[1] == "contains" && strings.Contains(v, m[2])) {
				route = m[4]
			}
		case reModeRule.MatchString(d):
			m := reModeRule.FindStringSubmatch(d)
			if route == m[1] {
				mode = engineModes[m[2]]
			}
		case strings.HasPrefix(d, "SecRule REQUEST_FILENAME"), strings.HasPrefix(d, "SecAction \"id:1"):
			t.Fatalf("unmodelled route-selection directive %q", d)
		}
	}
	return mode
}

// siteDirectives returns the trimmed directive lines of the one coraza_waf block in a rendered file.
func siteDirectives(t *testing.T, rendered string) []string {
	t.Helper()
	start, end := strings.Index(rendered, "directives `"), strings.LastIndex(rendered, "`")
	if start < 0 || end <= start {
		t.Fatalf("no directives block:\n%s", rendered)
	}
	var out []string
	for _, line := range strings.Split(rendered[start+len("directives `"):end], "\n") {
		if s := strings.TrimSpace(line); s != "" {
			out = append(out, s)
		}
	}
	return out
}

var pathPieces = []string{
	"/", "//", "/./", "/../", "/%2F", "/%2f", "/%252F", "/%2e/", "/%2E%2E/", "api", "API", "Api", "%61pi", "%41PI",
	"%2561pi", "v2", "V2", "admin", "ADMIN", "x", ".", "..", "...", "%00", "~",
}

// TestRouteTaggingIsNeverWeakerThanCaddysRoute: for every mode combination of four routes on one host
// and many generated paths, the mode Coraza applies is at least the mode of the route Caddy proxies the
// request to, whether Coraza's REQUEST_FILENAME is the decoded path or the raw one.
func TestRouteTaggingIsNeverWeakerThanCaddysRoute(t *testing.T) {
	rng := rand.New(rand.NewSource(20261219))
	paths := []string{"/API/x", "//api/x", "/./api/x", "/%2Fapi/x", "/%2fAPI", "/api./", "/admin.", "/x/../admin",
		"/%2e%2e/admin", "/%2561pi/x", "/Api/V2/x", "/api//v2"}
	for i := 0; i < 400; i++ {
		var b strings.Builder
		for n := 1 + rng.Intn(5); n > 0; n-- {
			b.WriteString(pathPieces[rng.Intn(len(pathPieces))])
		}
		p := b.String()
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		paths = append(paths, p)
	}
	modes := []WAFMode{WAFOff, WAFDetect, WAFBlock}
	// Each set lists route ids and prefixes; the second is all ties (equal after lower-casing and trimming a
	// trailing slash), which validation now refuses but rows saved before it may still hold.
	sets := [][][2]string{
		{{"rroot", ""}, {"rapi", "/api"}, {"rapiv2", "/Api/V2/"}, {"radmin", "/admin"}},
		{{"rapi", "/api"}, {"rapislash", "/api/"}, {"rapiupper", "/API"}, {"rroot", ""}, {"rslash", "/"}},
		{{"rv2", "/api/v2"}, {"rV2slash", "/API/V2/"}, {"rapi", "/Api"}, {"rapix", "/apix"}},
	}
	checked := 0
	for _, set := range sets {
		combos := 1
		for range set {
			combos *= 3
		}
		for combo := 0; combo < combos; combo++ {
			routes := make([]Route, len(set))
			for i, r := range set {
				div := 1
				for k := 0; k < i; k++ {
					div *= 3
				}
				routes[i] = Route{ID: r[0], Host: "app.example.com", PathPrefix: r[1], Target: "t" + r[0], Port: 80,
					RedirectHTTPS: true, WAFMode: modes[combo/div%3]}
			}
			checked += checkTagging(t, routes, paths)
		}
	}
	if checked < 50000 {
		t.Fatalf("only %d cases checked", checked)
	}
}

// TestTiedPrefixesTagTheServedRouteWithTheStrictestMode pins both halves of the tie handling: the route
// Caddy serves (first in handle order) is the one tagged, and it gets the strictest mode of the tie.
func TestTiedPrefixesTagTheServedRouteWithTheStrictestMode(t *testing.T) {
	routes := []Route{
		{ID: "rapi", Host: "app.example.com", PathPrefix: "/api", Target: "a", Port: 80, RedirectHTTPS: true, WAFMode: WAFOff},
		{ID: "rapislash", Host: "app.example.com", PathPrefix: "/api/", Target: "b", Port: 80, RedirectHTTPS: true, WAFMode: WAFDetect},
		{ID: "rupper", Host: "app.example.com", PathPrefix: "/API", Target: "c", Port: 80, RedirectHTTPS: true, WAFMode: WAFBlock},
	}
	rendered, err := RenderCaddyfileWAF(testWAFImage, "", routes, &wafRender{Settings: defaultWAFSettings("e1")})
	if err != nil {
		t.Fatal(err)
	}
	first := strings.Index(rendered, "# route ")
	served := rendered[first+len("# route ") : first+len("# route ")+strings.IndexByte(rendered[first+len("# route "):], '\n')]
	d := strings.Join(siteDirectives(t, rendered), "\n")
	if served != "rapislash" {
		t.Fatalf("expected the /api/ route to render first, got %q", served)
	}
	if strings.Count(d, `"@beginsWith /api"`) != 1 || !strings.Contains(d, "tx.mcharbor_route=rapislash'") {
		t.Fatalf("a tie must be tagged once, as the route Caddy serves:\n%s", d)
	}
	if !strings.Contains(d, `"@streq rapislash" "id:`) || !strings.Contains(d, "ctl:ruleEngine=On") || strings.Contains(d, "@streq rapi\"") {
		t.Fatalf("the served route must carry the strictest mode of the tie (block):\n%s", d)
	}
}

// checkTagging renders routes and checks every path in both REQUEST_FILENAME readings.
func checkTagging(t *testing.T, routes []Route, paths []string) int {
	t.Helper()
	checked := 0
	{
		if !siteNeedsWAF(routes) {
			return 0
		}
		rendered, err := RenderCaddyfileWAF(testWAFImage, "", routes, &wafRender{Settings: defaultWAFSettings("e1")})
		if err != nil {
			t.Fatal(err)
		}
		directives := siteDirectives(t, rendered)
		for _, raw := range paths {
			route, ok := caddyRoute(routes, raw)
			if !ok {
				continue
			}
			decoded, err := url.PathUnescape(raw)
			if err != nil {
				continue
			}
			for world, filename := range map[string]string{"decoded": decoded, "raw": raw} {
				got := corazaMode(t, directives, filename)
				if got.rank() < route.WAFMode.rank() {
					t.Fatalf("%s REQUEST_FILENAME %q: Caddy proxies %q to %s (%s) but Coraza applies %s\nroutes %+v\n%s",
						world, filename, raw, route.ID, route.WAFMode, got, routes, strings.Join(directives, "\n"))
				}
				checked++
			}
		}
	}
	return checked
}
