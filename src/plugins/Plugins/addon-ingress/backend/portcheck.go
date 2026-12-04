// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "sort"

// controllerContainer is the name the managed Caddy container carries.
const controllerContainer = "mcharbor-ingress"

// publishedPort is one host port a running container publishes.
type publishedPort struct {
	Container string
	Port      int
}

// ingressPorts are the host ports the controller must own.
var ingressPorts = []int{80, 443}

// FindPortConflicts returns every container other than the controller itself
// that publishes 80 or 443 on the host, sorted for a stable message.
func FindPortConflicts(published []publishedPort) []PortHolder {
	var out []PortHolder
	for _, p := range published {
		if p.Container == controllerContainer {
			continue
		}
		for _, want := range ingressPorts {
			if p.Port == want {
				out = append(out, PortHolder(p))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Container < out[j].Container
	})
	return out
}
