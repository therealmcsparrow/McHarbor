// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package registries is the contract other modules create container registries through, so
// the importer can bring a Portainer registry across without importing the registry module.
//
// Layer: platform.
package registries

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ErrExists means a registry of that name is already configured.
var ErrExists = errors.New("registries: a registry of that name already exists")

// Import is one registry to create. Password is stored in the vault as SecretName and the
// registry links it; it is never written to the registry row itself. An empty Password creates
// a registry that needs no login.
type Import struct {
	Name       string
	URL        string
	Username   string
	Password   string
	SecretName string
}

// Imported names what was created, never the password.
type Imported struct {
	ID       string
	SecretID string
}

// Creator creates registries whose password is a vault link; the registry module provides it.
type Creator interface {
	// Exists reports whether a registry of that name is configured.
	Exists(ctx context.Context, name string) (bool, error)
	// CreateWithVaultPassword stores the password in the vault, creates the registry linked to
	// it, and removes the secret again when the registry cannot be created.
	CreateWithVaultPassword(ctx context.Context, userID string, in Import) (*Imported, error)
}

// Key names the registry creator in a module plan.
var Key = module.NewKey[Creator]("registries.creator")
