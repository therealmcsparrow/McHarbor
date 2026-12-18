// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/netip"
	"regexp"
	"strings"
)

var (
	reName      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,40}$`)
	reDockerRef = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	reLabel     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	reHex32     = regexp.MustCompile(`^[0-9a-f]{32}$`)
	reUUID      = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	reSecret    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:/-]{0,127}$`)
)

// bad wraps ErrInvalidConfig with the offending field, which the handler returns as detail.
func bad(field, why string) error {
	return fmt.Errorf("%w: %s %s", ErrInvalidConfig, field, why)
}

// ValidHost accepts a lower-case DNS name of at least two labels.
func ValidHost(h string) error {
	if len(h) == 0 || len(h) > 253 || h != strings.ToLower(h) {
		return ErrInvalidHost
	}
	labels := strings.Split(h, ".")
	if len(labels) < 2 {
		return ErrInvalidHost
	}
	for _, l := range labels {
		if !reLabel.MatchString(l) {
			return ErrInvalidHost
		}
	}
	return nil
}

// hostAliases are names that reach the Docker host or its LAN instead of a container.
var hostAliases = map[string]bool{
	"localhost": true, "host.docker.internal": true, "gateway.docker.internal": true,
	"host.containers.internal": true, "host-gateway": true, "kubernetes.docker.internal": true,
}

// ValidTarget accepts the syntax of a container or compose service name and refuses what can only be
// somewhere else: an address, a loopback or host alias, or anything with a scheme or port. Whether the
// name is a real container the tunnel may reach is decided against the environment's containers.
func ValidTarget(t string) error {
	if !reDockerRef.MatchString(t) || hostAliases[strings.ToLower(t)] {
		return ErrInvalidTarget
	}
	if _, err := netip.ParseAddr(t); err == nil {
		return ErrInvalidTarget
	}
	return nil
}

// refusedNetworks are the networks a connector may never join: they give it the host's network or the
// shared default bridge, and so reach containers that are not part of the tunnel's scope.
var refusedNetworks = map[string]bool{"host": true, "bridge": true, "none": true, "default": true, "ingress": true, "docker_gwbridge": true}

// validNetworkName refuses the built-in networks and anything that is not a plain network name.
func validNetworkName(n string) bool {
	return reDockerRef.MatchString(n) && !refusedNetworks[strings.ToLower(n)]
}

// ValidPort accepts 1-65535.
func ValidPort(p int) error {
	if p < 1 || p > 65535 {
		return ErrInvalidPort
	}
	return nil
}

// Normalize trims and lower-cases the identifiers of a tunnel input in place.
func (in *TunnelInput) Normalize() {
	for _, p := range []*string{&in.Name, &in.Provider, &in.Placement, &in.Stack, &in.Network, &in.TokenSecret,
		&in.APITokenSecret, &in.AccountID, &in.TunnelID, &in.ZoneID, &in.ZoneName, &in.NodeName, &in.TailnetDomain} {
		*p = strings.TrimSpace(*p)
	}
	in.Name, in.Provider, in.Placement = strings.ToLower(in.Name), strings.ToLower(in.Provider), strings.ToLower(in.Placement)
	in.ZoneName, in.NodeName, in.TailnetDomain = strings.ToLower(in.ZoneName), strings.ToLower(in.NodeName), strings.ToLower(in.TailnetDomain)
	in.AccountID, in.ZoneID, in.TunnelID = strings.ToLower(in.AccountID), strings.ToLower(in.ZoneID), strings.ToLower(in.TunnelID)
}

// Validate checks the shared fields, the placement and then the settings of the chosen provider.
// A field that belongs to the other provider is refused so a typo cannot be silently ignored.
func (in TunnelInput) Validate() error {
	if !reName.MatchString(in.Name) {
		return bad("name", "must be lower-case letters, digits and - (1-41 characters)")
	}
	if !reSecret.MatchString(in.TokenSecret) {
		return bad("tokenSecret", "must name a vault secret")
	}
	switch in.Placement {
	case PlacementEnvironment:
		if in.Stack != "" || in.Network != "" {
			return bad("stack", "applies to the stack placement only")
		}
	case PlacementStack:
		if !reDockerRef.MatchString(in.Stack) {
			return bad("stack", "must be a compose project name")
		}
		if in.Network != "" && !validNetworkName(in.Network) {
			return bad("network", "must be a network of the stack, never host, bridge or none")
		}
	default:
		return bad("placement", "must be environment or stack")
	}
	switch in.Provider {
	case ProviderCloudflare:
		return in.validateCloudflare()
	case ProviderTailscale:
		return in.validateTailscale()
	default:
		return bad("provider", "must be cloudflare or tailscale")
	}
}

func (in TunnelInput) validateCloudflare() error {
	switch {
	case !reHex32.MatchString(in.AccountID):
		return bad("accountId", "must be the 32-character Cloudflare account id")
	case !reUUID.MatchString(in.TunnelID):
		return bad("tunnelId", "must be the tunnel's UUID")
	case !reHex32.MatchString(in.ZoneID):
		return bad("zoneId", "must be the 32-character zone id")
	case ValidHost(in.ZoneName) != nil:
		return bad("zoneName", "must be the zone's DNS name, such as example.com")
	case !reSecret.MatchString(in.APITokenSecret):
		return bad("apiTokenSecret", "must name the vault secret holding the Cloudflare API token")
	case in.NodeName != "" || in.TailnetDomain != "":
		return bad("nodeName", "applies to tailscale only")
	}
	return nil
}

func (in TunnelInput) validateTailscale() error {
	switch {
	case !reLabel.MatchString(in.NodeName):
		return bad("nodeName", "must be a single DNS label, the node's Tailscale hostname")
	case !strings.HasSuffix(in.TailnetDomain, ".ts.net") || ValidHost(in.TailnetDomain) != nil:
		return bad("tailnetDomain", "must be your tailnet's name ending in .ts.net")
	case in.AccountID != "" || in.TunnelID != "" || in.ZoneID != "" || in.ZoneName != "" || in.APITokenSecret != "":
		return bad("accountId", "applies to cloudflare only")
	}
	return nil
}

// ServesHost reports whether the tunnel can publish host: a Cloudflare tunnel serves its zone and
// everything under it, a Tailscale node serves its own MagicDNS name.
func (t Tunnel) ServesHost(host string) bool {
	switch t.Provider {
	case ProviderCloudflare:
		return host == t.ZoneName || strings.HasSuffix(host, "."+t.ZoneName)
	case ProviderTailscale:
		return t.TailnetDomain != "" && host == t.NodeName+"."+t.TailnetDomain
	}
	return false
}
