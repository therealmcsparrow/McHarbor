// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	"github.com/therealmcsparrow/mcharbor/core/contracts/backup"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// maxPathBytes bounds a root the way the agent's validation list does (README 6.1 item 1).
const maxPathBytes = 512

// Reasons a GET reports why the field cannot be used on an environment.
const (
	ReasonConnectionType   = "connection_type"
	ReasonAgentOffline     = "agent_offline"
	ReasonAgentUnsupported = "agent_unsupported"
)

// Reasons of a Changed event.
const (
	ChangeSet     = "set"
	ChangeCleared = "cleared"
)

// Refusal is a deliberate "no" with one i18n code and HTTP status; Data, when set, is returned
// beside the code (the failing validation), and Cause is the redacted detail.
type Refusal struct {
	Status int
	Code   i18n.MsgCode
	Cause  error
	Data   any
}

// Error renders the refusal for the server log.
func (r *Refusal) Error() string {
	if r.Cause != nil {
		return string(r.Code) + ": " + r.Cause.Error()
	}
	return string(r.Code)
}

// Unwrap exposes the cause to errors.Is.
func (r *Refusal) Unwrap() error { return r.Cause }

func refuse(status int, code i18n.MsgCode, cause error) *Refusal {
	return &Refusal{Status: status, Code: code, Cause: cause}
}

// Settings is an environment's data-root setting as the UI and CLI read it. Supported and
// Reason say whether a root can be set at all, so the field is disabled with its reason
// instead of failing on save.
type Settings struct {
	EnvironmentID     string `json:"environmentId"`
	DataRoot          string `json:"dataRoot"`
	GraceHours        int    `json:"graceHours"`
	SuggestedRoot     string `json:"suggestedRoot"`
	SuggestedPlatform string `json:"suggestedPlatform"`
	AppliedRoot       string `json:"appliedRoot"`
	AppliedAt         string `json:"appliedAt"`
	LastErrorCode     string `json:"lastErrorCode"`
	// CheckFsType, CheckFreeBytes and CheckedAt are the last validation of the committed root; empty
	// CheckedAt means none ran yet. Workloads counts the folders live workloads hold under the root.
	CheckFsType    string `json:"checkFsType"`
	CheckFreeBytes int64  `json:"checkFreeBytes"`
	CheckedAt      string `json:"checkedAt"`
	Workloads      int    `json:"workloads"`
	Supported      bool   `json:"supported"`
	Reason         string `json:"reason,omitempty"`
	MoveRunning    bool   `json:"moveRunning"`
}

// SettingsUpdate is the PUT body. An empty DataRoot clears the root; a nil GraceHours keeps the
// stored one. AcknowledgeWarnings accepts the validation's warnings (CEO decision 3: ownership
// and permission problems warn and need the admin's acknowledgement, they do not refuse).
type SettingsUpdate struct {
	DataRoot            string `json:"dataRoot"`
	GraceHours          *int   `json:"graceHours,omitempty"`
	AcknowledgeWarnings bool   `json:"acknowledgeWarnings,omitempty"`
}

// Candidate is the validate body.
type Candidate struct {
	DataRoot string `json:"dataRoot"`
}

// Change is what a committed PUT altered, for the audit row; Changed is false for a no-op PUT.
type Change struct {
	Changed bool
	Before  Settings
	After   Settings
}

// agentLink is the slice of an agent transport the service drives.
type agentLink interface {
	DataRootReady() error
	DataRoot(ctx context.Context, op string, body []byte, timeout time.Duration, onProgress func([]byte)) ([]byte, error)
}

// envInfo is what decides how an environment's host is reached.
type envInfo struct {
	ConnectionType string
	InstallKind    string
}

// Service owns the data-root setting: validation round-trip, storing, applying and announcing it.
type Service struct {
	store       *Store
	db          *sql.DB
	agents      func(envID string) agentLink
	local       LocalRunner
	bus         *hooks.Bus
	demo        func() bool
	moveRunning func(ctx context.Context, envID string) (bool, error)
	logger      *slog.Logger
	mu          sync.Mutex

	// participants and plans are filled by the dataroot.move module once the consumers mounted;
	// requests only arrive after boot, so they are never read before that.
	participants []dr.Participant
	plans        backup.PlanLookup
	// plugins reaches the plugins that declare a data-root-participant; nil plans without them.
	plugins *pluginParticipants
	backups backup.Runner

	// The move's engine and what it reaches beyond the store: the moves, the containers that bind
	// a folder, the audit trail, the live host_self.manage answer for the requester, and whether
	// this node drives an environment (it holds the agent, or leads for the local one).
	moves       *MoveStore
	engine      *Engine
	binders     binderLister
	audit       auditRecorder
	hostSelfFor func(ctx context.Context, userID string) (bool, error)
	// requesterOK reports whether a move's requester still exists, is active and holds
	// data_root.move; nil fails closed, so no move acts for an account nobody vouched for.
	requesterOK func(ctx context.Context, userID string) (bool, error)
	holds       func(envID string) bool
	leads       func(ctx context.Context) bool
	// parker parks a move start or early delete from an API key for approval and spends the one
	// approved replay; nil (no approvals module) refuses such a call with 403 as before.
	parker approvalsc.StepUpParker
}

// auditRecorder is the part of *audit.Logger the engine writes through; RecordContext returns
// the failure, so a delete never runs without its row.
type auditRecorder interface {
	RecordContext(ctx context.Context, userID, username string, e audit.Entry) error
}

// NewService wires the store, the agent pool (nil-safe), the local runner and the hook bus;
// demo reports demo mode, in which every write is refused.
func NewService(db *sql.DB, pool *coreagent.AgentPool, local LocalRunner, bus *hooks.Bus, demo func() bool, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	if demo == nil {
		demo = func() bool { return false }
	}
	s := &Service{
		store: NewStore(db), db: db, local: local, bus: bus, demo: demo, logger: logger, moves: NewMoveStore(db),
		agents: func(envID string) agentLink {
			if pool == nil {
				return nil
			}
			if t := pool.ResolveTransport(envID); t != nil {
				return t
			}
			return nil
		},
		holds: func(envID string) bool {
			if pool == nil {
				return false
			}
			_, ok := pool.Get(envID)
			return ok
		},
		leads: func(context.Context) bool { return true },
	}
	s.moveRunning = func(ctx context.Context, envID string) (bool, error) {
		_, open, err := s.moves.ActiveMove(ctx, envID)
		return open, err
	}
	s.engine = newEngine(s)
	return s
}

// Resolver returns the contract view of the service, creating folders through the same runner.
func (s *Service) Resolver() dr.Resolver {
	return &resolver{store: s.store, mkdir: s.mkdir}
}

func (s *Service) env(ctx context.Context, envID string) (envInfo, error) {
	var e envInfo
	err := s.db.QueryRowContext(ctx, `SELECT connection_type, COALESCE(agent_install_kind, '') FROM environments WHERE id = ?`, envID).
		Scan(&e.ConnectionType, &e.InstallKind)
	if errors.Is(err, sql.ErrNoRows) {
		return e, refuse(http.StatusNotFound, i18n.ErrEnvNotFound, nil)
	}
	if err != nil {
		return e, fmt.Errorf("reading environment %s: %w", envID, err)
	}
	return e, nil
}

// runner returns how one op reaches envID's host, or the refusal explaining why it cannot:
// tcp/tls/ssh and old or non-Linux agents answer data_root_unsupported at once, never after a timeout.
func (s *Service) runner(ctx context.Context, envID string) (func(ctx context.Context, op string, body []byte) ([]byte, error), envInfo, error) {
	return s.runnerFor(ctx, envID, 0)
}

// runnerFor is runner with an agent timeout for ops that outlast the 30 s default (plan, copy);
// the local runner bounds each op itself.
func (s *Service) runnerFor(ctx context.Context, envID string, timeout time.Duration) (func(ctx context.Context, op string, body []byte) ([]byte, error), envInfo, error) {
	e, err := s.env(ctx, envID)
	if err != nil {
		return nil, e, err
	}
	switch e.ConnectionType {
	case "agent":
		link := s.agents(envID)
		if link == nil {
			return nil, e, refuse(http.StatusConflict, ErrDataRootAgentOffline, nil)
		}
		if err := link.DataRootReady(); err != nil {
			return nil, e, refuse(http.StatusConflict, ErrDataRootUnsupported, err)
		}
		return func(ctx context.Context, op string, body []byte) ([]byte, error) {
			return link.DataRoot(ctx, op, body, timeout, nil)
		}, e, nil
	case "socket":
		if s.local == nil {
			return nil, e, refuse(http.StatusConflict, ErrDataRootUnsupported, ErrLocalUnsupported)
		}
		return func(ctx context.Context, op string, body []byte) ([]byte, error) {
			return s.local.Run(ctx, envID, op, body)
		}, e, nil
	}
	return nil, e, refuse(http.StatusConflict, ErrDataRootUnsupported, fmt.Errorf("connection type %q", e.ConnectionType))
}

// call runs op through run and maps the agent's closed errorCode set onto this module's codes.
func call[T any](ctx context.Context, run func(context.Context, string, []byte) ([]byte, error), op string, in any) (T, error) {
	var out T
	body, err := json.Marshal(in)
	if err != nil {
		return out, fmt.Errorf("encoding data-root %s: %w", op, err)
	}
	reply, err := run(ctx, op, body)
	if err != nil {
		var agentErr *coreagent.DataRootError
		switch {
		case errors.As(err, &agentErr):
			return out, refuse(http.StatusConflict, CodeForAgent(agentErr.Code), err)
		case errors.Is(err, ErrDaemonNotLocal):
			return out, refuse(http.StatusConflict, ErrDataRootDaemonNotLocal, err)
		case errors.Is(err, coreagent.ErrDataRootUnsupported), errors.Is(err, ErrLocalUnsupported):
			return out, refuse(http.StatusConflict, ErrDataRootUnsupported, err)
		}
		return out, refuse(http.StatusInternalServerError, ErrDataRootAgentFailed, err)
	}
	if err := json.Unmarshal(reply, &out); err != nil {
		return out, refuse(http.StatusInternalServerError, ErrDataRootAgentFailed, fmt.Errorf("decoding data-root %s reply: %w", op, err))
	}
	return out, nil
}

// checkSyntax applies the host-side half of README 6.1 item 1 before anything reaches an agent.
func checkSyntax(p string) error {
	if len(p) > maxPathBytes || strings.IndexFunc(p, func(c rune) bool { return c < 0x20 || c == 0x7f }) >= 0 {
		return refuse(http.StatusBadRequest, ErrDataRootInvalidPath, nil)
	}
	if !path.IsAbs(p) {
		return refuse(http.StatusBadRequest, ErrDataRootNotAbsolute, nil)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return refuse(http.StatusBadRequest, ErrDataRootNotAbsolute, nil)
		}
	}
	return nil
}

// usableResolved reports whether a path an agent resolved may be stored or applied: operator
// syntax, and never "/", since every stack folder would then land at the top of the host.
func usableResolved(p string) bool {
	return checkSyntax(p) == nil && p != "/"
}

// Settings returns envID's setting with whether a root can be set there.
func (s *Service) Settings(ctx context.Context, envID string) (Settings, error) {
	e, err := s.env(ctx, envID)
	if err != nil {
		return Settings{}, err
	}
	out := Settings{EnvironmentID: envID, GraceHours: dr.DefaultGraceHours}
	row, err := s.store.Get(ctx, envID)
	switch {
	case errors.Is(err, ErrNotFound):
	case err != nil:
		return Settings{}, err
	default:
		out = settingsOf(row)
	}
	out.Supported, out.Reason = s.support(envID, e)
	if out.DataRoot != "" {
		if out.Workloads, err = s.store.LiveAllocations(ctx, envID); err != nil {
			return Settings{}, err
		}
	}
	if out.MoveRunning, err = s.moveRunning(ctx, envID); err != nil {
		return Settings{}, err
	}
	return out, nil
}

func settingsOf(row Row) Settings {
	return Settings{
		EnvironmentID: row.EnvironmentID, DataRoot: row.DataRoot, GraceHours: row.GraceHours,
		SuggestedRoot: row.SuggestedRoot, SuggestedPlatform: row.SuggestedPlatform,
		AppliedRoot: row.AppliedRoot, AppliedAt: row.AppliedAt, LastErrorCode: row.LastErrorCode,
		CheckFsType: row.CheckFsType, CheckFreeBytes: row.CheckFreeBytes, CheckedAt: row.CheckedAt,
	}
}

func (s *Service) support(envID string, e envInfo) (bool, string) {
	switch e.ConnectionType {
	case "socket":
		if s.local == nil {
			return false, ReasonConnectionType
		}
		return true, ""
	case "agent":
		link := s.agents(envID)
		if link == nil {
			return false, ReasonAgentOffline
		}
		if link.DataRootReady() != nil {
			return false, ReasonAgentUnsupported
		}
		return true, ""
	}
	return false, ReasonConnectionType
}

// Validate runs the validation list on envID's host and returns every finding; it stores nothing.
func (s *Service) Validate(ctx context.Context, envID, root string) (ValidateResult, error) {
	if s.demo() {
		return ValidateResult{}, refuse(http.StatusConflict, ErrDataRootDemoMode, nil)
	}
	if err := checkSyntax(root); err != nil {
		return ValidateResult{}, err
	}
	run, _, err := s.runner(ctx, envID)
	if err != nil {
		return ValidateResult{}, err
	}
	res, err := call[ValidateResult](ctx, run, OpValidate, ValidateBody{Path: root})
	if err != nil {
		return res, err
	}
	s.recordCheck(ctx, envID, res)
	return res, nil
}

// recordCheck keeps a passing reading of the committed root; a candidate that is not the stored
// root is a what-if and leaves the stored reading alone. A failed write is logged, never fatal.
func (s *Service) recordCheck(ctx context.Context, envID string, res ValidateResult) {
	if !res.OK || res.Resolved == "" {
		return
	}
	row, err := s.store.Get(ctx, envID)
	if err != nil || row.DataRoot != res.Resolved {
		return
	}
	if err := s.store.SetCheck(ctx, envID, res.FsType, res.FreeBytes); err != nil {
		s.logger.Warn("dataroot: recording the check failed", "env", envID, "error", err)
	}
}

// Browse lists the sub-folders of p on envID's host for a path picker. It reads names only; the
// data-root refusals are renamed to the picker's own codes, since p need not be a data root.
func (s *Service) Browse(ctx context.Context, envID, p string) (BrowseResult, error) {
	if s.demo() {
		return BrowseResult{}, refuse(http.StatusConflict, ErrDataRootDemoMode, nil)
	}
	run, _, err := s.runner(ctx, envID)
	if err != nil {
		return BrowseResult{}, browseRefusal(err)
	}
	if p == "" {
		p = "/"
		row, err := s.store.Get(ctx, envID)
		switch {
		case err == nil && row.DataRoot != "":
			p = row.DataRoot
		case err != nil && !errors.Is(err, ErrNotFound):
			return BrowseResult{}, err
		}
	}
	if err := checkSyntax(p); err != nil {
		return BrowseResult{}, err
	}
	out, err := call[BrowseResult](ctx, run, OpBrowse, BrowseBody{Path: p})
	if err != nil {
		return BrowseResult{}, browseRefusal(err)
	}
	return out, nil
}

// browseCodes renames the data-root codes a browse can meet; an agent older than the op answers
// unsupported, which takes the same advice as an environment with no agent at all.
var browseCodes = map[i18n.MsgCode]i18n.MsgCode{
	ErrDataRootUnsupported:   ErrDataRootBrowseUnavailable,
	ErrDataRootMissing:       ErrDataRootBrowseMissing,
	ErrDataRootNotDirectory:  ErrDataRootBrowseNotFolder,
	ErrDataRootNotWritable:   ErrDataRootBrowseDenied,
	ErrDataRootAgentFailed:   ErrDataRootBrowseFailed,
	ErrDataRootSymlinkInPath: ErrDataRootBrowseFailed,
}

func browseRefusal(err error) error {
	var r *Refusal
	if errors.As(err, &r) {
		if code, ok := browseCodes[r.Code]; ok {
			return &Refusal{Status: r.Status, Code: code, Cause: r.Cause, Data: r.Data}
		}
	}
	return err
}

// Set validates, stores the resolved root and pushes it to the agent, then publishes Changed.
// A failed push leaves the root stored with last_error_code set; the agent gets it again on reconnect.
func (s *Service) Set(ctx context.Context, envID string, in SettingsUpdate) (Settings, Change, error) {
	if s.demo() {
		return Settings{}, Change{}, refuse(http.StatusConflict, ErrDataRootDemoMode, nil)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	before, err := s.Settings(ctx, envID)
	if err != nil {
		return Settings{}, Change{}, err
	}
	if before.MoveRunning {
		return Settings{}, Change{}, refuse(http.StatusConflict, ErrDataRootMoveRunning, nil)
	}
	grace := before.GraceHours
	if in.GraceHours != nil {
		grace = *in.GraceHours
	}
	if grace < 0 || grace > MaxGraceHours {
		return Settings{}, Change{}, refuse(http.StatusBadRequest, ErrDataRootInvalidGrace, nil)
	}
	resolved := ""
	var checked ValidateResult
	var run func(context.Context, string, []byte) ([]byte, error)
	var e envInfo
	if in.DataRoot != "" {
		if err := checkSyntax(in.DataRoot); err != nil {
			return Settings{}, Change{}, err
		}
		if run, e, err = s.runner(ctx, envID); err != nil {
			return Settings{}, Change{}, err
		}
		res, err := call[ValidateResult](ctx, run, OpValidate, ValidateBody{Path: in.DataRoot})
		if err != nil {
			return Settings{}, Change{}, err
		}
		if !res.OK || len(res.Errors) > 0 || res.Resolved == "" {
			code := ErrDataRootAgentFailed
			if len(res.Errors) > 0 {
				code = CodeForAgent(res.Errors[0].Code)
			}
			return Settings{}, Change{}, &Refusal{Status: http.StatusBadRequest, Code: code, Data: res}
		}
		if len(res.Warnings) > 0 && !in.AcknowledgeWarnings {
			return Settings{}, Change{}, &Refusal{Status: http.StatusConflict, Code: ErrDataRootWarningsNotAcknowledged, Data: res}
		}
		// The agent's answer is stored and later joined into stack paths, so it is held to the
		// same syntax as operator input rather than trusted.
		if !usableResolved(res.Resolved) {
			return Settings{}, Change{}, refuse(http.StatusBadGateway, ErrDataRootAgentFailed, fmt.Errorf("agent returned an unusable resolved path for %s", envID))
		}
		resolved, checked = res.Resolved, res
	} else if run, e, err = s.runner(ctx, envID); err != nil {
		var refusal *Refusal
		if !errors.As(err, &refusal) || refusal.Status == http.StatusNotFound {
			return Settings{}, Change{}, err
		}
		run = nil // clearing never needs the host; an offline agent learns it on reconnect
	}
	if _, err := s.store.Put(ctx, envID, resolved, grace); err != nil {
		return Settings{}, Change{}, err
	}
	if resolved != "" {
		s.recordCheck(ctx, envID, checked)
	}
	s.apply(ctx, envID, e, run, resolved, grace)
	after, err := s.Settings(ctx, envID)
	if err != nil {
		return Settings{}, Change{}, err
	}
	ch := Change{
		Changed: before.DataRoot != after.DataRoot || before.GraceHours != after.GraceHours,
		Before:  before,
		After:   after,
	}
	if ch.Changed {
		reason := ChangeSet
		if resolved == "" {
			reason = ChangeCleared
		}
		if !hooks.Publish(s.bus, dr.ChangedEvent, dr.Changed{EnvironmentID: envID, DataRoot: resolved, PreviousRoot: before.DataRoot, Reason: reason}) {
			s.logger.Warn("dataroot: Changed event dropped", "env", envID)
		}
	}
	return after, ch, nil
}

// apply records what the host now uses: an agent confirms through config, and the local host's
// runner confirms once it has written the config its one-shot agent reads.
func (s *Service) apply(ctx context.Context, envID string, e envInfo, run func(context.Context, string, []byte) ([]byte, error), root string, grace int) {
	applied, code := root, ""
	if e.ConnectionType == "agent" || e.ConnectionType == "socket" {
		if run == nil {
			applied, code = "", string(ErrDataRootAgentOffline)
			if e.ConnectionType == "socket" {
				code = string(ErrDataRootApplyFailed)
			}
		} else if res, err := call[ConfigResult](ctx, run, OpConfig, ConfigBody{Root: root, GraceHours: grace}); err != nil {
			s.logger.Warn("dataroot: agent did not apply the root", "env", envID, "error", err)
			applied, code = "", string(ErrDataRootApplyFailed)
		} else if res.Active && !usableResolved(res.Resolved) {
			s.logger.Warn("dataroot: agent applied an unusable resolved path", "env", envID)
			applied, code = "", string(ErrDataRootApplyFailed)
		} else {
			applied = res.Resolved
			if !res.Active {
				applied = ""
			}
		}
	}
	if err := s.store.SetApplied(ctx, envID, applied, code); err != nil {
		s.logger.Error("dataroot: recording the applied root failed", "env", envID, "error", err)
	}
}

// mkdir creates <root>/<name> through envID's runner; it is the allocator's only way to the host.
func (s *Service) mkdir(ctx context.Context, envID, root, name string) error {
	run, _, err := s.runner(ctx, envID)
	if err != nil {
		return err
	}
	_, err = call[MkdirResult](ctx, run, OpMkdir, MkdirBody{Root: root, Rel: name})
	return err
}
