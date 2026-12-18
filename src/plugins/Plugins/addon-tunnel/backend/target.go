// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"slices"
	"strings"
)

// containerInfo is what target resolution needs to know about one running container.
type containerInfo struct {
	Names    []string
	Labels   map[string]string
	Networks []string
	Ports    []int
	// Aliases maps a network name to the names Docker itself reports for this container on that network
	// (its network aliases and DNS names). A compose label is not among the evidence: only these are.
	Aliases map[string][]string
}

// hasAlias reports whether Docker reports name as one of this container's names on network.
func (c containerInfo) hasAlias(network, name string) bool {
	return slices.Contains(c.Aliases[network], name)
}

func (c containerInfo) name() string {
	if len(c.Names) == 0 {
		return ""
	}
	return strings.TrimPrefix(c.Names[0], "/")
}

// networkBelongsToProject reports whether a network carries the compose project label of the stack,
// which is what makes it the stack's own network and not another stack's or a shared one.
func networkBelongsToProject(labels map[string]string, project string) bool {
	return project != "" && labels[composeProjectLabel] == project
}

// targetsFor lists the containers a tunnel may publish and the name each is reached by.
//
// A stack tunnel offers only containers of its own compose project that are attached to the network the
// connector joined. An environment tunnel offers any other container of the environment, which the
// service then attaches to the tunnel's dedicated network. A connector is never a target.
func targetsFor(t Tunnel, all []containerInfo) []TargetInfo {
	out := []TargetInfo{}
	for _, c := range all {
		if c.Labels[managedLabel] == "true" || c.name() == "" {
			continue
		}
		if t.Placement == PlacementStack {
			if c.Labels[composeProjectLabel] != t.Stack || !slices.Contains(c.Networks, t.joinedNetwork()) {
				continue
			}
		}
		dial := dialName(t, c, all)
		if dial == "" {
			continue
		}
		out = append(out, TargetInfo{Name: dial, Container: c.name(), Ports: c.Ports})
	}
	slices.SortFunc(out, func(a, b TargetInfo) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// dialName is the host the connector dials for a container. A name is dialled only when Docker's own DNS
// is guaranteed to answer it with this container on the connector's network, because Docker forwards every
// other name to the host's resolver and a name like nas.lan would then leave the stack for the LAN.
//
// Two names qualify: the container's own name, and a network alias Docker reports for this container on
// the connector's network. The compose service label is only a candidate: it is dialled when Docker
// reports it as an alias there, it has no dot, it is a valid target, and no other container on the
// network answers to it. A label that is a forged or ordinary name with no such alias (nas.lan, printer,
// db.internal) is ignored and the container is dialled by its own name; a container whose own name is not
// a valid target (a container may be named 192.168.1.10) is not offered at all.
func dialName(t Tunnel, c containerInfo, all []containerInfo) string {
	// A container with a dot in its own name is not published at all, whatever alias Docker also reports
	// for it: Docker allows container_name: nas.lan, and the operator is told to rename it.
	if strings.Contains(c.name(), ".") {
		return ""
	}
	if t.Placement == PlacementStack {
		svc := c.Labels[composeServiceLabel]
		if svc != "" && c.hasAlias(t.joinedNetwork(), svc) && !strings.Contains(svc, ".") &&
			ValidTarget(svc) == nil && aliasIsUnambiguous(t, c, all, svc) {
			return svc
		}
	}
	// A name with a dot is never dialled, the container's own included: Docker allows container_name: nas.lan,
	// and a dotted name is the shape a resolver treats as a hostname to look up elsewhere.
	if ValidTarget(c.name()) == nil && !strings.Contains(c.name(), ".") {
		return c.name()
	}
	return ""
}

// targetPresent reports whether the container an exposure was made for is still there and still dialled by
// the same name: running, not a connector, and for a stack tunnel in the stack, on the connector's network.
// An environment tunnel only needs it to be running; the service re-attaches it to the tunnel's network.
func targetPresent(t Tunnel, e Exposure, all []containerInfo) bool {
	if e.Container == "" {
		return false
	}
	if t.Placement == PlacementStack {
		for _, c := range targetsFor(t, all) {
			if c.Container == e.Container && c.Name == e.Target {
				return true
			}
		}
		return false
	}
	for _, c := range all {
		if c.name() == e.Container && c.Labels[managedLabel] != "true" && dialName(t, c, all) == e.Target {
			return true
		}
	}
	return false
}

// aliasIsUnambiguous reports whether the connector's network resolves svc to c's own service: no other
// container on it is named svc, and none belongs to a different compose project with a service of that name.
func aliasIsUnambiguous(t Tunnel, c containerInfo, all []containerInfo, svc string) bool {
	for _, o := range all {
		if o.name() == c.name() || !slices.Contains(o.Networks, t.joinedNetwork()) {
			continue
		}
		if o.name() == svc {
			return false
		}
		// Another container reporting the same alias is only the same service when it is a replica of it.
		sameService := o.Labels[composeServiceLabel] == svc && o.Labels[composeProjectLabel] == c.Labels[composeProjectLabel]
		if o.hasAlias(t.joinedNetwork(), svc) && !sameService {
			return false
		}
		if o.Labels[composeServiceLabel] == svc && o.Labels[composeProjectLabel] != c.Labels[composeProjectLabel] {
			return false
		}
	}
	return true
}

// matchTarget resolves the name a user typed or picked to one of the containers the tunnel may publish.
// Anything else, an address, a host alias, a LAN name or another stack's container, is refused.
func matchTarget(t Tunnel, all []containerInfo, target string) (TargetInfo, error) {
	for _, c := range targetsFor(t, all) {
		if c.Name == target || c.Container == target {
			return c, nil
		}
	}
	// A container that exists but is refused only for its dotted name gets its own error, so the operator
	// is told to rename it instead of being told it is not a container.
	for _, c := range all {
		inScope := t.Placement != PlacementStack || c.Labels[composeProjectLabel] == t.Stack
		if inScope && c.Labels[managedLabel] != "true" && (c.name() == target || c.Labels[composeServiceLabel] == target) &&
			strings.Contains(c.name(), ".") {
			return TargetInfo{}, fmt.Errorf("%w: container %s has a dot in its name: %w", ErrDottedTarget, c.name(), ErrInvalidTarget)
		}
	}
	return TargetInfo{}, fmt.Errorf("%w: %s is not a container this tunnel may publish", ErrInvalidTarget, target)
}
