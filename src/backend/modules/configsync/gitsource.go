// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
	"time"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// Git source modes: propose records the plan for an operator to apply; apply
// applies it unattended as the source's owner, unless it needs review.
const (
	GitModePropose = "propose"
	GitModeApply   = "apply"
)

// Git source statuses, the outcome of the last check.
const (
	GitStatusUnchanged   = "unchanged"
	GitStatusProposed    = "proposed"
	GitStatusApplied     = "applied"
	GitStatusNeedsReview = "needs_review"
	GitStatusRefused     = "refused"
	GitStatusFailed      = "failed"
)

// gitSourceID is the one row of config_sync_git_source: an instance has one
// configuration repository, as it has one configuration.
const gitSourceID = "default"

// Bounds on the interval the watcher polls at.
const (
	minGitInterval     = 5
	maxGitInterval     = 1440
	defaultGitInterval = 15
)

var (
	branchRe = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,200}$`)
	commitRe = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
)

// Errors the Git source returns for the handler to map onto i18n codes.
var (
	ErrGitSourceMissing = errors.New("configsync: no git source is configured")
	ErrGitSourceInvalid = errors.New("configsync: the git source settings are invalid")
	ErrGitCommitMissing = errors.New("configsync: the commit is not on the configured branch")
	ErrGitRead          = errors.New("configsync: reading the repository failed")
	ErrGitNotConfigured = errors.New("configsync: no git reader is wired")
)

// GitSnapshot is the configuration documents of one commit.
type GitSnapshot struct {
	Commit string
	Files  []File
}

// GitReader reads configuration files from a repository directory. It is
// implemented by NewGitReader over the git module, which this module
// never imports; a missing commit is ErrGitCommitMissing.
type GitReader interface {
	// RepoExists reports whether repoID names a configured repository.
	RepoExists(ctx context.Context, repoID string) (bool, error)
	// ReadConfig reads every .yaml/.yml file under dir at commit, or at the
	// branch head when commit is empty, and returns the full commit sha.
	ReadConfig(ctx context.Context, repoID, branch, dir, commit string) (GitSnapshot, error)
}

// GitSource is the configured repository and what the watcher last saw.
type GitSource struct {
	RepoID             string   `json:"repoId"`
	Branch             string   `json:"branch"`
	Path               string   `json:"path"`
	Mode               string   `json:"mode"`
	Prune              bool     `json:"prune"`
	Enabled            bool     `json:"enabled"`
	IntervalMinutes    int      `json:"intervalMinutes"`
	OwnerUserID        string   `json:"ownerUserId"`
	OwnerName          string   `json:"ownerName"`
	LastCheckedAt      string   `json:"lastCheckedAt,omitempty"`
	LastCommit         string   `json:"lastCommit,omitempty"`
	LastStatus         string   `json:"lastStatus,omitempty"`
	LastError          string   `json:"lastError,omitempty"`
	PendingCommit      string   `json:"pendingCommit,omitempty"`
	PendingFingerprint string   `json:"pendingFingerprint,omitempty"`
	PendingSummary     *Summary `json:"pendingSummary,omitempty"`
	AppliedCommit      string   `json:"appliedCommit,omitempty"`
	UpdatedAt          string   `json:"updatedAt,omitempty"`
}

// GitSourceInput is the body of PUT /config-sync/git-source.
type GitSourceInput struct {
	RepoID          string `json:"repoId"`
	Branch          string `json:"branch"`
	Path            string `json:"path"`
	Mode            string `json:"mode"`
	Prune           bool   `json:"prune"`
	Enabled         bool   `json:"enabled"`
	IntervalMinutes int    `json:"intervalMinutes"`
}

// GitSourceView wraps the source so "none configured" is a null, not a 404.
type GitSourceView struct {
	Source *GitSource `json:"source"`
}

// GitPlanRequest plans one commit; an empty commit is the branch head.
type GitPlanRequest struct {
	Commit string `json:"commit"`
}

// GitPlanResult is a plan and the commit it was made from, which apply pins.
type GitPlanResult struct {
	Commit string `json:"commit"`
	Plan   Plan   `json:"plan"`
}

// GitApplyRequest applies the reviewed plan of one commit.
type GitApplyRequest struct {
	Commit         string `json:"commit"`
	Fingerprint    string `json:"fingerprint"`
	AcceptWidening bool   `json:"acceptWidening,omitempty"`
}

// GitApplyResult is an apply and the commit it applied.
type GitApplyResult struct {
	Commit string      `json:"commit"`
	Result ApplyResult `json:"result"`
}

// normalizeGitSource validates and fills defaults, so the store only ever holds
// a source the reader can act on. Path is relative and never climbs out.
func normalizeGitSource(in GitSourceInput) (GitSourceInput, error) {
	in.RepoID = strings.TrimSpace(in.RepoID)
	in.Branch = strings.TrimSpace(in.Branch)
	in.Path = strings.Trim(strings.TrimSpace(in.Path), "/")
	if in.Mode == "" {
		in.Mode = GitModePropose
	}
	if in.IntervalMinutes == 0 {
		in.IntervalMinutes = defaultGitInterval
	}
	switch {
	case in.RepoID == "" || len(in.RepoID) > 64:
		return in, fmt.Errorf("%w: repository", ErrGitSourceInvalid)
	case in.Branch != "" && (!branchRe.MatchString(in.Branch) || strings.Contains(in.Branch, "..")):
		return in, fmt.Errorf("%w: branch", ErrGitSourceInvalid)
	case in.Mode != GitModePropose && in.Mode != GitModeApply:
		return in, fmt.Errorf("%w: mode", ErrGitSourceInvalid)
	case in.IntervalMinutes < minGitInterval || in.IntervalMinutes > maxGitInterval:
		return in, fmt.Errorf("%w: interval", ErrGitSourceInvalid)
	}
	if in.Path != "" {
		clean := path.Clean(in.Path)
		if clean != in.Path || strings.HasPrefix(clean, "..") || strings.Contains(clean, "/../") || clean == "." ||
			strings.Contains(clean, "\\") || len(clean) > 300 {
			return in, fmt.Errorf("%w: path", ErrGitSourceInvalid)
		}
	}
	return in, nil
}

// GitStore persists the one Git source row.
type GitStore struct {
	db  *sql.DB
	now func() time.Time
}

// NewGitStore returns a store over db.
func NewGitStore(db *sql.DB) *GitStore {
	return &GitStore{db: db, now: time.Now}
}

func (g *GitStore) stamp() string { return g.now().UTC().Format(time.RFC3339) }

// Load returns the configured source, or nil when none is.
func (g *GitStore) Load(ctx context.Context) (*GitSource, error) {
	var s GitSource
	var prune, enabled int
	var summary string
	err := g.db.QueryRowContext(ctx, `SELECT repo_id, branch, path, mode, prune, enabled, interval_minutes,
		owner_user_id, owner_name, last_checked_at, last_commit, last_status, last_error,
		pending_commit, pending_fingerprint, pending_summary, applied_commit, updated_at
		FROM config_sync_git_source WHERE id = ?`, gitSourceID).Scan(
		&s.RepoID, &s.Branch, &s.Path, &s.Mode, &prune, &enabled, &s.IntervalMinutes,
		&s.OwnerUserID, &s.OwnerName, &s.LastCheckedAt, &s.LastCommit, &s.LastStatus, &s.LastError,
		&s.PendingCommit, &s.PendingFingerprint, &summary, &s.AppliedCommit, &s.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("loading the config git source: %w", err)
	}
	s.Prune, s.Enabled = prune == 1, enabled == 1
	if summary != "" {
		var sum Summary
		if err := json.Unmarshal([]byte(summary), &sum); err == nil {
			s.PendingSummary = &sum
		}
	}
	return &s, nil
}

// Save writes the settings and makes the caller the owner unattended applies run as.
// Changing what is watched clears the pending proposal and the last-seen commit.
func (g *GitStore) Save(ctx context.Context, in GitSourceInput, ownerID, ownerName string) error {
	now := g.stamp()
	res, err := g.db.ExecContext(ctx, `UPDATE config_sync_git_source SET
		pending_commit = CASE WHEN repo_id = ? AND branch = ? AND path = ? THEN pending_commit ELSE '' END,
		pending_fingerprint = CASE WHEN repo_id = ? AND branch = ? AND path = ? THEN pending_fingerprint ELSE '' END,
		pending_summary = CASE WHEN repo_id = ? AND branch = ? AND path = ? THEN pending_summary ELSE '' END,
		last_commit = CASE WHEN repo_id = ? AND branch = ? AND path = ? THEN last_commit ELSE '' END,
		repo_id = ?, branch = ?, path = ?, mode = ?, prune = ?, enabled = ?, interval_minutes = ?,
		owner_user_id = ?, owner_name = ?, updated_at = ? WHERE id = ?`,
		in.RepoID, in.Branch, in.Path, in.RepoID, in.Branch, in.Path, in.RepoID, in.Branch, in.Path, in.RepoID, in.Branch, in.Path,
		in.RepoID, in.Branch, in.Path, in.Mode, boolInt(in.Prune), boolInt(in.Enabled), in.IntervalMinutes,
		ownerID, ownerName, now, gitSourceID)
	if err != nil {
		return fmt.Errorf("saving the config git source: %w", err)
	}
	if coredb.RowsAffected(res) > 0 {
		return nil
	}
	_, err = g.db.ExecContext(ctx, `INSERT INTO config_sync_git_source (id, repo_id, branch, path, mode, prune, enabled,
		interval_minutes, owner_user_id, owner_name, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		gitSourceID, in.RepoID, in.Branch, in.Path, in.Mode, boolInt(in.Prune), boolInt(in.Enabled), in.IntervalMinutes,
		ownerID, ownerName, now, now)
	if err != nil {
		return fmt.Errorf("creating the config git source: %w", err)
	}
	return nil
}

// Delete removes the source; the watcher stops at its next tick.
func (g *GitStore) Delete(ctx context.Context) (bool, error) {
	res, err := g.db.ExecContext(ctx, `DELETE FROM config_sync_git_source WHERE id = ?`, gitSourceID)
	if err != nil {
		return false, fmt.Errorf("deleting the config git source: %w", err)
	}
	return coredb.RowsAffected(res) > 0, nil
}

// Claim moves last_commit from seen to commit, so of several nodes polling the
// same row only the one whose update lands acts on the new commit.
func (g *GitStore) Claim(ctx context.Context, seen, commit string) (bool, error) {
	res, err := g.db.ExecContext(ctx, `UPDATE config_sync_git_source SET last_commit = ?, last_checked_at = ?
		WHERE id = ? AND last_commit = ?`, commit, g.stamp(), gitSourceID, seen)
	if err != nil {
		return false, fmt.Errorf("claiming commit %s: %w", commit, err)
	}
	return coredb.RowsAffected(res) == 1, nil
}

// Checked records a check that found nothing new.
func (g *GitStore) Checked(ctx context.Context, status, errText string) error {
	_, err := g.db.ExecContext(ctx, `UPDATE config_sync_git_source SET last_checked_at = ?, last_status = ?, last_error = ?
		WHERE id = ?`, g.stamp(), status, errText, gitSourceID)
	if err != nil {
		return fmt.Errorf("recording the git source check: %w", err)
	}
	return nil
}

// Propose stores the plan of commit for an operator, or clears it when sum is nil.
func (g *GitStore) Propose(ctx context.Context, commit, fingerprint string, sum *Summary, status, errText string) error {
	raw := ""
	if sum != nil {
		b, err := json.Marshal(sum)
		if err != nil {
			return fmt.Errorf("encoding the plan summary: %w", err)
		}
		raw = string(b)
	} else {
		commit, fingerprint = "", ""
	}
	_, err := g.db.ExecContext(ctx, `UPDATE config_sync_git_source SET pending_commit = ?, pending_fingerprint = ?,
		pending_summary = ?, last_status = ?, last_error = ?, last_checked_at = ? WHERE id = ?`,
		commit, fingerprint, raw, status, errText, g.stamp(), gitSourceID)
	if err != nil {
		return fmt.Errorf("recording the git source proposal: %w", err)
	}
	return nil
}

// Applied records an applied commit and drops a proposal for that same commit.
func (g *GitStore) Applied(ctx context.Context, commit, status, errText string) error {
	_, err := g.db.ExecContext(ctx, `UPDATE config_sync_git_source SET applied_commit = ?, last_status = ?, last_error = ?,
		pending_commit = CASE WHEN pending_commit = ? THEN '' ELSE pending_commit END,
		pending_fingerprint = CASE WHEN pending_commit = ? THEN '' ELSE pending_fingerprint END,
		pending_summary = CASE WHEN pending_commit = ? THEN '' ELSE pending_summary END,
		last_checked_at = ? WHERE id = ?`, commit, status, errText, commit, commit, commit, g.stamp(), gitSourceID)
	if err != nil {
		return fmt.Errorf("recording the applied commit: %w", err)
	}
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
