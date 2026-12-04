// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

// Binaries is this module's served-binary lookup as a value, so the updates module
// takes it through its own AgentBinaries interface and never imports this one.
type Binaries struct{}

// AgentBinaryPath returns where the binary for osName/arch is served from.
func (Binaries) AgentBinaryPath(osName, arch string) string { return AgentBinaryPath(osName, arch) }

// BundledBinaryDigest hashes the binary shipped with this host.
func (Binaries) BundledBinaryDigest(osName, arch string) (string, error) {
	return BundledBinaryDigest(osName, arch)
}

// FileSHA256 hashes the file at path.
func (Binaries) FileSHA256(path string) (string, error) { return FileSHA256(path) }

// HasLocalAgentBinary reports whether a binary for osName/arch is on disk.
func (Binaries) HasLocalAgentBinary(osName, arch string) bool {
	return HasLocalAgentBinary(osName, arch)
}

// LocalAgentBuild returns the build stamp of the bundled agent.
func (Binaries) LocalAgentBuild() string { return LocalAgentBuild() }
