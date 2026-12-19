// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"net/mail"
	"net/netip"
	"path"
	"regexp"
	"strings"
)

// Validation sentinels map one-to-one onto i18n codes in the handler.
var (
	ErrInvalidHost   = errors.New("ingress: invalid hostname")
	ErrInvalidPath   = errors.New("ingress: invalid path prefix")
	ErrInvalidTarget = errors.New("ingress: invalid target container")
	ErrInvalidPort   = errors.New("ingress: invalid port")
	ErrInvalidAuth   = errors.New("ingress: invalid basic-auth user")
	ErrInvalidIP     = errors.New("ingress: invalid allow-list entry")
	ErrInvalidEmail  = errors.New("ingress: invalid ACME email")
	ErrWeakPassword  = errors.New("ingress: password too short")
	// ErrRoutePrefixTaken refuses a path prefix that Caddy would read as another route's on the same host.
	ErrRoutePrefixTaken = errors.New("ingress: another route on this host has the same path prefix")
)

// prefixKey is a path prefix as Caddy's matcher compares it: cleaned, without a trailing slash, in lower
// case. Two routes of one host with the same key are one handle block to Caddy, and only the first serves.
func prefixKey(p string) string {
	if p == "" {
		return ""
	}
	return strings.ToLower(strings.TrimRight(path.Clean(p), "/"))
}

// tiedRoute returns the route among others on r's host whose prefix has r's key, excluding r itself.
func tiedRoute(r Route, others []Route) (Route, bool) {
	key := prefixKey(r.PathPrefix)
	for _, o := range others {
		if o.ID != r.ID && strings.EqualFold(o.Host, r.Host) && prefixKey(o.PathPrefix) == key {
			return o, true
		}
	}
	return Route{}, false
}

var (
	hostPattern   = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	pathPattern   = regexp.MustCompile(`^/[A-Za-z0-9._~/-]{0,199}$`)
	targetPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	userPattern   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
)

// ValidHost accepts only a lower-case dotted DNS name whose last label is
// alphabetic; wildcards, IPs, ports, braces and whitespace are refused before
// they can reach a rendered config.
func ValidHost(host string) error {
	if len(host) > 253 || !hostPattern.MatchString(host) {
		return ErrInvalidHost
	}
	return nil
}

// ValidPathPrefix accepts "" or an absolute path of safe characters with no dot-dot segment.
func ValidPathPrefix(p string) error {
	if p == "" {
		return nil
	}
	if !pathPattern.MatchString(p) || strings.Contains(p, "..") || strings.Contains(p, "//") {
		return ErrInvalidPath
	}
	return nil
}

// ValidTarget accepts a Docker container or service name.
func ValidTarget(t string) error {
	if !targetPattern.MatchString(t) {
		return ErrInvalidTarget
	}
	return nil
}

// ValidPort accepts 1-65535.
func ValidPort(p int) error {
	if p < 1 || p > 65535 {
		return ErrInvalidPort
	}
	return nil
}

// ValidAuthUser accepts a conservative basic-auth username.
func ValidAuthUser(u string) error {
	if !userPattern.MatchString(u) {
		return ErrInvalidAuth
	}
	return nil
}

// NormalizeIPs parses each entry as an address or CIDR and returns canonical text.
func NormalizeIPs(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	for _, raw := range in {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			p, err := netip.ParsePrefix(s)
			if err != nil {
				return nil, ErrInvalidIP
			}
			out = append(out, p.Masked().String())
			continue
		}
		a, err := netip.ParseAddr(s)
		if err != nil || a.Zone() != "" {
			return nil, ErrInvalidIP
		}
		out = append(out, a.String())
	}
	return out, nil
}

// ValidEmail accepts "" (no ACME contact) or a bare address with no display name.
func ValidEmail(e string) error {
	if e == "" {
		return nil
	}
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || strings.ContainsAny(e, " {}\"'\\\n\r\t#") {
		return ErrInvalidEmail
	}
	return nil
}

// ValidateRoute checks every field of a route that reaches the rendered config.
func ValidateRoute(r Route) error {
	for _, err := range []error{
		ValidHost(r.Host), ValidPathPrefix(r.PathPrefix), ValidTarget(r.Target), ValidPort(r.Port),
	} {
		if err != nil {
			return err
		}
	}
	if r.AuthUser != "" {
		if err := ValidAuthUser(r.AuthUser); err != nil {
			return err
		}
	}
	if _, err := NormalizeIPs(r.AllowIPs); err != nil {
		return err
	}
	if r.SleepProject != "" {
		if !composeNameRe.MatchString(r.SleepProject) {
			return ErrInvalidWake
		}
		// A blank token is a stored one that could not be opened (see store.scanRoute): it renders as a
		// route the wake handler refuses, so one bad row does not stop the whole config. Sleep validates
		// the token it is given before it stores one.
		if r.WakeToken == "" {
			_, _, err := splitWakeURL(r.WakeURL)
			return err
		}
		if err := ValidWake(r.WakeURL, r.WakeToken); err != nil {
			return err
		}
	}
	return nil
}
