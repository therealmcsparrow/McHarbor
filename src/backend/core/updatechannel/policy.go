// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updatechannel

import (
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/versionorder"
)

// Path names an update path a prerelease can travel.
type Path string

// The update paths the switches govern.
const (
	PathMcHarbor Path = "mcharbor"
	PathAgents   Path = "agents"
	PathPlugins  Path = "plugins"
)

func isPre(version string) bool {
	return versionorder.IsPrerelease(strings.TrimPrefix(strings.TrimSpace(version), "v"))
}

// Allows reports whether version may be listed or offered on p: a stable
// release always, a prerelease only with that path switch on.
func (s Settings) Allows(p Path, version string) bool {
	if !isPre(version) {
		return true
	}
	switch p {
	case PathMcHarbor:
		return s.McHarborPrereleases
	case PathAgents:
		return s.AgentPrereleases
	case PathPlugins:
		return s.PluginPrereleases
	}
	return false
}

// AutoInstalls reports whether an automatic run may install version. A prerelease is for testing
// only and never installs itself, whatever is switched on: an admin starts each one.
func AutoInstalls(autoOn bool, version string) bool {
	return autoOn && !isPre(version)
}
