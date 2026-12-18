// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	gogitclient "github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/egress"
	"github.com/therealmcsparrow/mcharbor/core/envredact"
)

// Writeback modes a stack source can carry.
const (
	WritebackOff         = "off"
	WritebackBranch      = "branch"
	WritebackPullRequest = "pull_request"
)

// writebackTimeout bounds one clone-commit-push round trip, which runs on the
// request path while the operator waits for the save to finish.
const (
	writebackTimeout     = 2 * time.Minute
	maxCommitMessage     = 4000
	writebackDepth       = 50
	committerName        = "McHarbor"
	committerEmail       = "mcharbor@localhost"
	maxConflictTextBytes = 256 << 10
)

// Writeback sentinels, each mapped to one i18n code by the handler.
var (
	ErrWritebackNotLinked     = errors.New("gitops: the stack is not linked to a Git repository")
	ErrWritebackInvalid       = errors.New("gitops: the Git source settings are not valid")
	ErrWritebackRepoNotFound  = errors.New("gitops: the Git repository does not exist")
	ErrWritebackStackNotFound = errors.New("gitops: the stack does not exist or is not managed")
	ErrWritebackOff           = errors.New("gitops: writeback is off for this stack")
	ErrWritebackUnavailable   = errors.New("gitops: writeback is not wired on this server")
	ErrWritebackPinnedValue   = errors.New("gitops: the compose file carries a root-of-trust value")
	ErrWritebackCredential    = errors.New("gitops: the compose file carries a literal credential, which belongs in the env file or a vault secret")
	ErrWritebackUnsafePath    = errors.New("gitops: the repository path is a link, a .git entry or not a regular file")
	errNonFastForward         = errors.New("gitops: the remote refused a non-fast-forward update")
)

var branchNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)

// WritebackDeps is everything writeback needs from outside the module: the
// stack's saved compose and env from the stacks module, and the repository's
// vault-backed credential from the git module. main.go joins the two with
// NewWritebackDeps so neither module is imported here.
type WritebackDeps interface {
	StackIdentity(ctx context.Context, name string) (string, string, error)
	ComposeContent(ctx context.Context, name string) (string, error)
	EnvVars(ctx context.Context, name string) (map[string]string, error)
	RemoteAccess(ctx context.Context, repoID string) (string, gogitclient.AuthMethod, string, error)
}

// writebackState is the Service's writeback wiring, kept in one field so the
// test seams (forge resolution, clock) sit beside the dependency they replace.
type writebackState struct {
	deps   WritebackDeps
	backup ConfigBackupDeps
	// backupOwner re-checks a scoped plan's owner on a scheduled run; see AttachBackupOwnerCheck.
	backupOwner OwnerAuthorizer
	forgeFor    func(repoURL string) (forgeAPI, error)
	now         func() time.Time
}

// StackSource links one managed stack to the repository its compose lives in.
type StackSource struct {
	StackID             string `json:"stackId"`
	StackName           string `json:"stackName"`
	RepoID              string `json:"repoId"`
	Branch              string `json:"branch"`
	ComposePath         string `json:"composePath"`
	EnvPath             string `json:"envPath"`
	Writeback           string `json:"writeback"`
	LastCommit          string `json:"lastCommit"`
	LastWritebackAt     string `json:"lastWritebackAt,omitempty"`
	LastWritebackCommit string `json:"lastWritebackCommit,omitempty"`
	LastWritebackBranch string `json:"lastWritebackBranch,omitempty"`
	LastPullRequestURL  string `json:"lastPullRequestUrl,omitempty"`
	UpdatedBy           string `json:"updatedBy,omitempty"`
	UpdatedAt           string `json:"updatedAt"`
	// RedeployOnPush opts the stack in to a redeploy when a push changes its files.
	RedeployOnPush bool `json:"redeployOnPush"`
	// WatchPaths are extra globs, beyond the compose file's folder, whose change redeploys.
	WatchPaths []string `json:"watchPaths"`
	// AllowedSecrets are the vault references a deploy from the repository may make; any other is refused.
	AllowedSecrets []string `json:"allowedSecrets"`
	// LastPush is the newest push redeploy of this stack, so a failed one shows on the stack's Git tab.
	LastPush *LastPush `json:"lastPush,omitempty"`
}

// LastPush is the outcome of the newest push redeploy of one stack.
type LastPush struct {
	Status     string `json:"status"`
	Message    string `json:"message"`
	Commit     string `json:"commit"`
	FinishedAt string `json:"finishedAt,omitempty"`
}

// StackSourceInput creates or replaces a stack's Git source. A nil RedeployOnPush or WatchPaths
// leaves the stored value alone, so a client that predates push redeploys cannot switch it off.
type StackSourceInput struct {
	RepoID         string    `json:"repoId"`
	Branch         string    `json:"branch"`
	ComposePath    string    `json:"composePath"`
	EnvPath        string    `json:"envPath"`
	Writeback      string    `json:"writeback"`
	RedeployOnPush *bool     `json:"redeployOnPush,omitempty"`
	WatchPaths     *[]string `json:"watchPaths,omitempty"`
}

// WritebackInput is one commit request. OnTopOf is the remote commit the
// operator was shown in a conflict; it lets the commit land on that commit with
// a normal fast-forward instead of ever rewriting the branch.
type WritebackInput struct {
	Message string `json:"message"`
	OnTopOf string `json:"onTopOf"`
}

// WritebackAuthor is the authenticated operator behind a commit. Username is the only
// identity the commit trusts: Name and Email are the operator's editable profile, kept
// as a claim in the pull-request body and never as the commit's author address.
type WritebackAuthor struct {
	Username string
	Name     string
	Email    string
}

// authorEmailDomain is the reserved domain no forge maps to an account.
const authorEmailDomain = "@users.mcharbor.invalid"

// signature binds the commit author to the username, whatever profile name or
// email the operator typed, so a commit cannot be attributed to another account.
func (a WritebackAuthor) signature() (name, email string) {
	user := strings.TrimSpace(a.Username)
	if user == "" {
		return committerName, committerEmail
	}
	name = strings.TrimSpace(a.Name)
	if name == "" {
		name = user
	}
	return name, user + authorEmailDomain
}

// WritebackResult is what one writeback did.
type WritebackResult struct {
	Mode           string   `json:"mode"`
	Commit         string   `json:"commit,omitempty"`
	Branch         string   `json:"branch"`
	Unchanged      bool     `json:"unchanged"`
	PullRequestURL string   `json:"pullRequestUrl,omitempty"`
	Provider       string   `json:"provider,omitempty"`
	ProviderError  string   `json:"providerError,omitempty"`
	Withheld       []string `json:"withheld"`
}

// WritebackConflict is the body of a refused writeback: what the remote holds
// now against what McHarbor would have committed, so the operator can see why.
type WritebackConflict struct {
	Branch         string `json:"branch"`
	Path           string `json:"path"`
	RecordedCommit string `json:"recordedCommit"`
	RemoteCommit   string `json:"remoteCommit"`
	Remote         string `json:"remote"`
	Local          string `json:"local"`
	Diff           string `json:"diff"`
}

// ConflictError carries a WritebackConflict through the error return.
type ConflictError struct {
	Conflict WritebackConflict
}

// Error names the branch that moved, never the credential or the URL.
func (e *ConflictError) Error() string {
	return fmt.Sprintf("gitops: branch %s moved on the remote to %s", e.Conflict.Branch, shortSHA(e.Conflict.RemoteCommit))
}

// AttachWritebackDeps wires the writeback dependencies; until it is called every
// writeback route answers that the feature is unavailable.
func (s *Service) AttachWritebackDeps(deps WritebackDeps) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wb.deps = deps
}

func (s *Service) writebackDeps() (WritebackDeps, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.wb.deps == nil {
		return nil, ErrWritebackUnavailable
	}
	return s.wb.deps, nil
}

func (s *Service) writebackNow() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.wb.now != nil {
		return s.wb.now()
	}
	return time.Now()
}

func (s *Service) writebackForge(repoURL string) (forgeAPI, error) {
	s.mu.RLock()
	resolve := s.wb.forgeFor
	s.mu.RUnlock()
	if resolve != nil {
		return resolve(repoURL)
	}
	return resolveForge(repoURL)
}

// validWritebackMode reports whether mode is one of the three a source accepts.
func validWritebackMode(mode string) bool {
	return mode == WritebackOff || mode == WritebackBranch || mode == WritebackPullRequest
}

// validBranchName refuses a branch that git would reject or that could be read
// as a refspec modifier, which is what keeps a "+" from ever reaching a push.
func validBranchName(b string) bool {
	return branchNamePattern.MatchString(b) && !strings.Contains(b, "..") &&
		!strings.HasSuffix(b, "/") && !strings.HasSuffix(b, ".lock") &&
		plumbing.NewBranchReferenceName(b).Validate() == nil
}

// normalizeSourceInput validates and defaults an input in place.
func normalizeSourceInput(in *StackSourceInput) error {
	in.RepoID = strings.TrimSpace(in.RepoID)
	in.Branch = strings.TrimSpace(in.Branch)
	in.Writeback = strings.TrimSpace(in.Writeback)
	if in.Branch == "" {
		in.Branch = "main"
	}
	if in.Writeback == "" {
		in.Writeback = WritebackOff
	}
	if in.RepoID == "" || !validBranchName(in.Branch) || !validWritebackMode(in.Writeback) {
		return ErrWritebackInvalid
	}
	compose, err := cleanComposePath(in.ComposePath)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWritebackInvalid, err)
	}
	in.ComposePath = compose
	if strings.TrimSpace(in.EnvPath) != "" {
		envPath, err := cleanComposePath(in.EnvPath)
		if err != nil || envPath == compose {
			return ErrWritebackInvalid
		}
		in.EnvPath = envPath
	} else {
		in.EnvPath = ""
	}
	return nil
}

const stackSourceColumns = `stack_id, repo_id, branch, compose_path, env_path, git_writeback, last_commit,
	COALESCE(last_writeback_at, ''), last_writeback_commit, last_writeback_branch, last_pull_request_url,
	updated_by, updated_at, redeploy_on_push, watch_paths, allowed_secrets`

// scanStackSource reads one gitops_stack_sources row in the stackSourceColumns order.
func scanStackSource(row interface{ Scan(...any) error }) (StackSource, error) {
	var src StackSource
	var on int
	var watch, allowed string
	if err := row.Scan(&src.StackID, &src.RepoID, &src.Branch, &src.ComposePath, &src.EnvPath, &src.Writeback, &src.LastCommit,
		&src.LastWritebackAt, &src.LastWritebackCommit, &src.LastWritebackBranch, &src.LastPullRequestURL,
		&src.UpdatedBy, &src.UpdatedAt, &on, &watch, &allowed); err != nil {
		return StackSource{}, err
	}
	src.RedeployOnPush = on != 0
	src.WatchPaths = decodeStringList(watch)
	src.AllowedSecrets = decodeStringList(allowed)
	return src, nil
}

// decodeStringList reads a stored JSON list (watched paths, allowed secrets); an unreadable
// value is an empty list.
func decodeStringList(raw string) []string {
	out := []string{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func encodeStringList(paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	b, err := json.Marshal(paths)
	if err != nil {
		return ""
	}
	return string(b)
}

func (s *Service) loadStackSource(ctx context.Context, stackID, stackName string) (*StackSource, error) {
	src, err := scanStackSource(s.db.QueryRowContext(ctx,
		`SELECT `+stackSourceColumns+` FROM gitops_stack_sources WHERE stack_id = ? LIMIT 1`, stackID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWritebackNotLinked
	}
	if err != nil {
		return nil, fmt.Errorf("gitops: reading the Git source of stack %s: %w", stackName, err)
	}
	src.StackName = stackName
	src.LastPush = s.lastPushOf(ctx, stackID)
	return &src, nil
}

// stackID resolves a managed stack's id through the stacks module; a name with
// no stack record is a discovered project McHarbor cannot write back for.
func (s *Service) stackID(ctx context.Context, deps WritebackDeps, name string) (string, error) {
	id, _, err := deps.StackIdentity(ctx, name)
	if err != nil {
		return "", fmt.Errorf("gitops: resolving stack %s: %w", name, err)
	}
	if id == "" {
		return "", ErrWritebackStackNotFound
	}
	return id, nil
}

// StackSourceFor returns the Git source of the stack called name.
func (s *Service) StackSourceFor(ctx context.Context, name string) (*StackSource, error) {
	deps, err := s.writebackDeps()
	if err != nil {
		return nil, err
	}
	id, err := s.stackID(ctx, deps, name)
	if err != nil {
		return nil, err
	}
	return s.loadStackSource(ctx, id, name)
}

// SetStackSource links the stack called name to a repository, or changes the
// link. A new link, or one moved to another repository or branch, records the
// branch's current tip as the commit the stack is at, so the first writeback has
// a base to detect a moved remote against.
func (s *Service) SetStackSource(ctx context.Context, name, userID string, in StackSourceInput) (*StackSource, error) {
	deps, err := s.writebackDeps()
	if err != nil {
		return nil, err
	}
	if err := normalizeSourceInput(&in); err != nil {
		return nil, err
	}
	id, err := s.stackID(ctx, deps, name)
	if err != nil {
		return nil, err
	}
	exists, err := s.repoExists(ctx, in.RepoID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrWritebackRepoNotFound
	}
	existing, err := s.loadStackSource(ctx, id, name)
	if err != nil && !errors.Is(err, ErrWritebackNotLinked) {
		return nil, err
	}
	lastCommit := ""
	if existing != nil && existing.RepoID == in.RepoID && existing.Branch == in.Branch {
		lastCommit = existing.LastCommit
	}
	if lastCommit == "" {
		tip, err := s.remoteBranchTip(ctx, deps, in.RepoID, in.Branch)
		if err != nil {
			return nil, err
		}
		lastCommit = tip
	}
	onPush, watch := 0, ""
	if existing != nil {
		onPush, watch = boolToInt(existing.RedeployOnPush), encodeStringList(existing.WatchPaths)
	}
	if in.RedeployOnPush != nil {
		onPush = boolToInt(*in.RedeployOnPush)
	}
	if onPush == 1 && (existing == nil || !existing.RedeployOnPush) {
		if err := s.refuseSelfTarget(ctx, deps, id, name); err != nil {
			return nil, err
		}
	}
	if in.WatchPaths != nil {
		clean, err := cleanWatchPaths(*in.WatchPaths)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrWritebackInvalid, err)
		}
		watch = encodeStringList(clean)
	}
	now := s.writebackNow().UTC().Format(time.RFC3339)
	if existing == nil {
		_, err = s.db.ExecContext(ctx,
			`INSERT INTO gitops_stack_sources (id, stack_id, repo_id, branch, compose_path, env_path, git_writeback,
			 last_commit, updated_by, redeploy_on_push, watch_paths, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			xid.New().String(), id, in.RepoID, in.Branch, in.ComposePath, in.EnvPath, in.Writeback, lastCommit, userID,
			onPush, watch, now, now)
	} else {
		// The allowed vault secrets were approved for one repository; another repository starts empty.
		moved := boolToInt(existing.RepoID != in.RepoID)
		_, err = s.db.ExecContext(ctx,
			`UPDATE gitops_stack_sources SET repo_id = ?, branch = ?, compose_path = ?, env_path = ?, git_writeback = ?,
			 last_commit = ?, updated_by = ?, redeploy_on_push = ?, watch_paths = ?,
			 allowed_secrets = CASE WHEN ? = 1 THEN '' ELSE allowed_secrets END,
			 allowed_secrets_seed = CASE WHEN ? = 1 THEN 0 ELSE allowed_secrets_seed END,
			 updated_at = ? WHERE stack_id = ?`,
			in.RepoID, in.Branch, in.ComposePath, in.EnvPath, in.Writeback, lastCommit, userID, onPush, watch, moved, moved, now, id)
	}
	if err != nil {
		return nil, fmt.Errorf("gitops: saving the Git source of stack %s: %w", name, err)
	}
	return s.loadStackSource(ctx, id, name)
}

// DeleteStackSource unlinks the stack called name and returns its id; nothing in
// the repository changes.
func (s *Service) DeleteStackSource(ctx context.Context, name string) (string, error) {
	deps, err := s.writebackDeps()
	if err != nil {
		return "", err
	}
	id, err := s.stackID(ctx, deps, name)
	if err != nil {
		return "", err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM gitops_stack_sources WHERE stack_id = ?`, id)
	if err != nil {
		return "", fmt.Errorf("gitops: unlinking stack %s: %w", name, err)
	}
	if db.RowsAffected(res) == 0 {
		return "", ErrWritebackNotLinked
	}
	return id, nil
}

// remoteBranchTip lists the remote's refs with the vault credential and returns
// the branch's commit; an empty repository answers with no commit rather than an error.
func (s *Service) remoteBranchTip(ctx context.Context, deps WritebackDeps, repoID, branch string) (string, error) {
	if err := forgeReachable(); err != nil {
		return "", err
	}
	repoURL, auth, _, err := deps.RemoteAccess(ctx, repoID)
	if err != nil {
		return "", fmt.Errorf("gitops: reading repository %s: %w", repoID, err)
	}
	ctx, err = egress.WithGitPolicy(ctx, repoURL)
	if err != nil {
		return "", fmt.Errorf("gitops: listing refs: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, lsRemoteTimeout)
	defer cancel()
	remote := gogit.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: "origin", URLs: []string{repoURL}})
	refs, err := remote.ListContext(ctx, &gogit.ListOptions{Auth: auth})
	if err != nil {
		if errors.Is(err, gogitclient.ErrEmptyRemoteRepository) {
			return "", nil
		}
		return "", errors.New(scrubCredentials(fmt.Sprintf("gitops: listing refs: %v", err), repoURL, auth))
	}
	want := plumbing.NewBranchReferenceName(branch)
	for _, ref := range refs {
		if ref.Name() == want {
			return ref.Hash().String(), nil
		}
	}
	return "", nil
}

// writebackRefSpec is the only refspec writeback ever pushes. It names the
// branch on both sides and never carries the leading "+" that would let the
// remote accept a non-fast-forward, so a moved remote is refused, not overwritten.
func writebackRefSpec(branch string) config.RefSpec {
	ref := plumbing.NewBranchReferenceName(branch).String()
	return config.RefSpec(ref + ":" + ref)
}

// pushWriteback pushes one branch without force and maps every flavour of the
// remote's "you are behind" answer to errNonFastForward.
func pushWriteback(ctx context.Context, repo *gogit.Repository, auth gogitclient.AuthMethod, branch string) error {
	spec := writebackRefSpec(branch)
	if strings.HasPrefix(string(spec), "+") {
		return errors.New("gitops: refusing a forced refspec")
	}
	err := repo.PushContext(ctx, &gogit.PushOptions{
		RemoteName: "origin",
		RefSpecs:   []config.RefSpec{spec},
		Auth:       auth,
		Force:      false,
	})
	if err == nil || errors.Is(err, gogit.NoErrAlreadyUpToDate) {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if errors.Is(err, gogit.ErrNonFastForwardUpdate) || strings.Contains(msg, "non-fast-forward") ||
		strings.Contains(msg, "fetch first") || strings.Contains(msg, "rejected") {
		return fmt.Errorf("%w: %w", errNonFastForward, err)
	}
	return err
}

// renderEnvFile writes the stack's variables as a dotenv file, leaving out every
// value that looks like a credential: a secret belongs in the vault, not in Git.
func renderEnvFile(vars map[string]string) (string, []string) {
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	withheld := []string{}
	for _, k := range keys {
		v := vars[k]
		if envredact.SensitiveName(k) || envredact.SensitiveValue(v) || strings.Contains(v, envredact.Marker) {
			withheld = append(withheld, k)
			continue
		}
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(v)
		b.WriteString("\n")
	}
	return b.String(), withheld
}

// writebackMessage trims the operator's message or generates one.
func writebackMessage(stack, msg string) string {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return "Update " + stack + " from McHarbor"
	}
	if len(msg) > maxCommitMessage {
		msg = msg[:maxCommitMessage]
	}
	return msg
}

// pullRequestBranch is the branch a pull-request writeback pushes.
func pullRequestBranch(stack string, at time.Time) string {
	label := sanitizeHostLabel(stack)
	if label == "" {
		label = "stack"
	}
	return "mcharbor/" + label + "-" + at.UTC().Format("20060102150405")
}

// Writeback commits the stack's saved compose (and env file, when the source
// names one) to its repository as author, and pushes it to the source branch or
// to a new pull-request branch. A remote that moved since the stack's recorded
// commit is refused with a *ConflictError; nothing is ever force-pushed.
func (s *Service) Writeback(ctx context.Context, name string, author WritebackAuthor, in WritebackInput) (*WritebackResult, error) {
	deps, err := s.writebackDeps()
	if err != nil {
		return nil, err
	}
	if err := forgeReachable(); err != nil {
		return nil, err
	}
	id, err := s.stackID(ctx, deps, name)
	if err != nil {
		return nil, err
	}
	unlock := s.lockStack("writeback:" + id)
	defer unlock()

	src, err := s.loadStackSource(ctx, id, name)
	if err != nil {
		return nil, err
	}
	if src.Writeback == WritebackOff {
		return nil, ErrWritebackOff
	}
	files, withheld, err := s.writebackFiles(ctx, deps, name, src)
	if err != nil {
		return nil, err
	}
	repoURL, auth, token, err := deps.RemoteAccess(ctx, src.RepoID)
	if err != nil {
		return nil, fmt.Errorf("gitops: reading repository %s: %w", src.RepoID, err)
	}
	result, err := s.commitAndPush(ctx, src, files, author, in, repoURL, auth, token)
	if err != nil {
		var conflict *ConflictError
		if errors.As(err, &conflict) || errors.Is(err, ErrWritebackUnsafePath) {
			return nil, err
		}
		return nil, errors.New(scrubCredentials(err.Error(), repoURL, auth))
	}
	result.Withheld = withheld
	return result, nil
}

// writebackFiles reads what the commit will contain, refusing a compose file that
// carries a root-of-trust value or anything the stacks compose GET would mask.
func (s *Service) writebackFiles(ctx context.Context, deps WritebackDeps, name string, src *StackSource) (map[string]string, []string, error) {
	compose, err := deps.ComposeContent(ctx, name)
	if err != nil {
		return nil, nil, fmt.Errorf("gitops: reading the compose file of %s: %w", name, err)
	}
	if envredact.ReplacePinned(compose, "") != compose {
		return nil, nil, ErrWritebackPinnedValue
	}
	if masked, fields := maskCompose(compose); masked != compose || len(fields) > 0 {
		return nil, nil, fmt.Errorf("%w (fields %s)", ErrWritebackCredential, strings.Join(fields, ", "))
	}
	files := map[string]string{src.ComposePath: compose}
	withheld := []string{}
	if src.EnvPath != "" {
		vars, err := deps.EnvVars(ctx, name)
		if err != nil {
			return nil, nil, fmt.Errorf("gitops: reading the variables of %s: %w", name, err)
		}
		files[src.EnvPath], withheld = renderEnvFile(vars)
	}
	return files, withheld, nil
}

// commitAndPush is the git half of Writeback, run in a scratch clone that is
// removed before it returns.
func (s *Service) commitAndPush(ctx context.Context, src *StackSource, files map[string]string, author WritebackAuthor,
	in WritebackInput, repoURL string, auth gogitclient.AuthMethod, token string) (*WritebackResult, error) {
	root, err := s.checkoutRoot()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(root, "writeback-"+xid.New().String())
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, fmt.Errorf("creating the checkout directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			slog.Warn("gitops: removing a writeback checkout failed", "dir", dir, "error", err)
		}
	}()

	ctx, err = egress.WithGitPolicy(ctx, repoURL)
	if err != nil {
		return nil, fmt.Errorf("cloning branch %s: %w", src.Branch, err)
	}
	ctx, cancel := context.WithTimeout(ctx, writebackTimeout)
	defer cancel()
	repo, err := gogit.PlainCloneContext(ctx, dir, false, &gogit.CloneOptions{
		URL:           repoURL,
		Auth:          auth,
		ReferenceName: plumbing.NewBranchReferenceName(src.Branch),
		SingleBranch:  true,
		Depth:         writebackDepth,
		Tags:          gogit.NoTags,
	})
	if err != nil {
		return nil, fmt.Errorf("cloning branch %s: %w", src.Branch, err)
	}
	head, err := repo.Head()
	if err != nil {
		return nil, fmt.Errorf("resolving branch %s: %w", src.Branch, err)
	}
	remoteHead := head.Hash().String()
	base := src.LastCommit
	if strings.TrimSpace(in.OnTopOf) != "" {
		base = strings.TrimSpace(in.OnTopOf)
	}
	if base != "" && base != remoteHead {
		return nil, conflictFrom(repo, src, remoteHead, files[src.ComposePath])
	}

	wt, err := repo.Worktree()
	if err != nil {
		return nil, fmt.Errorf("opening the work tree: %w", err)
	}
	for rel, content := range files {
		if err := writeInClone(dir, rel, content); err != nil {
			return nil, err
		}
		if _, err := wt.Add(rel); err != nil {
			return nil, fmt.Errorf("staging %s: %w", rel, err)
		}
	}
	status, err := wt.Status()
	if err != nil {
		return nil, fmt.Errorf("reading the work tree status: %w", err)
	}
	mode := src.Writeback
	if status.IsClean() {
		if err := s.recordWriteback(ctx, src, remoteHead, "", src.Branch, ""); err != nil {
			return nil, err
		}
		return &WritebackResult{Mode: mode, Branch: src.Branch, Unchanged: true, Commit: remoteHead}, nil
	}

	now := s.writebackNow()
	name, email := author.signature()
	message := writebackMessage(src.StackName, in.Message)
	commit, err := wt.Commit(message, &gogit.CommitOptions{
		Author:    &object.Signature{Name: name, Email: email, When: now},
		Committer: &object.Signature{Name: committerName, Email: committerEmail, When: now},
	})
	if err != nil {
		return nil, fmt.Errorf("committing: %w", err)
	}
	sha := commit.String()

	if mode == WritebackBranch {
		if err := pushWriteback(ctx, repo, auth, src.Branch); err != nil {
			if errors.Is(err, errNonFastForward) {
				return nil, s.conflictAfterRefusal(ctx, repo, auth, src, files[src.ComposePath])
			}
			return nil, fmt.Errorf("pushing %s: %w", src.Branch, err)
		}
		if err := s.recordWriteback(ctx, src, sha, sha, src.Branch, ""); err != nil {
			return nil, err
		}
		return &WritebackResult{Mode: mode, Branch: src.Branch, Commit: sha}, nil
	}

	prBranch := pullRequestBranch(src.StackName, now)
	if err := repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName(prBranch), commit)); err != nil {
		return nil, fmt.Errorf("creating branch %s: %w", prBranch, err)
	}
	if err := pushWriteback(ctx, repo, auth, prBranch); err != nil {
		return nil, fmt.Errorf("pushing %s: %w", prBranch, err)
	}
	res := &WritebackResult{Mode: mode, Branch: prBranch, Commit: sha}
	body := "Proposed from McHarbor by " + name + " for stack " + src.StackName + ".\n\nAuthor: " + name + " <" + email + ">"
	if claimed := strings.TrimSpace(author.Email); claimed != "" && claimed != email {
		body += "\nProfile email (unverified, claimed by the operator): " + claimed
	}
	api, ferr := s.writebackForge(repoURL)
	if ferr == nil {
		res.Provider = string(api.kind)
		res.PullRequestURL, ferr = s.openPullRequest(ctx, api, token, prBranch, src.Branch, firstLine(message), body)
	}
	if ferr != nil {
		res.ProviderError = scrubCredentials(ferr.Error(), repoURL, auth)
		if token != "" {
			res.ProviderError = strings.ReplaceAll(res.ProviderError, token, "[redacted]")
		}
	}
	if err := s.recordWriteback(ctx, src, remoteHead, sha, prBranch, res.PullRequestURL); err != nil {
		return nil, err
	}
	return res, nil
}

// conflictAfterRefusal re-reads the branch once the remote refused the push, so
// the conflict shows the commit that won the race rather than the stale one.
func (s *Service) conflictAfterRefusal(ctx context.Context, repo *gogit.Repository, auth gogitclient.AuthMethod, src *StackSource, local string) error {
	ref := plumbing.NewBranchReferenceName(src.Branch)
	err := repo.FetchContext(ctx, &gogit.FetchOptions{
		RemoteName: "origin",
		RefSpecs:   []config.RefSpec{config.RefSpec(ref.String() + ":refs/remotes/origin/" + src.Branch)},
		Auth:       auth,
		Depth:      writebackDepth,
		Tags:       gogit.NoTags,
	})
	if err != nil && !errors.Is(err, gogit.NoErrAlreadyUpToDate) {
		masked, _ := maskCompose(local)
		return &ConflictError{Conflict: WritebackConflict{Branch: src.Branch, Path: src.ComposePath, RecordedCommit: src.LastCommit, Local: capText(masked)}}
	}
	remoteRef, err := repo.Reference(plumbing.NewRemoteReferenceName("origin", src.Branch), true)
	if err != nil {
		masked, _ := maskCompose(local)
		return &ConflictError{Conflict: WritebackConflict{Branch: src.Branch, Path: src.ComposePath, RecordedCommit: src.LastCommit, Local: capText(masked)}}
	}
	return conflictFrom(repo, src, remoteRef.Hash().String(), local)
}

// conflictFrom builds the conflict body from the compose file at the remote commit.
// Both sides are masked before the diff is taken, because the body goes to any
// gitops.manage holder, who may not hold the stack's reveal rights.
func conflictFrom(repo *gogit.Repository, src *StackSource, remoteHead, local string) error {
	remote := ""
	if c, err := repo.CommitObject(plumbing.NewHash(remoteHead)); err == nil {
		if f, err := c.File(src.ComposePath); err == nil {
			if content, err := f.Contents(); err == nil {
				remote = content
			}
		}
	}
	remote, _ = maskCompose(remote)
	local, _ = maskCompose(local)
	return &ConflictError{Conflict: WritebackConflict{
		Branch:         src.Branch,
		Path:           src.ComposePath,
		RecordedCommit: src.LastCommit,
		RemoteCommit:   remoteHead,
		Remote:         capText(remote),
		Local:          capText(local),
		Diff:           capText(unifiedDiff(remote, local)),
	}}
}

// maskCompose applies the stacks compose GET policy for a caller without reveal rights.
// McHarbor-service detection is left out: without reveal a root-of-trust name is withheld
// on every service, and the pinned keys are registered process-wide.
func maskCompose(text string) (string, []string) {
	if text == "" {
		return text, nil
	}
	return envredact.Policy{}.Compose(text, nil)
}

// writeInClone writes one file into the scratch clone. go-git checks symlink entries out
// with any target, so every existing component is Lstat-ed and a link refused, and the
// write itself goes through os.Root so nothing can resolve outside dir.
func writeInClone(dir, rel, content string) error {
	if err := refuseLinkedPath(dir, rel); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("opening the work tree: %w", err)
	}
	defer func() {
		if cerr := root.Close(); cerr != nil {
			slog.Debug("gitops: closing the work tree root failed", "error", cerr)
		}
	}()
	native := filepath.FromSlash(rel)
	if parent := filepath.Dir(native); parent != "." {
		if err := root.MkdirAll(parent, 0o750); err != nil {
			return fmt.Errorf("preparing %s: %w", rel, err)
		}
	}
	f, err := root.OpenFile(native, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("writing %s: %w", rel, err)
	}
	if _, err := f.WriteString(content); err != nil {
		return errors.Join(fmt.Errorf("writing %s: %w", rel, err), f.Close())
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", rel, err)
	}
	return nil
}

// refuseLinkedPath walks rel under dir and refuses a .git component, a parent that is not
// a plain directory, or a target that exists as anything but a regular file. Components
// that do not exist yet are created by writeInClone, so the walk stops at the first one.
func refuseLinkedPath(dir, rel string) error {
	parts := strings.Split(rel, "/")
	for _, part := range parts {
		if strings.EqualFold(part, ".git") {
			return fmt.Errorf("%w: %s", ErrWritebackUnsafePath, rel)
		}
	}
	cur := dir
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspecting %s: %w", rel, err)
		}
		last := i == len(parts)-1
		if (last && !info.Mode().IsRegular()) || (!last && !info.IsDir()) {
			return fmt.Errorf("%w: %s", ErrWritebackUnsafePath, rel)
		}
	}
	return nil
}

func capText(v string) string {
	if len(v) > maxConflictTextBytes {
		return v[:maxConflictTextBytes]
	}
	return v
}

// recordWriteback stores the commit the stack is now at and what was pushed.
func (s *Service) recordWriteback(ctx context.Context, src *StackSource, lastCommit, pushed, branch, prURL string) error {
	now := s.writebackNow().UTC().Format(time.RFC3339)
	var err error
	if pushed == "" {
		_, err = s.db.ExecContext(ctx,
			`UPDATE gitops_stack_sources SET last_commit = ?, updated_at = ? WHERE stack_id = ?`,
			lastCommit, now, src.StackID)
	} else {
		_, err = s.db.ExecContext(ctx,
			`UPDATE gitops_stack_sources SET last_commit = ?, last_writeback_at = ?, last_writeback_commit = ?,
			 last_writeback_branch = ?, last_pull_request_url = ?, updated_at = ? WHERE stack_id = ?`,
			lastCommit, now, pushed, branch, prURL, now, src.StackID)
	}
	if err != nil {
		return fmt.Errorf("gitops: recording the writeback of %s: %w", src.StackName, err)
	}
	return nil
}

func firstLine(msg string) string {
	line, _, _ := strings.Cut(msg, "\n")
	return strings.TrimSpace(line)
}
