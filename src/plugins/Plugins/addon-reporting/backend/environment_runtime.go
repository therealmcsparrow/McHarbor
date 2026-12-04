// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "strings"

// runtimeOf returns the container runtime an environment reports, defaulting to docker because
// older hosts and Kubernetes environments omit the field.
func runtimeOf(e envRow) string {
	if r := strings.ToLower(strings.TrimSpace(e.Runtime)); r != "" {
		return r
	}
	return "docker"
}

// engineLabel prefixes the engine version with the runtime name only when the runtime is not the
// default, so a Docker host reads as before and a Podman host cannot be mistaken for one.
func engineLabel(e envRow, version string) string {
	rt := runtimeOf(e)
	if rt == "docker" {
		return version
	}
	label := titleCase(rt)
	if version != "" && version != "—" {
		label += " " + version
	}
	if e.RuntimeRootless {
		label += " (rootless)"
	}
	return label
}
