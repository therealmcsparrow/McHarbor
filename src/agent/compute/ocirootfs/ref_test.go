// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ocirootfs

import (
	"errors"
	"strings"
	"testing"
)

const goodDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestParseRef(t *testing.T) {
	cases := []struct {
		in   string
		want Ref
	}{
		{"ubuntu", Ref{Registry: "docker.io", Repository: "library/ubuntu", Tag: "latest"}},
		{"ubuntu:22.04", Ref{Registry: "docker.io", Repository: "library/ubuntu", Tag: "22.04"}},
		{"grafana/grafana:10", Ref{Registry: "docker.io", Repository: "grafana/grafana", Tag: "10"}},
		{"index.docker.io/library/alpine", Ref{Registry: "docker.io", Repository: "library/alpine", Tag: "latest"}},
		{"ghcr.io/owner/app/sub:v1", Ref{Registry: "ghcr.io", Repository: "owner/app/sub", Tag: "v1"}},
		{"localhost:5000/team/app", Ref{Registry: "localhost:5000", Repository: "team/app", Tag: "latest"}},
		{"registry.example.com:8443/app@" + goodDigest, Ref{Registry: "registry.example.com:8443", Repository: "app", Digest: goodDigest}},
		{"alpine:3.20@" + goodDigest, Ref{Registry: "docker.io", Repository: "library/alpine", Tag: "3.20", Digest: goodDigest}},
	}
	for _, tc := range cases {
		got, err := ParseRef(tc.in)
		if err != nil {
			t.Errorf("ParseRef(%q): %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseRef(%q) = %+v, want %+v", tc.in, got, tc.want)
		}
	}
}

func TestParseRefRefusals(t *testing.T) {
	bad := []string{
		"", " ubuntu", "ubuntu latest", "https://ghcr.io/a/b", "UPPER/case", "a//b",
		"ubuntu:", "ubuntu:-bad", "user@host/app", "ghcr.io/../etc", "ghcr.io/a/./b",
		"app@sha256:short", "app@md5:" + strings.Repeat("a", 32), "ghcr.io/a b",
		"app\x00", "app:" + strings.Repeat("a", 129), strings.Repeat("a", 600),
		"ghcr.io:99999999/app", "a/b/../c",
	}
	for _, in := range bad {
		if _, err := ParseRef(in); !errors.Is(err, ErrBadRef) {
			t.Errorf("ParseRef(%q) = %v, want ErrBadRef", in, err)
		}
	}
}

func TestRefURLs(t *testing.T) {
	hub, err := ParseRef("nginx")
	if err != nil {
		t.Fatal(err)
	}
	if hub.BaseURL() != "https://registry-1.docker.io" || hub.Reference() != "latest" {
		t.Fatalf("hub: %s %s", hub.BaseURL(), hub.Reference())
	}
	local, err := ParseRef("localhost:5000/a")
	if err != nil {
		t.Fatal(err)
	}
	if local.BaseURL() != "http://localhost:5000" {
		t.Fatalf("a loopback registry is the only plain-http one, got %s", local.BaseURL())
	}
	remote, err := ParseRef("registry.example.com/a@" + goodDigest)
	if err != nil {
		t.Fatal(err)
	}
	if remote.BaseURL() != "https://registry.example.com" || remote.Reference() != goodDigest {
		t.Fatalf("remote: %s %s", remote.BaseURL(), remote.Reference())
	}
	if got := remote.String(); got != "registry.example.com/a@"+goodDigest {
		t.Fatalf("String = %s", got)
	}
}
