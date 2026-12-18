// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"errors"
	"fmt"
	"slices"
	"testing"
)

// TestNormalizeCIDRsCanonicalisesAndRefusesMalformed guards the save-time contract: single
// addresses become host prefixes, host bits are masked, duplicates collapse, and anything
// malformed is refused rather than silently dropped.
func TestNormalizeCIDRsCanonicalisesAndRefusesMalformed(t *testing.T) {
	got, err := NormalizeCIDRs([]string{" 10.0.0.0/8 ", "192.0.2.7", "2001:db8::/32", "2001:db8::1", "10.1.2.3/8", ""})
	if err != nil {
		t.Fatalf("NormalizeCIDRs: %v", err)
	}
	want := []string{"10.0.0.0/8", "192.0.2.7/32", "2001:db8::/32", "2001:db8::1/128"}
	if !slices.Equal(got, want) {
		t.Fatalf("NormalizeCIDRs = %v, want %v", got, want)
	}

	for _, bad := range []string{"10.0.0.0/33", "not-an-ip", "10.0.0", "2001:db8::/129", "fe80::1%eth0", "10.0.0.0/8/8", "::ffff:10.0.0.1"} {
		if _, err := NormalizeCIDRs([]string{bad}); !errors.Is(err, ErrCIDRInvalid) {
			t.Errorf("NormalizeCIDRs(%q) error = %v, want ErrCIDRInvalid", bad, err)
		}
	}

	tooMany := make([]string, MaxAllowedCIDRs+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("10.0.%d.0/24", i)
	}
	if _, err := NormalizeCIDRs(tooMany); !errors.Is(err, ErrCIDRTooMany) {
		t.Fatalf("33 entries: error = %v, want ErrCIDRTooMany", err)
	}
	if got, err := NormalizeCIDRs(nil); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("NormalizeCIDRs(nil) = %#v, %v; want an empty, non-nil list", got, err)
	}
}

// TestAllowListMatchesIPv4IPv6AndSingleAddresses guards the request-time check: an empty
// list allows everything, a list allows only its members, and an unparsable or IPv4-mapped
// client address is judged on its real address, never waved through.
func TestAllowListMatchesIPv4IPv6AndSingleAddresses(t *testing.T) {
	list, err := ParseAllowList(`["10.0.0.0/8","192.0.2.7/32","2001:db8::/32"]`)
	if err != nil {
		t.Fatalf("ParseAllowList: %v", err)
	}
	cases := map[string]bool{
		"10.20.30.40":      true,
		"192.0.2.7":        true,
		"192.0.2.8":        false,
		"2001:db8:1::5":    true,
		"2001:db9::1":      false,
		"::ffff:10.1.1.1":  true,
		"::ffff:11.1.1.1":  false,
		"":                 false,
		"garbage":          false,
		"203.0.113.9":      false,
		"[2001:db8::1]":    false,
		"10.0.0.1:443":     false,
		"fe80::1%eth0":     false,
		"2001:db8::1%eth0": false,
	}
	for addr, want := range cases {
		if got := list.Allows(addr); got != want {
			t.Errorf("Allows(%q) = %v, want %v", addr, got, want)
		}
	}

	empty, err := ParseAllowList(`[]`)
	if err != nil {
		t.Fatal(err)
	}
	if !empty.Allows("203.0.113.9") || !empty.Allows("") {
		t.Fatal("an empty list must mean any address")
	}
	if _, err := ParseAllowList(`["nonsense"]`); err == nil {
		t.Fatal("a corrupt stored list must fail closed, not read as empty")
	}
	if _, err := ParseAllowList(`{`); err == nil {
		t.Fatal("corrupt JSON must fail closed")
	}
}

// TestWithinRequiresEveryChildPrefixInsideTheParent guards the exchange narrowing rule.
func TestWithinRequiresEveryChildPrefixInsideTheParent(t *testing.T) {
	parent := mustAllowList(t, `["10.0.0.0/8","2001:db8::/32"]`)
	cases := []struct {
		child string
		want  bool
	}{
		{`["10.1.0.0/16"]`, true},
		{`["10.1.2.3/32","2001:db8:5::/48"]`, true},
		{`["10.0.0.0/8"]`, true},
		{`["10.0.0.0/7"]`, false},
		{`["11.0.0.0/16"]`, false},
		{`["10.1.0.0/16","192.0.2.0/24"]`, false},
		{`[]`, false},
	}
	for _, c := range cases {
		if got := mustAllowList(t, c.child).Within(parent); got != c.want {
			t.Errorf("%s within parent = %v, want %v", c.child, got, c.want)
		}
	}
	anyParent := mustAllowList(t, `[]`)
	if !mustAllowList(t, `[]`).Within(anyParent) || !mustAllowList(t, `["10.0.0.0/8"]`).Within(anyParent) {
		t.Fatal("any list is within an unrestricted parent")
	}
}

func mustAllowList(t *testing.T, raw string) AllowList {
	t.Helper()
	l, err := ParseAllowList(raw)
	if err != nil {
		t.Fatalf("ParseAllowList(%s): %v", raw, err)
	}
	return l
}
