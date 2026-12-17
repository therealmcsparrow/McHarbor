// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package useragent

import "testing"

func TestBrowserNamesTheFamily(t *testing.T) {
	cases := []struct {
		ua   string
		want string
	}{
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36", "Chrome"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0", "Edge"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 OPR/115.0.0.0", "Opera"},
		{"Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0", "Firefox"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 14_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15", "Safari"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/131.0 Mobile/15E148 Safari/604.1", "Chrome"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) FxiOS/133.0 Mobile/15E148 Safari/605.1.15", "Firefox"},
		{"curl/8.5.0", "curl"},
		{"mcharbor-cli/2026.12.02", "McHarbor CLI"},
		{"Wget/1.21", "Other"},
		{"", ""},
		{"   ", ""},
	}
	for _, c := range cases {
		if got := Browser(c.ua); got != c.want {
			t.Errorf("Browser(%q) = %q, want %q", c.ua, got, c.want)
		}
	}
}

func TestSameFamilyIgnoresVersion(t *testing.T) {
	a := "Mozilla/5.0 (X11; Linux x86_64; rv:132.0) Gecko/20100101 Firefox/132.0"
	b := "Mozilla/5.0 (Windows NT 10.0; rv:133.0) Gecko/20100101 Firefox/133.0"
	if !SameFamily(a, b) {
		t.Fatal("two Firefox versions must be one family, or every browser update raises a new-location notice")
	}
	if SameFamily(a, "curl/8.5.0") {
		t.Fatal("Firefox and curl are different families")
	}
	if SameFamily("", "") {
		t.Fatal("two unknown agents prove nothing about the browser and must not count as a match")
	}
}
