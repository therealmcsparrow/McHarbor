// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	gogitclient "github.com/go-git/go-git/v5/plumbing/transport"

	"github.com/therealmcsparrow/mcharbor/core/egress"
)

// pushDiffer lists the paths that differ between two commits of a repository. The production one
// fetches both commits; tests substitute one that answers without a network.
type pushDiffer func(ctx context.Context, repoID, branch, before, after, workID string) ([]string, error)

// setPushDiffer replaces the git diff; tests use it.
func (s *Service) setPushDiffer(d pushDiffer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.differ = d
}

func (s *Service) diffFn() pushDiffer {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.differ != nil {
		return s.differ
	}
	return s.diffCommits
}

// pushAncestry reports whether candidate is a strict ancestor of descendant, so a stack that
// already runs descendant is not rolled back to candidate. An answer of false with no error also
// covers history too short to tell.
type pushAncestry func(ctx context.Context, repoID, branch, candidate, descendant, workID string) (bool, error)

// setPushAncestry replaces the git ancestry check; tests use it.
func (s *Service) setPushAncestry(a pushAncestry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ancestry = a
}

func (s *Service) ancestryFn() pushAncestry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.ancestry != nil {
		return s.ancestry
	}
	return s.commitIsAncestor
}

// commitIsAncestor is the production pushAncestry: the branch's recent history fetched into a scratch
// repository and removed before returning.
func (s *Service) commitIsAncestor(ctx context.Context, repoID, branch, candidate, descendant, workID string) (bool, error) {
	root, err := s.checkoutRoot()
	if err != nil {
		return false, err
	}
	repoURL, auth, err := s.remoteFor(ctx, repoID)
	if err != nil {
		return false, err
	}
	select {
	case s.fetchSlots <- struct{}{}:
		defer func() { <-s.fetchSlots }()
	case <-ctx.Done():
		return false, fmt.Errorf("waiting for a fetch slot: %w", ctx.Err())
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return false, fmt.Errorf("creating the checkout directory: %w", err)
	}
	dir := filepath.Join(root, "anc-"+sanitizeHostLabel(workID))
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			slog.Warn("gitops: removing an ancestry checkout failed", "dir", dir, "error", err)
		}
	}()
	older, err := ancestorAt(ctx, dir, repoURL, auth, branch, candidate, descendant, defaultCheckoutLimits())
	if err != nil {
		return false, errors.New(scrubCredentials(err.Error(), repoURL, auth))
	}
	return older, nil
}

// ancestorAt fetches the branch's recent history into dir and asks go-git whether candidate is an
// ancestor of descendant. A commit outside the fetched history is not an answer, so it reads as false.
func ancestorAt(ctx context.Context, dir, repoURL string, auth gogitclient.AuthMethod,
	branch, candidate, descendant string, limits checkoutLimits) (bool, error) {
	ctx, err := egress.WithGitPolicy(ctx, repoURL)
	if err != nil {
		return false, err
	}
	fetchCtx, cancel := context.WithTimeout(ctx, limits.timeout)
	defer cancel()
	repo, err := gogit.PlainInit(dir, true)
	if err != nil {
		return false, fmt.Errorf("preparing the checkout: %w", err)
	}
	if _, err := repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{repoURL}}); err != nil {
		return false, fmt.Errorf("preparing the checkout: %w", err)
	}
	branchRef := plumbing.NewBranchReferenceName(branch)
	err = repo.FetchContext(fetchCtx, &gogit.FetchOptions{
		RemoteName: "origin",
		RefSpecs:   []config.RefSpec{config.RefSpec("+" + branchRef.String() + ":refs/remotes/origin/" + branch)},
		Depth:      ancestryDepth,
		Auth:       auth,
		Tags:       gogit.NoTags,
	})
	if err != nil && !errors.Is(err, gogit.NoErrAlreadyUpToDate) {
		return false, fmt.Errorf("fetching branch %s: %w", branch, err)
	}
	if dirSize(dir) > limits.maxBytes {
		return false, fmt.Errorf("the repository exceeded the %d MiB checkout limit", limits.maxBytes>>20)
	}
	older, err := repo.CommitObject(plumbing.NewHash(candidate))
	if err != nil {
		return false, nil //nolint:nilerr // a commit outside the fetched history is not an ancestor we can show
	}
	newer, err := repo.CommitObject(plumbing.NewHash(descendant))
	if err != nil {
		return false, nil //nolint:nilerr // see above: no answer is not an error
	}
	if older.Hash == newer.Hash {
		return false, nil
	}
	return older.IsAncestor(newer)
}

// ancestryDepth is how much of the branch the ancestry check fetches.
const ancestryDepth = 200

// diffCommits is the production pushDiffer: a depth-one fetch of each commit into a scratch bare
// repository, a tree diff, and the scratch directory removed before returning.
func (s *Service) diffCommits(ctx context.Context, repoID, branch, before, after, workID string) ([]string, error) {
	root, err := s.checkoutRoot()
	if err != nil {
		return nil, err
	}
	repoURL, auth, err := s.remoteFor(ctx, repoID)
	if err != nil {
		return nil, err
	}
	select {
	case s.fetchSlots <- struct{}{}:
		defer func() { <-s.fetchSlots }()
	case <-ctx.Done():
		return nil, fmt.Errorf("waiting for a fetch slot: %w", ctx.Err())
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("creating the checkout directory: %w", err)
	}
	dir := filepath.Join(root, "diff-"+sanitizeHostLabel(workID))
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			slog.Warn("gitops: removing a diff checkout failed", "dir", dir, "error", err)
		}
	}()
	paths, err := diffCommitsAt(ctx, dir, repoURL, auth, branch, before, after, defaultCheckoutLimits())
	if err != nil {
		return nil, errors.New(scrubCredentials(err.Error(), repoURL, auth))
	}
	return paths, nil
}

// diffCommitsAt does the git half of diffCommits against dir, which it creates.
func diffCommitsAt(ctx context.Context, dir, repoURL string, auth gogitclient.AuthMethod,
	branch, before, after string, limits checkoutLimits) ([]string, error) {
	if !fullSHA.MatchString(before) || !fullSHA.MatchString(after) {
		return nil, errors.New("both commits must be full SHAs")
	}
	ctx, err := egress.WithGitPolicy(ctx, repoURL)
	if err != nil {
		return nil, err
	}
	fetchCtx, cancel := context.WithTimeout(ctx, limits.timeout)
	defer cancel()

	repo, err := gogit.PlainInit(dir, true)
	if err != nil {
		return nil, fmt.Errorf("preparing the checkout: %w", err)
	}
	if _, err := repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{repoURL}}); err != nil {
		return nil, fmt.Errorf("preparing the checkout: %w", err)
	}

	var exceeded atomic.Bool
	done := make(chan struct{})
	var watch sync.WaitGroup
	watch.Add(1)
	go func() { // goroutine lifecycle: stopped by closing done before this function returns
		defer watch.Done()
		ticker := time.NewTicker(limits.pollEvery)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if dirSize(dir) > limits.maxBytes {
					exceeded.Store(true)
					cancel()
					return
				}
			}
		}
	}()
	defer func() {
		close(done)
		watch.Wait()
	}()

	for i, sha := range []string{before, after} {
		err := repo.FetchContext(fetchCtx, &gogit.FetchOptions{
			RemoteName: "origin",
			RefSpecs:   []config.RefSpec{config.RefSpec(fmt.Sprintf("+%s:refs/gitops/diff%d", sha, i))},
			Depth:      1,
			Auth:       auth,
			Tags:       gogit.NoTags,
		})
		if err != nil && !errors.Is(err, gogit.NoErrAlreadyUpToDate) {
			if exceeded.Load() {
				return nil, fmt.Errorf("the repository exceeded the %d MiB checkout limit", limits.maxBytes>>20)
			}
			// A server that refuses an exact-commit want still serves the branch's recent history.
			slog.Debug("gitops: exact-commit fetch refused for the push diff, falling back to the branch", "commit", shortSHA(sha), "error", err)
			branchRef := plumbing.NewBranchReferenceName(branch)
			berr := repo.FetchContext(fetchCtx, &gogit.FetchOptions{
				RemoteName: "origin",
				RefSpecs:   []config.RefSpec{config.RefSpec("+" + branchRef.String() + ":refs/remotes/origin/" + branch)},
				Depth:      checkoutFallbackDepth,
				Auth:       auth,
				Tags:       gogit.NoTags,
			})
			if berr != nil && !errors.Is(berr, gogit.NoErrAlreadyUpToDate) {
				if exceeded.Load() {
					return nil, fmt.Errorf("the repository exceeded the %d MiB checkout limit", limits.maxBytes>>20)
				}
				return nil, fmt.Errorf("fetching commit %s: %w", shortSHA(sha), berr)
			}
		}
	}
	from, err := repo.CommitObject(plumbing.NewHash(before))
	if err != nil {
		return nil, fmt.Errorf("reading commit %s: %w", shortSHA(before), err)
	}
	to, err := repo.CommitObject(plumbing.NewHash(after))
	if err != nil {
		return nil, fmt.Errorf("reading commit %s: %w", shortSHA(after), err)
	}
	fromTree, err := from.Tree()
	if err != nil {
		return nil, fmt.Errorf("reading the tree of %s: %w", shortSHA(before), err)
	}
	toTree, err := to.Tree()
	if err != nil {
		return nil, fmt.Errorf("reading the tree of %s: %w", shortSHA(after), err)
	}
	changes, err := object.DiffTreeWithOptions(fetchCtx, fromTree, toTree, object.DefaultDiffTreeOptions)
	if err != nil {
		return nil, fmt.Errorf("diffing %s..%s: %w", shortSHA(before), shortSHA(after), err)
	}
	seen := map[string]bool{}
	for _, c := range changes {
		for _, name := range []string{c.From.Name, c.To.Name} {
			if name != "" {
				seen[name] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}
