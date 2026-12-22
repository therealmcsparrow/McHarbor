// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"flag"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden Caddyfiles under testdata/waf")

const testWAFImage = "ghcr.io/therealmcsparrow/mcharbor-caddy:2.11.9-waf.1@sha256:" +
	"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func wafRoutes(app, api, other WAFMode) []Route {
	return []Route{
		{ID: "r1app", Host: "app.example.com", Target: "web", Port: 8080, RedirectHTTPS: true, WAFMode: app},
		{ID: "r2api", Host: "app.example.com", PathPrefix: "/api/", Target: "api", Port: 9000, RedirectHTTPS: true, WAFMode: api},
		{ID: "r3other", Host: "other.example.com", Target: "other", Port: 80, RedirectHTTPS: true, WAFMode: other},
	}
}

func TestWAFGoldenCaddyfiles(t *testing.T) {
	settings := WAFSettings{ParanoiaLevel: 2, InboundThreshold: 7, RequestBodyLimitMiB: 16}
	excl := map[string][]WAFExclusion{"r1app": {
		{Kind: "rule", RuleID: 942100},
		{Kind: "target", RuleID: 932130, TargetKind: "args", TargetName: "q"},
		{Kind: "target", RuleID: 920350, TargetKind: "header", TargetName: "X-Token"},
		{Kind: "target", RuleID: 942440, TargetKind: "cookie", TargetName: "session_id"},
	}}
	cases := []struct {
		name   string
		image  string
		routes []Route
		excl   map[string][]WAFExclusion
	}{
		{"all-off", testWAFImage, wafRoutes(WAFOff, WAFOff, WAFOff), nil},
		{"block-one-site", testWAFImage, wafRoutes(WAFBlock, WAFBlock, WAFOff), nil},
		{"mixed-modes", testWAFImage, wafRoutes(WAFDetect, WAFBlock, WAFOff), nil},
		{"off-route-on-waf-site", testWAFImage, wafRoutes(WAFOff, WAFDetect, WAFDetect), nil},
		{"exclusions", testWAFImage, wafRoutes(WAFDetect, WAFOff, WAFOff), excl},
		{"stock-image-ignores-modes", controllerImage, wafRoutes(WAFBlock, WAFDetect, WAFBlock), excl},
		{"mixed-case-prefix", testWAFImage, append(wafRoutes(WAFOff, WAFBlock, WAFOff),
			Route{ID: "r4adm", Host: "app.example.com", PathPrefix: "/Admin/Panel/", Target: "adm", Port: 80, RedirectHTTPS: true, WAFMode: WAFDetect}), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := RenderCaddyfileWAF(c.image, "ops@example.com", c.routes, &wafRender{Settings: settings, Exclusions: c.excl})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", "waf", c.name+".caddyfile")
			if *updateGolden {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("golden %s missing (run with -update): %v", path, err)
			}
			if strings.ReplaceAll(string(want), "\r\n", "\n") != got {
				t.Fatalf("%s differs from its golden file:\n%s", c.name, got)
			}
		})
	}
}

// TestWAFRunsBeforeEveryRouteHandler pins the ordering the threat model relies on: the global order
// puts coraza_waf first, and the block sits ahead of the route handlers, wake handler included.
func TestWAFRunsBeforeEveryRouteHandler(t *testing.T) {
	routes := wafRoutes(WAFBlock, WAFOff, WAFOff)
	routes[0].SleepProject, routes[0].WakeURL, routes[0].WakeToken = "shop", "http://mcharbor:8705/api/wake", strings.Repeat("a", 40)
	got, err := RenderCaddyfileWAF(testWAFImage, "", routes, &wafRender{Settings: defaultWAFSettings("e1")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "\torder coraza_waf first\n") {
		t.Fatalf("no global order for coraza_waf:\n%s", got)
	}
	waf, wake, proxy := strings.Index(got, "coraza_waf {"), strings.Index(got, "forward_auth"), strings.Index(got, "reverse_proxy web:8080")
	if waf < 0 || wake < 0 || proxy < 0 || waf > wake || wake > proxy {
		t.Fatalf("order waf=%d wake=%d proxy=%d, want waf < wake < proxy:\n%s", waf, wake, proxy, got)
	}
}

func TestWAFRenderRefusesWhatValidationWouldRefuse(t *testing.T) {
	bad := map[string]func(rs []Route, ex map[string][]WAFExclusion){
		"stored exclusion with a quote": func(_ []Route, ex map[string][]WAFExclusion) {
			ex["r1app"] = []WAFExclusion{{Kind: "target", RuleID: 942100, TargetKind: "args", TargetName: `q"`}}
		},
		"stored exclusion inside the local id range": func(_ []Route, ex map[string][]WAFExclusion) {
			ex["r1app"] = []WAFExclusion{{Kind: "rule", RuleID: wafLocalIDBase}}
		},
		"unknown mode": func(rs []Route, _ map[string][]WAFExclusion) { rs[0].WAFMode = "strict" },
		"route id with punctuation": func(rs []Route, _ map[string][]WAFExclusion) {
			rs[0].ID = "r1'app"
		},
	}
	for name, mutate := range bad {
		rs, ex := wafRoutes(WAFDetect, WAFOff, WAFOff), map[string][]WAFExclusion{}
		mutate(rs, ex)
		if _, err := RenderCaddyfileWAF(testWAFImage, "", rs, &wafRender{Settings: defaultWAFSettings("e1"), Exclusions: ex}); err == nil {
			t.Errorf("%s: rendered", name)
		}
	}
	if _, err := RenderCaddyfileWAF(testWAFImage, "", wafRoutes(WAFDetect, WAFOff, WAFOff),
		&wafRender{Settings: WAFSettings{ParanoiaLevel: 5, InboundThreshold: 5, RequestBodyLimitMiB: 32}}); err == nil {
		t.Error("paranoia level 5 rendered")
	}
	if _, err := RenderCaddyfileWAF(testWAFImage, "", wafRoutes(WAFDetect, WAFOff, WAFOff),
		&wafRender{Settings: WAFSettings{ParanoiaLevel: 1, InboundThreshold: 5}}); err == nil {
		t.Error("a zero body limit rendered")
	}
}

// TestBodyLimitsAreStatedNotInherited: the request body limit is the environment's, the limit action only
// stops reading (it ignores the per-request engine), and the 413 comes from a phase-2 rule on
// INBOUND_DATA_ERROR, which follows each route's ctl:ruleEngine: a detect route on a host with a block route
// only logs. Responses are never buffered.
func TestBodyLimitsAreStatedNotInherited(t *testing.T) {
	settings := defaultWAFSettings("e1")
	for _, modes := range [][3]WAFMode{{WAFBlock, WAFOff, WAFOff}, {WAFDetect, WAFBlock, WAFOff}, {WAFDetect, WAFOff, WAFOff}} {
		got, err := RenderCaddyfileWAF(testWAFImage, "", wafRoutes(modes[0], modes[1], modes[2]), &wafRender{Settings: settings})
		if err != nil {
			t.Fatal(err)
		}
		directives := siteDirectives(t, got)
		d := strings.Join(directives, "\n") + "\n"
		for _, want := range []string{
			"SecRequestBodyAccess On", "SecRequestBodyLimit 33554432", "SecRequestBodyLimitAction ProcessPartial", "SecResponseBodyAccess Off",
		} {
			if !strings.Contains(d, want+"\n") {
				t.Fatalf("modes %v: missing %q in\n%s", modes, want, d)
			}
		}
		if strings.Contains(d, "SecRequestBodyLimitAction Reject") {
			t.Fatalf("modes %v: Reject would answer 413 on detect routes too", modes)
		}
		if strings.Index(d, "SecResponseBodyAccess Off") < strings.Index(d, "Include @coraza.conf-recommended") {
			t.Fatal("the stated limits must come after the recommended file they override")
		}
		ruleAt, lastMode := -1, -1
		for i, line := range directives {
			if regexp.MustCompile(`^SecRule INBOUND_DATA_ERROR "@eq 1" "id:1\d{4},phase:2,t:none,deny,status:413,log,msg:'request body over limit'"$`).MatchString(line) {
				ruleAt = i
			}
			if strings.Contains(line, "ctl:ruleEngine=") {
				lastMode = i
			}
		}
		if ruleAt < 0 || ruleAt < lastMode {
			t.Fatalf("modes %v: the 413 rule is missing or comes before the per-route engine rules:\n%s", modes, d)
		}
	}
	settings.RequestBodyLimitMiB = 1024
	got, err := RenderCaddyfileWAF(testWAFImage, "", wafRoutes(WAFBlock, WAFOff, WAFOff), &wafRender{Settings: settings})
	if err != nil || !strings.Contains(got, "SecRequestBodyLimit 1073741824\n") {
		t.Fatalf("1024 MiB: %v\n%s", err, got)
	}
}

var exclusionLineRe = regexp.MustCompile(`^\t\t\tSecRule TX:MCHARBOR_ROUTE "@streq r1app" "id:1[0-9]{4},phase:1,pass,nolog,` +
	`ctl:(ruleRemoveById=[0-9]{1,8}|ruleRemoveTargetById=[0-9]{1,8};(ARGS|REQUEST_HEADERS|REQUEST_COOKIES):[A-Za-z0-9_.-]{1,64})"$`)

// TestExclusionInputNeverEscapesItsDirective is the property test: over generated input, anything
// ValidExclusion accepts renders as exactly one well-formed ctl line, and the directives block keeps
// exactly its two backticks.
func TestExclusionInputNeverEscapesItsDirective(t *testing.T) {
	rng := rand.New(rand.NewSource(20261219))
	alphabet := []rune("aZ09_.-\"'`\\ \n\r\t;,:|{}#$%()[]=@/é\x00")
	kinds := []string{"rule", "target", "", "Rule", "targets", "rule\n"}
	targets := []string{"args", "header", "cookie", "", "ARGS", "args;REQUEST_BODY", "xml"}
	accepted, refused := 0, 0
	for i := 0; i < 5000; i++ {
		n := rng.Intn(70)
		name := make([]rune, n)
		for j := range name {
			name[j] = alphabet[rng.Intn(len(alphabet))]
		}
		ruleIDs := []int{rng.Intn(1000000), -rng.Intn(10), wafLocalIDBase + rng.Intn(10000), maxCRSRuleID + rng.Intn(5), 942100}
		e := WAFExclusion{
			Kind: kinds[rng.Intn(len(kinds))], RuleID: ruleIDs[rng.Intn(len(ruleIDs))],
			TargetKind: targets[rng.Intn(len(targets))], TargetName: string(name),
		}
		if e.Kind == "rule" && rng.Intn(2) == 0 {
			e.TargetKind, e.TargetName = "", ""
		}
		if ValidExclusion(e) != nil {
			refused++
			continue
		}
		accepted++
		got, err := RenderCaddyfileWAF(testWAFImage, "", wafRoutes(WAFDetect, WAFOff, WAFOff),
			&wafRender{Settings: defaultWAFSettings("e1"), Exclusions: map[string][]WAFExclusion{"r1app": {e}}})
		if err != nil {
			t.Fatalf("accepted %+v but render failed: %v", e, err)
		}
		if strings.Count(got, "`") != 2 {
			t.Fatalf("accepted %+v changed the directive quoting:\n%s", e, got)
		}
		lines := 0
		for _, line := range strings.Split(got, "\n") {
			if strings.Contains(line, "ctl:ruleRemove") {
				lines++
				if !exclusionLineRe.MatchString(line) {
					t.Fatalf("accepted %+v rendered an unexpected line: %q", e, line)
				}
			}
		}
		if lines != 1 {
			t.Fatalf("accepted %+v rendered %d exclusion lines", e, lines)
		}
	}
	if accepted < 100 || refused < 100 {
		t.Fatalf("generator is not exercising both sides: accepted %d refused %d", accepted, refused)
	}
}

func TestWAFImageTag(t *testing.T) {
	if !ImageSupportsPerHost(testWAFImage) || !ImageSupportsPerHost("ghcr.io/therealmcsparrow/mcharbor-caddy:2.11.9-waf.12") {
		t.Fatal("a 2.11.9-waf.N tag must read as a Caddy with per-host metrics")
	}
	if !ImageIsWAF(testWAFImage) || ImageIsWAF(controllerImage) || ImageIsWAF("caddy:2") || ImageIsWAF("registry:5000/caddy") {
		t.Fatal("ImageIsWAF must accept only the -waf.N tag")
	}
	if wafImageRef(caddyWAFImageRepo, caddyWAFImageTag, "sha256:abc") != "" || wafImageRef(caddyWAFImageRepo, "2.10.2", "sha256:"+strings.Repeat("a", 64)) != "" {
		t.Fatal("a malformed digest or a non-WAF tag must not produce an image")
	}
	if caddyWAFImageDigest != "" && (pinnedCaddyWAFImage == "" || !ImageIsWAF(pinnedCaddyWAFImage)) {
		t.Fatalf("the released digest %q does not form a usable WAF image", caddyWAFImageDigest)
	}
}
