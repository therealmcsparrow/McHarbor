// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// EnvImportVaultRow asks that one imported key be stored in the vault under Name; Link points it
// at an existing secret of that name instead of creating one.
type EnvImportVaultRow struct {
	Key  string
	Name string
	Link bool
}

// EnvImport is a .env import into an existing managed stack: the text, merge or replace, and the
// rows that go to the vault at stack or environment scope.
type EnvImport struct {
	Text       string
	Mode       string
	VaultScope string
	Vault      []EnvImportVaultRow
}

// EnvImportAuth carries what the caller may do with the vault: Vault is secrets.manage and
// secrets.use at the stack's environment; Use answers secrets.use at another environment.
type EnvImportAuth struct {
	Vault bool
	Use   func(ctx context.Context, envID string) (bool, error)
}

// EnvImportResult names what an import vaulted or linked; never a value.
type EnvImportResult struct {
	Added   int
	Vaulted []string
	Linked  []string
}

// VaultNameCheck reports whether a vault name is already taken from a stack's point of view and
// whether the existing secret could be linked instead.
type VaultNameCheck struct {
	Exists   bool
	Linkable bool
}

// EnvImporter is the stacks module's .env import, offered to the importer so stacks moved in from
// another tool reach the vault through the one path that rolls back, instead of a second one.
type EnvImporter interface {
	// ManagedStackEnvironment reports the environment of a managed stack named name; found is
	// false when McHarbor manages no stack of that name (a discovered project is not one).
	ManagedStackEnvironment(ctx context.Context, name string) (envID string, found bool, err error)
	// VaultName is the default vault secret name for a key of a stack.
	VaultName(stack, key string) string
	// SecretLooking reports whether a value must be treated as a credential and kept server-side.
	SecretLooking(key, value string) bool
	// CheckVaultName reports whether name is taken by a secret visible from the stack.
	CheckVaultName(ctx context.Context, envID, stack, name string) (VaultNameCheck, error)
	// ImportEnv applies the import all-or-nothing: every secret it created is removed on failure.
	ImportEnv(ctx context.Context, userID, stack string, req EnvImport, authz EnvImportAuth) (*EnvImportResult, error)
	// DataDir returns the data-root folder a managed stack is pinned to, or "" for none.
	DataDir(ctx context.Context, name string) (string, error)
}

// EnvImporterKey names the .env importer in a module plan; the stacks module provides it.
var EnvImporterKey = module.NewKey[EnvImporter]("stacks.env_importer")
