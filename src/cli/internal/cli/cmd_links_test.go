// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestParseServiceLinks(t *testing.T) {
	cases := []struct {
		name   string
		labels map[string]string
		host   string
		want   []serviceLink
	}{
		{"single", map[string]string{"mcharbor.url": "https://app.example.com"},
			"", []serviceLink{{"app.example.com", "https://app.example.com/"}}},
		{"list with names", map[string]string{"mcharbor.urls": "Web=https://a.example.com,http://b.example.com:8080/x?y=1\nAdmin=https://a.example.com/admin"},
			"", []serviceLink{{"Web", "https://a.example.com/"}, {"b.example.com", "http://b.example.com:8080/x?y=1"}, {"Admin", "https://a.example.com/admin"}}},
		{"named and compat", map[string]string{"mcharbor.url.grafana": "https://g.example.com", "homepage.href": "https://h.example.com", "homepage.name": "Home", "x-arcane.urls": "https://x.example.com"},
			"", []serviceLink{{"x.example.com", "https://x.example.com/"}, {"grafana", "https://g.example.com/"}, {"Home", "https://h.example.com/"}}},
		{"duplicates collapse", map[string]string{"mcharbor.url": "https://a.example.com", "mcharbor.urls": "https://a.example.com/"},
			"", []serviceLink{{"a.example.com", "https://a.example.com/"}}},
		{"template needs host", map[string]string{"mcharbor.url": "http://{{host}}:3000"}, "", nil},
		{"template filled", map[string]string{"mcharbor.url": "http://{{host}}:3000"}, "nas.lan",
			[]serviceLink{{"nas.lan", "http://nas.lan:3000/"}}},
		{"template filled with port", map[string]string{"mcharbor.url": "http://{{host}}/x"}, "nas.lan:8443",
			[]serviceLink{{"nas.lan", "http://nas.lan:8443/x"}}},
		{"template unsafe host", map[string]string{"mcharbor.url": "http://{{host}}:3000"}, "evil.com/@x", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseServiceLinks(tc.labels, tc.host)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseServiceLinksCapsCount(t *testing.T) {
	var parts []string
	for i := 0; i < 50; i++ {
		parts = append(parts, fmt.Sprintf("https://h%d.example.com", i))
	}
	if got := parseServiceLinks(map[string]string{"mcharbor.urls": strings.Join(parts, ",")}, ""); len(got) != maxServiceLinks {
		t.Fatalf("got %d links, want %d", len(got), maxServiceLinks)
	}
}

func TestSafeServiceURLRejectsHostileInput(t *testing.T) {
	hostile := []string{
		"javascript:alert(1)", "JaVaScRiPt:alert(1)", " javascript:alert(1)", "java\tscript:alert(1)",
		"data:text/html,<script>alert(1)</script>", "vbscript:msgbox(1)", "file:///etc/passwd",
		"ftp://example.com", "ssh://example.com", "//example.com", "/relative/path", "example.com",
		"http://", "https://", "http://user:pass@example.com", "https://google.com@evil.example.com",
		"http://exa mple.com", "http://example.com/a\nb", "http://example.com/\x00",
		"https://example.com/" + strings.Repeat("a", 3000), "http://{{host}}.{{host}}{{", "", "   ",
	}
	for _, raw := range hostile {
		if got, ok := safeServiceURL(raw, ""); ok {
			t.Errorf("accepted %q as %q", raw, got)
		}
		for _, key := range []string{"mcharbor.url", "mcharbor.urls", "mcharbor.url.x", "homepage.href"} {
			for _, l := range parseServiceLinks(map[string]string{key: raw}, "") {
				if !strings.HasPrefix(l.URL, "http://") && !strings.HasPrefix(l.URL, "https://") {
					t.Errorf("label %s=%q emitted %q", key, raw, l.URL)
				}
			}
		}
	}
	if got, ok := safeServiceURL("http://192.168.1.5:8080", ""); !ok || got != "http://192.168.1.5:8080/" {
		t.Errorf("ordinary url rejected or changed: %q %v", got, ok)
	}
}

func TestLinkRowsReadsContainerListShape(t *testing.T) {
	rows := linkRows([]map[string]any{
		{"Names": []any{"/grafana"}, "State": "running", "Labels": map[string]any{"mcharbor.url": "https://g.example.com"}},
		{"Names": []any{"/plain"}, "State": "running", "Labels": map[string]any{}},
	}, "env1", "")
	if len(rows) != 1 || rows[0]["container"] != "grafana" || rows[0]["url"] != "https://g.example.com/" || rows[0]["environment"] != "env1" {
		t.Fatalf("unexpected rows: %v", rows)
	}
}

func TestPublicHostOf(t *testing.T) {
	envs := []map[string]any{
		{"id": "a", "isDefault": true, "publicHost": "nas.lan"},
		{"id": "b", "isDefault": false, "publicHost": " lab.lan:8443 "},
		{"id": "c", "isDefault": false},
	}
	cases := []struct{ env, want string }{
		{"a", "nas.lan"}, {"b", "lab.lan:8443"}, {"c", ""}, {"missing", ""}, {"", "nas.lan"},
	}
	for _, tc := range cases {
		if got := publicHostOf(envs, tc.env); got != tc.want {
			t.Errorf("publicHostOf(%q) = %q, want %q", tc.env, got, tc.want)
		}
	}
}
