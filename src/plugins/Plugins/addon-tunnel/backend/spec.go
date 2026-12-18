// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "fmt"

// Connector images, pinned by the digest of the multi-arch index published as :latest on 2026-12-18.
// A moving tag would let an upstream push change what runs next to the operator's services.
const (
	cloudflaredImage = "cloudflare/cloudflared@sha256:1984c699f48667554b8249e4f4953bf3d217ec20a9f6974a3770fb79712087e4"
	tailscaleImage   = "tailscale/tailscale@sha256:72c1e19e0aedca96b8533bbb0b4368564410ff20b17e53b804eb6c1f04a31be4"
)

// Labels every object the plugin creates carries. The janitor and the removal path act on a
// container or network only when managedLabel is "true", so nothing the operator runs is ever touched.
const (
	managedLabel   = "mcharbor.tunnel.managed"
	tunnelIDLabel  = "mcharbor.tunnel.id"
	providerLabel  = "mcharbor.tunnel.provider"
	placementLabel = "mcharbor.tunnel.placement"
	// environmentLabel scopes a connector to the environment that created it, so a sweep in one
	// environment never removes another's.
	environmentLabel = "mcharbor.tunnel.environment"
	// composeProjectLabel is the label Docker Compose puts on a stack's containers and networks.
	composeProjectLabel = "com.docker.compose.project"
	// composeServiceLabel names a container's compose service, a stable DNS alias on the stack network.
	composeServiceLabel = "com.docker.compose.service"
)

const (
	tokenPath = "/run/mcharbor/token"
	servePath = "/config/serve.json"
	// cloudflaredUID is the nonroot user the cloudflared image runs as.
	cloudflaredUID = 65532
)

// FileSpec is a file written into the container before it starts. A secret is delivered this way
// rather than in the environment, which `docker inspect` and every sibling process can read.
type FileSpec struct {
	Path string
	Body []byte
	Mode int64
	UID  int
}

// ContainerSpec is everything the engine needs to create one connector. It holds no behaviour, so
// the shape of the container is testable without a Docker daemon.
type ContainerSpec struct {
	Name   string
	Image  string
	Labels map[string]string
	Env    []string
	Cmd    []string
	User   string
	// Network is the one network the connector joins, set as the container's network mode so it never
	// touches the default bridge. A connector has exactly one: more would let it reach what the tunnel
	// was not scoped to.
	Network string
	// StackProject is the compose project Network must belong to; empty when the tunnel owns Network.
	StackProject string
	// ManagedNetworks are created (labelled) when missing and removed with the tunnel.
	ManagedNetworks []string
	// Volumes maps a managed volume name to its mount path.
	Volumes map[string]string
	Files   []FileSpec
}

func (t Tunnel) short() string {
	if len(t.ID) > 12 {
		return t.ID[:12]
	}
	return t.ID
}

// containerName is the connector's container name.
func (t Tunnel) containerName() string { return "mcharbor-tunnel-" + t.short() }

// networkName is the dedicated network an environment-placed connector lives on.
func (t Tunnel) networkName() string { return "mcharbor-tunnel-" + t.short() }

// stateVolume is the tailscale node state, kept so a restart does not register a new node.
func (t Tunnel) stateVolume() string { return "mcharbor-tunnel-" + t.short() + "-state" }

// joinedNetwork is the network targets are reached on: the stack's own for a sidecar, the tunnel's own otherwise.
func (t Tunnel) joinedNetwork() string {
	if t.Placement == PlacementStack {
		if t.Network != "" {
			return t.Network
		}
		return t.Stack + "_default"
	}
	return t.networkName()
}

// buildSpec derives the container for a tunnel. secret is the resolved connector token or auth key.
//
// Neither connector uses the host network or any added capability: cloudflared only dials out, and
// tailscale runs in userspace-networking mode, so the connector is an ordinary container that can
// reach exactly the networks it is joined to.
func buildSpec(t Tunnel, secret string, exposures []Exposure) (ContainerSpec, error) {
	spec := ContainerSpec{
		Name: t.containerName(),
		Labels: map[string]string{
			managedLabel: "true", tunnelIDLabel: t.ID, providerLabel: t.Provider, placementLabel: t.Placement,
			environmentLabel: t.EnvironmentID,
		},
		Network: t.joinedNetwork(),
	}
	if !validNetworkName(spec.Network) {
		return ContainerSpec{}, fmt.Errorf("%w: connectors may not join the %s network", ErrInvalidConfig, spec.Network)
	}
	if t.Placement == PlacementEnvironment {
		spec.ManagedNetworks = []string{t.networkName()}
	} else {
		spec.StackProject = t.Stack
	}
	switch t.Provider {
	case ProviderCloudflare:
		spec.Image = cloudflaredImage
		spec.User = fmt.Sprint(cloudflaredUID)
		spec.Cmd = []string{"tunnel", "run", "--token-file", tokenPath}
		spec.Files = []FileSpec{{Path: tokenPath, Body: []byte(secret), Mode: 0o400, UID: cloudflaredUID}}
	case ProviderTailscale:
		serve, err := buildServeConfig(exposures)
		if err != nil {
			return ContainerSpec{}, err
		}
		spec.Image = tailscaleImage
		spec.Env = []string{
			"TS_HOSTNAME=" + t.NodeName,
			"TS_STATE_DIR=/var/lib/tailscale",
			"TS_USERSPACE=true",
			"TS_AUTH_ONCE=true",
			"TS_SERVE_CONFIG=" + servePath,
			"TS_EXTRA_ARGS=--auth-key=file:" + tokenPath,
		}
		spec.Volumes = map[string]string{t.stateVolume(): "/var/lib/tailscale"}
		spec.Files = []FileSpec{
			{Path: tokenPath, Body: []byte(secret), Mode: 0o400},
			{Path: servePath, Body: serve, Mode: 0o644},
		}
	default:
		return ContainerSpec{}, fmt.Errorf("%w: provider %q", ErrInvalidConfig, t.Provider)
	}
	return spec, nil
}
