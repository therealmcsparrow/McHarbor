// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"testing"

	gogitclient "github.com/go-git/go-git/v5/plumbing/transport"
)

type fakeWritebackStacks struct{}

func (fakeWritebackStacks) StackIdentity(context.Context, string) (string, string, error) {
	return "stack-id", "env-id", nil
}
func (fakeWritebackStacks) ComposeContent(context.Context, string) (string, error) {
	return "services: {}", nil
}
func (fakeWritebackStacks) EnvVars(context.Context, string) (map[string]string, error) {
	return map[string]string{"A": "1"}, nil
}

type fakeRemote struct{}

func (fakeRemote) RemoteAccess(context.Context, string) (string, gogitclient.AuthMethod, string, error) {
	return "https://example.invalid/repo.git", nil, "token", nil
}

// TestNewWritebackDepsAnswersFromBothHalves: stack reads come from the stacks half and
// the credential from the git half.
func TestNewWritebackDepsAnswersFromBothHalves(t *testing.T) {
	d := NewWritebackDeps(fakeWritebackStacks{}, fakeRemote{})
	ctx := context.Background()
	if id, env, err := d.StackIdentity(ctx, "web"); err != nil || id != "stack-id" || env != "env-id" {
		t.Fatalf("StackIdentity = %q %q %v", id, env, err)
	}
	if c, err := d.ComposeContent(ctx, "web"); err != nil || c != "services: {}" {
		t.Fatalf("ComposeContent = %q %v", c, err)
	}
	if v, err := d.EnvVars(ctx, "web"); err != nil || v["A"] != "1" {
		t.Fatalf("EnvVars = %v %v", v, err)
	}
	if u, _, tok, err := d.RemoteAccess(ctx, "r"); err != nil || u == "" || tok != "token" {
		t.Fatalf("RemoteAccess = %q %q %v", u, tok, err)
	}
}
