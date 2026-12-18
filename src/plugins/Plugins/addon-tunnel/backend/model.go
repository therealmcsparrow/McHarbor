// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "errors"

// Providers a tunnel can run on.
const (
	ProviderCloudflare = "cloudflare"
	ProviderTailscale  = "tailscale"
)

// Placements of the connector container: one per environment, or a sidecar on one stack's network.
const (
	PlacementEnvironment = "environment"
	PlacementStack       = "stack"
)

// Tunnel is one managed connector and the provider settings that go with it. Secrets are held
// as vault names only: no value is ever stored by the plugin or returned by the API.
type Tunnel struct {
	ID             string `json:"id"`
	EnvironmentID  string `json:"environmentId"`
	Name           string `json:"name"`
	Provider       string `json:"provider"`
	Placement      string `json:"placement"`
	Stack          string `json:"stack"`
	Network        string `json:"network"`
	TokenSecret    string `json:"tokenSecret"`
	APITokenSecret string `json:"apiTokenSecret"`
	AccountID      string `json:"accountId"`
	TunnelID       string `json:"tunnelId"`
	ZoneID         string `json:"zoneId"`
	ZoneName       string `json:"zoneName"`
	NodeName       string `json:"nodeName"`
	TailnetDomain  string `json:"tailnetDomain"`
	Container      string `json:"container"`
	LastError      string `json:"lastError"`
	State          string `json:"state"`
	Exposures      int    `json:"exposures"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt"`
}

// TunnelInput is the body of a tunnel create. Only the fields of the chosen provider may be set.
type TunnelInput struct {
	Name           string `json:"name"`
	Provider       string `json:"provider"`
	Placement      string `json:"placement"`
	Stack          string `json:"stack"`
	Network        string `json:"network"`
	TokenSecret    string `json:"tokenSecret"`
	APITokenSecret string `json:"apiTokenSecret"`
	AccountID      string `json:"accountId"`
	TunnelID       string `json:"tunnelId"`
	ZoneID         string `json:"zoneId"`
	ZoneName       string `json:"zoneName"`
	NodeName       string `json:"nodeName"`
	TailnetDomain  string `json:"tailnetDomain"`
}

// Exposure is one stack service published through a tunnel under a hostname.
type Exposure struct {
	ID         string `json:"id"`
	TunnelID   string `json:"tunnelId"`
	Hostname   string `json:"hostname"`
	Target     string `json:"target"`
	Port       int    `json:"port"`
	ListenPort int    `json:"listenPort"`
	Funnel     bool   `json:"funnel"`
	ManagedBy  string `json:"managedBy"`
	LastError  string `json:"lastError"`
	CreatedAt  string `json:"createdAt"`
	// DNSRecordID is the Cloudflare record this exposure created, the only one it may ever delete.
	DNSRecordID string `json:"-"`
	// Container is the name of the container the exposure was made for. The exposure is live only while
	// that same container is running and reachable on the connector's network.
	Container string `json:"container"`
	// Suspended marks an exposure whose target container is stopped or gone: Cloudflare answers 503 for
	// it and a Tailscale node stops serving it, until the container is back.
	Suspended   bool   `json:"suspended"`
	SuspendedAt string `json:"suspendedAt"`
}

// ExposureInput is the body of an expose. ListenPort and Funnel apply to Tailscale only.
// ConfirmFunnel must be true for a Funnel exposure: it opens the service to the whole internet.
type ExposureInput struct {
	Hostname      string `json:"hostname"`
	Target        string `json:"target"`
	Port          int    `json:"port"`
	ListenPort    int    `json:"listenPort"`
	Funnel        bool   `json:"funnel"`
	ConfirmFunnel bool   `json:"confirmFunnel"`
}

// TargetInfo is a container a tunnel may publish: its dial name and the ports it exposes.
type TargetInfo struct {
	Name      string `json:"name"`
	Container string `json:"container"`
	Ports     []int  `json:"ports"`
}

// Sentinel errors the handler maps onto status codes and message codes.
var (
	ErrInvalidConfig  = errors.New("tunnel: invalid settings")
	ErrInvalidHost    = errors.New("tunnel: invalid hostname")
	ErrInvalidTarget  = errors.New("tunnel: invalid target")
	ErrInvalidPort    = errors.New("tunnel: invalid port")
	ErrTunnelNotFound = errors.New("tunnel: tunnel not found")
	ErrTunnelExists   = errors.New("tunnel: tunnel name already used")
	ErrExposureGone   = errors.New("tunnel: exposure not found")
	ErrExposureExists = errors.New("tunnel: hostname already exposed elsewhere")
	ErrPortsExhausted = errors.New("tunnel: no free tailscale https port")
	ErrNoProvider     = errors.New("tunnel: no tunnel serves this hostname")
	// ErrForeignRule is a hostname the tunnel's ingress already routes; the plugin never overwrites a rule it did not write.
	ErrForeignRule = errors.New("tunnel: the hostname already has an ingress rule")
	// ErrForeignDNS is a hostname that already has a DNS record; the plugin never overwrites a record it did not create.
	ErrForeignDNS = errors.New("tunnel: the hostname already has a DNS record")
	// ErrDottedTarget is a container that exists but has a dot in its name, which is never dialled.
	ErrDottedTarget = errors.New("tunnel: the container's name contains a dot")
	// ErrConfirmRequired is a Funnel exposure without the explicit second confirmation.
	ErrConfirmRequired = errors.New("tunnel: funnel needs explicit confirmation")
	// ErrContainerPermission is a user without containers.manage where a container would be attached to the tunnel network.
	ErrContainerPermission = errors.New("tunnel: containers.manage is required in this environment")
	ErrDockerConn          = errors.New("docker connection failed")
)
