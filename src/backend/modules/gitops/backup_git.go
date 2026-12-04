// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/filemode"
	"github.com/go-git/go-git/v5/plumbing/object"
	gogitclient "github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/egress"
)

// backupDir is the repository folder a plan's stack documents live in.
func backupDir(prefix string) string {
	if prefix == "" {
		return backupStacksDir
	}
	return prefix + "/" + backupStacksDir
}

// backupFilePath joins a plan's folder and an exported document name, refusing a name that
// could leave the folder or reach a .git entry.
func backupFilePath(prefix, name string) (string, error) {
	if name == "" || strings.Contains(name, `\`) || !filepath.IsLocal(filepath.FromSlash(name)) || path.Clean(name) != name {
		return "", fmt.Errorf("%w: %s", ErrWritebackUnsafePath, name)
	}
	rel := name
	if prefix != "" {
		rel = prefix + "/" + name
	}
	for _, part := range strings.Split(rel, "/") {
		if strings.EqualFold(part, ".git") {
			return "", fmt.Errorf("%w: %s", ErrWritebackUnsafePath, rel)
		}
	}
	return rel, nil
}

func isBackupDoc(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".yaml" || ext == ".yml"
}

// RunBackupPlan exports every stack's configuration, commits it when it differs from the
// branch tip and pushes without force. The run is recorded whether it succeeds or fails,
// and a failure is also returned so the operator sees the reason.
func (s *Service) RunBackupPlan(ctx context.Context, planID, trigger string, author WritebackAuthor) (*BackupRun, error) {
	deps, err := s.backupDeps()
	if err != nil {
		return nil, err
	}
	if err := forgeReachable(); err != nil {
		return nil, err
	}
	plan, err := s.BackupPlanByID(ctx, planID)
	if err != nil {
		return nil, err
	}
	unlock := s.lockStack("stackbackup:" + plan.ID)
	defer unlock()

	run := &BackupRun{ID: xid.New().String(), PlanID: plan.ID, Trigger: trigger, StartedAt: s.writebackNow().UTC().Format(time.RFC3339)}
	var runErr error
	if trigger == BackupTriggerScheduled {
		runErr = s.checkScopeOwner(ctx, plan)
	}
	if runErr == nil {
		runErr = s.executeBackup(ctx, deps, plan, run, author)
	}
	run.CompletedAt = s.writebackNow().UTC().Format(time.RFC3339)
	switch {
	case runErr != nil:
		run.Status, run.Error = BackupRunFailed, runErr.Error()
	case run.Changed:
		run.Status = BackupRunSuccess
	default:
		run.Status = BackupRunUnchanged
	}
	if err := s.recordBackupRun(ctx, plan, run); err != nil {
		slog.Warn("gitops: recording a stack backup run failed", "plan", plan.ID, "error", err)
	}
	return run, runErr
}

func (s *Service) executeBackup(ctx context.Context, deps ConfigBackupDeps, plan *BackupPlan, run *BackupRun, author WritebackAuthor) error {
	files, err := deps.ExportStacks(ctx, plan.EnvironmentID)
	if err != nil {
		return fmt.Errorf("exporting the stack configuration: %w", err)
	}
	run.Stacks = len(files)
	repoURL, auth, token, err := deps.RemoteAccess(ctx, plan.RepoID)
	if err != nil {
		return fmt.Errorf("reading repository %s: %w", plan.RepoID, err)
	}
	message := fmt.Sprintf("%s: %s\n\nRun: %s\nTrigger: %s\nStacks: %d", backupMessagePrefix, plan.Name, run.ID, run.Trigger, len(files))
	commit, changed, err := s.commitBackup(ctx, plan, files, author, message, repoURL, auth)
	if err != nil {
		if errors.Is(err, ErrWritebackUnsafePath) || errors.Is(err, ErrBackupRemoteMoved) {
			return err
		}
		text := scrubCredentials(err.Error(), repoURL, auth)
		if token != "" {
			text = strings.ReplaceAll(text, token, "[redacted]")
		}
		return errors.New(text)
	}
	run.Commit, run.Changed = commit, changed
	return nil
}

// commitBackup is the git half of a run, in a scratch clone that is removed before it
// returns. Writes go through writeInClone, which refuses links and .git components.
func (s *Service) commitBackup(ctx context.Context, plan *BackupPlan, files []ConfigFile, author WritebackAuthor,
	message, repoURL string, auth gogitclient.AuthMethod) (string, bool, error) {
	root, err := s.checkoutRoot()
	if err != nil {
		return "", false, err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", false, fmt.Errorf("creating the checkout directory: %w", err)
	}
	dir := filepath.Join(root, "stackbackup-"+xid.New().String())
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			slog.Warn("gitops: removing a backup checkout failed", "dir", dir, "error", err)
		}
	}()
	ctx, err = egress.WithGitPolicy(ctx, repoURL)
	if err != nil {
		return "", false, err
	}
	ctx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()

	branchRef := plumbing.NewBranchReferenceName(plan.Branch)
	repo, err := gogit.PlainCloneContext(ctx, dir, false, &gogit.CloneOptions{
		URL: repoURL, Auth: auth, ReferenceName: branchRef, SingleBranch: true, Depth: 1, Tags: gogit.NoTags,
	})
	empty := false
	if errors.Is(err, gogitclient.ErrEmptyRemoteRepository) {
		empty = true
		if rerr := os.RemoveAll(dir); rerr != nil {
			return "", false, fmt.Errorf("resetting the checkout: %w", rerr)
		}
		repo, err = initEmptyBackupClone(dir, repoURL, branchRef)
	}
	if err != nil {
		return "", false, fmt.Errorf("cloning branch %s: %w", plan.Branch, err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		return "", false, fmt.Errorf("opening the work tree: %w", err)
	}

	want := map[string]bool{}
	for _, f := range files {
		rel, err := backupFilePath(plan.PathPrefix, f.Name)
		if err != nil {
			return "", false, err
		}
		want[rel] = true
		if err := writeInClone(dir, rel, string(f.Data)); err != nil {
			return "", false, err
		}
		if _, err := wt.Add(rel); err != nil {
			return "", false, fmt.Errorf("staging %s: %w", rel, err)
		}
	}
	if !empty {
		if err := removeStaleBackupDocs(repo, wt, dir, backupDir(plan.PathPrefix), want); err != nil {
			return "", false, err
		}
	}
	status, err := wt.Status()
	if err != nil {
		return "", false, fmt.Errorf("reading the work tree status: %w", err)
	}
	if status.IsClean() {
		if head, herr := repo.Head(); herr == nil {
			return head.Hash().String(), false, nil
		}
		return "", false, nil
	}

	now := s.writebackNow()
	name, email := strings.TrimSpace(author.Name), strings.TrimSpace(author.Email)
	if name == "" {
		name = committerName
	}
	if email == "" {
		email = committerEmail
	}
	hash, err := wt.Commit(message, &gogit.CommitOptions{
		Author:    &object.Signature{Name: name, Email: email, When: now},
		Committer: &object.Signature{Name: committerName, Email: committerEmail, When: now},
	})
	if err != nil {
		return "", false, fmt.Errorf("committing: %w", err)
	}
	if err := pushWriteback(ctx, repo, auth, plan.Branch); err != nil {
		if errors.Is(err, errNonFastForward) {
			return "", false, ErrBackupRemoteMoved
		}
		return "", false, fmt.Errorf("pushing %s: %w", plan.Branch, err)
	}
	return hash.String(), true, nil
}

// initEmptyBackupClone prepares a fresh repository for a remote that has no commits yet,
// so the first backup creates the branch.
func initEmptyBackupClone(dir, repoURL string, branchRef plumbing.ReferenceName) (*gogit.Repository, error) {
	repo, err := gogit.PlainInit(dir, false)
	if err != nil {
		return nil, fmt.Errorf("initialising the checkout: %w", err)
	}
	if _, err := repo.CreateRemote(&config.RemoteConfig{Name: "origin", URLs: []string{repoURL}}); err != nil {
		return nil, fmt.Errorf("adding the remote: %w", err)
	}
	if err := repo.Storer.SetReference(plumbing.NewSymbolicReference(plumbing.HEAD, branchRef)); err != nil {
		return nil, fmt.Errorf("naming the branch: %w", err)
	}
	return repo, nil
}

// removeStaleBackupDocs deletes the YAML documents under dir at the branch tip that the
// export no longer produced, so a removed stack leaves the backup too. A link or other
// non-regular entry is left alone rather than followed.
func removeStaleBackupDocs(repo *gogit.Repository, wt *gogit.Worktree, root, dir string, want map[string]bool) error {
	head, err := repo.Head()
	if err != nil {
		return fmt.Errorf("resolving the branch: %w", err)
	}
	commit, err := repo.CommitObject(head.Hash())
	if err != nil {
		return fmt.Errorf("reading the branch tip: %w", err)
	}
	iter, err := commit.Files()
	if err != nil {
		return fmt.Errorf("listing the branch tip: %w", err)
	}
	var stale []string
	err = iter.ForEach(func(f *object.File) error {
		if f.Mode != filemode.Regular && f.Mode != filemode.Executable {
			return nil
		}
		if path.Dir(f.Name) == dir && isBackupDoc(f.Name) && !want[f.Name] {
			stale = append(stale, f.Name)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("listing the branch tip: %w", err)
	}
	for _, rel := range stale {
		if err := refuseLinkedPath(root, rel); err != nil {
			return err
		}
		if _, err := wt.Remove(rel); err != nil {
			return fmt.Errorf("removing %s: %w", rel, err)
		}
	}
	return nil
}

// recordBackupRun stores the run, updates the plan's last-run summary and, for a scheduled
// run, moves next_run_at on so a failing plan does not retry every minute.
func (s *Service) recordBackupRun(ctx context.Context, plan *BackupPlan, run *BackupRun) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO stack_git_backup_runs (id, plan_id, trigger_kind, status, commit_sha, changed, stack_count, error, started_at, completed_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.PlanID, run.Trigger, run.Status, run.Commit, boolInt(run.Changed), run.Stacks, run.Error, run.StartedAt, run.CompletedAt)
	if err != nil {
		return fmt.Errorf("inserting the run: %w", err)
	}
	next := plan.NextRunAt
	if run.Trigger == BackupTriggerScheduled {
		next = nextBackupRun(plan.Cron, plan.Enabled, s.writebackNow().UTC())
	}
	commit := run.Commit
	if commit == "" {
		commit = plan.LastCommit
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE stack_git_backup_plans SET last_run_at = ?, last_status = ?, last_commit = ?, last_error = ?, next_run_at = ? WHERE id = ?`,
		run.CompletedAt, run.Status, commit, run.Error, nullIfEmpty(next), plan.ID); err != nil {
		return fmt.Errorf("updating the plan: %w", err)
	}
	_, err = s.db.ExecContext(ctx,
		`DELETE FROM stack_git_backup_runs WHERE plan_id = ? AND id NOT IN
		 (SELECT id FROM stack_git_backup_runs WHERE plan_id = ? ORDER BY started_at DESC, id DESC LIMIT ?)`,
		plan.ID, plan.ID, maxBackupRunsKept)
	if err != nil {
		return fmt.Errorf("pruning old runs: %w", err)
	}
	return nil
}

// RunDueBackups runs every enabled scheduled plan whose next_run_at has passed. One
// failing plan never stops the others; each run records its own outcome.
func (s *Service) RunDueBackups(ctx context.Context) {
	if _, err := s.backupDeps(); err != nil {
		return
	}
	now := s.writebackNow().UTC().Format(time.RFC3339)
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM stack_git_backup_plans WHERE enabled = 1 AND cron <> '' AND next_run_at IS NOT NULL AND next_run_at <= ? ORDER BY next_run_at LIMIT 100`, now)
	if err != nil {
		slog.Warn("gitops: listing due stack backups failed", "error", err)
		return
	}
	due, err := scanDueBackups(rows)
	if err != nil {
		slog.Warn("gitops: reading due stack backups failed", "error", err)
		return
	}
	for _, id := range due {
		if ctx.Err() != nil {
			return
		}
		if _, err := s.RunBackupPlan(ctx, id, BackupTriggerScheduled, WritebackAuthor{}); err != nil {
			slog.Warn("gitops: scheduled stack backup failed", "plan", id, "error", err)
		}
	}
}

// cloneBackupRepo fetches the plan's branch into memory; a restore never needs a work tree.
func (s *Service) cloneBackupRepo(ctx context.Context, deps ConfigBackupDeps, plan *BackupPlan) (*gogit.Repository, string, gogitclient.AuthMethod, error) {
	if err := forgeReachable(); err != nil {
		return nil, "", nil, err
	}
	repoURL, auth, _, err := deps.RemoteAccess(ctx, plan.RepoID)
	if err != nil {
		return nil, "", nil, fmt.Errorf("reading repository %s: %w", plan.RepoID, err)
	}
	ctx, err = egress.WithGitPolicy(ctx, repoURL)
	if err != nil {
		return nil, "", nil, err
	}
	repo, err := gogit.CloneContext(ctx, memory.NewStorage(), nil, &gogit.CloneOptions{
		URL: repoURL, Auth: auth, ReferenceName: plumbing.NewBranchReferenceName(plan.Branch),
		SingleBranch: true, Depth: backupCloneDepth, Tags: gogit.NoTags,
	})
	if err != nil {
		return nil, "", nil, errors.New(scrubCredentials(fmt.Sprintf("cloning branch %s: %v", plan.Branch, err), repoURL, auth))
	}
	return repo, repoURL, auth, nil
}

// ListBackupCommits returns the newest commits a backup run made on the plan's branch.
func (s *Service) ListBackupCommits(ctx context.Context, planID string) ([]BackupCommit, error) {
	deps, err := s.backupDeps()
	if err != nil {
		return nil, err
	}
	plan, err := s.BackupPlanByID(ctx, planID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()
	repo, _, _, err := s.cloneBackupRepo(ctx, deps, plan)
	if err != nil {
		return nil, err
	}
	head, err := repo.Head()
	if err != nil {
		return nil, fmt.Errorf("resolving branch %s: %w", plan.Branch, err)
	}
	iter, err := repo.Log(&gogit.LogOptions{From: head.Hash()})
	if err != nil {
		return nil, fmt.Errorf("reading the history: %w", err)
	}
	defer iter.Close()
	commits := []BackupCommit{}
	errStop := errors.New("enough commits")
	err = iter.ForEach(func(c *object.Commit) error {
		if strings.HasPrefix(c.Message, backupMessagePrefix) {
			commits = append(commits, BackupCommit{SHA: c.Hash.String(), Message: firstLine(c.Message), Author: c.Author.Name, When: c.Committer.When.UTC().Format(time.RFC3339)})
		}
		if len(commits) >= maxBackupCommits {
			return errStop
		}
		return nil
	})
	if err != nil && !errors.Is(err, errStop) {
		return nil, fmt.Errorf("reading the history: %w", err)
	}
	return commits, nil
}

// backupFilesAt reads the plan's stack documents at one commit straight from the object
// store, so no link or hook in the repository is ever followed. It returns the full SHA.
func (s *Service) backupFilesAt(ctx context.Context, deps ConfigBackupDeps, plan *BackupPlan, sha string) ([]ConfigFile, string, error) {
	sha = strings.TrimSpace(sha)
	if sha != "" && !backupSHAPattern.MatchString(sha) {
		return nil, "", ErrBackupCommitNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()
	repo, _, _, err := s.cloneBackupRepo(ctx, deps, plan)
	if err != nil {
		return nil, "", err
	}
	var hash plumbing.Hash
	if sha == "" {
		head, err := repo.Head()
		if err != nil {
			return nil, "", fmt.Errorf("resolving branch %s: %w", plan.Branch, err)
		}
		hash = head.Hash()
	} else {
		resolved, err := repo.ResolveRevision(plumbing.Revision(sha))
		if err != nil {
			return nil, "", ErrBackupCommitNotFound
		}
		hash = *resolved
	}
	commit, err := repo.CommitObject(hash)
	if err != nil {
		return nil, "", ErrBackupCommitNotFound
	}
	iter, err := commit.Files()
	if err != nil {
		return nil, "", fmt.Errorf("listing the commit: %w", err)
	}
	dir := backupDir(plan.PathPrefix)
	var files []ConfigFile
	err = iter.ForEach(func(f *object.File) error {
		if path.Dir(f.Name) != dir || !isBackupDoc(f.Name) || (f.Mode != filemode.Regular && f.Mode != filemode.Executable) {
			return nil
		}
		if f.Size > maxBackupFileBytes || len(files) >= maxBackupFiles {
			return fmt.Errorf("the backup holds more than %d files or a file over %d bytes", maxBackupFiles, maxBackupFileBytes)
		}
		content, err := f.Contents()
		if err != nil {
			return fmt.Errorf("reading %s: %w", f.Name, err)
		}
		files = append(files, ConfigFile{Name: path.Base(f.Name), Data: []byte(content)})
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	for i := range files {
		files[i].Name = backupStacksDir + "/" + files[i].Name
	}
	return files, hash.String(), nil
}

// BackupRestorePreview is a restore plan for one commit.
type BackupRestorePreview struct {
	Commit string `json:"commit"`
	Plan   any    `json:"plan"`
}

// PreviewBackupRestore plans restoring the stack documents of one commit against the
// current state, changing nothing. An empty sha means the branch tip.
func (s *Service) PreviewBackupRestore(ctx context.Context, planID, sha string, prune bool, can ConfigAuthorizer) (*BackupRestorePreview, error) {
	deps, err := s.backupDeps()
	if err != nil {
		return nil, err
	}
	plan, err := s.BackupPlanByID(ctx, planID)
	if err != nil {
		return nil, err
	}
	files, full, err := s.backupFilesAt(ctx, deps, plan, sha)
	if err != nil {
		return nil, err
	}
	out, err := deps.PlanConfig(ctx, files, prune, scopedConfigAuthorizer(plan.EnvironmentID, can))
	if err != nil {
		return nil, err
	}
	return &BackupRestorePreview{Commit: full, Plan: out}, nil
}

// BackupRestoreInput applies the plan the operator reviewed for one commit.
type BackupRestoreInput struct {
	Commit      string `json:"commit"`
	Prune       bool   `json:"prune"`
	Fingerprint string `json:"fingerprint"`
}

// ApplyBackupRestore re-plans the commit and applies it only when the fingerprint still
// matches what the operator reviewed; each applied step is handed to audit.
func (s *Service) ApplyBackupRestore(ctx context.Context, planID string, in BackupRestoreInput, can ConfigAuthorizer, audit func(ConfigApplyStep)) (*ConfigApplyOutcome, error) {
	deps, err := s.backupDeps()
	if err != nil {
		return nil, err
	}
	plan, err := s.BackupPlanByID(ctx, planID)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Commit) == "" {
		return nil, ErrBackupCommitNotFound
	}
	files, _, err := s.backupFilesAt(ctx, deps, plan, in.Commit)
	if err != nil {
		return nil, err
	}
	return deps.ApplyConfig(ctx, files, in.Prune, in.Fingerprint, scopedConfigAuthorizer(plan.EnvironmentID, can), audit)
}

// scanDueBackups reads the plan ids of a due-backups query and always closes rows.
func scanDueBackups(rows *sql.Rows) ([]string, error) {
	defer func() {
		if err := rows.Close(); err != nil {
			slog.Debug("gitops: closing the due backup rows failed", "error", err)
		}
	}()
	var due []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		due = append(due, id)
	}
	return due, rows.Err()
}
