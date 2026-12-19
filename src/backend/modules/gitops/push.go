// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Delivery and per-stack result statuses of a push.
const (
	pushAccepted   = "accepted"
	pushIgnored    = "ignored"
	pushNoMatch    = "no_match"
	pushFailed     = "failed"
	resultQueued   = "queued"
	resultRunning  = "running"
	resultOK       = "succeeded"
	resultFailed   = "failed"
	resultSkipped  = "skipped"
	resultSuperset = "superseded"
)

// Codes a delivery's note carries when the changed paths were not read straight from the payload.
const (
	noteForcePush     = "force_push"
	noteUnknownBefore = "unknown_before"
	noteDiffFailed    = "diff_failed"
	// noteDispatchFailed marks a delivery whose matching or queueing broke after it was accepted.
	noteDispatchFailed = "dispatch_failed"
)

// pushHistoryLimit is how many deliveries the repository page lists, and pushRetain how many a
// repository keeps for replay refusal before the oldest are pruned.
const (
	pushHistoryLimit = 50
	pushRetain       = 500
)

// ErrPushReplay reports a delivery id McHarbor has already processed for the repository.
var ErrPushReplay = errors.New("gitops: this push delivery was already received")

// ErrPushUnavailable reports a push redeploy attempted before the stacks seam was wired.
var ErrPushUnavailable = errors.New("gitops: push redeploys are not available on this server")

// PushRedeployer is the stacks side of a push redeploy: it saves the compose file read from the
// pushed commit into the managed stack and redeploys it through the stacks service, so the
// stack's own guards (another environment, McHarbor itself) apply. actor names the push for logs.
// env, when not nil, is the complete variable set to store with the compose file. A redeploy a
// before-deploy hook refuses leaves the stack's saved files as they were. allowed is the stack's
// vault allow-list: a listed reference in env is recorded as a link with no person behind the save.
type PushRedeployer interface {
	RedeployFromGit(ctx context.Context, envID, name, actor, compose string, env map[string]string, allowed []string) error
	// StackEnv returns the stack's stored variables, vault references included.
	StackEnv(ctx context.Context, name string) (map[string]string, error)
	// TargetsMcHarbor reports whether the stack runs McHarbor itself, which a push must never redeploy.
	TargetsMcHarbor(ctx context.Context, envID, name string) (bool, error)
}

// ErrPushSelfTarget refuses Redeploy on push for a stack that runs McHarbor itself: a push would
// restart the server that is performing the redeploy.
var ErrPushSelfTarget = errors.New("gitops: a stack that runs McHarbor cannot redeploy on push")

// outOfOrderMessage is the message of a push whose commit is older than the one the stack already runs.
const outOfOrderMessage = "a newer commit is already deployed, so this older push was not applied"

// pushAlreadyThere is the message of a stack that already runs the pushed commit.
const pushAlreadyThere = "the stack already runs this commit"

// AttachPushRedeployer wires the stacks seam; until it is called a matching push records every
// stack as failed rather than silently doing nothing.
func (s *Service) AttachPushRedeployer(r PushRedeployer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pushRedeployer = r
}

// SetStackPermission wires the per-stack check behind the Redeploy on push toggle.
func (s *Service) SetStackPermission(check func(ctx context.Context, userID, envID, stack string) (bool, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.canManageStack = check
}

// CanManageStack reports whether userID holds stacks.manage on the named stack; with no check
// wired it answers no, so the toggle fails closed.
func (s *Service) CanManageStack(ctx context.Context, userID, name string) (bool, error) {
	s.mu.RLock()
	check := s.canManageStack
	s.mu.RUnlock()
	if check == nil {
		return false, nil
	}
	envID := ""
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(environment_id, '') FROM stacks WHERE name = ?`, name).Scan(&envID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("gitops: reading the environment of stack %s: %w", name, err)
	}
	return check(ctx, userID, envID, name)
}

// lastPushOf reads the newest push result of a stack; nil when there is none or it cannot be read.
func (s *Service) lastPushOf(ctx context.Context, stackID string) *LastPush {
	var lp LastPush
	err := s.db.QueryRowContext(ctx,
		`SELECT r.status, r.message, d.after_sha, r.finished_at
		 FROM gitops_push_results r JOIN gitops_push_deliveries d ON d.id = r.delivery_id
		 WHERE r.stack_id = ? ORDER BY r.id DESC LIMIT 1`, stackID).Scan(&lp.Status, &lp.Message, &lp.Commit, &lp.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		slog.Warn("gitops: reading the last push of a stack failed", "stack", stackID, "error", err)
		return nil
	}
	return &lp
}

// refuseSelfTarget refuses to switch Redeploy on push on for a stack that runs McHarbor itself.
// With no stacks seam wired it refuses too: it cannot tell, and a push redeploy of McHarbor's own
// stack would restart the server mid-redeploy.
func (s *Service) refuseSelfTarget(ctx context.Context, deps WritebackDeps, _, name string) error {
	s.mu.RLock()
	r := s.pushRedeployer
	s.mu.RUnlock()
	if r == nil {
		return ErrPushUnavailable
	}
	_, envID, err := deps.StackIdentity(ctx, name)
	if err != nil {
		return fmt.Errorf("gitops: resolving stack %s: %w", name, err)
	}
	self, err := r.TargetsMcHarbor(ctx, envID, name)
	if err != nil {
		return fmt.Errorf("gitops: checking whether stack %s runs McHarbor: %w", name, err)
	}
	if self {
		return ErrPushSelfTarget
	}
	return nil
}

// optedInStack names a stack that redeploys on push and the environment it lives in.
type optedInStack struct {
	Name  string
	EnvID string
}

// optedInStacks lists the stacks of repoID that redeploy on push, on any branch.
func (s *Service) optedInStacks(ctx context.Context, repoID string) ([]optedInStack, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT st.name, COALESCE(st.environment_id, '') FROM gitops_stack_sources s JOIN stacks st ON st.id = s.stack_id
		 WHERE s.repo_id = ? AND s.redeploy_on_push = 1 ORDER BY st.name LIMIT 1000`, repoID)
	if err != nil {
		return nil, fmt.Errorf("gitops: listing push-redeploy stacks: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("gitops: closing the opted-in stack rows failed", "error", cerr)
		}
	}()
	var out []optedInStack
	for rows.Next() {
		var o optedInStack
		if err := rows.Scan(&o.Name, &o.EnvID); err != nil {
			return nil, fmt.Errorf("gitops: reading a push-redeploy stack: %w", err)
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// CanManageRepoStacks reports whether userID holds stacks.manage on every stack of repoID that
// redeploys on push. A repository with none is open to anyone with the gitops key, as before.
// The webhook secret is what authorises those redeploys, so whoever changes it must be able to
// deploy each of them.
func (s *Service) CanManageRepoStacks(ctx context.Context, userID, repoID string) (bool, error) {
	stacks, err := s.optedInStacks(ctx, repoID)
	if err != nil {
		return false, err
	}
	s.mu.RLock()
	check := s.canManageStack
	s.mu.RUnlock()
	for _, st := range stacks {
		if check == nil {
			return false, nil
		}
		ok, err := check(ctx, userID, st.EnvID, st.Name)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

// PushRequest is one inbound push delivery as received.
type PushRequest struct {
	RepoID string
	Header http.Header
	Body   []byte
}

// PushOutcome is what the receiver answers a forge with.
type PushOutcome struct {
	DeliveryID string   `json:"deliveryId"`
	Status     string   `json:"status"`
	Mode       string   `json:"mode,omitempty"`
	Stacks     []string `json:"stacks"`
	Branch     string   `json:"branch,omitempty"`
	Commit     string   `json:"commit,omitempty"`
	// Pending means the changed paths are still being worked out in the background, so Stacks is not final.
	Pending bool `json:"pending,omitempty"`
}

// PushResult is one stack's outcome within a delivery.
type PushResult struct {
	ID            string `json:"id"`
	StackName     string `json:"stackName"`
	EnvironmentID string `json:"environmentId"`
	Status        string `json:"status"`
	Actor         string `json:"actor"`
	Message       string `json:"message"`
	StartedAt     string `json:"startedAt,omitempty"`
	FinishedAt    string `json:"finishedAt,omitempty"`
}

// PushDelivery is one recorded push with the stacks it matched.
type PushDelivery struct {
	ID           string       `json:"id"`
	RepoID       string       `json:"repoId"`
	ForgeID      string       `json:"forgeDeliveryId"`
	Forge        string       `json:"forge"`
	Ref          string       `json:"ref"`
	Branch       string       `json:"branch"`
	Before       string       `json:"before"`
	After        string       `json:"after"`
	Mode         string       `json:"mode"`
	ChangedCount int          `json:"changedCount"`
	Status       string       `json:"status"`
	Note         string       `json:"note"`
	ReceivedAt   string       `json:"receivedAt"`
	Results      []PushResult `json:"results"`
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// pushCandidate is one opted-in stack on the pushed branch.
type pushCandidate struct {
	Source    StackSource
	StackName string
	EnvID     string
}

// pushCandidates lists the stacks of repoID that follow branch and opted in to push redeploys.
func (s *Service) pushCandidates(ctx context.Context, repoID, branch string) ([]pushCandidate, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT s.stack_id, s.repo_id, s.branch, s.compose_path, s.env_path, s.git_writeback, s.last_commit,
		        COALESCE(s.last_writeback_at, ''), s.last_writeback_commit, s.last_writeback_branch, s.last_pull_request_url,
		        s.updated_by, s.updated_at, s.redeploy_on_push, s.watch_paths, st.name, COALESCE(st.environment_id, '')
		 FROM gitops_stack_sources s JOIN stacks st ON st.id = s.stack_id
		 WHERE s.repo_id = ? AND s.branch = ? AND s.redeploy_on_push = 1
		 ORDER BY st.name LIMIT 1000`, repoID, branch)
	if err != nil {
		return nil, fmt.Errorf("gitops: listing push-redeploy stacks: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("gitops: closing the push candidate rows failed", "error", cerr)
		}
	}()
	var out []pushCandidate
	for rows.Next() {
		var c pushCandidate
		var on int
		var watch string
		src := &c.Source
		if err := rows.Scan(&src.StackID, &src.RepoID, &src.Branch, &src.ComposePath, &src.EnvPath, &src.Writeback, &src.LastCommit,
			&src.LastWritebackAt, &src.LastWritebackCommit, &src.LastWritebackBranch, &src.LastPullRequestURL,
			&src.UpdatedBy, &src.UpdatedAt, &on, &watch, &c.StackName, &c.EnvID); err != nil {
			return nil, fmt.Errorf("gitops: reading a push-redeploy stack: %w", err)
		}
		src.RedeployOnPush = on != 0
		src.WatchPaths = decodeStringList(watch)
		src.StackName = c.StackName
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gitops: listing push-redeploy stacks: %w", err)
	}
	return out, nil
}

// ReceivePush verifies one push delivery, records it, and queues a redeploy for every opted-in
// stack the push changed. Signature failures, unknown repositories and missing secrets all come
// back as ErrWebhookSignatureInvalid or ErrWebhookSecretMissing so a prober learns nothing.
func (s *Service) ReceivePush(ctx context.Context, req PushRequest) (*PushOutcome, error) {
	exists, err := s.repoExists(ctx, req.RepoID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrWebhookSignatureInvalid
	}
	secret, err := s.webhookSecret(ctx, req.RepoID)
	if err != nil {
		return nil, err
	}
	d := WebhookDelivery{
		RepoID:      req.RepoID,
		Body:        req.Body,
		HMACHeader:  firstHeaderOf(req.Header, "X-Hub-Signature-256", "X-Gitea-Signature"),
		TokenHeader: req.Header.Get("X-Gitlab-Token"),
	}
	if err := d.verifySignature(secret); err != nil {
		return nil, err
	}
	ev, err := parsePushEvent(req.Header, req.Body)
	if err != nil {
		return nil, err
	}

	rowID := xid.New().String()
	forgeKey := ev.DeliveryID
	if forgeKey == "" {
		forgeKey = rowID
	}
	now := time.Now().UTC().Format(time.RFC3339)
	status, note := pushAccepted, ""
	if ev.Ignored != "" {
		status, note = pushIgnored, ev.Ignored
	}
	// The same push under a new delivery id is still the same push: a captured body re-sent, or a
	// forge's own redelivery, must not redeploy again.
	if ev.Ignored == "" {
		seen, err := s.pushAlreadySeen(ctx, req.RepoID, ev.Ref, ev.After)
		if err != nil {
			return nil, err
		}
		if seen {
			return nil, ErrPushReplay
		}
	}
	if err := s.insertPushDelivery(ctx, rowID, forgeKey, req.RepoID, ev, status, note, now); err != nil {
		return nil, err
	}
	out := &PushOutcome{DeliveryID: rowID, Status: status, Stacks: []string{}, Branch: ev.Branch, Commit: shortSHA(ev.After)}
	if ev.Ignored != "" {
		return out, nil
	}

	cands, err := s.pushCandidates(ctx, req.RepoID, ev.Branch)
	if err != nil {
		return nil, err
	}
	if len(cands) == 0 {
		out.Status = pushNoMatch
		return out, s.finishPushDelivery(ctx, rowID, "", 0, pushNoMatch, "")
	}

	run := pushRun{repoID: req.RepoID, deliveryID: rowID, ev: ev, cands: cands, now: now}
	if needsDiff(ev) {
		// The diff fetches two commits from the forge, which can outlast the forge's own delivery
		// timeout, so the webhook answers now and the job finishes the matching.
		out.Mode, out.Pending = changeModeDiff, true
		if err := s.finishPushDelivery(ctx, rowID, changeModeDiff, 0, pushAccepted, ""); err != nil {
			return nil, err
		}
		s.goBackground(ctx, func(bg context.Context) {
			paths, mode, why := s.pushChangedPaths(bg, req.RepoID, rowID, ev)
			if _, err := s.dispatchPush(bg, run, paths, mode, why); err != nil {
				slog.Error("gitops: dispatching a push failed", "delivery", rowID, "error", err)
				s.failPushDelivery(bg, rowID, err)
			}
		})
		return out, nil
	}
	paths, mode, why := s.pushChangedPaths(ctx, req.RepoID, rowID, ev)
	out.Mode = mode
	names, err := s.dispatchPush(ctx, run, paths, mode, why)
	if err != nil {
		s.failPushDelivery(ctx, rowID, err)
		return nil, err
	}
	out.Stacks = names
	if len(names) == 0 {
		out.Status = pushNoMatch
	}
	return out, nil
}

// pushRun is what one accepted delivery carries from the webhook request to the matching.
type pushRun struct {
	repoID     string
	deliveryID string
	ev         PushEvent
	cands      []pushCandidate
	now        string
}

// needsDiff reports whether the changed paths can only come from a before..after diff.
func needsDiff(ev PushEvent) bool { return !ev.Forced && !ev.UnknownBefore() && ev.Truncated }

// dispatchPush matches the stacks against the changed paths, records a result for each and queues
// the redeploys. A stack that already runs the pushed commit (this includes McHarbor's own
// write-back pushes) is recorded as skipped, never redeployed. It returns the stacks it queued.
func (s *Service) dispatchPush(ctx context.Context, run pushRun, paths []string, mode, note string) ([]string, error) {
	actor := fmt.Sprintf("Git push (%s@%s)", s.repoName(ctx, run.repoID), shortSHA(run.ev.After))
	names := []string{}
	matched := 0
	var jobs []pushJob
	for _, c := range run.cands {
		if mode != changeModeAll && !pathsAffectStack(c.Source, paths) {
			continue
		}
		matched++
		job := pushJob{
			resultID: xid.New().String(), deliveryID: run.deliveryID, repoID: run.repoID, branch: run.ev.Branch, after: run.ev.After,
			src: c.Source, envID: c.EnvID, stackName: c.StackName, actor: actor,
			applyEnv: c.Source.EnvPath != "" && (mode == changeModeAll || slices.Contains(paths, c.Source.EnvPath)),
		}
		if err := s.insertPushResult(ctx, job, run.now); err != nil {
			return nil, err
		}
		if c.Source.LastCommit == run.ev.After {
			s.finishPushResult(ctx, job.resultID, resultSkipped, pushAlreadyThere)
			continue
		}
		jobs = append(jobs, job)
		names = append(names, c.StackName)
	}
	status := pushAccepted
	if matched == 0 {
		status = pushNoMatch
	}
	if err := s.finishPushDelivery(ctx, run.deliveryID, mode, len(paths), status, note); err != nil {
		return nil, err
	}
	for _, job := range jobs {
		s.submitPush(ctx, job)
	}
	return names, nil
}

// failPushDelivery records a delivery whose dispatch broke as failed, with the reason scrubbed of
// any repository credential, and fails the results it had queued so none reads as waiting forever.
// It writes on a context detached from cancellation, like every other outcome.
func (s *Service) failPushDelivery(ctx context.Context, deliveryID string, cause error) {
	ctx = context.WithoutCancel(ctx)
	reason := scrubCredentials(cause.Error(), "", nil)
	if err := s.finishPushDelivery(ctx, deliveryID, "", 0, pushFailed, noteDispatchFailed+": "+reason); err != nil {
		slog.Error("gitops: recording a failed push dispatch failed", "delivery", deliveryID, "error", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx,
		`UPDATE gitops_push_results SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE delivery_id = ? AND status = ?`,
		resultFailed, "the push could not be dispatched: "+reason, now, now, deliveryID, resultQueued); err != nil {
		slog.Error("gitops: failing the queued results of a push failed", "delivery", deliveryID, "error", err)
	}
}

// pushAlreadySeen reports whether a delivery for the same ref and commit was already recorded.
func (s *Service) pushAlreadySeen(ctx context.Context, repoID, ref, after string) (bool, error) {
	var id string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM gitops_push_deliveries WHERE repo_id = ? AND ref = ? AND after_sha = ? AND status NOT IN (?, ?) LIMIT 1`,
		repoID, ref, after, pushIgnored, pushFailed).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("gitops: checking for a repeated push: %w", err)
	}
	return true, nil
}

func firstHeaderOf(h http.Header, names ...string) string {
	for _, n := range names {
		if v := h.Get(n); v != "" {
			return v
		}
	}
	return ""
}

// pushChangedPaths settles what changed: the payload's own list when it is complete, a
// before..after diff when it was truncated, and everything when the history cannot be trusted.
func (s *Service) pushChangedPaths(ctx context.Context, repoID, workID string, ev PushEvent) ([]string, string, string) {
	switch {
	case ev.Forced:
		return nil, changeModeAll, noteForcePush
	case ev.UnknownBefore():
		return nil, changeModeAll, noteUnknownBefore
	case ev.Truncated:
		paths, err := s.diffFn()(ctx, repoID, ev.Branch, ev.Before, ev.After, workID)
		if err != nil {
			slog.Warn("gitops: push diff failed, treating every opted-in stack as changed", "repo", repoID, "error", err)
			return nil, changeModeAll, noteDiffFailed + ": " + err.Error()
		}
		return paths, changeModeDiff, ""
	}
	return ev.Paths, changeModePayload, ""
}

func (s *Service) repoName(ctx context.Context, repoID string) string {
	var name string
	if err := s.db.QueryRowContext(ctx, `SELECT name FROM git_repos WHERE id = ?`, repoID).Scan(&name); err != nil || name == "" {
		return repoID
	}
	return name
}

func (s *Service) insertPushDelivery(ctx context.Context, id, forgeKey, repoID string, ev PushEvent, status, note, now string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO gitops_push_deliveries (id, repo_id, delivery_id, forge, ref, branch, before_sha, after_sha,
		 status, note, received_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, repoID, forgeKey, string(ev.Forge), ev.Ref, ev.Branch, ev.Before, ev.After, status, note, now, now, now)
	if err == nil {
		s.prunePushDeliveries(ctx, repoID)
		return nil
	}
	// The unique indexes are what make two simultaneous identical deliveries race to one winner:
	// the loser's insert fails on the delivery id, or on the same ref and commit.
	var seen string
	if qerr := s.db.QueryRowContext(ctx,
		`SELECT id FROM gitops_push_deliveries WHERE repo_id = ? AND delivery_id = ? LIMIT 1`, repoID, forgeKey).Scan(&seen); qerr == nil {
		return ErrPushReplay
	}
	if status != pushIgnored {
		if dup, qerr := s.pushAlreadySeen(ctx, repoID, ev.Ref, ev.After); qerr == nil && dup {
			return ErrPushReplay
		}
	}
	return fmt.Errorf("gitops: recording a push delivery: %w", err)
}

func (s *Service) finishPushDelivery(ctx context.Context, id, mode string, changed int, status, note string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE gitops_push_deliveries SET mode = ?, changed_count = ?, status = ?, note = ?, updated_at = ? WHERE id = ?`,
		mode, changed, status, note, time.Now().UTC().Format(time.RFC3339), id); err != nil {
		return fmt.Errorf("gitops: recording a push delivery: %w", err)
	}
	return nil
}

func (s *Service) insertPushResult(ctx context.Context, j pushJob, now string) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO gitops_push_results (id, delivery_id, stack_id, stack_name, environment_id, status, actor, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		j.resultID, j.deliveryID, j.src.StackID, j.stackName, j.envID, resultQueued, j.actor, now, now); err != nil {
		return fmt.Errorf("gitops: recording a push result: %w", err)
	}
	return nil
}

// prunePushDeliveries drops the deliveries past the newest pushRetain of a repository.
func (s *Service) prunePushDeliveries(ctx context.Context, repoID string) {
	old, err := s.expiredPushDeliveries(ctx, repoID)
	if err != nil {
		slog.Warn("gitops: listing old push deliveries failed", "repo", repoID, "error", err)
		return
	}
	for _, id := range old {
		for _, q := range []string{`DELETE FROM gitops_push_results WHERE delivery_id = ?`, `DELETE FROM gitops_push_deliveries WHERE id = ?`} {
			if _, err := s.db.ExecContext(ctx, q, id); err != nil {
				slog.Warn("gitops: pruning a push delivery failed", "delivery", id, "error", err)
			}
		}
	}
}

// expiredPushDeliveries lists the ids of the deliveries past the newest pushRetain of a repository.
func (s *Service) expiredPushDeliveries(ctx context.Context, repoID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM gitops_push_deliveries WHERE repo_id = ? ORDER BY received_at DESC, id DESC LIMIT 1000 OFFSET ?`, repoID, pushRetain)
	if err != nil {
		return nil, fmt.Errorf("querying: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("gitops: closing the old push delivery rows failed", "error", cerr)
		}
	}()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// recentPushDeliveries reads the newest pushHistoryLimit deliveries of repoID, without results.
func (s *Service) recentPushDeliveries(ctx context.Context, repoID string) ([]PushDelivery, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, repo_id, delivery_id, forge, ref, branch, before_sha, after_sha, mode, changed_count, status, note, received_at
		 FROM gitops_push_deliveries WHERE repo_id = ? ORDER BY received_at DESC, id DESC LIMIT ?`, repoID, pushHistoryLimit)
	if err != nil {
		return nil, fmt.Errorf("gitops: listing push deliveries: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("gitops: closing the push delivery rows failed", "error", cerr)
		}
	}()
	out := []PushDelivery{}
	for rows.Next() {
		var d PushDelivery
		if err := rows.Scan(&d.ID, &d.RepoID, &d.ForgeID, &d.Forge, &d.Ref, &d.Branch, &d.Before, &d.After, &d.Mode,
			&d.ChangedCount, &d.Status, &d.Note, &d.ReceivedAt); err != nil {
			return nil, fmt.Errorf("gitops: reading a push delivery: %w", err)
		}
		d.Results = []PushResult{}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gitops: listing push deliveries: %w", err)
	}
	return out, nil
}

// ListPushDeliveries returns the newest deliveries of repoID with each stack's outcome.
func (s *Service) ListPushDeliveries(ctx context.Context, repoID string) ([]PushDelivery, error) {
	out, err := s.recentPushDeliveries(ctx, repoID)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	index := make(map[string]int, len(out))
	for i, d := range out {
		index[d.ID] = i
	}
	rr, err := s.db.QueryContext(ctx,
		`SELECT r.delivery_id, r.id, r.stack_name, r.environment_id, r.status, r.actor, r.message, r.started_at, r.finished_at
		 FROM gitops_push_results r WHERE r.delivery_id IN (SELECT id FROM (
		   SELECT id FROM gitops_push_deliveries WHERE repo_id = ? ORDER BY received_at DESC, id DESC LIMIT ?) recent)
		 ORDER BY r.stack_name LIMIT 5000`, repoID, pushHistoryLimit)
	if err != nil {
		return nil, fmt.Errorf("gitops: listing push results: %w", err)
	}
	defer func() {
		if cerr := rr.Close(); cerr != nil {
			slog.Warn("gitops: closing the push result rows failed", "error", cerr)
		}
	}()
	for rr.Next() {
		var deliveryID string
		var p PushResult
		if err := rr.Scan(&deliveryID, &p.ID, &p.StackName, &p.EnvironmentID, &p.Status, &p.Actor, &p.Message, &p.StartedAt, &p.FinishedAt); err != nil {
			return nil, fmt.Errorf("gitops: reading a push result: %w", err)
		}
		if i, ok := index[deliveryID]; ok {
			out[i].Results = append(out[i].Results, p)
		}
	}
	return out, rr.Err()
}

// pushJob is one stack's redeploy for one delivery.
type pushJob struct {
	resultID   string
	deliveryID string
	repoID     string
	branch     string
	after      string
	src        StackSource
	envID      string
	stackName  string
	actor      string
	// applyEnv means the push changed the stack's env file, which is read back into its variables.
	applyEnv bool
}

// pushQueue serialises the redeploys of one stack: a push that arrives while one runs waits as
// the single pending job, and a still newer push replaces it, since both would deploy the
// repository's latest compose file.
type pushQueue struct {
	mu    sync.Mutex
	slots map[string]*pushJob
}

// submitPush runs job now, or queues it behind the redeploy already running for its stack.
func (s *Service) submitPush(ctx context.Context, job pushJob) {
	q := &s.pushQ
	q.mu.Lock()
	if q.slots == nil {
		q.slots = map[string]*pushJob{}
	}
	if _, busy := q.slots[job.src.StackID]; busy {
		old := q.slots[job.src.StackID]
		q.slots[job.src.StackID] = &job
		q.mu.Unlock()
		if old != nil {
			s.finishPushResult(ctx, old.resultID, resultSuperset, "a newer push replaced this queued redeploy")
		}
		return
	}
	q.slots[job.src.StackID] = nil
	q.mu.Unlock()
	s.goBackground(ctx, func(bg context.Context) { s.drainPush(bg, job) })
}

// drainPush runs job and then whatever queued behind it, until the stack's slot is empty.
func (s *Service) drainPush(ctx context.Context, job pushJob) {
	for {
		s.runPush(ctx, job)
		q := &s.pushQ
		q.mu.Lock()
		next := q.slots[job.src.StackID]
		if next == nil {
			delete(q.slots, job.src.StackID)
			q.mu.Unlock()
			return
		}
		q.slots[job.src.StackID] = nil
		q.mu.Unlock()
		job = *next
	}
}

// runPush fetches the compose file at the pushed commit and redeploys the stack, then records
// the outcome. The opt-in is read again so a stack switched off while queued is left alone.
func (s *Service) runPush(ctx context.Context, job pushJob) {
	var on int
	var composePath, envPath, lastCommit, allowed string
	err := s.db.QueryRowContext(ctx,
		`SELECT redeploy_on_push, compose_path, env_path, last_commit, allowed_secrets FROM gitops_stack_sources WHERE stack_id = ?`, job.src.StackID,
	).Scan(&on, &composePath, &envPath, &lastCommit, &allowed)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && on == 0) {
		s.finishPushResult(ctx, job.resultID, resultSkipped, "Redeploy on push was switched off before this ran")
		return
	}
	if err != nil {
		s.finishPushResult(ctx, job.resultID, resultFailed, fmt.Sprintf("reading the Git source failed: %v", err))
		return
	}
	if lastCommit == job.after {
		s.finishPushResult(ctx, job.resultID, resultSkipped, pushAlreadyThere)
		return
	}
	// Forges deliver out of order now and then: never roll a stack back to an ancestor of what it runs.
	if lastCommit != "" && fullSHA.MatchString(lastCommit) && fullSHA.MatchString(job.after) {
		older, aerr := s.ancestryFn()(ctx, job.repoID, job.branch, job.after, lastCommit, job.resultID)
		switch {
		case aerr != nil:
			slog.Warn("gitops: the push ancestry check failed, deploying the pushed commit", "stack", job.stackName, "error", aerr)
		case older:
			s.finishPushResult(ctx, job.resultID, resultSkipped, outOfOrderMessage)
			return
		}
	}
	s.markPushRunning(ctx, job.resultID)

	s.mu.RLock()
	redeployer := s.pushRedeployer
	s.mu.RUnlock()
	if redeployer == nil {
		s.finishPushResult(ctx, job.resultID, resultFailed, ErrPushUnavailable.Error())
		return
	}
	compose, err := s.composeFetcher()(ctx, composeRequest{
		RepoID: job.repoID, Branch: job.branch, Commit: job.after, ComposePath: composePath, WorkID: job.resultID,
	})
	if err != nil {
		s.finishPushResult(ctx, job.resultID, resultFailed, fmt.Sprintf("fetching the compose file failed: %v", err))
		return
	}
	env, fileVars, stored, notes := s.envFromPush(ctx, redeployer, job, envPath, decodeStringList(allowed))
	var refusal deployRefusal
	if err := refuseUnlistedSecrets(job.stackName, decodeStringList(allowed), compose, fileVars, stored); errors.As(err, &refusal) {
		s.finishPushResult(ctx, job.resultID, resultFailed, refusal.message(ctx))
		return
	}
	linkCtx, links := secrets.CollectLinks(ctx)
	err = redeployer.RedeployFromGit(linkCtx, job.envID, job.stackName, job.actor, compose, env, decodeStringList(allowed))
	// A link is recorded once the variables are saved, even when the deploy that follows fails.
	s.auditPushLinks(ctx, job, links)
	if err != nil {
		s.finishPushResult(ctx, job.resultID, resultFailed, fmt.Sprintf("redeploying stack %s failed: %v", job.stackName, err))
		return
	}
	// The stack now runs the pushed commit, so a later writeback is based on it rather than
	// refused as a moved remote.
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx),
		`UPDATE gitops_stack_sources SET last_commit = ?, updated_at = ? WHERE stack_id = ? AND repo_id = ? AND branch = ?`,
		job.after, time.Now().UTC().Format(time.RFC3339), job.src.StackID, job.repoID, job.branch); err != nil {
		slog.Warn("gitops: recording the pushed commit failed", "stack", job.stackName, "error", err)
	}
	s.finishPushResult(ctx, job.resultID, resultOK, strings.Join(notes, "; "))
}

// auditPushLinks records the vault links a push saved as the system on the strength of the stack's
// allow-list, naming the stack, the commit and the user who last saved the list, when one is known.
func (s *Service) auditPushLinks(ctx context.Context, job pushJob, links *secrets.LinkedSet) {
	detail := links.String()
	logger := s.audit()
	if detail == "" || logger == nil {
		return
	}
	var listedBy string
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(updated_by, '') FROM gitops_stack_sources WHERE stack_id = ? LIMIT 1`,
		job.src.StackID).Scan(&listedBy); err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Warn("gitops: reading who allow-listed the stack's secrets failed", "stack", job.stackName, "error", err)
	}
	detail += " commit=" + job.after
	if listedBy != "" {
		// updated_by is whoever last saved the Git source, the allow-list included.
		detail += " source_updated_by=" + listedBy
	}
	if err := logger.RecordContext(context.WithoutCancel(ctx), "", "gitops", audit.Entry{
		Action: "gitops.push.secrets_linked", Severity: "info", EntityType: "stack", EntityID: job.src.StackID,
		EntityName: job.stackName, EnvironmentID: job.envID, Details: detail,
	}); err != nil {
		slog.Warn("gitops: auditing the push's secret links failed", "stack", job.stackName, "error", err)
	}
}

// envFromPush reads the stack's env file at the pushed commit and merges it into the stack's
// stored variables. It returns nil when the push did not change the env file; the file's own
// variables and the stored ones, for the allow-list check; and notes the variables it left alone
// (a vault link, a masked value) so the delivery records them.
func (s *Service) envFromPush(ctx context.Context, r PushRedeployer, job pushJob, envPath string, allowed []string) (map[string]string, map[string]string, map[string]string, []string) {
	if !job.applyEnv || envPath == "" {
		return nil, nil, nil, nil
	}
	content, err := s.composeFetcher()(ctx, composeRequest{
		RepoID: job.repoID, Branch: job.branch, Commit: job.after, ComposePath: envPath, WorkID: job.resultID + "-env",
	})
	if err != nil {
		return nil, nil, nil, []string{"the env file was not applied: " + err.Error()}
	}
	stored, err := r.StackEnv(ctx, job.stackName)
	if err != nil {
		return nil, nil, nil, []string{"the env file was not applied: reading the stack's variables failed: " + err.Error()}
	}
	file := parseEnvFile(content)
	merged, conflicts := mergeGitEnv(stored, file, allowed)
	var notes []string
	if len(conflicts) > 0 {
		notes = append(notes, "env variables not changed: "+strings.Join(conflicts, ", "))
	}
	return merged, file, stored, notes
}

func (s *Service) markPushRunning(ctx context.Context, resultID string) {
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx),
		`UPDATE gitops_push_results SET status = ?, started_at = ?, updated_at = ? WHERE id = ?`, resultRunning, now, now, resultID); err != nil {
		slog.Warn("gitops: recording a running push redeploy failed", "result", resultID, "error", err)
	}
}

// finishPushResult records a terminal outcome on a context detached from cancellation, so a
// redeploy cut short by shutdown still reads as failed rather than queued.
func (s *Service) finishPushResult(ctx context.Context, resultID, status, message string) {
	now := time.Now().UTC().Format(time.RFC3339)
	if status == resultFailed {
		slog.Warn("gitops: push redeploy failed", "result", resultID, "reason", message)
	}
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx),
		`UPDATE gitops_push_results SET status = ?, message = ?, finished_at = ?, updated_at = ? WHERE id = ?`,
		status, message, now, now, resultID); err != nil {
		slog.Error("gitops: recording a push redeploy outcome failed", "result", resultID, "error", err)
	}
}
