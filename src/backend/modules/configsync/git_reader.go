// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/storage/memory"

	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/egress"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

// Limits on what one configuration commit may hold, matching the zip upload's.
const (
	configGitMaxFiles     = 2000
	configGitMaxFileBytes = 1 << 20
	configGitMaxTotal     = 32 << 20
	// configGitHistory is how far back a named commit is looked for; older
	// commits are not plannable, which keeps a clone of a busy repo bounded.
	configGitHistory = 200
	configGitTimeout = 2 * time.Minute
)

// GitRepos is the git module's side of the Git source: a repository's tracked branch,
// and its URL, go-git auth and API token read through the vault.
type GitRepos interface {
	RepoBranch(ctx context.Context, repoID string) (branch string, found bool, err error)
	RemoteAccess(ctx context.Context, repoID string) (string, transport.AuthMethod, string, error)
}

// configGitReader reads configuration documents from a repository registered in
// the git module, through its vault-backed credentials.
type configGitReader struct{ repos GitRepos }

// NewGitReader returns the GitReader over the git module's repositories.
func NewGitReader(repos GitRepos) GitReader { return configGitReader{repos: repos} }

// RepoExists reports whether repoID names a registered repository.
func (g configGitReader) RepoExists(ctx context.Context, repoID string) (bool, error) {
	_, found, err := g.repos.RepoBranch(ctx, repoID)
	return found, err
}

// ReadConfig clones the branch into memory and reads dir at commit (or the
// head). Nothing is checked out, so no hook, link or attribute in the
// repository is ever followed.
func (g configGitReader) ReadConfig(ctx context.Context, repoID, branch, dir, commit string) (GitSnapshot, error) {
	if coredemo.Active() {
		return GitSnapshot{}, fmt.Errorf("%w: the demo has no network", ErrGitRead)
	}
	repoBranch, found, err := g.repos.RepoBranch(ctx, repoID)
	if err != nil {
		return GitSnapshot{}, err
	}
	if !found {
		return GitSnapshot{}, fmt.Errorf("%w: repository", ErrGitSourceInvalid)
	}
	if branch == "" {
		branch = repoBranch
	}
	if branch == "" {
		branch = "main"
	}
	repoURL, authMethod, _, err := g.repos.RemoteAccess(ctx, repoID)
	if err != nil {
		return GitSnapshot{}, fmt.Errorf("%w: %w", ErrGitRead, err)
	}
	ctx, cancel := context.WithTimeout(ctx, configGitTimeout)
	defer cancel()
	ctx, err = egress.WithGitPolicy(ctx, repoURL)
	if err != nil {
		return GitSnapshot{}, fmt.Errorf("%w: %w", ErrGitRead, err)
	}
	depth := 1
	if commit != "" {
		depth = configGitHistory
	}
	cloned, err := gogit.CloneContext(ctx, memory.NewStorage(), nil, &gogit.CloneOptions{
		URL: repoURL, Auth: authMethod, ReferenceName: plumbing.NewBranchReferenceName(branch),
		SingleBranch: true, Depth: depth, Tags: gogit.NoTags,
	})
	if err != nil {
		return GitSnapshot{}, fmt.Errorf("%w: %s", ErrGitRead, scrubURL(err.Error(), repoURL))
	}
	return snapshotAt(cloned, commit, dir)
}

// scrubURL strips the user info of repoURL from msg, then redacts what is left.
func scrubURL(msg, repoURL string) string {
	if parsed, err := url.Parse(repoURL); err == nil && parsed.User != nil {
		clean := *parsed
		clean.User = nil
		msg = strings.ReplaceAll(msg, repoURL, clean.String())
	}
	return redact.ErrorDetail(msg)
}

// snapshotAt reads every .yaml/.yml regular file under dir at commit, or the
// head when commit is empty, from the object store.
func snapshotAt(repo *gogit.Repository, commit, dir string) (GitSnapshot, error) {
	var hash plumbing.Hash
	if commit == "" {
		head, err := repo.Head()
		if err != nil {
			return GitSnapshot{}, fmt.Errorf("%w: resolving the branch: %w", ErrGitRead, err)
		}
		hash = head.Hash()
	} else {
		resolved, err := repo.ResolveRevision(plumbing.Revision(commit))
		if err != nil {
			return GitSnapshot{}, ErrGitCommitMissing
		}
		hash = *resolved
	}
	c, err := repo.CommitObject(hash)
	if err != nil {
		return GitSnapshot{}, ErrGitCommitMissing
	}
	iter, err := c.Files()
	if err != nil {
		return GitSnapshot{}, fmt.Errorf("%w: listing the commit: %w", ErrGitRead, err)
	}
	prefix := ""
	if dir != "" {
		prefix = strings.Trim(dir, "/") + "/"
	}
	var files []File
	var total int64
	errLimit := errors.New("limit")
	err = iter.ForEach(func(f *object.File) error {
		ext := strings.ToLower(path.Ext(f.Name))
		if !strings.HasPrefix(f.Name, prefix) || (ext != ".yaml" && ext != ".yml") || f.Mode != filemode.Regular {
			return nil
		}
		total += f.Size
		if f.Size > configGitMaxFileBytes || total > configGitMaxTotal || len(files) >= configGitMaxFiles {
			return errLimit
		}
		content, err := f.Contents()
		if err != nil {
			return fmt.Errorf("reading %s: %w", f.Name, err)
		}
		files = append(files, File{Name: strings.TrimPrefix(f.Name, prefix), Data: []byte(content)})
		return nil
	})
	if errors.Is(err, errLimit) {
		return GitSnapshot{}, ErrBundleTooBig
	}
	if err != nil {
		return GitSnapshot{}, fmt.Errorf("%w: %w", ErrGitRead, err)
	}
	return GitSnapshot{Commit: hash.String(), Files: files}, nil
}
