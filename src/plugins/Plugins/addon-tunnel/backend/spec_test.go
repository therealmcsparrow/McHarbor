// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

const secretValue = "tunnel-secret-value-123"

var reDigestPin = regexp.MustCompile(`@sha256:[0-9a-f]{64}$`)

func cfTunnel() Tunnel {
	return Tunnel{ID: "abcdef0123456789abcdef01", Name: "edge", Provider: ProviderCloudflare, Placement: PlacementEnvironment,
		TokenSecret: "cf-connector", APITokenSecret: "cf-api", AccountID: testAccount, TunnelID: testTunnel,
		ZoneID: testZone, ZoneName: "example.com"}
}

func tsTunnel() Tunnel {
	return Tunnel{ID: "fedcba9876543210fedcba98", Name: "home", Provider: ProviderTailscale, Placement: PlacementStack,
		Stack: "shop", TokenSecret: "ts-key", NodeName: "shop", TailnetDomain: "tail1234.ts.net"}
}

func TestSpecsPinImagesByDigest(t *testing.T) {
	for _, tn := range []Tunnel{cfTunnel(), tsTunnel()} {
		spec, err := buildSpec(tn, secretValue, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !reDigestPin.MatchString(spec.Image) {
			t.Errorf("%s image %q is not pinned by digest", tn.Provider, spec.Image)
		}
	}
}

func TestSpecsLabelEverythingAndNameByTunnelID(t *testing.T) {
	for _, tn := range []Tunnel{cfTunnel(), tsTunnel()} {
		spec, _ := buildSpec(tn, secretValue, nil)
		if spec.Labels[managedLabel] != "true" || spec.Labels[tunnelIDLabel] != tn.ID ||
			spec.Labels[providerLabel] != tn.Provider || spec.Labels[placementLabel] != tn.Placement {
			t.Errorf("%s labels = %v", tn.Provider, spec.Labels)
		}
		if spec.Name != "mcharbor-tunnel-"+tn.ID[:12] {
			t.Errorf("name = %s", spec.Name)
		}
	}
}

// assertSecretOnlyInFiles fails when the secret appears anywhere in the spec except the file bodies:
// environment, command, user, labels, volumes, names, whatever field a future change adds.
func assertSecretOnlyInFiles(t *testing.T, spec ContainerSpec, secret string) {
	t.Helper()
	withoutFiles := spec
	withoutFiles.Files = nil
	if dump := fmt.Sprintf("%+v", withoutFiles); strings.Contains(dump, secret) {
		t.Errorf("the secret is in the container spec outside its files: %s", dump)
	}
}

func TestTheSecretOnlyEverTravelsAsAFile(t *testing.T) {
	for _, tn := range []Tunnel{cfTunnel(), tsTunnel()} {
		spec, _ := buildSpec(tn, secretValue, nil)
		assertSecretOnlyInFiles(t, spec, secretValue)
		var tokenFile *FileSpec
		for i := range spec.Files {
			if spec.Files[i].Path == tokenPath {
				tokenFile = &spec.Files[i]
			}
		}
		if tokenFile == nil || string(tokenFile.Body) != secretValue || tokenFile.Mode != 0o400 {
			t.Errorf("%s: token file = %+v", tn.Provider, tokenFile)
		}
	}
}

func TestCloudflaredReadsTheTokenFileAndRunsAsNonroot(t *testing.T) {
	spec, _ := buildSpec(cfTunnel(), secretValue, nil)
	if strings.Join(spec.Cmd, " ") != "tunnel run --token-file "+tokenPath {
		t.Fatalf("cmd = %v", spec.Cmd)
	}
	if spec.User != "65532" || spec.Files[0].UID != 65532 {
		t.Fatalf("user = %s file uid = %d", spec.User, spec.Files[0].UID)
	}
}

func TestPlacementDecidesTheNetworks(t *testing.T) {
	env, _ := buildSpec(cfTunnel(), secretValue, nil)
	if len(env.ManagedNetworks) != 1 || env.Network != env.ManagedNetworks[0] || env.StackProject != "" {
		t.Fatalf("environment placement: %v / %v", env.Network, env.ManagedNetworks)
	}
	stack, _ := buildSpec(tsTunnel(), secretValue, nil)
	if len(stack.ManagedNetworks) != 0 || stack.Network != "shop_default" || stack.StackProject != "shop" {
		t.Fatalf("stack placement joins the stack network without owning it: %v / %v", stack.Network, stack.ManagedNetworks)
	}
	custom := tsTunnel()
	custom.Network = "shop_backend"
	if spec, _ := buildSpec(custom, secretValue, nil); spec.Network != "shop_backend" || spec.StackProject != "shop" {
		t.Fatalf("explicit network ignored: %v", spec.Network)
	}
}

func TestASidecarNeverJoinsHostBridgeOrNoneNetworks(t *testing.T) {
	for _, n := range []string{"host", "bridge", "none", "default", "HOST", "ingress"} {
		tn := tsTunnel()
		tn.Network = n
		if _, err := buildSpec(tn, secretValue, nil); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("network %q: err = %v", n, err)
		}
		in := tsInput()
		in.Network = n
		if err := in.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("input network %q accepted: %v", n, err)
		}
	}
}

func TestOnlyTheStacksOwnNetworkQualifies(t *testing.T) {
	if !networkBelongsToProject(map[string]string{composeProjectLabel: "shop"}, "shop") {
		t.Error("the stack's own network was refused")
	}
	for name, labels := range map[string]map[string]string{
		"another stack": {composeProjectLabel: "other"},
		"unlabelled":    {},
		"nil":           nil,
	} {
		if networkBelongsToProject(labels, "shop") {
			t.Errorf("%s network accepted for stack shop", name)
		}
	}
	if networkBelongsToProject(map[string]string{composeProjectLabel: ""}, "") {
		t.Error("an empty project must never match")
	}
}

func TestTailscaleSpecKeepsStateAndWritesTheServeConfig(t *testing.T) {
	spec, err := buildSpec(tsTunnel(), secretValue, []Exposure{{Target: "web", Port: 80, ListenPort: 443}})
	if err != nil {
		t.Fatal(err)
	}
	env := strings.Join(spec.Env, "\n")
	for _, want := range []string{"TS_HOSTNAME=shop", "TS_USERSPACE=true", "TS_SERVE_CONFIG=" + servePath, "--auth-key=file:" + tokenPath} {
		if !strings.Contains(env, want) {
			t.Errorf("env lacks %q: %s", want, env)
		}
	}
	if len(spec.Volumes) != 1 {
		t.Fatalf("volumes = %v", spec.Volumes)
	}
	var serve string
	for _, f := range spec.Files {
		if f.Path == servePath {
			serve = string(f.Body)
		}
	}
	if !strings.Contains(serve, "http://web:80") {
		t.Fatalf("serve config = %s", serve)
	}
}

func TestNoSpecAsksForHostNetworkOrExtraPrivilege(t *testing.T) {
	// ContainerSpec has no field for capabilities or privileged mode, the engine always drops every
	// capability, and it has exactly one Network, set as the container's network mode.
	for _, tn := range []Tunnel{cfTunnel(), tsTunnel()} {
		spec, _ := buildSpec(tn, secretValue, nil)
		if !validNetworkName(spec.Network) {
			t.Errorf("%s joins the %s network", tn.Provider, spec.Network)
		}
	}
}
