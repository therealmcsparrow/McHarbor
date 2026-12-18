// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

// MaxAllowedCIDRs caps one key's IP allow-list, so a key row stays small and the
// per-request check stays a short linear scan.
const MaxAllowedCIDRs = 32

// Errors NormalizeCIDRs returns; the handler maps both to a 400 with an i18n code.
var (
	ErrCIDRInvalid = errors.New("api key ip allow-list entry is not an IP address or CIDR")
	ErrCIDRTooMany = errors.New("api key ip allow-list has too many entries")
)

// NormalizeCIDRs validates an allow-list on save and returns it in canonical form: a single
// address becomes a host prefix, host bits are masked off and duplicates collapse. An
// IPv4-mapped IPv6 or zoned address is refused because it would never match what it reads as.
func NormalizeCIDRs(in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range in {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		prefix, err := parseEntry(raw)
		if err != nil {
			return nil, fmt.Errorf("%w: %q", ErrCIDRInvalid, raw)
		}
		text := prefix.String()
		if seen[text] {
			continue
		}
		seen[text] = true
		out = append(out, text)
	}
	if len(out) > MaxAllowedCIDRs {
		return nil, fmt.Errorf("%w: %d > %d", ErrCIDRTooMany, len(out), MaxAllowedCIDRs)
	}
	return out, nil
}

// parseEntry reads one allow-list entry, an address or a prefix, as a masked prefix.
func parseEntry(raw string) (netip.Prefix, error) {
	if strings.Contains(raw, "/") {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return netip.Prefix{}, err
		}
		if prefix.Addr().Is4In6() {
			return netip.Prefix{}, errors.New("ipv4-mapped prefix")
		}
		return prefix.Masked(), nil
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return netip.Prefix{}, err
	}
	if addr.Zone() != "" || addr.Is4In6() {
		return netip.Prefix{}, errors.New("zoned or ipv4-mapped address")
	}
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

// AllowList is a parsed allow-list. The zero value is empty and allows every address.
type AllowList struct {
	prefixes []netip.Prefix
}

// ParseAllowList reads the stored JSON column. A corrupt value is an error rather than an
// empty list, so damage to the row fails closed instead of lifting the restriction.
func ParseAllowList(stored string) (AllowList, error) {
	stored = strings.TrimSpace(stored)
	if stored == "" {
		return AllowList{}, nil
	}
	var entries []string
	if err := json.Unmarshal([]byte(stored), &entries); err != nil {
		return AllowList{}, fmt.Errorf("decoding ip allow-list: %w", err)
	}
	list := AllowList{prefixes: make([]netip.Prefix, 0, len(entries))}
	for _, e := range entries {
		prefix, err := parseEntry(strings.TrimSpace(e))
		if err != nil {
			return AllowList{}, fmt.Errorf("%w: stored entry %q", ErrCIDRInvalid, e)
		}
		list.prefixes = append(list.prefixes, prefix)
	}
	return list, nil
}

// Empty reports whether the list places no restriction.
func (l AllowList) Empty() bool { return len(l.prefixes) == 0 }

// Allows reports whether clientIP may use the key. An empty list allows any address; a
// non-empty one refuses an address it cannot parse, so a missing or mangled client address
// never slips past it. An IPv4-mapped IPv6 client is judged by its IPv4 address.
func (l AllowList) Allows(clientIP string) bool {
	if l.Empty() {
		return true
	}
	addr, err := netip.ParseAddr(strings.TrimSpace(clientIP))
	if err != nil || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	for _, p := range l.prefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// Within reports whether every prefix of l lies inside some prefix of parent. An unrestricted
// parent contains anything; a restricted parent never contains an unrestricted child.
func (l AllowList) Within(parent AllowList) bool {
	if parent.Empty() {
		return true
	}
	if l.Empty() {
		return false
	}
	for _, child := range l.prefixes {
		inside := false
		for _, p := range parent.prefixes {
			if p.Addr().BitLen() == child.Addr().BitLen() && p.Bits() <= child.Bits() && p.Contains(child.Addr()) {
				inside = true
				break
			}
		}
		if !inside {
			return false
		}
	}
	return true
}

// Strings returns the canonical entries, never nil.
func (l AllowList) Strings() []string {
	out := make([]string, len(l.prefixes))
	for i, p := range l.prefixes {
		out[i] = p.String()
	}
	return out
}
