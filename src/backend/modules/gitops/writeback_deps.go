// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"

	gogitclient "github.com/go-git/go-git/v5/plumbing/transport"
)

// WritebackStacks is the stacks module's half of WritebackDeps: a stack's identity and
// its compose file and variables as saved.
type WritebackStacks interface {
	StackIdentity(ctx context.Context, name string) (string, string, error)
	ComposeContent(ctx context.Context, name string) (string, error)
	EnvVars(ctx context.Context, name string) (map[string]string, error)
}

// RemoteAccessor is the git module's half: a repository's URL, go-git auth and API token,
// read through the vault.
type RemoteAccessor interface {
	RemoteAccess(ctx context.Context, repoID string) (string, gogitclient.AuthMethod, string, error)
}

// NewWritebackDeps joins the stacks and git modules' halves into WritebackDeps.
func NewWritebackDeps(stacks WritebackStacks, repos RemoteAccessor) WritebackDeps {
	return writebackDeps{WritebackStacks: stacks, RemoteAccessor: repos}
}

type writebackDeps struct {
	WritebackStacks
	RemoteAccessor
}
