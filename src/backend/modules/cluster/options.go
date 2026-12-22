// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cluster

import "github.com/therealmcsparrow/mcharbor/core/nodelink"

// ServiceOption configures a Service at construction, so the composition root hands over
// what it already built instead of calling a setter after NewService.
type ServiceOption func(*Service)

// WithKeyHasher gives the readiness key gate the hasher it fingerprints the key with.
func WithKeyHasher(k KeyHasher) ServiceOption { return func(s *Service) { s.SetKeyHasher(k) } }

// WithRegistry attaches the instance heartbeat registry the readiness and status read.
func WithRegistry(r *Registry) ServiceOption { return func(s *Service) { s.SetRegistry(r) } }

// WithNodeLink attaches the node-to-node link; nil on a single-node install.
func WithNodeLink(link *nodelink.Link) ServiceOption { return func(s *Service) { s.SetNodeLink(link) } }

// WithSecretConfigured records whether the session secret is set, for the readiness gate.
func WithSecretConfigured(ok bool) ServiceOption {
	return func(s *Service) { s.SetSecretConfigured(ok) }
}

// WithPluginStore records the configured package store kind for the status page.
func WithPluginStore(kind string) ServiceOption { return func(s *Service) { s.SetPluginStore(kind) } }

// WithKeyPinned records whether an operator supplied the encryption key, for the readiness gate.
func WithKeyPinned(ok bool) ServiceOption { return func(s *Service) { s.SetKeyPinned(ok) } }

// WithBackupKeyLoaded records whether a backup encryption key was loaded at boot, for the migration checks.
func WithBackupKeyLoaded(ok bool) ServiceOption { return func(s *Service) { s.SetBackupKeyLoaded(ok) } }
