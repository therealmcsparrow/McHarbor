// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package leakscan

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/core/cronspec"
	"github.com/therealmcsparrow/mcharbor/core/inapp"
	"github.com/therealmcsparrow/mcharbor/core/notifyprefs"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Validation and access errors the handler maps onto i18n codes.
var (
	ErrCronInvalid     = errors.New("leak scan schedule invalid")
	ErrSourceInvalid   = errors.New("leak scan source invalid")
	ErrReasonRequired  = errors.New("acknowledgement reason too short")
	ErrStatusInvalid   = errors.New("leak finding status filter invalid")
	errNoAuthorization = errors.New("no authorizer")
)

// ackReasonMin is the shortest acknowledgement reason: it is the audit trail for accepting a leak.
const ackReasonMin = 10

// maxSourceBytes bounds a source's per-resource byte limit: the whole run's budget.
const maxSourceBytes = RunBudget

// Kinds lists every source kind the host knows, in display order.
func Kinds() []string {
	return []string{leakscanc.KindStackEnv, leakscanc.KindCompose, leakscanc.KindContainerEnv,
		leakscanc.KindContainerLogs, leakscanc.KindBuildLogs, leakscanc.KindStoredLogs}
}

func knownKind(k string) bool {
	for _, known := range Kinds() {
		if known == k {
			return true
		}
	}
	return false
}

// Authorizer is the one RBAC question the service asks per finding row.
type Authorizer interface {
	HasPermission(ctx context.Context, userID, envID string, perm rbac.Permission) (bool, error)
}

// Service is the leak scan's business layer: listing with access filtering, acknowledgement,
// settings and the alert reader.
type Service struct {
	db      *sql.DB
	store   *Store
	scanner *Scanner
	vault   Vault
	auth    Authorizer
}

// NewService builds the service; db is only used for the in-app notice.
func NewService(db *sql.DB, store *Store, scanner *Scanner, vault Vault, auth Authorizer) *Service {
	s := &Service{db: db, store: store, scanner: scanner, vault: vault, auth: auth}
	scanner.onNew = s.notifyNew
	return s
}

// FindingPage is one page of findings the caller may see.
type FindingPage struct {
	Items []Finding
	Total int
}

// Findings lists the findings userID may see: leakscan.view at the finding's environment and view
// on the secret it names (role and folder grants). Anything else is dropped, not masked.
func (s *Service) Findings(ctx context.Context, userID string, filter FindingFilter, page, perPage int) (FindingPage, error) {
	if filter.Status != "" && filter.Status != StatusOpen && filter.Status != StatusAcknowledged && filter.Status != StatusResolved {
		return FindingPage{}, ErrStatusInvalid
	}
	// Environment access is part of the query: environments the caller cannot view never leave the database.
	envs, err := s.viewableEnvironments(ctx, userID, filter)
	if err != nil {
		return FindingPage{}, err
	}
	from, to := (page-1)*perPage, page*perPage
	out := FindingPage{Items: []Finding{}}
	var cursor FindingCursor
	for len(envs) > 0 {
		rows, next, err := s.store.FindingsAfter(ctx, filter, envs, cursor, findingBatch)
		if err != nil {
			return FindingPage{}, err
		}
		if len(rows) == 0 {
			break
		}
		cursor = next
		visible, err := s.visible(ctx, userID, rows)
		if err != nil {
			return FindingPage{}, err
		}
		for _, f := range visible {
			if out.Total >= from && out.Total < to {
				out.Items = append(out.Items, f)
			}
			out.Total++
		}
		if len(rows) < findingBatch {
			break
		}
	}
	return out, nil
}

// viewableEnvironments lists the environments with matching findings where userID holds leakscan.view.
func (s *Service) viewableEnvironments(ctx context.Context, userID string, filter FindingFilter) ([]string, error) {
	all, err := s.store.FindingEnvironments(ctx, filter)
	if err != nil {
		return nil, err
	}
	allowed := []string{}
	for _, env := range all {
		ok, err := s.can(ctx, userID, env, PermLeakscanView)
		if err != nil {
			return nil, err
		}
		if ok {
			allowed = append(allowed, env)
		}
	}
	return allowed, nil
}

// visible filters rows to what userID may see and names each secret.
func (s *Service) visible(ctx context.Context, userID string, rows []Finding) ([]Finding, error) {
	ids := make([]string, 0, len(rows))
	var copies []coresecrets.CopyKey
	for _, f := range rows {
		if f.SecretID != "" {
			ids = append(ids, f.SecretID)
		} else {
			copies = append(copies, coresecrets.CopyKey{SourceID: f.SourceID, Ref: f.ExternalRef, FallbackEnv: f.EnvironmentID})
		}
	}
	secrets, err := s.vault.ViewableLeakSecrets(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	viewableCopies, err := s.vault.ViewableCopies(ctx, userID, copies)
	if err != nil {
		return nil, err
	}
	envOK := map[string]bool{}
	out := []Finding{}
	for _, f := range rows {
		name := f.ExternalRef
		if f.SecretID != "" {
			sec, ok := secrets[f.SecretID]
			if !ok {
				continue
			}
			name = sec.Name
		} else if !viewableCopies[coresecrets.CopyKey{SourceID: f.SourceID, Ref: f.ExternalRef, FallbackEnv: f.EnvironmentID}] {
			continue
		}
		allowed, seen := envOK[f.EnvironmentID]
		if !seen {
			allowed, err = s.can(ctx, userID, f.EnvironmentID, PermLeakscanView)
			if err != nil {
				return nil, err
			}
			envOK[f.EnvironmentID] = allowed
		}
		if !allowed {
			continue
		}
		f.SecretName = name
		out = append(out, f)
	}
	return out, nil
}

func (s *Service) can(ctx context.Context, userID, envID string, perm rbac.Permission) (bool, error) {
	if s.auth == nil {
		return false, errNoAuthorization
	}
	ok, err := s.auth.HasPermission(ctx, userID, envID, perm)
	if err != nil {
		return false, fmt.Errorf("checking %s: %w", perm, err)
	}
	return ok, nil
}

// Acknowledge accepts a finding with a reason. A finding the caller may not see is not found.
func (s *Service) Acknowledge(ctx context.Context, userID, id, reason string) (Finding, error) {
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < ackReasonMin {
		return Finding{}, ErrReasonRequired
	}
	f, err := s.store.FindingByID(ctx, id)
	if err != nil {
		return Finding{}, err
	}
	seen, err := s.visible(ctx, userID, []Finding{f})
	if err != nil {
		return Finding{}, err
	}
	if len(seen) == 0 {
		return Finding{}, ErrFindingNotFound
	}
	if err := s.store.Acknowledge(ctx, id, userID, reason); err != nil {
		return Finding{}, err
	}
	out := seen[0]
	out.Status, out.AckBy, out.AckReason = StatusAcknowledged, userID, reason
	return out, nil
}

// Settings is the scanner's configuration as the page shows it.
type Settings struct {
	Cron      string          `json:"cron"`
	NextRunAt string          `json:"nextRunAt"`
	Sources   []SourceSetting `json:"sources"`
	Kinds     []KindInfo      `json:"kinds"`
	Budget    int64           `json:"budget"`
}

// KindInfo is one source kind: whether a module registered it in this host and its defaults.
type KindInfo struct {
	Kind              string `json:"kind"`
	Registered        bool   `json:"registered"`
	DefaultEnabled    bool   `json:"defaultEnabled"`
	DefaultOverAgents bool   `json:"defaultOverAgents"`
}

// ReadSettings returns the schedule, its next fire time and the source settings.
func (s *Service) ReadSettings(ctx context.Context) (Settings, error) {
	cron, err := s.store.Cron(ctx)
	if err != nil {
		return Settings{}, err
	}
	sources, err := s.store.Sources(ctx)
	if err != nil {
		return Settings{}, err
	}
	registered := map[string]bool{}
	for _, src := range s.scanner.sources() {
		registered[src.Kind()] = true
	}
	kinds := make([]KindInfo, 0, len(Kinds()))
	for _, k := range Kinds() {
		kinds = append(kinds, KindInfo{Kind: k, Registered: registered[k], DefaultEnabled: DefaultEnabled(k, false), DefaultOverAgents: DefaultEnabled(k, true)})
	}
	return Settings{
		Cron: cron, NextRunAt: cronspec.Next(cron, time.Now()).UTC().Format(time.RFC3339),
		Sources: sources, Kinds: kinds, Budget: RunBudget,
	}, nil
}

// SaveSchedule validates and stores the cron schedule.
func (s *Service) SaveSchedule(ctx context.Context, cron string) error {
	cron = strings.TrimSpace(cron)
	if !cronspec.Valid(cron) {
		return ErrCronInvalid
	}
	return s.store.SetCron(ctx, cron)
}

// SaveSources validates and replaces the source settings.
func (s *Service) SaveSources(ctx context.Context, rows []SourceSetting) error {
	seen := map[string]bool{}
	for i := range rows {
		r := &rows[i]
		r.EnvironmentID = strings.TrimSpace(r.EnvironmentID)
		if !knownKind(r.Kind) || r.MaxBytes < 0 || r.MaxBytes > maxSourceBytes {
			return ErrSourceInvalid
		}
		key := r.Kind + "\x1f" + r.EnvironmentID
		if seen[key] {
			return ErrSourceInvalid
		}
		seen[key] = true
		if r.EnvironmentID != "" {
			var n int
			if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM environments WHERE id = ?", r.EnvironmentID).Scan(&n); err != nil {
				return fmt.Errorf("checking a source environment: %w", err)
			}
			if n == 0 {
				return ErrSourceInvalid
			}
		}
	}
	return s.store.ReplaceSources(ctx, rows)
}

// Runs lists recent runs.
func (s *Service) Runs(ctx context.Context, limit int) ([]Run, error) {
	return s.store.Runs(ctx, limit)
}

// Coverage is what the scan cannot see, each list filtered to what the caller may view: weak values
// (not fingerprinted), values that did not open (retried next run), and external references whose
// source never stores a copy (not scannable).
type Coverage struct {
	Weak         []WeakSecret                  `json:"weak"`
	Unopenable   []WeakSecret                  `json:"unopenable"`
	NotScannable []coresecrets.NotScannableRef `json:"notScannable"`
}

// Coverage lists the secrets and references the scan cannot see that userID may view.
func (s *Service) Coverage(ctx context.Context, userID string) (Coverage, error) {
	weak, err := s.vault.WeakLeakSecrets(ctx)
	if err != nil {
		return Coverage{}, err
	}
	unopenable, err := s.vault.UnopenableLeakSecrets(ctx)
	if err != nil {
		return Coverage{}, err
	}
	refs, err := s.vault.NotScannableRefs(ctx, userID)
	if err != nil {
		return Coverage{}, err
	}
	out := Coverage{NotScannable: refs}
	if out.Weak, err = s.viewableList(ctx, userID, weak); err != nil {
		return Coverage{}, err
	}
	if out.Unopenable, err = s.viewableList(ctx, userID, unopenable); err != nil {
		return Coverage{}, err
	}
	return out, nil
}

// viewableList keeps the secrets userID may view, names only.
func (s *Service) viewableList(ctx context.Context, userID string, list []coresecrets.LeakSecret) ([]WeakSecret, error) {
	ids := make([]string, 0, len(list))
	for _, w := range list {
		ids = append(ids, w.ID)
	}
	visible, err := s.vault.ViewableLeakSecrets(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	out := []WeakSecret{}
	for _, w := range list {
		if _, ok := visible[w.ID]; ok {
			out = append(out, WeakSecret{ID: w.ID, Name: w.Name, Scope: w.Scope, EnvironmentID: w.EnvironmentID})
		}
	}
	return out, nil
}

// WeakSecret is a weak secret as the API returns it: a name, never a value.
type WeakSecret struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Scope         string `json:"scope"`
	EnvironmentID string `json:"environmentId,omitempty"`
}

// OpenFindings implements leakscanc.FindingsReader for the alert condition: open leak and
// old-value findings, each with its secret's name and whether its folder is restricted.
func (s *Service) OpenFindings(ctx context.Context) ([]leakscanc.Finding, error) {
	out := []leakscanc.Finding{}
	var cursor FindingCursor
	// bounded by the open findings in leak_findings, read findingBatch rows at a time.
	for {
		rows, next, err := s.store.FindingsAfter(ctx, FindingFilter{Status: StatusOpen}, nil, cursor, findingBatch)
		if err != nil {
			return nil, err
		}
		cursor = next
		ids := make([]string, 0, len(rows))
		for _, f := range rows {
			ids = append(ids, f.SecretID)
		}
		secrets, err := s.vault.LeakSecrets(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, f := range rows {
			// Delivered findings are shown on the page only; they never alert.
			if f.Class == ClassDelivered {
				continue
			}
			name, restricted := f.ExternalRef, false
			if f.SecretID != "" {
				sec, ok := secrets[f.SecretID]
				if !ok {
					continue
				}
				name, restricted = sec.Name, sec.Restricted
			}
			first, _ := time.Parse(time.RFC3339, f.FirstSeen) //nolint:errcheck // a zero time for an unparseable stamp only blanks a label
			out = append(out, leakscanc.Finding{
				ID: f.ID, SecretID: f.SecretID, SecretName: name, Class: f.Class, Kind: f.Kind,
				EnvironmentID: f.EnvironmentID, ResourceName: f.ResourceName, FirstSeen: first, Restricted: restricted,
			})
		}
		if len(rows) < findingBatch {
			return out, nil
		}
	}
}

// notifyNew posts the in-app notice for a run that opened leak or old-value findings; delivered
// ones never notify. A new leak posts at warning; old values alone post at info, the lower
// severity. It names counts only: the notice is a broadcast.
func (s *Service) notifyNew(ctx context.Context, leaks, oldValues int) {
	if s.db == nil || leaks+oldValues == 0 {
		return
	}
	level := "warning"
	if leaks == 0 {
		level = "info"
	}
	if err := inapp.CreateBroadcastContext(context.WithoutCancel(ctx), s.db, inapp.Record{
		Level:      level,
		Title:      "Secret leak found",
		Message:    "The leak scan found " + strconv.Itoa(leaks) + " new leak finding(s) and " + strconv.Itoa(oldValues) + " of an older value. Review them in Security > Leak scan.",
		EntityType: "leakscan",
		ItemKey:    notifyprefs.ItemSecretLeakFound,
	}); err != nil {
		s.scanner.logger.Error("leakscan: posting the in-app notice failed", "error", err)
	}
}
