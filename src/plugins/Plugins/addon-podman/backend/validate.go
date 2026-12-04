// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"regexp"
	"strings"
)

// maxKubeYAML bounds a play or down body; a pod spec larger than this is a
// mistake, and libpod holds the whole document in memory.
const maxKubeYAML = 1 << 20

// Validation errors, each mapped to its own i18n code by the handler.
var (
	ErrInvalidPod    = errors.New("podman: invalid pod name or id")
	ErrInvalidAction = errors.New("podman: unknown pod action")
	ErrInvalidYAML   = errors.New("podman: kube yaml empty or too large")
	ErrPodNotFound   = errors.New("podman: pod not found")
)

// podRefPattern is Podman's own name grammar, bounded at 128: a reference that
// passes is one path segment that needs no escaping.
var podRefPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

func validPodRef(s string) bool { return podRefPattern.MatchString(s) }

// podActions is the closed set of libpod pod verbs the plugin forwards.
var podActions = map[string]bool{
	"start": true, "stop": true, "restart": true, "pause": true, "unpause": true, "kill": true,
}

func validPodAction(a string) bool { return podActions[a] }

func validKubeYAML(s string) bool {
	return strings.TrimSpace(s) != "" && len(s) <= maxKubeYAML
}
