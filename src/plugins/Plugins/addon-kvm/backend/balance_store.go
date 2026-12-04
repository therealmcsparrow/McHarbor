// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rs/xid"
)

// Balancing modes of a group.
const (
	balModeRecommend = "recommend"
	balModeApproval  = "approval"
	balModeAutomatic = "automatic"
)

// Move statuses.
const (
	balMoveQueued    = "queued"
	balMoveRunning   = "running"
	balMoveCompleted = "completed"
	balMoveFailed    = "failed"
)

// Errors the balance handlers map onto codes.
var (
	ErrBalanceInvalid       = errors.New("the balancing group is not valid")
	ErrBalanceRecommendOnly = errors.New("this group only recommends moves; change its mode to apply them")
	ErrBalanceBusy          = errors.New("this group is already applying moves")
	ErrBalanceStale         = errors.New("the plan changed since it was shown")
)

// BalanceGroup is a set of hosts balanced together, with the mode and window it runs in.
type BalanceGroup struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	EnvironmentIDs     []string `json:"environmentIds"`
	Mode               string   `json:"mode"`
	WindowCron         string   `json:"windowCron"`
	Enabled            bool     `json:"enabled"`
	ImbalanceThreshold float64  `json:"imbalanceThreshold"`
	MaxMoves           int      `json:"maxMoves"`
	CPUWeightPct       int      `json:"cpuWeightPct"`
	// RequireApproval holds every apply and every automatic run as a proposal in the host's
	// approvals queue until someone other than the requester approves it.
	RequireApproval bool       `json:"requireApproval"`
	LastRunAt       *time.Time `json:"lastRunAt,omitempty"`
	NextRunAt       *time.Time `json:"nextRunAt,omitempty"`
	LastError       string     `json:"lastError,omitempty"`
	// DefaultPool serves a host with no pool of its own and no guest to learn one from;
	// HostPools names a pool per host and wins over both.
	DefaultPool *BalancePool           `json:"defaultPool,omitempty"`
	HostPools   map[string]BalancePool `json:"hostPools,omitempty"`
	// BridgeMap renames a guest's bridge on every host of the group (source bridge to target
	// bridge); HostBridgeMaps does the same per target host and wins over it.
	BridgeMap      map[string]string            `json:"bridgeMap,omitempty"`
	HostBridgeMaps map[string]map[string]string `json:"hostBridgeMaps,omitempty"`
	CreatedAt      time.Time                    `json:"createdAt"`
	UpdatedAt      time.Time                    `json:"updatedAt"`
}

// BalanceGroupInput is the body of a group create or update.
type BalanceGroupInput struct {
	Name               string   `json:"name"`
	EnvironmentIDs     []string `json:"environmentIds"`
	Mode               string   `json:"mode"`
	WindowCron         *string  `json:"windowCron,omitempty"`
	Enabled            *bool    `json:"enabled,omitempty"`
	ImbalanceThreshold *float64 `json:"imbalanceThreshold,omitempty"`
	MaxMoves           *int     `json:"maxMoves,omitempty"`
	CPUWeightPct       *int     `json:"cpuWeightPct,omitempty"`
	RequireApproval    *bool    `json:"requireApproval,omitempty"`
	// DefaultPool and HostPools replace the group's pools when present; a pool with an empty id
	// clears that entry, and leaving the field out keeps what is stored.
	DefaultPool *BalancePool           `json:"defaultPool,omitempty"`
	HostPools   map[string]BalancePool `json:"hostPools,omitempty"`
	// BridgeMap and HostBridgeMaps replace the group's bridge maps when present (an empty map
	// clears them); leaving the field out keeps what is stored.
	BridgeMap      map[string]string            `json:"bridgeMap,omitempty"`
	HostBridgeMaps map[string]map[string]string `json:"hostBridgeMaps,omitempty"`
	// PoolSpecs, DefaultPoolSpec and BridgeMapSpecs are the flat forms the CLI sends, parsed
	// into the fields above before validation: "env=pool[|backend|target]", "pool[|backend|target]"
	// and "[env:]from=to".
	PoolSpecs       []string `json:"poolSpecs,omitempty"`
	DefaultPoolSpec string   `json:"defaultPoolSpec,omitempty"`
	BridgeMapSpecs  []string `json:"bridgeMapSpecs,omitempty"`
}

// BalanceRule is a placement rule over a set of guests within one group.
type BalanceRule struct {
	ID        string    `json:"id"`
	GroupID   string    `json:"groupId"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	VMIDs     []string  `json:"vmIds"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// BalanceRuleInput is the body of a rule create or update.
type BalanceRuleInput struct {
	Name  string   `json:"name"`
	Kind  string   `json:"kind"`
	VMIDs []string `json:"vmIds"`
}

// BalanceMove is one applied or attempted move, kept as the group's history.
type BalanceMove struct {
	ID          string    `json:"id"`
	GroupID     string    `json:"groupId"`
	VMID        string    `json:"vmId"`
	VMName      string    `json:"vmName"`
	From        string    `json:"from"`
	To          string    `json:"to"`
	Trigger     string    `json:"trigger"`
	Reason      string    `json:"reason"`
	Status      string    `json:"status"`
	Error       string    `json:"error,omitempty"`
	ScoreBefore float64   `json:"scoreBefore"`
	ScoreAfter  float64   `json:"scoreAfter"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// ensureBalanceSchema creates the balancing tables on an installation whose migrations ran
// before they existed; it matches migrations/0011_balancing.sql.
func (s *Service) ensureBalanceSchema(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_groups (
		    id TEXT PRIMARY KEY, name TEXT NOT NULL, environment_ids TEXT NOT NULL DEFAULT '[]',
		    mode TEXT NOT NULL DEFAULT 'recommend', window_cron TEXT NOT NULL DEFAULT '',
		    enabled INTEGER NOT NULL DEFAULT 1, imbalance_threshold REAL NOT NULL DEFAULT 10,
		    max_moves INTEGER NOT NULL DEFAULT 3, cpu_weight_pct INTEGER NOT NULL DEFAULT 50,
		    last_run_at TEXT, next_run_at TEXT, last_error TEXT, updated_by TEXT NOT NULL DEFAULT '',
		    created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_rules (
		    id TEXT PRIMARY KEY, group_id TEXT NOT NULL, name TEXT NOT NULL, kind TEXT NOT NULL,
		    vm_ids TEXT NOT NULL DEFAULT '[]', created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS idx_plugin_addon_kvm_balance_rules_group
		    ON plugin_addon_kvm_balance_rules(group_id)`,
		`CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_moves (
		    id TEXT PRIMARY KEY, group_id TEXT NOT NULL DEFAULT '', vm_id TEXT NOT NULL, vm_name TEXT NOT NULL,
		    from_env TEXT NOT NULL, to_env TEXT NOT NULL, triggered_by TEXT NOT NULL,
		    reason TEXT NOT NULL DEFAULT '', status TEXT NOT NULL, error TEXT,
		    score_before REAL NOT NULL DEFAULT 0, score_after REAL NOT NULL DEFAULT 0,
		    actor TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS idx_plugin_addon_kvm_balance_moves_group
		    ON plugin_addon_kvm_balance_moves(group_id, created_at)`,
		`CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_pools (
		    group_id TEXT NOT NULL, environment_id TEXT NOT NULL DEFAULT '', pool_id TEXT NOT NULL,
		    backend TEXT NOT NULL, target TEXT NOT NULL, PRIMARY KEY (group_id, environment_id))`,
		`CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_bridge_maps (
		    group_id TEXT NOT NULL, environment_id TEXT NOT NULL DEFAULT '', source_bridge TEXT NOT NULL,
		    target_bridge TEXT NOT NULL, PRIMARY KEY (group_id, environment_id, source_bridge))`,
		`CREATE TABLE IF NOT EXISTS plugin_addon_kvm_balance_proposals (
		    id TEXT PRIMARY KEY, group_id TEXT NOT NULL, group_name TEXT NOT NULL DEFAULT '',
		    status TEXT NOT NULL DEFAULT 'pending', triggered_by TEXT NOT NULL DEFAULT '',
		    requested_by TEXT NOT NULL DEFAULT '', moves TEXT NOT NULL DEFAULT '[]',
		    score_before REAL NOT NULL DEFAULT 0, score_after REAL NOT NULL DEFAULT 0,
		    created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS idx_plugin_addon_kvm_balance_proposals_status
		    ON plugin_addon_kvm_balance_proposals(status, created_at)`,
	}
	for _, statement := range statements {
		if _, err := s.db.Exec(ctx, statement); err != nil {
			return fmt.Errorf("preparing the balancing tables: %w", err)
		}
	}
	// An ALTER in a migration file fails a repair once this has added the column.
	if _, err := s.db.Exec(ctx,
		`ALTER TABLE plugin_addon_kvm_balance_groups ADD COLUMN require_approval INTEGER NOT NULL DEFAULT 0`); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return fmt.Errorf("adding the approval column: %w", err)
	}
	return nil
}

const balanceGroupColumns = `id, name, environment_ids, mode, window_cron, enabled, imbalance_threshold,
	max_moves, cpu_weight_pct, last_run_at, next_run_at, COALESCE(last_error, ''), created_at, updated_at,
	require_approval`

func (s *Service) scanBalanceGroups(ctx context.Context, where string, args ...any) ([]BalanceGroup, error) {
	rows, err := s.db.Query(ctx, `SELECT `+balanceGroupColumns+` FROM plugin_addon_kvm_balance_groups `+
		where+` ORDER BY name LIMIT ?`, append(args, maxRows)...)
	if err != nil {
		return nil, fmt.Errorf("reading balancing groups: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []BalanceGroup{}
	for rows.Next() {
		var g BalanceGroup
		var envs, lastRun, nextRun, created, updated string
		var enabled, requireApproval int
		var last, next *string
		if err := rows.Scan(&g.ID, &g.Name, &envs, &g.Mode, &g.WindowCron, &enabled, &g.ImbalanceThreshold,
			&g.MaxMoves, &g.CPUWeightPct, &last, &next, &g.LastError, &created, &updated, &requireApproval); err != nil {
			return nil, fmt.Errorf("reading a balancing group: %w", err)
		}
		if last != nil {
			lastRun = *last
		}
		if next != nil {
			nextRun = *next
		}
		g.Enabled, g.RequireApproval = enabled != 0, requireApproval != 0
		g.EnvironmentIDs = decodeStrings(envs)
		g.LastRunAt, g.NextRunAt = parseTimePtr(lastRun), parseTimePtr(nextRun)
		g.CreatedAt, g.UpdatedAt = parseTime(created), parseTime(updated)
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	if err := s.attachGroupPools(ctx, out); err != nil {
		return nil, err
	}
	if err := s.attachGroupBridges(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// decodeStrings reads a JSON string array, treating anything unreadable as empty.
func decodeStrings(raw string) []string {
	out := []string{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func encodeStrings(values []string) string {
	body, err := json.Marshal(values)
	if err != nil {
		return "[]"
	}
	return string(body)
}

// ListBalanceGroups returns every balancing group.
func (s *Service) ListBalanceGroups(ctx context.Context) ([]BalanceGroup, error) {
	return s.scanBalanceGroups(ctx, "")
}

// BalanceGroup reads one group.
func (s *Service) BalanceGroup(ctx context.Context, id string) (BalanceGroup, error) {
	groups, err := s.scanBalanceGroups(ctx, "WHERE id = ?", id)
	if err != nil {
		return BalanceGroup{}, err
	}
	if len(groups) == 0 {
		return BalanceGroup{}, ErrNotFound
	}
	return groups[0], nil
}

// validateBalanceInput normalises a group body and refuses what cannot run.
func validateBalanceInput(in BalanceGroupInput, base BalanceGroup) (BalanceGroup, error) {
	g := base
	g.Name = strings.TrimSpace(in.Name)
	g.EnvironmentIDs = uniqueStrings(in.EnvironmentIDs)
	g.Mode = strings.TrimSpace(in.Mode)
	if in.WindowCron != nil {
		g.WindowCron = strings.TrimSpace(*in.WindowCron)
	}
	if g.Mode == "" {
		g.Mode = balModeRecommend
	}
	if in.Enabled != nil {
		g.Enabled = *in.Enabled
	}
	if in.ImbalanceThreshold != nil {
		g.ImbalanceThreshold = *in.ImbalanceThreshold
	}
	if in.MaxMoves != nil {
		g.MaxMoves = *in.MaxMoves
	}
	if in.CPUWeightPct != nil {
		g.CPUWeightPct = *in.CPUWeightPct
	}
	if in.RequireApproval != nil {
		g.RequireApproval = *in.RequireApproval
	}
	switch {
	case g.Name == "" || len([]rune(g.Name)) > 120:
		return g, fmt.Errorf("%w: a name of up to 120 characters is required", ErrBalanceInvalid)
	case len(g.EnvironmentIDs) < 2 || len(g.EnvironmentIDs) > 64:
		return g, fmt.Errorf("%w: choose between 2 and 64 hosts", ErrBalanceInvalid)
	case g.Mode != balModeRecommend && g.Mode != balModeApproval && g.Mode != balModeAutomatic:
		return g, fmt.Errorf("%w: unknown mode %q", ErrBalanceInvalid, g.Mode)
	case g.ImbalanceThreshold < 1 || g.ImbalanceThreshold > 100:
		return g, fmt.Errorf("%w: the threshold must be between 1 and 100", ErrBalanceInvalid)
	case g.MaxMoves < 1 || g.MaxMoves > 50:
		return g, fmt.Errorf("%w: moves per run must be between 1 and 50", ErrBalanceInvalid)
	case g.CPUWeightPct < 0 || g.CPUWeightPct > 100:
		return g, fmt.Errorf("%w: the processor weight must be between 0 and 100", ErrBalanceInvalid)
	case g.Mode == balModeAutomatic && !validCronSpec(g.WindowCron):
		return g, fmt.Errorf("%w: %w", ErrBalanceInvalid, ErrInvalidCron)
	}
	return g, nil
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// nextBalanceRun is when an automatic group next evaluates, nil when it never does.
func nextBalanceRun(g BalanceGroup, from time.Time) *time.Time {
	if g.Mode != balModeAutomatic || !g.Enabled || !validCronSpec(g.WindowCron) {
		return nil
	}
	next := nextCronRun(g.WindowCron, from)
	return &next
}

func timePtrText(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339)
}

// SaveBalanceGroup creates a group when id is empty and updates it otherwise.
func (s *Service) SaveBalanceGroup(ctx context.Context, id, userID string, in BalanceGroupInput) (BalanceGroup, error) {
	now := time.Now().UTC()
	base := BalanceGroup{Enabled: true, ImbalanceThreshold: 10, MaxMoves: 3, CPUWeightPct: 50}
	if id != "" {
		existing, err := s.BalanceGroup(ctx, id)
		if err != nil {
			return BalanceGroup{}, err
		}
		base = existing
		if strings.TrimSpace(in.Name) == "" {
			in.Name = existing.Name
		}
		if in.EnvironmentIDs == nil {
			in.EnvironmentIDs = existing.EnvironmentIDs
		}
		if strings.TrimSpace(in.Mode) == "" {
			in.Mode = existing.Mode
		}
	}
	if err := parseGroupSpecs(&in); err != nil {
		return BalanceGroup{}, err
	}
	g, err := validateBalanceInput(in, base)
	if err != nil {
		return BalanceGroup{}, err
	}
	if g, err = s.validateGroupPools(ctx, g, in); err != nil {
		return BalanceGroup{}, err
	}
	if g, err = s.validateGroupBridges(ctx, g, in); err != nil {
		return BalanceGroup{}, err
	}
	g.NextRunAt = nextBalanceRun(g, now)
	g.UpdatedAt = now
	if id == "" {
		g.ID, g.CreatedAt = xid.New().String(), now
		_, err = s.db.Exec(ctx, `
			INSERT INTO plugin_addon_kvm_balance_groups
				(id, name, environment_ids, mode, window_cron, enabled, imbalance_threshold, max_moves,
				 cpu_weight_pct, next_run_at, updated_by, created_at, updated_at, require_approval)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			g.ID, g.Name, encodeStrings(g.EnvironmentIDs), g.Mode, g.WindowCron, boolToInt(g.Enabled),
			g.ImbalanceThreshold, g.MaxMoves, g.CPUWeightPct, timePtrText(g.NextRunAt), userID,
			now.Format(time.RFC3339), now.Format(time.RFC3339), boolToInt(g.RequireApproval))
	} else {
		_, err = s.db.Exec(ctx, `
			UPDATE plugin_addon_kvm_balance_groups
			   SET name = ?, environment_ids = ?, mode = ?, window_cron = ?, enabled = ?,
			       imbalance_threshold = ?, max_moves = ?, cpu_weight_pct = ?, next_run_at = ?,
			       updated_by = ?, updated_at = ?, require_approval = ?
			 WHERE id = ?`,
			g.Name, encodeStrings(g.EnvironmentIDs), g.Mode, g.WindowCron, boolToInt(g.Enabled),
			g.ImbalanceThreshold, g.MaxMoves, g.CPUWeightPct, timePtrText(g.NextRunAt), userID,
			now.Format(time.RFC3339), boolToInt(g.RequireApproval), id)
	}
	if err != nil {
		return BalanceGroup{}, fmt.Errorf("saving the balancing group: %w", err)
	}
	if err := s.saveGroupPools(ctx, g); err != nil {
		return BalanceGroup{}, err
	}
	if err := s.saveGroupBridges(ctx, g); err != nil {
		return BalanceGroup{}, err
	}
	return g, nil
}

// DeleteBalanceGroup removes a group and its rules; its move history stays as the record.
func (s *Service) DeleteBalanceGroup(ctx context.Context, id string) error {
	if _, err := s.BalanceGroup(ctx, id); err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_kvm_balance_rules WHERE group_id = ?`, id); err != nil {
		return fmt.Errorf("deleting balancing rules: %w", err)
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_kvm_balance_pools WHERE group_id = ?`, id); err != nil {
		return fmt.Errorf("deleting the group's pools: %w", err)
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_kvm_balance_bridge_maps WHERE group_id = ?`, id); err != nil {
		return fmt.Errorf("deleting the group's bridge maps: %w", err)
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_kvm_balance_groups WHERE id = ?`, id); err != nil {
		return fmt.Errorf("deleting the balancing group: %w", err)
	}
	return nil
}

// markBalanceRun records that a group was evaluated and when it next will be.
func (s *Service) markBalanceRun(ctx context.Context, g BalanceGroup, runErr error) {
	now := time.Now().UTC()
	msg := ""
	if runErr != nil {
		msg = boundText(runErr.Error())
	}
	if _, err := s.db.Exec(ctx, `
		UPDATE plugin_addon_kvm_balance_groups SET last_run_at = ?, next_run_at = ?, last_error = ? WHERE id = ?`,
		now.Format(time.RFC3339), timePtrText(nextBalanceRun(g, now)), nullIfEmpty(msg), g.ID); err != nil {
		s.logger.Warn("kvm: recording a balancing run failed", "group", g.ID, "error", err)
	}
}

// BalanceRules lists a group's placement rules.
func (s *Service) BalanceRules(ctx context.Context, groupID string) ([]BalanceRule, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, group_id, name, kind, vm_ids, created_at, updated_at
		  FROM plugin_addon_kvm_balance_rules WHERE group_id = ? ORDER BY name LIMIT ?`, groupID, maxRows)
	if err != nil {
		return nil, fmt.Errorf("reading balancing rules: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []BalanceRule{}
	for rows.Next() {
		var r BalanceRule
		var ids, created, updated string
		if err := rows.Scan(&r.ID, &r.GroupID, &r.Name, &r.Kind, &ids, &created, &updated); err != nil {
			return nil, fmt.Errorf("reading a balancing rule: %w", err)
		}
		r.VMIDs = decodeStrings(ids)
		r.CreatedAt, r.UpdatedAt = parseTime(created), parseTime(updated)
		out = append(out, r)
	}
	return out, rows.Err()
}

func validateRuleInput(in BalanceRuleInput) (BalanceRuleInput, error) {
	in.Name, in.Kind, in.VMIDs = strings.TrimSpace(in.Name), strings.TrimSpace(in.Kind), uniqueStrings(in.VMIDs)
	switch {
	case in.Name == "" || len([]rune(in.Name)) > 120:
		return in, fmt.Errorf("%w: a rule name of up to 120 characters is required", ErrBalanceInvalid)
	case in.Kind != balKindAffinity && in.Kind != balKindAnti:
		return in, fmt.Errorf("%w: unknown rule kind %q", ErrBalanceInvalid, in.Kind)
	case len(in.VMIDs) < 2 || len(in.VMIDs) > 200:
		return in, fmt.Errorf("%w: a rule needs between 2 and 200 virtual machines", ErrBalanceInvalid)
	}
	return in, nil
}

// SaveBalanceRule creates a rule in groupID when ruleID is empty and updates it otherwise.
func (s *Service) SaveBalanceRule(ctx context.Context, groupID, ruleID string, in BalanceRuleInput) (BalanceRule, error) {
	in, err := validateRuleInput(in)
	if err != nil {
		return BalanceRule{}, err
	}
	if _, err := s.BalanceGroup(ctx, groupID); err != nil {
		return BalanceRule{}, err
	}
	now := time.Now().UTC()
	rule := BalanceRule{ID: ruleID, GroupID: groupID, Name: in.Name, Kind: in.Kind, VMIDs: in.VMIDs, CreatedAt: now, UpdatedAt: now}
	if ruleID == "" {
		rule.ID = xid.New().String()
		_, err = s.db.Exec(ctx, `
			INSERT INTO plugin_addon_kvm_balance_rules (id, group_id, name, kind, vm_ids, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, rule.ID, groupID, rule.Name, rule.Kind, encodeStrings(rule.VMIDs),
			now.Format(time.RFC3339), now.Format(time.RFC3339))
	} else {
		var changed int64
		changed, err = s.db.Exec(ctx, `
			UPDATE plugin_addon_kvm_balance_rules SET name = ?, kind = ?, vm_ids = ?, updated_at = ?
			 WHERE id = ? AND group_id = ?`, rule.Name, rule.Kind, encodeStrings(rule.VMIDs),
			now.Format(time.RFC3339), ruleID, groupID)
		if err == nil && changed == 0 {
			return BalanceRule{}, ErrNotFound
		}
	}
	if err != nil {
		return BalanceRule{}, fmt.Errorf("saving the balancing rule: %w", err)
	}
	return rule, nil
}

// DeleteBalanceRule removes one rule from groupID.
func (s *Service) DeleteBalanceRule(ctx context.Context, groupID, ruleID string) error {
	changed, err := s.db.Exec(ctx, `DELETE FROM plugin_addon_kvm_balance_rules WHERE id = ? AND group_id = ?`, ruleID, groupID)
	if err != nil {
		return fmt.Errorf("deleting the balancing rule: %w", err)
	}
	if changed == 0 {
		return ErrNotFound
	}
	return nil
}

// recordBalanceMove stores one move row and returns its id.
func (s *Service) recordBalanceMove(ctx context.Context, m BalanceMove, actor string) (string, error) {
	now := time.Now().UTC().Format(time.RFC3339)
	id := xid.New().String()
	_, err := s.db.Exec(ctx, `
		INSERT INTO plugin_addon_kvm_balance_moves
			(id, group_id, vm_id, vm_name, from_env, to_env, triggered_by, reason, status, error,
			 score_before, score_after, actor, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, m.GroupID, m.VMID, m.VMName, m.From, m.To, m.Trigger, m.Reason, m.Status, nullIfEmpty(m.Error),
		m.ScoreBefore, m.ScoreAfter, actor, now, now)
	if err != nil {
		return "", fmt.Errorf("recording a balancing move: %w", err)
	}
	return id, nil
}

// finishBalanceMove sets a move's final status.
func (s *Service) finishBalanceMove(ctx context.Context, id, status, detail string) {
	if _, err := s.db.Exec(ctx, `UPDATE plugin_addon_kvm_balance_moves SET status = ?, error = ?, updated_at = ? WHERE id = ?`,
		status, nullIfEmpty(boundText(detail)), time.Now().UTC().Format(time.RFC3339), id); err != nil {
		s.logger.Warn("kvm: updating a balancing move failed", "move", id, "error", err)
	}
}

// BalanceMoves lists recent moves, newest first, for one group or for all of them.
func (s *Service) BalanceMoves(ctx context.Context, groupID string) ([]BalanceMove, error) {
	query := `SELECT id, group_id, vm_id, vm_name, from_env, to_env, triggered_by, reason, status,
	                 COALESCE(error, ''), score_before, score_after, created_at, updated_at
	            FROM plugin_addon_kvm_balance_moves`
	args := []any{}
	if groupID != "" {
		query += ` WHERE group_id = ?`
		args = append(args, groupID)
	}
	rows, err := s.db.Query(ctx, query+` ORDER BY created_at DESC LIMIT 200`, args...)
	if err != nil {
		return nil, fmt.Errorf("reading balancing moves: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []BalanceMove{}
	for rows.Next() {
		var m BalanceMove
		var created, updated string
		if err := rows.Scan(&m.ID, &m.GroupID, &m.VMID, &m.VMName, &m.From, &m.To, &m.Trigger, &m.Reason,
			&m.Status, &m.Error, &m.ScoreBefore, &m.ScoreAfter, &created, &updated); err != nil {
			return nil, fmt.Errorf("reading a balancing move: %w", err)
		}
		m.CreatedAt, m.UpdatedAt = parseTime(created), parseTime(updated)
		out = append(out, m)
	}
	return out, rows.Err()
}
