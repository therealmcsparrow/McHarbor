// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// WAFMode is how the Core Rule Set treats one route's requests.
type WAFMode string

// The three modes, weakest first.
const (
	WAFOff    WAFMode = "off"
	WAFDetect WAFMode = "detect"
	WAFBlock  WAFMode = "block"
)

// WAF validation sentinels map one-to-one onto i18n codes in the handler.
var (
	ErrInvalidWAFMode       = errors.New("ingress: invalid firewall mode")
	ErrInvalidWAFSettings   = errors.New("ingress: invalid firewall settings")
	ErrInvalidExclusion     = errors.New("ingress: invalid firewall exclusion")
	ErrExclusionNotFound    = errors.New("ingress: firewall exclusion not found")
	ErrTooManyExclusions    = errors.New("ingress: too many firewall exclusions on this route")
	ErrWAFImageUnpinned     = errors.New("ingress: this release has no pinned firewall image")
	ErrWAFSwitchUnconfirmed = errors.New("ingress: enabling the firewall recreates the proxy and was not confirmed")
)

const (
	defaultParanoiaLevel    = 1
	defaultInboundThreshold = 5
	maxInboundThreshold     = 100
	defaultRequestBodyMiB   = 32
	maxRequestBodyMiB       = 1024
	maxExclusionsPerRoute   = 100
	maxExclusionNote        = 200
	maxCRSRuleID            = 99999999
	// wafLocalIDBase and wafLocalIDMax bound the rule ids McHarbor generates inside one site's WAF.
	// ModSecurity reserves 1-99,999 for local use and the CRS takes 900,000-999,999, so neither the
	// rule set nor an exclusion an operator writes against it can collide with these.
	wafLocalIDBase = 10000
	wafLocalIDMax  = 19999
	// crsParanoiaRuleID and crsThresholdRuleID are the ids crs-setup.conf.example documents (commented
	// out) for setting the blocking paranoia level and the inbound anomaly threshold.
	crsParanoiaRuleID  = 900000
	crsThresholdRuleID = 900110
	wafMarkerPrefix    = "mcharbor route "
)

var (
	exclusionNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	routeIDRe       = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)
)

// exclusionTargets maps an exclusion's target kind onto its SecLang collection.
var exclusionTargets = map[string]string{
	"args":   "ARGS",
	"header": "REQUEST_HEADERS",
	"cookie": "REQUEST_COOKIES",
}

// ParseWAFMode accepts exactly off, detect or block.
func ParseWAFMode(s string) (WAFMode, error) {
	switch WAFMode(s) {
	case WAFOff, WAFDetect, WAFBlock:
		return WAFMode(s), nil
	}
	return "", ErrInvalidWAFMode
}

func (m WAFMode) rank() int {
	switch m {
	case WAFDetect:
		return 1
	case WAFBlock:
		return 2
	}
	return 0
}

// engineDirective is the ctl:ruleEngine value for the mode.
func (m WAFMode) engineDirective() string {
	switch m {
	case WAFDetect:
		return "DetectionOnly"
	case WAFBlock:
		return "On"
	}
	return "Off"
}

// WAFSettings is one environment's rule-set tuning plus when its controller moved to the WAF image.
type WAFSettings struct {
	EnvironmentID    string `json:"environmentId"`
	ParanoiaLevel    int    `json:"paranoiaLevel"`
	InboundThreshold int    `json:"inboundThreshold"`
	// RequestBodyLimitMiB is how much of a request body the rule set reads; past it a block site answers
	// 413 and a detect site inspects only the first part.
	RequestBodyLimitMiB int    `json:"requestBodyLimitMiB"`
	ImageSwitchedAt     string `json:"imageSwitchedAt"`
	UpdatedBy           string `json:"updatedBy"`
	UpdatedAt           string `json:"updatedAt"`
}

func defaultWAFSettings(envID string) WAFSettings {
	return WAFSettings{EnvironmentID: envID, ParanoiaLevel: defaultParanoiaLevel, InboundThreshold: defaultInboundThreshold,
		RequestBodyLimitMiB: defaultRequestBodyMiB}
}

// ValidWAFSettings accepts a paranoia level of 1-4, an inbound threshold of 1-100 and a request body
// limit of 1-1024 MiB (Coraza's own ceiling is 1 GiB).
func ValidWAFSettings(s WAFSettings) error {
	if s.ParanoiaLevel < 1 || s.ParanoiaLevel > 4 || s.InboundThreshold < 1 || s.InboundThreshold > maxInboundThreshold ||
		s.RequestBodyLimitMiB < 1 || s.RequestBodyLimitMiB > maxRequestBodyMiB {
		return ErrInvalidWAFSettings
	}
	return nil
}

// loosens reports whether next inspects less than prev: a lower paranoia level or a higher threshold,
// which the audit records at warning.
func (next WAFSettings) loosens(prev WAFSettings) bool {
	return next.ParanoiaLevel < prev.ParanoiaLevel || next.InboundThreshold > prev.InboundThreshold
}

// WAFExclusion removes one CRS rule, or one rule's look at one named input, from one route.
type WAFExclusion struct {
	ID         string `json:"id"`
	RouteID    string `json:"routeId"`
	Kind       string `json:"kind"`
	RuleID     int    `json:"ruleId"`
	TargetKind string `json:"targetKind"`
	TargetName string `json:"targetName"`
	Note       string `json:"note"`
	CreatedBy  string `json:"createdBy"`
	CreatedAt  string `json:"createdAt"`
}

// ValidExclusion accepts only the structured shapes: a rule id outside McHarbor's own range, and for a
// target exclusion a known collection plus a plain name. Nothing an operator types is SecLang.
func ValidExclusion(e WAFExclusion) error {
	if e.RuleID < 1 || e.RuleID > maxCRSRuleID || (e.RuleID >= wafLocalIDBase && e.RuleID <= wafLocalIDMax) {
		return ErrInvalidExclusion
	}
	if utf8.RuneCountInString(e.Note) > maxExclusionNote {
		return ErrInvalidExclusion
	}
	switch e.Kind {
	case "rule":
		if e.TargetKind != "" || e.TargetName != "" {
			return ErrInvalidExclusion
		}
	case "target":
		if _, ok := exclusionTargets[e.TargetKind]; !ok || !exclusionNameRe.MatchString(e.TargetName) {
			return ErrInvalidExclusion
		}
	default:
		return ErrInvalidExclusion
	}
	return nil
}

// exclusionAction is the ctl action of a validated exclusion.
func exclusionAction(e WAFExclusion) string {
	if e.Kind == "target" {
		return fmt.Sprintf("ctl:ruleRemoveTargetById=%d;%s:%s", e.RuleID, exclusionTargets[e.TargetKind], e.TargetName)
	}
	return fmt.Sprintf("ctl:ruleRemoveById=%d", e.RuleID)
}

// wafRender is what a config needs to carry the firewall: the environment's settings and every route's
// exclusions. nil renders no firewall at all, which is what a stock Caddy image must get.
type wafRender struct {
	Settings   WAFSettings
	Exclusions map[string][]WAFExclusion
}

// wafGlobalOption puts the coraza_waf handler ahead of every other handler of a site, so a request the
// rule set blocks never reaches the wake handler or an upstream.
const wafGlobalOption = "\torder coraza_waf first\n"

// siteNeedsWAF reports whether any route of one host runs the rule set.
func siteNeedsWAF(group []Route) bool {
	for _, r := range group {
		if r.WAFMode != WAFOff && r.WAFMode != "" {
			return true
		}
	}
	return false
}

// validateWAFRoute re-checks what a route contributes to the directives, as every other field is
// re-checked at render.
func validateWAFRoute(r Route, excl []WAFExclusion) error {
	if _, err := ParseWAFMode(string(r.WAFMode)); err != nil {
		return err
	}
	if !routeIDRe.MatchString(r.ID) {
		return fmt.Errorf("%w: route id", ErrInvalidExclusion)
	}
	for _, e := range excl {
		if err := ValidExclusion(e); err != nil {
			return err
		}
	}
	return nil
}

// renderWAFSite writes one site's coraza_waf block. One instance per site keeps the rule set loaded
// once per hostname; each route is told apart by the longest path prefix it owns, recorded in
// TX:MCHARBOR_ROUTE, and its mode and exclusions key on that variable. The site's default engine is
// its strictest route's mode, so a path the prefix rules do not recognise is never inspected less.
func renderWAFSite(b *strings.Builder, group []Route, w *wafRender) error {
	strictest := WAFOff
	for _, r := range group {
		if err := validateWAFRoute(r, w.Exclusions[r.ID]); err != nil {
			return fmt.Errorf("route %s: %w", r.ID, err)
		}
		if r.WAFMode.rank() > strictest.rank() {
			strictest = r.WAFMode
		}
	}
	if err := ValidWAFSettings(w.Settings); err != nil {
		return err
	}
	ordered := wafBuckets(group)

	id := wafLocalIDBase
	next := func() int { id++; return id - 1 }
	line := func(format string, args ...any) { fmt.Fprintf(b, "\t\t\t"+format+"\n", args...) }

	b.WriteString("\tcoraza_waf {\n")
	b.WriteString("\t\tload_owasp_crs\n")
	b.WriteString("\t\tdirectives `\n")
	line("Include @coraza.conf-recommended")
	line("Include @crs-setup.conf.example")
	line("SecRuleEngine %s", strictest.engineDirective())
	line("SecAuditEngine Off")
	// Body limits are stated rather than inherited from coraza.conf-recommended. The limit action itself
	// ignores the per-request engine, so it only stops reading; the 413 comes from a rule, which follows
	// each route's ctl:ruleEngine: a block route refuses an oversized body, a detect route only logs it.
	line("SecRequestBodyAccess On")
	line("SecRequestBodyLimit %d", w.Settings.RequestBodyLimitMiB<<20)
	line("SecRequestBodyLimitAction ProcessPartial")
	line("SecResponseBodyAccess Off")
	line(`SecAction "id:%d,phase:1,pass,nolog,t:none,setvar:tx.blocking_paranoia_level=%d"`, crsParanoiaRuleID, w.Settings.ParanoiaLevel)
	line(`SecAction "id:%d,phase:1,pass,nolog,t:none,setvar:tx.inbound_anomaly_score_threshold=%d"`, crsThresholdRuleID, w.Settings.InboundThreshold)
	// Route selection mirrors Caddy's path matcher: dot segments and doubled slashes resolved, compared
	// case-insensitively, longest prefix last so it wins. A path still holding a "%" after decoding is
	// one the two may read differently, so it is tagged with no route and gets the strictest mode.
	for _, bk := range ordered {
		if bk.prefix == "" {
			line(`SecAction "id:%d,phase:1,pass,nolog,setvar:'tx.mcharbor_route=%s'"`, next(), bk.served.ID)
		} else {
			line(`SecRule REQUEST_FILENAME "@beginsWith %s" "id:%d,phase:1,pass,nolog,t:none,t:normalizePath,t:lowercase,setvar:'tx.mcharbor_route=%s'"`,
				bk.prefix, next(), bk.served.ID)
		}
	}
	line(`SecRule REQUEST_FILENAME "@contains %%" "id:%d,phase:1,pass,nolog,t:none,setvar:'tx.mcharbor_route=%s'"`, next(), wafNoRoute)
	for _, bk := range ordered {
		line(`SecRule TX:MCHARBOR_ROUTE "@streq %s" "id:%d,phase:1,pass,nolog,ctl:ruleEngine=%s"`, bk.served.ID, next(), bk.mode.engineDirective())
		for _, e := range w.Exclusions[bk.served.ID] {
			line(`SecRule TX:MCHARBOR_ROUTE "@streq %s" "id:%d,phase:1,pass,nolog,%s"`, bk.served.ID, next(), exclusionAction(e))
		}
	}
	line(`SecRule INBOUND_DATA_ERROR "@eq 1" "id:%d,phase:2,t:none,deny,status:413,log,msg:'request body over limit'"`, next())
	line("Include @owasp_crs/*.conf")
	for _, bk := range ordered {
		if bk.mode == WAFOff {
			continue
		}
		line(`SecRule TX:MCHARBOR_ROUTE "@streq %s" "id:%d,phase:5,pass,log,msg:'%s%s',chain"`, bk.served.ID, next(), wafMarkerPrefix, bk.served.ID)
		line(`	SecRule TX:BLOCKING_INBOUND_ANOMALY_SCORE "@gt 0" "t:none"`)
	}
	if id-1 > wafLocalIDMax {
		return fmt.Errorf("%w: too many generated rules on one site", ErrInvalidExclusion)
	}
	b.WriteString("\t\t`\n")
	b.WriteString("\t}\n")
	return nil
}

// wafBucket is the routes of one site that share a normalized path prefix. Caddy serves only the first of
// them in handle order; the firewall tags that one and gives it the strictest mode of the bucket, so a
// duplicate saved before duplicates were refused can never weaken what the served route gets.
type wafBucket struct {
	prefix string
	served Route
	mode   WAFMode
}

// wafBuckets groups a site's routes, given in the order renderCaddyfile writes their handle blocks, by
// normalized prefix, and returns the buckets shortest prefix first so the longest match is tagged last.
// Caddy stable-sorts handle blocks by matcher length, and tied prefixes render identical matchers, so the
// first route of a tie in file order is the one Caddy serves.
func wafBuckets(group []Route) []*wafBucket {
	byPrefix := map[string]*wafBucket{}
	var out []*wafBucket
	for _, r := range group {
		mode := r.WAFMode
		if mode == "" {
			mode = WAFOff
		}
		key := wafPrefix(r)
		if bk, ok := byPrefix[key]; ok {
			if mode.rank() > bk.mode.rank() {
				bk.mode = mode
			}
			continue
		}
		bk := &wafBucket{prefix: key, served: r, mode: mode}
		byPrefix[key] = bk
		out = append(out, bk)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if len(out[i].prefix) != len(out[j].prefix) {
			return len(out[i].prefix) < len(out[j].prefix)
		}
		return out[i].prefix < out[j].prefix
	})
	return out
}

// wafNoRoute is the route tag of a request whose path the firewall will not attribute to a route; no
// route's mode or exclusions apply to it, so the site's strictest mode does.
const wafNoRoute = "-"

// wafPrefix is the path prefix as the route's Caddy matcher reads it: without a trailing slash, and lower
// case because Caddy's path matcher is case-insensitive.
func wafPrefix(r Route) string {
	return strings.ToLower(strings.TrimRight(r.PathPrefix, "/"))
}
