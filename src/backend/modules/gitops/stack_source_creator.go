// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	gitc "github.com/therealmcsparrow/mcharbor/core/contracts/gitops"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// RepoKey names the git module's half of the stack source creator; the composition root builds it
// over the git module and the vault, because this module imports neither.
var RepoKey = module.NewKey[RepoCreator]("gitops.repo_creator")

// RepoImport is one repository to create. Credential is stored in the vault as SecretName and the
// repository links it; AuthType is "basic" for a user:password credential and "token" otherwise.
type RepoImport struct {
	Name       string
	URL        string
	Branch     string
	AuthType   string
	Credential string
	SecretName string
}

// RepoCreated names what the git side made, never the credential.
type RepoCreated struct {
	RepoID   string
	SecretID string
}

// RepoCreator creates a repository whose credential is a vault link and removes it again.
type RepoCreator interface {
	// CreateRepo stores the credential in the vault and creates the repository linked to it; a
	// failed create removes the secret it just made.
	CreateRepo(ctx context.Context, userID string, in RepoImport) (*RepoCreated, error)
	// RemoveRepo deletes the repository and the secret created with it.
	RemoveRepo(ctx context.Context, repoID, secretID string) error
}

// stackSourceCreator is the gitops module's side of the gitops contract.
type stackSourceCreator struct {
	svc   *Service
	repos RepoCreator
}

// NewStackSourceCreator builds the creator other modules put a stack under Git through.
func NewStackSourceCreator(svc *Service, repos RepoCreator) gitc.Creator {
	return stackSourceCreator{svc: svc, repos: repos}
}

// CreateStackSource creates the repository with its vault credential, then links the stack to it;
// a refused link removes the repository and the secret again, so nothing is left behind.
func (c stackSourceCreator) CreateStackSource(ctx context.Context, userID string, in gitc.StackSource) (*gitc.Linked, error) {
	if c.repos == nil {
		return nil, errors.New("gitops: no repository creator is wired")
	}
	branch := strings.TrimSpace(in.Branch)
	if branch == "" {
		branch = "main"
	}
	authType, credential := "none", ""
	switch {
	case in.Password != "" && in.Username != "":
		authType, credential = "basic", in.Username+":"+in.Password
	case in.Password != "":
		authType, credential = "token", in.Password
	}
	created, err := c.repos.CreateRepo(ctx, userID, RepoImport{
		Name: in.RepoName, URL: in.URL, Branch: branch, AuthType: authType, Credential: credential, SecretName: in.SecretName,
	})
	if err != nil {
		return nil, fmt.Errorf("creating the repository: %w", err)
	}
	_, err = c.svc.SetStackSource(ctx, in.StackName, userID, StackSourceInput{RepoID: created.RepoID, Branch: branch, ComposePath: in.ComposePath})
	if err != nil {
		if rerr := c.repos.RemoveRepo(context.WithoutCancel(ctx), created.RepoID, created.SecretID); rerr != nil {
			slog.Error("gitops: removing a repository after a refused stack link failed", "repo_id", created.RepoID, "error", rerr)
		}
		switch {
		case errors.Is(err, ErrWritebackStackNotFound):
			return nil, fmt.Errorf("%w: %w", gitc.ErrStackNotFound, err)
		case errors.Is(err, ErrWritebackInvalid):
			return nil, fmt.Errorf("%w: %w", gitc.ErrInvalid, err)
		}
		return nil, fmt.Errorf("linking stack %s to its repository: %w", in.StackName, err)
	}
	return &gitc.Linked{RepoID: created.RepoID, SecretID: created.SecretID}, nil
}

// RemoveStackSource unlinks the stack, then deletes the repository and its credential secret.
func (c stackSourceCreator) RemoveStackSource(ctx context.Context, stackName string, l gitc.Linked) error {
	if _, err := c.svc.DeleteStackSource(ctx, stackName); err != nil &&
		!errors.Is(err, ErrWritebackNotLinked) && !errors.Is(err, ErrWritebackStackNotFound) {
		return fmt.Errorf("unlinking stack %s: %w", stackName, err)
	}
	if c.repos == nil {
		return errors.New("gitops: no repository creator is wired")
	}
	return c.repos.RemoveRepo(ctx, l.RepoID, l.SecretID)
}
