// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package hostnames is the contract a host module reaches a hostname-provider plugin through:
// it lists the providers the installed plugins declare and asks one of them to publish,
// read and release a public hostname, without naming any plugin.
//
// Layer: platform.
package hostnames

import (
	"context"
	"errors"
)

// Provisioning states a provider reports for a hostname.
const (
	StatusPending = "pending"
	StatusActive  = "active"
	StatusFailed  = "failed"
)

// ErrUnavailable means no installed plugin declares the provider that was asked for.
var ErrUnavailable = errors.New("no such hostname provider is installed")

// RefusalError carries a provider's own refusal, which the operator reads as the plugin wrote it.
type RefusalError struct{ Message string }

// Error returns the provider's message.
func (e *RefusalError) Error() string { return e.Message }

// Provider is one installed plugin that declares a hostname-provider capability.
type Provider struct {
	// Plugin is the declaring plugin's slug, the value a settings page stores to pick it.
	Plugin string `json:"plugin"`
}

// Upstream is the container and port a published hostname proxies to.
type Upstream struct {
	Target string
	Port   int
}

// Lease is one hostname a provider holds for a caller, with everything needed to read or release it.
type Lease struct {
	Plugin        string
	EnvironmentID string
	Hostname      string
	// URL is the address the provider says the hostname is served on; empty when it names none.
	URL    string
	Status string
	Detail string
}

// Port asks a hostname provider to publish, read and release hostnames. Every call runs as
// userID, so the provider's own permission middleware judges it as it would that operator's browser.
type Port interface {
	// Providers lists the installed hostname providers, sorted by plugin.
	Providers() []Provider
	// Request asks provider to publish hostname in envID, proxied to up.
	Request(ctx context.Context, userID, provider, envID, hostname string, up Upstream) (Lease, error)
	// Status re-reads the provisioning state of a held lease.
	Status(ctx context.Context, userID string, l Lease) (Lease, error)
	// Release gives a held lease back; releasing one the provider no longer has is success.
	Release(ctx context.Context, userID string, l Lease) error
}
