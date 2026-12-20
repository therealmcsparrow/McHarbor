// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package gitops is the contract other modules put a stack under Git through, so the importer
// can keep a Git-backed Portainer stack synced without importing the git or gitops modules.
//
// Layer: platform.
package gitops

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ErrInvalid means the repository address, branch or compose path was refused before anything
// was created.
var ErrInvalid = errors.New("gitops: the Git source is not valid")

// ErrStackNotFound means no managed stack of that name exists to link the repository to.
var ErrStackNotFound = errors.New("gitops: the stack to link does not exist")

// StackSource is one Git source for an existing managed stack. Password is stored in the vault
// as SecretName and the repository links it; it is never written to the repository row itself.
// An empty Password creates a repository that needs no login.
type StackSource struct {
	StackName   string
	RepoName    string
	URL         string
	Branch      string
	ComposePath string
	// Username makes the credential a username and password pair; empty means Password is a token.
	Username   string
	Password   string
	SecretName string
}

// Linked names what was created, never the credential.
type Linked struct {
	RepoID   string
	SecretID string
}

// Creator creates a repository with a vault credential and links an existing stack to it; the
// gitops module provides it.
type Creator interface {
	// CreateStackSource stores the credential in the vault, creates the repository linked to it
	// and links the stack to the repository. A failed step removes what the earlier ones made.
	CreateStackSource(ctx context.Context, userID string, in StackSource) (*Linked, error)
	// RemoveStackSource unlinks the stack and deletes the repository and secret CreateStackSource
	// made, for a caller whose later step failed. A link or repository already gone is not an error.
	RemoveStackSource(ctx context.Context, stackName string, l Linked) error
}

// Key names the stack source creator in a module plan.
var Key = module.NewKey[Creator]("gitops.stack_source_creator")
