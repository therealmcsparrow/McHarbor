// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	gogitclient "github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"

	"github.com/therealmcsparrow/mcharbor/core/egress"
)

// fetchLimits bounds one shallow fetch. The fetch runs on the McHarbor server,
// so a hostile or enormous repository must not fill its disk or hold a slot forever.
type fetchLimits struct {
	timeout   time.Duration
	maxBytes  int64
	pollEvery time.Duration
}

func defaultFetchLimits() fetchLimits {
	return fetchLimits{timeout: 5 * time.Minute, maxBytes: 512 << 20, pollEvery: 250 * time.Millisecond}
}

var fullSHA = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)

const targetRef = "refs/mcharbor-build/target"

// fetchCommit does a depth-1 fetch of ref (a full SHA, a branch or a tag) into
// a bare repository at dir and returns the commit. No worktree is checked out:
// the build context is read straight from the commit's tree.
func fetchCommit(ctx context.Context, dir, repoURL string, auth gogitclient.AuthMethod, ref string, limits fetchLimits) (*object.Commit, error) {
	ctx, err := egress.WithGitPolicy(ctx, repoURL)
	if err != nil {
		return nil, err
	}
	fetchCtx, cancel := context.WithTimeout(ctx, limits.timeout)
	defer cancel()

	var exceeded atomic.Bool
	done := make(chan struct{})
	var watch sync.WaitGroup
	watch.Add(1)
	go func() { // goroutine lifecycle: ends when done is closed below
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
	stopped := false
	stopWatch := func() {
		if !stopped {
			stopped = true
			close(done)
			watch.Wait()
		}
	}
	defer stopWatch()

	limitErr := func(err error) error {
		if exceeded.Load() || dirSize(dir) > limits.maxBytes {
			return fmt.Errorf("the repository exceeded the %d MiB fetch limit", limits.maxBytes>>20)
		}
		if errors.Is(fetchCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
			return fmt.Errorf("fetching the repository did not finish within %s", limits.timeout)
		}
		return err
	}

	repo, err := gogit.PlainInit(dir, true)
	if err != nil {
		return nil, fmt.Errorf("preparing the fetch: %w", err)
	}
	if _, err := repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{repoURL}}); err != nil {
		return nil, fmt.Errorf("preparing the fetch: %w", err)
	}

	var sources []string
	if fullSHA.MatchString(ref) {
		sources = []string{ref}
	} else {
		sources = []string{plumbing.NewBranchReferenceName(ref).String(), plumbing.NewTagReferenceName(ref).String()}
	}
	var lastErr error
	fetched := false
	for _, src := range sources {
		err := repo.FetchContext(fetchCtx, &gogit.FetchOptions{
			RemoteName: "origin",
			RefSpecs:   []config.RefSpec{config.RefSpec("+" + src + ":" + targetRef)},
			Depth:      1,
			Auth:       auth,
			Tags:       gogit.NoTags,
		})
		if err == nil || errors.Is(err, gogit.NoErrAlreadyUpToDate) {
			fetched = true
			break
		}
		if fetchCtx.Err() != nil {
			return nil, limitErr(fmt.Errorf("fetching %s: %w", ref, err))
		}
		lastErr = err
	}
	stopWatch()
	if !fetched {
		return nil, limitErr(fmt.Errorf("ref %s was not found in the repository: %w", ref, lastErr))
	}
	if exceeded.Load() || dirSize(dir) > limits.maxBytes {
		return nil, fmt.Errorf("the repository exceeded the %d MiB fetch limit", limits.maxBytes>>20)
	}

	hash, err := repo.ResolveRevision(plumbing.Revision(targetRef))
	if err != nil {
		return nil, fmt.Errorf("resolving %s: %w", ref, err)
	}
	if tag, tagErr := repo.TagObject(*hash); tagErr == nil {
		return tag.Commit()
	}
	commit, err := repo.CommitObject(*hash)
	if err != nil {
		return nil, fmt.Errorf("reading commit of %s: %w", ref, err)
	}
	return commit, nil
}

// gitAuth builds basic auth from a username and an already-resolved token.
// Forges accept any non-empty username with a token, so one is filled in.
func gitAuth(username, token string) gogitclient.AuthMethod {
	if token == "" {
		return nil
	}
	if username == "" {
		username = "mcharbor"
	}
	return &githttp.BasicAuth{Username: username, Password: token}
}

// scrubCredentials removes the token and any URL userinfo from a message that
// will reach the run log.
func scrubCredentials(msg, repoURL, token string) string {
	if parsed, err := url.Parse(repoURL); err == nil && parsed.User != nil {
		redacted := *parsed
		redacted.User = nil
		msg = strings.ReplaceAll(msg, repoURL, redacted.String())
	}
	if len(token) >= 4 {
		msg = strings.ReplaceAll(msg, token, "[redacted]")
	}
	return msg
}

// dirSize sums the regular files under dir; an entry that vanishes mid-walk
// counts as zero, and the check after the fetch is the authoritative one.
func dirSize(dir string) int64 {
	var total int64
	if walkErr := filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // a vanished entry counts as zero bytes, see dirSize
		}
		if d.Type().IsRegular() {
			if info, infoErr := d.Info(); infoErr == nil {
				total += info.Size()
			}
		}
		return nil
	}); walkErr != nil {
		slog.Debug("builds: measuring fetch size failed", "dir", dir, "error", walkErr)
	}
	return total
}
