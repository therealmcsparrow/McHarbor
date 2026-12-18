// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// ErrInvalidHash is returned when a stored basic-auth hash is not a bcrypt hash,
// which would otherwise be written into the config verbatim.
var ErrInvalidHash = errors.New("ingress: basic-auth hash is not bcrypt")

var bcryptPattern = regexp.MustCompile(`^\$2[aby]\$[0-9]{2}\$[./A-Za-z0-9]{53}$`)

// RenderCaddyfile turns routes into a Caddyfile. Every field is re-validated
// here so that a row written by an older version cannot smuggle syntax into the
// config; the output is deterministic so a reload only happens on a real change.
func RenderCaddyfile(email string, routes []Route) (string, error) {
	return renderCaddyfile(email, routes, false, nil)
}

// RenderCaddyfileFor renders for a controller image: the per-host metrics option is written only
// when that image's Caddy knows it, because a Caddy that does not would refuse the whole file.
func RenderCaddyfileFor(image, email string, routes []Route) (string, error) {
	return RenderCaddyfileWAF(image, email, routes, nil)
}

// RenderCaddyfileWAF is RenderCaddyfileFor plus the firewall. The coraza_waf directives are written
// only for a WAF image, since a stock Caddy refuses them; on any other image the stored modes wait.
func RenderCaddyfileWAF(image, email string, routes []Route, waf *wafRender) (string, error) {
	if !ImageIsWAF(image) {
		waf = nil
	}
	return renderCaddyfile(email, routes, ImageSupportsPerHost(image), waf)
}

func renderCaddyfile(email string, routes []Route, metrics bool, waf *wafRender) (string, error) {
	if err := ValidEmail(email); err != nil {
		return "", err
	}
	byHost := map[string][]Route{}
	for _, r := range routes {
		if err := ValidateRoute(r); err != nil {
			return "", fmt.Errorf("route %s: %w", r.ID, err)
		}
		if r.AuthUser != "" && !bcryptPattern.MatchString(r.AuthHash) {
			return "", fmt.Errorf("route %s: %w", r.ID, ErrInvalidHash)
		}
		byHost[r.Host] = append(byHost[r.Host], r)
	}

	var b strings.Builder
	b.WriteString("{\n")
	if email != "" {
		fmt.Fprintf(&b, "\temail %s\n", email)
	}
	if metrics {
		b.WriteString(metricsGlobalOption)
	}
	hosts := make([]string, 0, len(byHost))
	anyWAF := false
	for h, group := range byHost {
		hosts = append(hosts, h)
		anyWAF = anyWAF || siteNeedsWAF(group)
	}
	if waf != nil && anyWAF {
		b.WriteString(wafGlobalOption)
	}
	b.WriteString("}\n")
	sort.Strings(hosts)

	for _, host := range hosts {
		group := byHost[host]
		sort.SliceStable(group, func(i, j int) bool {
			if len(group[i].PathPrefix) != len(group[j].PathPrefix) {
				return len(group[i].PathPrefix) > len(group[j].PathPrefix)
			}
			return group[i].PathPrefix < group[j].PathPrefix
		})
		redirect := false
		for _, r := range group {
			redirect = redirect || r.RedirectHTTPS
		}
		b.WriteString("\n")
		if redirect {
			fmt.Fprintf(&b, "%s {\n", host)
		} else {
			fmt.Fprintf(&b, "http://%s, https://%s {\n", host, host)
		}
		if waf != nil && siteNeedsWAF(group) {
			if err := renderWAFSite(&b, group, waf); err != nil {
				return "", fmt.Errorf("site %s: %w", host, err)
			}
		}
		for _, r := range group {
			renderRoute(&b, r)
		}
		b.WriteString("}\n")
	}
	return b.String(), nil
}

func renderRoute(b *strings.Builder, r Route) {
	fmt.Fprintf(b, "\t# route %s\n", r.ID)
	switch {
	case r.PathPrefix == "":
		b.WriteString("\thandle {\n")
	case r.StripPrefix:
		fmt.Fprintf(b, "\thandle_path %s* {\n", strings.TrimRight(r.PathPrefix, "/"))
	default:
		fmt.Fprintf(b, "\thandle %s* {\n", strings.TrimRight(r.PathPrefix, "/"))
	}
	if ips, _ := NormalizeIPs(r.AllowIPs); len(ips) > 0 {
		fmt.Fprintf(b, "\t\t@denied not remote_ip %s\n", strings.Join(ips, " "))
		b.WriteString("\t\trespond @denied 403\n")
	}
	if r.AuthUser != "" {
		b.WriteString("\t\tbasic_auth {\n")
		fmt.Fprintf(b, "\t\t\t%s %s\n", r.AuthUser, r.AuthHash)
		b.WriteString("\t\t}\n")
	}
	// A parked route asks the wake handler first, after the allow-list and basic-auth, so a visitor
	// the route would turn away cannot wake the stack either.
	if r.SleepProject != "" {
		renderWake(b, r)
	}
	fmt.Fprintf(b, "\t\treverse_proxy %s:%d\n", r.Target, r.Port)
	b.WriteString("\t}\n")
}
