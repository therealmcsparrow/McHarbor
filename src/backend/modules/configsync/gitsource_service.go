// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

// OwnerAuthorizer answers permission questions as a user with no request, for
// the unattended apply that runs as the source's owner.
type OwnerAuthorizer func(userID string) Authorizer

// UnattendedAuditor records one step of an unattended apply under its owner.
type UnattendedAuditor func(ctx context.Context, userID, username string, k Kind, r StepResult)

// GitSync plans and applies configuration read from a Git repository.
type GitSync struct {
	svc    *Service
	store  *GitStore
	reader GitReader
	owner  OwnerAuthorizer
	audit  UnattendedAuditor
	now    func() time.Time
	// sealed reports whether stored credentials cannot be read; nil means never.
	sealed func() bool
}

// NewGitSync builds the Git source over the engine. reader may be nil, which
// leaves the routes answering ErrGitNotConfigured and the watcher idle.
func NewGitSync(svc *Service, store *GitStore, reader GitReader, owner OwnerAuthorizer, audit UnattendedAuditor) *GitSync {
	return &GitSync{svc: svc, store: store, reader: reader, owner: owner, audit: audit, now: time.Now}
}

// Source returns the configured source, or nil.
func (g *GitSync) Source(ctx context.Context) (*GitSource, error) { return g.store.Load(ctx) }

// SaveSource validates in, checks the repository exists, and stores it with the
// caller as owner: the unattended apply never holds more than that person does.
func (g *GitSync) SaveSource(ctx context.Context, in GitSourceInput, ownerID, ownerName string) (*GitSource, error) {
	if g.reader == nil {
		return nil, ErrGitNotConfigured
	}
	in, err := normalizeGitSource(in)
	if err != nil {
		return nil, err
	}
	ok, err := g.reader.RepoExists(ctx, in.RepoID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: repository", ErrGitSourceInvalid)
	}
	if err := g.store.Save(ctx, in, ownerID, ownerName); err != nil {
		return nil, err
	}
	return g.store.Load(ctx)
}

// DeleteSource removes the source.
func (g *GitSync) DeleteSource(ctx context.Context) (bool, error) { return g.store.Delete(ctx) }

// snapshot reads the source's documents at commit ("" is the branch head).
func (g *GitSync) snapshot(ctx context.Context, commit string) (*GitSource, string, []Doc, error) {
	if g.reader == nil {
		return nil, "", nil, ErrGitNotConfigured
	}
	src, err := g.store.Load(ctx)
	if err != nil {
		return nil, "", nil, err
	}
	if src == nil {
		return nil, "", nil, ErrGitSourceMissing
	}
	commit = strings.TrimSpace(commit)
	if commit != "" && !commitRe.MatchString(commit) {
		return nil, "", nil, ErrGitCommitMissing
	}
	snap, err := g.reader.ReadConfig(ctx, src.RepoID, src.Branch, src.Path, commit)
	if err != nil {
		return nil, "", nil, err
	}
	docs, err := decodeFiles(snap.Files)
	if err != nil {
		return nil, "", nil, err
	}
	return src, snap.Commit, docs, nil
}

// decodeFiles reads every file into documents, naming the file on an error.
func decodeFiles(files []File) ([]Doc, error) {
	if len(files) > maxZipFiles {
		return nil, ErrBundleTooBig
	}
	var docs []Doc
	for _, f := range files {
		part, err := DecodeStream(f.Data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		docs = append(docs, part...)
		if len(docs) > maxDocuments {
			return nil, ErrBundleTooBig
		}
	}
	return docs, nil
}

// PlanCommit plans one commit as the caller and returns the full sha, which
// the apply that follows must name so it applies exactly what was reviewed.
func (g *GitSync) PlanCommit(ctx context.Context, commit string, can Authorizer) (GitPlanResult, error) {
	src, sha, docs, err := g.snapshot(ctx, commit)
	if err != nil {
		return GitPlanResult{}, err
	}
	plan, err := g.svc.Plan(ctx, docs, src.Prune, can)
	if err != nil {
		return GitPlanResult{}, err
	}
	return GitPlanResult{Commit: sha, Plan: plan}, nil
}

// ApplyCommit applies the reviewed plan of one pinned commit as the caller.
func (g *GitSync) ApplyCommit(ctx context.Context, req GitApplyRequest, can Authorizer, audit StepAuditor) (GitApplyResult, error) {
	if strings.TrimSpace(req.Commit) == "" {
		return GitApplyResult{}, ErrGitCommitMissing
	}
	src, sha, docs, err := g.snapshot(ctx, req.Commit)
	if err != nil {
		return GitApplyResult{}, err
	}
	res, err := g.svc.ApplyAccepting(ctx, docs, src.Prune, req.Fingerprint, req.AcceptWidening, can, audit)
	if err != nil {
		return GitApplyResult{Commit: sha, Result: res}, err
	}
	status, errText := GitStatusApplied, ""
	if res.Failed > 0 {
		status, errText = GitStatusFailed, firstFailure(res)
	}
	if err := g.store.Applied(ctx, sha, status, errText); err != nil {
		return GitApplyResult{Commit: sha, Result: res}, err
	}
	return GitApplyResult{Commit: sha, Result: res}, nil
}

// touchesAccessRules reports whether any applicable step is on a guarded kind.
// Even a narrowing policy change can lock every administrator out (a deny on
// rbac.policies.manage), so access rules are never changed without a person.
func (g *GitSync) touchesAccessRules(plan Plan) bool {
	for _, st := range plan.Steps {
		if !st.Applicable() {
			continue
		}
		if _, ok := g.svc.byKey[normalizeKind(st.Kind)].(AccessGuard); ok {
			return true
		}
	}
	return false
}

func firstFailure(res ApplyResult) string {
	for _, r := range res.Results {
		if r.Status == StatusFailed {
			return r.Error
		}
	}
	return ""
}

// due reports whether the source should be checked at now.
func (g *GitSync) due(src *GitSource) bool {
	if !src.Enabled {
		return false
	}
	if src.LastCheckedAt == "" {
		return true
	}
	last, err := time.Parse(time.RFC3339, src.LastCheckedAt)
	if err != nil {
		return true
	}
	return !g.now().Before(last.Add(time.Duration(src.IntervalMinutes) * time.Minute))
}

// Check is one watcher pass: when the branch has a commit not seen before it is
// planned as the owner, then proposed or, in apply mode, applied. An apply that
// widens access, is invalid, or whose owner no longer holds config_sync.manage
// is never made unattended; it is left as a proposal marked needs_review.
func (g *GitSync) Check(ctx context.Context) error {
	if g.reader == nil || g.owner == nil {
		return nil
	}
	src, err := g.store.Load(ctx)
	if err != nil || src == nil || !g.due(src) {
		return err
	}
	snap, err := g.reader.ReadConfig(ctx, src.RepoID, src.Branch, src.Path, "")
	if err != nil {
		return g.store.Checked(ctx, GitStatusFailed, redact.ErrorDetail(err.Error()))
	}
	if snap.Commit == src.LastCommit {
		return g.store.Checked(ctx, src.LastStatus, src.LastError)
	}
	claimed, err := g.store.Claim(ctx, src.LastCommit, snap.Commit)
	if err != nil || !claimed {
		return err
	}
	docs, err := decodeFiles(snap.Files)
	if err != nil {
		return g.store.Propose(ctx, "", "", nil, GitStatusFailed, redact.ErrorDetail(err.Error()))
	}
	ctx = context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: src.OwnerUserID, Username: src.OwnerName})
	can := g.owner(src.OwnerUserID)
	plan, err := g.svc.Plan(ctx, docs, src.Prune, can)
	if err != nil {
		return g.store.Propose(ctx, "", "", nil, GitStatusFailed, redact.ErrorDetail(err.Error()))
	}
	sum := plan.Summary
	if sum.Create+sum.Change+sum.Delete+sum.Invalid == 0 {
		return g.store.Propose(ctx, "", "", nil, GitStatusUnchanged, "")
	}
	if src.Mode != GitModeApply {
		return g.store.Propose(ctx, snap.Commit, plan.Fingerprint, &sum, GitStatusProposed, "")
	}
	if sum.Invalid > 0 {
		return g.store.Propose(ctx, snap.Commit, plan.Fingerprint, &sum, GitStatusRefused, ErrPlanInvalid.Error())
	}
	held, err := can(ctx, "", rbac.PermConfigSyncManage)
	if err != nil {
		return err
	}
	if !held || sum.Widening > 0 || g.touchesAccessRules(plan) {
		return g.store.Propose(ctx, snap.Commit, plan.Fingerprint, &sum, GitStatusNeedsReview, "")
	}
	audit := func(k Kind, r StepResult) {
		if g.audit != nil {
			g.audit(ctx, src.OwnerUserID, src.OwnerName, k, r)
		}
	}
	started := g.now()
	res, err := g.svc.ApplyAccepting(ctx, docs, src.Prune, plan.Fingerprint, false, can, audit)
	if runs := g.svc.Runs(); runs != nil {
		run := ApplyRun(src.OwnerUserID, src.OwnerName, src.Prune, plan.Fingerprint, started, g.now(), res, err)
		if _, rerr := runs.Record(ctx, run); rerr != nil {
			slog.Error("config sync: recording the unattended run failed", "error", rerr)
		}
	}
	switch {
	case errors.Is(err, ErrWideningNotAccepted), errors.Is(err, ErrStalePlan), errors.Is(err, ErrPlanInvalid):
		return g.store.Propose(ctx, snap.Commit, plan.Fingerprint, &sum, GitStatusNeedsReview, err.Error())
	case err != nil:
		return g.store.Applied(ctx, snap.Commit, GitStatusFailed, redact.ErrorDetail(err.Error()))
	case res.Failed > 0:
		return g.store.Applied(ctx, snap.Commit, GitStatusFailed, firstFailure(res))
	}
	return g.store.Applied(ctx, snap.Commit, GitStatusApplied, "")
}

// Watch runs Check every interval until ctx ends; a failed pass is logged and
// the next one tries again.
func (g *GitSync) Watch(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Git credentials are sealed: check again after the unseal instead of recording a failure.
			if g.sealed != nil && g.sealed() {
				continue
			}
			pass, cancel := context.WithTimeout(ctx, 5*time.Minute)
			if err := g.Check(pass); err != nil {
				slog.Warn("config sync: git source check failed", "error", err)
			}
			cancel()
		}
	}
}
