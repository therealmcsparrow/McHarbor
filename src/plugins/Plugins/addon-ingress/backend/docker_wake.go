// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"
)

// wakeNetwork is the network a parked route's forward_auth reaches the wake handler over. Only the
// controller and the wake host join it, never a route target, so a routed workload cannot reach the
// wake host (McHarbor) through it.
const wakeNetwork = "mcharbor-wake"

// probeTimeoutSeconds bounds one TCP probe of a route target.
const probeTimeoutSeconds = 2

// ErrProbeUnsupported means the controller image cannot probe a target (no nc), so readiness is left
// to the host's own checks.
var ErrProbeUnsupported = errors.New("ingress: the controller cannot probe targets")

// WakeEndpoint is a container on the wake network: its id, its address there and, for a member list, its
// name and compose project.
type WakeEndpoint struct {
	ContainerID string `json:"containerId"`
	IP          string `json:"ip"`
	Name        string `json:"name,omitempty"`
	Project     string `json:"project,omitempty"`
}

// wakeNetEngine joins the controller and a wake host to the wake network and lists who is on it now.
type wakeNetEngine interface {
	JoinWakeNetwork(ctx context.Context, envID, container string) (WakeEndpoint, error)
	// WakeMembers lists every container on the wake network as Docker reports it now; none when the
	// network does not exist.
	WakeMembers(ctx context.Context, envID string) ([]WakeEndpoint, error)
}

// probeEngine checks from inside the controller that a target accepts TCP connections.
type probeEngine interface {
	ProbeTarget(ctx context.Context, envID, host string, port int) (bool, error)
}

var (
	_ wakeNetEngine = (*moby)(nil)
	_ probeEngine   = (*moby)(nil)
)

// JoinWakeNetwork creates the wake network when missing and connects the controller and the wake host to
// it. Both are idempotent, so it runs on every reload: a recreated controller or McHarbor container has
// lost the network.
func (m *moby) JoinWakeNetwork(ctx context.Context, envID, container string) (WakeEndpoint, error) {
	cli, err := m.client(envID)
	if err != nil {
		return WakeEndpoint{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	if err := ensureWakeNetwork(ctx, cli, container); err != nil {
		return WakeEndpoint{}, err
	}
	var ep WakeEndpoint
	for _, name := range []string{controllerContainer, container} {
		res, err := cli.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
		if err != nil {
			return WakeEndpoint{}, fmt.Errorf("inspecting %s: %w", name, err)
		}
		joined := false
		if res.Container.NetworkSettings != nil {
			if n, ok := res.Container.NetworkSettings.Networks[wakeNetwork]; ok && n != nil {
				joined = true
				if name == container && n.IPAddress.IsValid() {
					ep = WakeEndpoint{ContainerID: res.Container.ID, IP: n.IPAddress.String()}
				}
			}
		}
		if joined {
			continue
		}
		if _, err := cli.NetworkConnect(ctx, wakeNetwork, client.NetworkConnectOptions{Container: name}); err != nil && !cerrdefs.IsConflict(err) {
			return WakeEndpoint{}, fmt.Errorf("connecting %s to the wake network: %w", name, err)
		}
		if name == container {
			again, err := cli.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
			if err == nil && again.Container.NetworkSettings != nil {
				if n, ok := again.Container.NetworkSettings.Networks[wakeNetwork]; ok && n != nil && n.IPAddress.IsValid() {
					ep = WakeEndpoint{ContainerID: again.Container.ID, IP: n.IPAddress.String()}
				}
			}
		}
	}
	return ep, nil
}

// ErrWakeNetworkNotInternal refuses to park while the wake network exists without the internal flag (an
// early build made it so) and a container other than the proxy and the wake host is on it.
var ErrWakeNetworkNotInternal = errors.New("the mcharbor-wake network is not internal and a container other than the proxy and McHarbor is on it: disconnect that container or remove the network, then park again")

// ensureWakeNetwork creates the wake network as internal when it is missing. One an early build made
// without the flag is recreated as internal when only the proxy and the wake host are on it, and
// refused with ErrWakeNetworkNotInternal when anything else is.
func ensureWakeNetwork(ctx context.Context, cli *client.Client, wakeHost string) error {
	res, err := cli.NetworkInspect(ctx, wakeNetwork, client.NetworkInspectOptions{})
	switch {
	case err == nil:
		if res.Network.Internal {
			return nil
		}
		for _, ep := range res.Network.Containers {
			if ep.Name != controllerContainer && ep.Name != wakeHost {
				return ErrWakeNetworkNotInternal
			}
		}
		for _, ep := range res.Network.Containers {
			if _, err := cli.NetworkDisconnect(ctx, wakeNetwork, client.NetworkDisconnectOptions{Container: ep.Name, Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
				return fmt.Errorf("disconnecting %s from the old wake network: %w", ep.Name, err)
			}
		}
		if _, err := cli.NetworkRemove(ctx, wakeNetwork, client.NetworkRemoveOptions{}); err != nil && !cerrdefs.IsNotFound(err) {
			return fmt.Errorf("removing the old wake network: %w", err)
		}
	case !cerrdefs.IsNotFound(err):
		return fmt.Errorf("inspecting the wake network: %w", err)
	}
	// Internal: the network carries proxy-to-McHarbor traffic only and gives no route out; both still
	// reach the world through their other networks. IPv6 off keeps it to the one IPv4 address the
	// host's guard knows.
	ipv6 := false
	_, err = cli.NetworkCreate(ctx, wakeNetwork, client.NetworkCreateOptions{Driver: "bridge", Internal: true, EnableIPv6: &ipv6,
		Labels: map[string]string{managedLabel: "true"}})
	if err != nil && !cerrdefs.IsConflict(err) {
		return fmt.Errorf("creating the wake network: %w", err)
	}
	return nil
}

// ProbeTarget runs `nc -z` in the controller, which sits on the ingress network with the targets, so the
// answer is what the proxy itself would get. host and port are validated route fields and go in as
// separate arguments, never through a shell.
func (m *moby) ProbeTarget(ctx context.Context, envID, host string, port int) (bool, error) {
	cli, err := m.client(envID)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	ex, err := cli.ExecCreate(ctx, controllerContainer, client.ExecCreateOptions{
		Cmd: []string{"nc", "-z", "-w", strconv.Itoa(probeTimeoutSeconds), host, strconv.Itoa(port)},
	})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return false, ErrNoController
		}
		// Anything else (a busy daemon, a controller restarting) is "not yet": the host asks again.
		return false, nil
	}
	if _, err := cli.ExecStart(ctx, ex.ID, client.ExecStartOptions{Detach: true}); err != nil {
		return probeStartOutcome(err)
	}
	code, err := waitExec(ctx, cli, ex.ID)
	if err != nil {
		return false, nil
	}
	return probeExitOutcome(code)
}

// probeStartOutcome reads a failed exec start: only a missing nc means the controller cannot probe at
// all; any other failure is "not ready" and is retried.
func probeStartOutcome(err error) (bool, error) {
	if strings.Contains(strings.ToLower(err.Error()), "executable file not found") {
		return false, ErrProbeUnsupported
	}
	return false, nil
}

// probeExitOutcome reads nc's exit code: 0 answers, 127 is the shell's "command not found", anything else
// is a target that does not answer yet.
func probeExitOutcome(code int) (bool, error) {
	switch code {
	case 0:
		return true, nil
	case 127:
		return false, ErrProbeUnsupported
	default:
		return false, nil
	}
}

// WakeMembers lists the wake network's containers with their addresses, names and compose projects.
func (m *moby) WakeMembers(ctx context.Context, envID string) ([]WakeEndpoint, error) {
	cli, err := m.client(envID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, dockerCallTimeout)
	defer cancel()
	res, err := cli.NetworkInspect(ctx, wakeNetwork, client.NetworkInspectOptions{})
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return []WakeEndpoint{}, nil
		}
		return nil, fmt.Errorf("inspecting the wake network: %w", err)
	}
	projects, err := m.ContainerProjects(ctx, envID)
	if err != nil {
		projects = map[string]string{}
	}
	out := make([]WakeEndpoint, 0, len(res.Network.Containers))
	for id, ep := range res.Network.Containers {
		w := WakeEndpoint{ContainerID: id, Name: ep.Name, Project: projects[ep.Name]}
		if ep.IPv4Address.IsValid() {
			w.IP = ep.IPv4Address.Addr().String()
		}
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ContainerID < out[j].ContainerID })
	return out, nil
}
