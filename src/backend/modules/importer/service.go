// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	gitc "github.com/therealmcsparrow/mcharbor/core/contracts/gitops"
	regc "github.com/therealmcsparrow/mcharbor/core/contracts/registries"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Authorizer answers one permission at one environment; *rbac.Service satisfies it.
type Authorizer interface {
	HasPermission(ctx context.Context, userID, envID string, perm rbac.Permission) (bool, error)
}

// DataCopier copies a folder's data into rel below a stack's data folder on an environment,
// creating rel's missing parents inside that folder.
type DataCopier interface {
	Copy(ctx context.Context, envID, src, dataDir, rel string) error
}

// Deps is what the service is built from; Registries, GitOps, DataRoot, Docker, Copier, StackImports
// and Plugins may be nil (with no stack importer loaded, Swarm and Kubernetes stacks are refused).
type Deps struct {
	Store      *store
	Sources    map[string]Source
	Deployer   stacksc.ComposeDeployer
	Env        stacksc.EnvImporter
	Registries regc.Creator
	GitOps     gitc.Creator
	DataRoot   dr.Resolver
	Docker     func(ctx context.Context, envID string) (DockerAPI, error)
	Folder     func(DockerAPI) FolderReader
	Copier     DataCopier
	Authz      Authorizer
	Log        *slog.Logger
	// StackImports and Plugins reach the plugins that record a Swarm or Kubernetes stack.
	StackImports StackImports
	Plugins      PluginRoutes
}

// Service runs scans, keeps the review and applies it.
type Service struct{ d Deps }

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	return &Service{d: d}
}

var stackNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// scanTimeout is the deadline of one scan: the design's 30 s for an uploaded backup, longer for
// a folder scan that may first pull the helper image and for an API that answers per call.
func scanTimeout(kind string) time.Duration {
	if kind == SourcePortainerBackup {
		return scanDeadline
	}
	return 3 * time.Minute
}

// can answers a permission for a user; the system user (auth disabled) holds every key.
func (s *Service) can(ctx context.Context, userID, envID string, perm rbac.Permission) (bool, error) {
	if userID == "system" {
		return true, nil
	}
	if s.d.Authz == nil {
		return false, nil
	}
	ok, err := s.d.Authz.HasPermission(ctx, userID, envID, perm)
	if err != nil {
		return false, fmt.Errorf("checking %s: %w", perm, err)
	}
	return ok, nil
}

// vaultAllowed is the .env import's own rule: secrets.manage and secrets.use at the environment.
func (s *Service) vaultAllowed(ctx context.Context, userID, envID string) (bool, error) {
	manage, err := s.can(ctx, userID, envID, rbac.PermSecretsManage)
	if err != nil || !manage {
		return false, err
	}
	return s.can(ctx, userID, envID, permSecretsUse)
}

// Detect reports the tool's container, version and folders on an environment before a scan.
func (s *Service) Detect(ctx context.Context, kind, envID string) (*Detection, error) {
	if kind != SourceDockge && kind != SourceArcane {
		return nil, ErrInvalidChoice
	}
	d, err := s.d.Docker(ctx, envID)
	if err != nil {
		return nil, err
	}
	det, err := detectTool(ctx, d, kind)
	if err != nil {
		return nil, err
	}
	return &det.Detection, nil
}

// Scan reads a source into a new session. Nothing is created anywhere but the staging tables.
func (s *Service) Scan(ctx context.Context, userID, kind string, in ScanInput) (*Session, error) {
	src, ok := s.d.Sources[kind]
	if !ok {
		return nil, ErrInvalidChoice
	}
	ctx, cancel := context.WithTimeout(ctx, scanTimeout(kind))
	defer cancel()
	staged, err := src.Scan(ctx, in)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, ErrScanTimeout) {
			return nil, fmt.Errorf("%w: %w", ErrScanTimeout, err)
		}
		return nil, err
	}
	items := s.stage(ctx, staged)
	sess := Session{SourceKind: kind, SourceLabel: staged.Label, SourceEnvironmentID: staged.SourceEnvironmentID, Version: staged.Version,
		Warnings: staged.Warnings, ToolRunning: staged.ToolRunning, CreatedBy: userID, Endpoints: endpointsOf(staged.Endpoints)}
	id, err := s.d.Store.createSession(ctx, sess, items)
	if err != nil {
		return nil, err
	}
	out, err := s.d.Store.session(ctx, id)
	if err != nil {
		return nil, err
	}
	out.ItemCount = len(items)
	out.ReadPaths = staged.Roots
	return &out, nil
}

func endpointsOf(m map[string]string) []Endpoint {
	out := []Endpoint{}
	for id, name := range m {
		out = append(out, Endpoint{ID: id, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// stage turns a source's items into stored rows with review defaults: the original project name,
// mounts kept where the data already is, credential-looking values bound for the vault.
func (s *Service) stage(ctx context.Context, st *Staged) []storedItem {
	var hostPaths []string
	analyses := make([]*analysis, len(st.Items))
	for i, it := range st.Items {
		if it.Kind != KindStack || it.SkipReason != "" || !isComposeType(it.StackType) {
			continue
		}
		a := analyzeCompose(it.Compose, analyzeInput{OriginalDir: it.OriginalDir, Project: it.Name, Name: it.Name})
		analyses[i] = a
		for _, m := range a.Mounts {
			if m.HostPath != "" {
				hostPaths = append(hostPaths, m.HostPath)
			}
		}
	}
	sizes := map[string]int64{}
	if st.SourceEnvironmentID != "" && len(hostPaths) > 0 && s.d.Docker != nil && s.d.Folder != nil {
		if d, err := s.d.Docker(ctx, st.SourceEnvironmentID); err == nil {
			sizes = s.d.Folder(d).Sizes(ctx, hostPaths)
		}
	}
	out := make([]storedItem, 0, len(st.Items))
	for i, it := range st.Items {
		row := storedItem{
			Item: Item{Kind: it.Kind, SourceRef: it.SourceRef, Name: it.Name, PortainerEndpoint: it.PortainerEndpoint,
				TargetEnvironmentID: st.SourceEnvironmentID, Decision: DecisionApproved, Choices: Choices{Mounts: map[string]string{}, GitMode: GitPlain}},
			OriginalName: it.Name, ComposeText: it.Compose, EnvText: it.Env, Overrides: it.Overrides, Notes: it.Notes,
			sourceEnv: st.SourceEnvironmentID,
		}
		row.Meta = ItemMeta{StackType: it.StackType, SkipReason: it.SkipReason, OriginalDir: it.OriginalDir, GlobalEnvKeys: it.GlobalEnvKeys,
			Git: it.Git, Registry: it.Registry, Mounts: []BindMount{}}
		for _, o := range it.Overrides {
			row.Meta.OverrideNames = append(row.Meta.OverrideNames, o.Name)
		}
		if it.Registry != nil {
			row.Secret = it.Registry.Password
		}
		if it.Kind == KindStack {
			row.Secret = it.GitPassword
		}
		if it.SkipReason != "" {
			row.Decision = DecisionSkipped
		}
		if isPluginStack(&row) {
			s.stagePluginDefaults(&row, it.Namespace)
		}
		inUse := usageOf(it.Notes)
		if a := analyses[i]; a != nil {
			for _, m := range a.Mounts {
				if n, ok := sizes[m.HostPath]; ok {
					m.SizeKiB = n
				}
				m.InUse = inUse
				m.KeepAllowed = m.HostPath != ""
				if m.KeepAllowed {
					m.Choice = MountKeep
				}
				m.CopyBlocked = s.copyBlocked(ctx, &row, m)
				m.CopyAllowed = m.CopyBlocked == ""
				row.Meta.Mounts = append(row.Meta.Mounts, m)
				row.Choices.Mounts[m.ID] = m.Choice
			}
		}
		if it.Kind == KindStack && it.SkipReason == "" && !isPluginStack(&row) {
			row.Choices.Vault = s.defaultVault(ctx, row)
		}
		row.Findings = s.findings(ctx, &row)
		out = append(out, row)
	}
	return out
}

// usageOf reads the in-use count a folder source noted.
func usageOf(notes []Finding) int {
	for _, n := range notes {
		if n.Code == "in_use" {
			var v int
			if _, err := fmt.Sscanf(n.Detail, "%d", &v); err == nil {
				return v
			}
		}
	}
	return 0
}

// envPair is one KEY=VALUE line of staged env text.
type envPair struct {
	Key, Value string
	Line       int
}

// parseEnvPairs reads KEY=VALUE lines; the stacks module's own parser re-validates on apply.
func parseEnvPairs(text string) []envPair {
	var out []envPair
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		out = append(out, envPair{Key: strings.TrimSpace(k), Value: v, Line: i + 1})
	}
	return out
}

// defaultVault ticks every credential-looking value for the vault under its suggested name; a
// name already taken gets an _IMPORTED suffix so the default never links a stranger's secret.
func (s *Service) defaultVault(ctx context.Context, it storedItem) []VaultRow {
	rows := []VaultRow{}
	if s.d.Env == nil {
		return rows
	}
	for _, p := range parseEnvPairs(it.EnvText) {
		if p.Value == "" || secrets.ContainsReference(p.Value) || !s.d.Env.SecretLooking(p.Key, p.Value) {
			continue
		}
		name := s.d.Env.VaultName(it.Name, p.Key)
		if chk, err := s.d.Env.CheckVaultName(ctx, it.TargetEnvironmentID, it.Name, name); err == nil && chk.Exists {
			name = strings.TrimRight(name[:min(len(name), 55)], "_") + "_IMPORTED"
		}
		rows = append(rows, VaultRow{Key: p.Key, Name: name})
	}
	return rows
}

// findings recomputes everything the review shows about an item from its current choices.
func (s *Service) findings(ctx context.Context, it *storedItem) []Finding {
	out := append([]Finding{}, it.Notes...)
	if it.Meta.SkipReason != "" {
		out = append(out, Finding{Code: it.Meta.SkipReason, Severity: SeverityBlocking, Detail: it.Meta.StackType})
		return out
	}
	if it.Kind == KindRegistry {
		return append(out, s.registryFindings(ctx, it)...)
	}
	if it.TargetEnvironmentID == "" {
		out = append(out, Finding{Code: "no_target_environment", Severity: SeverityBlocking})
	}
	if isPluginStack(it) {
		if !stackNamePattern.MatchString(it.Name) {
			out = append(out, Finding{Code: "invalid_name", Severity: SeverityBlocking, Detail: it.Name})
		}
		return append(out, s.pluginFindings(it)...)
	}
	if !stackNamePattern.MatchString(it.Name) {
		out = append(out, Finding{Code: "invalid_name", Severity: SeverityBlocking, Detail: it.Name})
	} else if s.d.Env != nil {
		if envID, found, err := s.d.Env.ManagedStackEnvironment(ctx, it.Name); err == nil && found {
			out = append(out, Finding{Code: "name_collision", Severity: SeverityBlocking, Detail: envID})
		}
	}
	out = append(out, analyzeCompose(it.ComposeText, analyzeInput{OriginalDir: it.Meta.OriginalDir, Project: it.OriginalName, Name: it.Name}).Findings...)
	if it.Choices.GitMode == GitGitOps {
		out = append(out, s.gitOpsFindings(it)...)
	}
	for _, m := range it.Meta.Mounts {
		switch it.Choices.Mounts[m.ID] {
		case MountKeep:
			if !m.KeepAllowed {
				out = append(out, Finding{Code: "keep_not_allowed", Severity: SeverityBlocking, Service: m.Service, Detail: m.Source})
			}
		case MountCopy:
			if reason := s.copyBlocked(ctx, it, m); reason != "" {
				out = append(out, Finding{Code: reason, Severity: SeverityBlocking, Service: m.Service, Detail: m.Source})
			} else if m.InUse > 0 {
				out = append(out, Finding{Code: "copy_needs_stop", Severity: SeverityWarning, Service: m.Service, Detail: m.Source})
			}
		}
	}
	return out
}

// gitOpsFindings are the blockers of the GitOps choice: no creator on this host, no Git source on
// the stack, a ref that is not a branch, or a login whose password the source did not carry.
func (s *Service) gitOpsFindings(it *storedItem) []Finding {
	g := it.Meta.Git
	switch {
	case s.d.GitOps == nil:
		return []Finding{{Code: "gitops_unavailable", Severity: SeverityBlocking}}
	case g == nil || g.URL == "":
		return []Finding{{Code: "gitops_no_source", Severity: SeverityBlocking}}
	}
	var out []Finding
	if _, ok := branchOf(g.Branch); !ok {
		out = append(out, Finding{Code: "gitops_ref_not_branch", Severity: SeverityBlocking, Detail: g.Branch})
	}
	if g.HasCredentials && it.Secret == "" {
		out = append(out, Finding{Code: "git_password_needed", Severity: SeverityBlocking})
	}
	return out
}

// branchOf reads a Portainer ReferenceName as a branch name: refs/heads/x is x, a bare name is
// itself, empty means the default, and a tag or other ref is refused.
func branchOf(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if b, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
		return b, b != ""
	}
	if strings.HasPrefix(ref, "refs/") {
		return "", false
	}
	return ref, true
}

// registryFindings are a registry's blockers: no registry module, a taken name, or no password.
func (s *Service) registryFindings(ctx context.Context, it *storedItem) []Finding {
	var out []Finding
	if s.d.Registries == nil {
		return append(out, Finding{Code: "registries_unavailable", Severity: SeverityBlocking})
	}
	if exists, err := s.d.Registries.Exists(ctx, it.Name); err == nil && exists {
		out = append(out, Finding{Code: "registry_exists", Severity: SeverityBlocking, Detail: it.Name})
	}
	if it.Meta.Registry != nil && it.Meta.Registry.NeedsPassword && it.Secret == "" {
		out = append(out, Finding{Code: "needs_password", Severity: SeverityBlocking})
	}
	return out
}

// copyBlocked says why a mount's data cannot be copied: the original folder is unknown or lies
// outside the stack folder, the stack moves to another environment, or no data root is set there.
func (s *Service) copyBlocked(ctx context.Context, it *storedItem, m BindMount) string {
	sourceEnv := it.sourceEnv
	switch {
	case m.HostPath == "":
		return "copy_no_original"
	case strings.HasPrefix(path.Clean(m.Source), ".."):
		return "copy_outside_folder"
	case sourceEnv == "" || sourceEnv != it.TargetEnvironmentID:
		return "copy_other_environment"
	}
	root, err := dr.RootOf(ctx, s.d.DataRoot, it.TargetEnvironmentID)
	if err != nil || !root.Set {
		return "copy_no_data_root"
	}
	return ""
}

// itemState is the chip the review table shows.
func itemState(it storedItem) string {
	switch {
	case it.Decision == DecisionApplied:
		return StateApplied
	case it.Decision == DecisionSkipped:
		return StateSkipped
	case it.LastError != "":
		return StateFailed
	}
	state := StateReady
	for _, f := range it.Findings {
		if f.Severity == SeverityBlocking {
			return StateBlocked
		}
		if f.Severity == SeverityWarning {
			state = StateWarning
		}
	}
	return state
}

// List returns the caller's sessions, newest first. Only the sessions pinned to an environment where the caller holds imports.manage are listed; a
// Portainer session, read from no environment, needs the global grant.
func (s *Service) List(ctx context.Context, userID string) ([]Session, error) {
	all, err := s.d.Store.listSessions(ctx)
	if err != nil {
		return nil, err
	}
	out := []Session{}
	allowed := map[string]bool{}
	for _, sess := range all {
		ok, seen := allowed[sess.SourceEnvironmentID]
		if !seen {
			if ok, err = s.can(ctx, userID, sess.SourceEnvironmentID, PermImportsManage); err != nil {
				return nil, err
			}
			allowed[sess.SourceEnvironmentID] = ok
		}
		if ok {
			out = append(out, sess)
		}
	}
	return out, nil
}

// sessionFor loads a session for a caller who holds imports.manage on the environment it is
// pinned to; any other caller gets ErrSessionNotFound, so a session's existence is not leaked.
func (s *Service) sessionFor(ctx context.Context, userID, id string) (Session, error) {
	sess, err := s.d.Store.session(ctx, id)
	if err != nil {
		return sess, err
	}
	ok, err := s.can(ctx, userID, sess.SourceEnvironmentID, PermImportsManage)
	if err != nil {
		return sess, err
	}
	if !ok {
		return Session{}, ErrSessionNotFound
	}
	return sess, nil
}

// Get returns a session with its items as the caller may see them: credential-looking env values
// masked, registry passwords never, and the vault toggles only where the caller may vault.
func (s *Service) Get(ctx context.Context, userID, id string, lang i18n.Lang) (*SessionDetail, error) {
	sess, err := s.sessionFor(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	items, err := s.d.Store.items(ctx, id)
	if err != nil {
		return nil, err
	}
	out := &SessionDetail{Session: sess, Items: make([]Item, 0, len(items))}
	out.ItemCount = len(items)
	allowed := map[string]bool{}
	for _, it := range items {
		view := it.Item
		view.State = itemState(it)
		view.Compose = it.ComposeText
		view.Overrides = it.Overrides
		view.HasPassword = it.Secret != ""
		view.GitOpsAvailable = s.d.GitOps != nil && !isPluginStack(&it)
		view.Providers = []ImportProvider{}
		if view.LastError != "" {
			view.LastErrorMessage = i18n.T(lang, i18n.MsgCode(view.LastError))
		}
		if view.ResultSecrets == nil {
			view.ResultSecrets = []string{}
		}
		if it.Kind == KindStack {
			env := it.TargetEnvironmentID
			ok, seen := allowed[env]
			if !seen {
				if ok, err = s.vaultAllowed(ctx, userID, env); err != nil {
					return nil, err
				}
				allowed[env] = ok
			}
			view.VaultAllowed = ok && !isPluginStack(&it)
			view.Env = s.envRows(ctx, it)
			if isPluginStack(&it) {
				if view.Providers, err = s.providerViews(ctx, userID, &it); err != nil {
					return nil, err
				}
			}
		} else {
			view.Env = []EnvRow{}
		}
		out.Items = append(out.Items, view)
	}
	return out, nil
}

// envRows renders staged env text for the review; a credential-looking value is never returned.
func (s *Service) envRows(ctx context.Context, it storedItem) []EnvRow {
	shared := map[string]bool{}
	for _, k := range it.Meta.GlobalEnvKeys {
		shared[k] = true
	}
	rows := []EnvRow{}
	for _, p := range parseEnvPairs(it.EnvText) {
		row := EnvRow{Key: p.Key, Line: p.Line, Status: "new", Value: p.Value, Empty: p.Value == "",
			Reference: secrets.ContainsReference(p.Value), Shared: shared[p.Key]}
		if s.d.Env != nil {
			row.SuggestedName = s.d.Env.VaultName(it.Name, p.Key)
			if s.d.Env.SecretLooking(p.Key, p.Value) {
				row.Secret, row.Masked, row.Value = true, true, ""
				if chk, err := s.d.Env.CheckVaultName(ctx, it.TargetEnvironmentID, it.Name, row.SuggestedName); err == nil {
					row.VaultExists, row.VaultExistsLinkable = chk.Exists, chk.Linkable
				}
			}
		} else {
			row.Secret, row.Masked, row.Value = true, true, ""
		}
		rows = append(rows, row)
	}
	return rows
}

// openSession returns a session that can still be reviewed or applied.
func (s *Service) openSession(ctx context.Context, userID, id string) (Session, error) {
	sess, err := s.sessionFor(ctx, userID, id)
	if err != nil {
		return sess, err
	}
	if sess.Status != StatusStaged {
		return sess, ErrSessionClosed
	}
	return sess, nil
}

// UpdateItem applies one review change and recomputes the item's findings.
func (s *Service) UpdateItem(ctx context.Context, userID, sessionID, itemID string, upd ItemUpdate) error {
	sess, err := s.openSession(ctx, userID, sessionID)
	if err != nil {
		return err
	}
	it, err := s.d.Store.item(ctx, sessionID, itemID)
	if err != nil {
		return err
	}
	it.sourceEnv = sess.SourceEnvironmentID
	if it.Decision == DecisionApplied {
		return ErrSessionClosed
	}
	if err := s.applyUpdate(ctx, userID, &it, upd); err != nil {
		return err
	}
	it.Findings = s.findings(ctx, &it)
	return s.d.Store.saveReview(ctx, it)
}

// applyUpdate validates and writes each field of an update into the item.
func (s *Service) applyUpdate(ctx context.Context, userID string, it *storedItem, upd ItemUpdate) error {
	if upd.Decision != nil {
		if *upd.Decision != DecisionApproved && *upd.Decision != DecisionSkipped {
			return fmt.Errorf("%w: decision", ErrInvalidChoice)
		}
		if *upd.Decision == DecisionApproved && it.Meta.SkipReason != "" {
			return fmt.Errorf("%w: this item cannot be imported", ErrInvalidChoice)
		}
		it.Decision = *upd.Decision
	}
	if upd.TargetEnvironmentID != nil && it.Kind == KindStack {
		env := strings.TrimSpace(*upd.TargetEnvironmentID)
		if env != "" {
			ok, err := s.can(ctx, userID, env, PermImportsManage)
			if err != nil {
				return err
			}
			if !ok {
				return ErrForbidden
			}
		}
		it.TargetEnvironmentID = env
	}
	if upd.Name != nil {
		name := strings.TrimSpace(*upd.Name)
		if !stackNamePattern.MatchString(name) && it.Kind == KindStack {
			return fmt.Errorf("%w: name", ErrInvalidChoice)
		}
		if name == "" {
			return fmt.Errorf("%w: name", ErrInvalidChoice)
		}
		it.Name = name
	}
	if err := s.applyPluginChoices(it, upd); err != nil {
		return err
	}
	if upd.Vault != nil {
		if len(*upd.Vault) > 0 && isPluginStack(it) {
			return fmt.Errorf("%w: a Swarm or Kubernetes stack keeps its env in the plugin, not the vault", ErrInvalidChoice)
		}
		if err := checkVaultRows(it.EnvText, *upd.Vault); err != nil {
			return err
		}
		it.Choices.Vault = *upd.Vault
	}
	for id, choice := range upd.Mounts {
		known := false
		for _, m := range it.Meta.Mounts {
			if m.ID == id {
				known = true
			}
		}
		if !known || (choice != MountKeep && choice != MountCopy && choice != MountFresh) {
			return fmt.Errorf("%w: mount %s", ErrInvalidChoice, id)
		}
		if it.Choices.Mounts == nil {
			it.Choices.Mounts = map[string]string{}
		}
		it.Choices.Mounts[id] = choice
	}
	if upd.GitMode != nil {
		if *upd.GitMode != GitPlain && *upd.GitMode != GitGitOps {
			return fmt.Errorf("%w: git mode", ErrInvalidChoice)
		}
		if *upd.GitMode == GitGitOps && isPluginStack(it) {
			return fmt.Errorf("%w: a GitOps source is for compose stacks", ErrInvalidChoice)
		}
		it.Choices.GitMode = *upd.GitMode
	}
	if upd.GitPassword != nil {
		if it.Kind != KindStack || it.Meta.Git == nil {
			return fmt.Errorf("%w: git password", ErrInvalidChoice)
		}
		it.Secret = *upd.GitPassword
	}
	if upd.RegistryPassword != nil {
		if it.Kind != KindRegistry {
			return fmt.Errorf("%w: password", ErrInvalidChoice)
		}
		it.Secret = *upd.RegistryPassword
	}
	for i := range it.Meta.Mounts {
		m := &it.Meta.Mounts[i]
		m.Choice = it.Choices.Mounts[m.ID]
		m.CopyBlocked = s.copyBlocked(ctx, it, *m)
		m.CopyAllowed = m.CopyBlocked == ""
	}
	return nil
}

// checkVaultRows refuses a vault row for a key the env does not set, a bad name or a repeat.
func checkVaultRows(envText string, rows []VaultRow) error {
	values := map[string]string{}
	for _, p := range parseEnvPairs(envText) {
		values[p.Key] = p.Value
	}
	seenKey, seenName := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		v, ok := values[r.Key]
		if !ok || seenKey[r.Key] || seenName[r.Name] || secrets.ValidateName(r.Name) != nil || (!r.Link && v == "") {
			return fmt.Errorf("%w: vault row %s", ErrInvalidChoice, r.Key)
		}
		seenKey[r.Key], seenName[r.Name] = true, true
	}
	return nil
}

// Discard closes a staged session and purges its staged files and credentials.
func (s *Service) Discard(ctx context.Context, userID, id string) (Session, error) {
	sess, err := s.sessionFor(ctx, userID, id)
	if err != nil {
		return sess, err
	}
	if err := s.d.Store.setStatus(ctx, id, StatusDiscarded); err != nil {
		return sess, err
	}
	return sess, nil
}

// Apply creates every approved item. Each stack is all-or-nothing: it is created stopped, its env
// goes through the stacks module's .env import (which rolls its vault rows back on failure), its
// data is copied when asked, and any failure discards the stack again. Nothing is started.
func (s *Service) Apply(ctx context.Context, userID, id string, req ApplyRequest, lang i18n.Lang) (*ApplyResult, error) {
	sess, err := s.openSession(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	items, err := s.d.Store.items(ctx, id)
	if err != nil {
		return nil, err
	}
	only := map[string]bool{}
	for _, x := range req.Items {
		only[x] = true
	}
	out := &ApplyResult{Results: []ApplyItemResult{}}
	remaining := 0
	for _, it := range items {
		if it.Decision != DecisionApproved {
			continue
		}
		if len(only) > 0 && !only[it.ID] && !only[it.Name] {
			remaining++
			continue
		}
		res := s.applyItem(ctx, userID, sess, it)
		if res.Code != "" {
			res.Message = i18n.T(lang, i18n.MsgCode(res.Code))
			remaining++
		}
		out.Results = append(out.Results, res)
	}
	if remaining == 0 {
		if err := s.d.Store.setStatus(ctx, id, StatusApplied); err != nil {
			return out, err
		}
	}
	return out, nil
}

// applyItem applies one item and records the outcome on it.
func (s *Service) applyItem(ctx context.Context, userID string, sess Session, it storedItem) ApplyItemResult {
	res := ApplyItemResult{ItemID: it.ID, Name: it.Name, Kind: it.Kind, Secrets: []string{}}
	it.sourceEnv = sess.SourceEnvironmentID
	it.Findings = s.findings(ctx, &it)
	fail := func(code i18n.MsgCode, err error) ApplyItemResult {
		res.Code = string(code)
		if err != nil {
			res.Detail = response.Detail(err, i18n.T(i18n.EN, code))
			s.d.Log.Error("import item failed", "session", sess.ID, "item", it.ID, "kind", it.Kind, "error", err)
		}
		if rerr := s.d.Store.recordResult(ctx, it, false, res.Code, res.Detail); rerr != nil {
			s.d.Log.Error("recording an import failure failed", "item", it.ID, "error", rerr)
		}
		return res
	}
	if itemState(storedItem{Item: Item{Decision: DecisionApproved, Findings: it.Findings}}) == StateBlocked {
		return fail(ErrImporterItemBlocked, nil)
	}
	var err error
	switch it.Kind {
	case KindRegistry:
		var code i18n.MsgCode
		code, err = s.applyRegistry(ctx, userID, &it)
		if err != nil || code != "" {
			return fail(code, err)
		}
	default:
		apply := s.applyStack
		if isPluginStack(&it) {
			apply = s.applyPluginStack
		}
		var code i18n.MsgCode
		code, err = apply(ctx, userID, sess, &it)
		if err != nil || code != "" {
			return fail(code, err)
		}
	}
	res.OK, res.Stack, res.Secrets, res.GitRepo = true, it.ResultStack, it.ResultSecrets, it.resultGitRepo
	if isPluginStack(&it) {
		res.Provider = it.Choices.Provider
	}
	if rerr := s.d.Store.recordResult(ctx, it, true, "", ""); rerr != nil {
		s.d.Log.Error("recording an import result failed", "item", it.ID, "error", rerr)
	}
	return res
}

// applyRegistry re-checks registry.manage and secrets.manage, then creates the registry with its
// password in the vault.
func (s *Service) applyRegistry(ctx context.Context, userID string, it *storedItem) (i18n.MsgCode, error) {
	if s.d.Registries == nil {
		return ErrImporterRegistryFailed, errors.New("the registry module is not loaded")
	}
	for _, perm := range []rbac.Permission{permRegistryManage, rbac.PermSecretsManage} {
		ok, err := s.can(ctx, userID, "", perm)
		if err != nil {
			return ErrImporterApplyFailed, err
		}
		if !ok {
			return ErrImporterItemForbidden, nil
		}
	}
	reg := it.Meta.Registry
	if reg == nil {
		return ErrImporterRegistryFailed, errors.New("no registry data staged")
	}
	secretName := registrySecretName(it.Name)
	created, err := s.d.Registries.CreateWithVaultPassword(ctx, userID, regc.Import{Name: it.Name, URL: reg.URL, Username: reg.Username,
		Password: it.Secret, SecretName: secretName})
	if errors.Is(err, regc.ErrExists) {
		return ErrImporterRegistryExists, nil
	}
	if err != nil {
		return ErrImporterRegistryFailed, err
	}
	it.ResultStack = created.ID
	it.ResultSecrets = []string{}
	if created.SecretID != "" {
		it.ResultSecrets = append(it.ResultSecrets, secretName)
	}
	return "", nil
}

var registryNameUnsafe = regexp.MustCompile(`[^A-Z0-9_]+`)

// registrySecretName is REGISTRY_<NAME>_PASSWORD in the vault's name grammar.
func registrySecretName(name string) string {
	n := strings.Trim(registryNameUnsafe.ReplaceAllString(strings.ToUpper(name), "_"), "_")
	if n == "" {
		n = "IMPORTED"
	}
	if len(n) > 46 {
		n = n[:46]
	}
	return "REGISTRY_" + strings.TrimRight(n, "_") + "_PASSWORD"
}

// applyStack re-checks the keys, creates the stack stopped, imports its env and copies its data.
func (s *Service) applyStack(ctx context.Context, userID string, sess Session, it *storedItem) (i18n.MsgCode, error) {
	env := it.TargetEnvironmentID
	ok, err := s.can(ctx, userID, env, rbac.PermStacksManage)
	if err != nil {
		return ErrImporterApplyFailed, err
	}
	if !ok {
		return ErrImporterItemForbidden, nil
	}
	vault, err := s.vaultAllowed(ctx, userID, env)
	if err != nil {
		return ErrImporterApplyFailed, err
	}
	if len(it.Choices.Vault) > 0 && !vault {
		return ErrImporterVaultForbidden, nil
	}
	if it.Choices.GitMode == GitGitOps {
		if code, err := s.checkGitOpsAllowed(ctx, userID, it); code != "" || err != nil {
			return code, err
		}
	}
	var copies []BindMount
	for _, m := range it.Meta.Mounts {
		if it.Choices.Mounts[m.ID] == MountCopy {
			copies = append(copies, m)
		}
	}
	if len(copies) > 0 {
		if code, err := s.checkStopped(ctx, sess.SourceEnvironmentID, it.OriginalName); code != "" || err != nil {
			return code, err
		}
	}
	compose, err := rewriteBinds(it.ComposeText, it.Meta.OriginalDir, it.Meta.Mounts, it.Choices.Mounts)
	if err != nil {
		return ErrImporterStackCreateFailed, err
	}
	if err := s.d.Deployer.Create(ctx, stacksc.StackCreate{Name: it.Name, Compose: compose, EnvironmentID: env,
		Description: describeOrigin(sess, *it)}); err != nil {
		return ErrImporterStackCreateFailed, err
	}
	discard := func() {
		if derr := s.d.Deployer.Discard(context.WithoutCancel(ctx), it.Name); derr != nil {
			s.d.Log.Error("discarding an imported stack after a failure failed", "stack", it.Name, "error", derr)
		}
	}
	// The copy runs before the env import, so a failed copy never leaves vault secrets behind:
	// the env import is the last step and rolls its own secrets back.
	for _, m := range copies {
		if err := s.copyMount(ctx, env, it.Name, m); err != nil {
			discard()
			return ErrImporterCopyFailed, err
		}
	}
	it.ResultSecrets = []string{}
	// The Git source goes before the env import: that import is the last step that can fail and
	// rolls its own vault rows back, so a failure after the link also takes the link away.
	var linked *gitc.Linked
	if it.Choices.GitMode == GitGitOps {
		l, err := s.linkGitOps(ctx, userID, it)
		if err != nil {
			discard()
			return ErrImporterGitOpsFailed, err
		}
		linked = l
		it.resultGitRepo = l.RepoID
		if l.SecretID != "" {
			it.ResultSecrets = append(it.ResultSecrets, gitSecretName(it.Name))
		}
	}
	if strings.TrimSpace(it.EnvText) != "" {
		rows := make([]stacksc.EnvImportVaultRow, 0, len(it.Choices.Vault))
		for _, v := range it.Choices.Vault {
			rows = append(rows, stacksc.EnvImportVaultRow{Key: v.Key, Name: v.Name, Link: v.Link})
		}
		authz := stacksc.EnvImportAuth{Vault: vault, Use: func(c context.Context, e string) (bool, error) {
			return s.can(c, userID, e, permSecretsUse)
		}}
		res, err := s.d.Env.ImportEnv(ctx, userID, it.Name, stacksc.EnvImport{Text: it.EnvText, Mode: "merge", VaultScope: "stack", Vault: rows}, authz)
		if err != nil {
			if linked != nil {
				if rerr := s.d.GitOps.RemoveStackSource(context.WithoutCancel(ctx), it.Name, *linked); rerr != nil {
					s.d.Log.Error("removing the Git source after a failed env import failed", "stack", it.Name, "repo", linked.RepoID, "error", rerr)
				}
				it.resultGitRepo = ""
			}
			discard()
			return ErrImporterEnvImportFailed, err
		}
		it.ResultSecrets = append(append(it.ResultSecrets, res.Vaulted...), res.Linked...)
	}
	it.ResultStack = it.Name
	return "", nil
}

// checkGitOpsAllowed re-checks the keys a GitOps source needs before anything is created: the
// repository and the pipeline module's manage keys, and the vault's when a login is stored.
func (s *Service) checkGitOpsAllowed(ctx context.Context, userID string, it *storedItem) (i18n.MsgCode, error) {
	perms := []rbac.Permission{permGitManage, permGitopsManage}
	if it.Secret != "" {
		perms = append(perms, rbac.PermSecretsManage, rbac.PermSecretsManageGlobal)
	}
	for _, perm := range perms {
		ok, err := s.can(ctx, userID, "", perm)
		if err != nil {
			return ErrImporterApplyFailed, err
		}
		if !ok {
			return ErrImporterItemForbidden, nil
		}
	}
	return "", nil
}

// linkGitOps creates the repository, its vault login and the stack's Git source through the
// gitops contract; the stack already exists, stopped.
func (s *Service) linkGitOps(ctx context.Context, userID string, it *storedItem) (*gitc.Linked, error) {
	if s.d.GitOps == nil {
		return nil, errors.New("the gitops module is not loaded")
	}
	g := it.Meta.Git
	if g == nil {
		return nil, errors.New("no Git source staged")
	}
	branch, _ := branchOf(g.Branch)
	in := gitc.StackSource{StackName: it.Name, RepoName: it.Name + " (imported)", URL: g.URL, Branch: branch, ComposePath: g.Path}
	if it.Secret != "" {
		in.Username, in.Password, in.SecretName = g.Username, it.Secret, gitSecretName(it.Name)
	}
	linked, err := s.d.GitOps.CreateStackSource(ctx, userID, in)
	if err != nil {
		return nil, err
	}
	return linked, nil
}

var gitNameUnsafe = regexp.MustCompile(`[^A-Z0-9_]+`)

// gitSecretName is GIT_<NAME>_CREDENTIAL in the vault's name grammar.
func gitSecretName(name string) string {
	n := strings.Trim(gitNameUnsafe.ReplaceAllString(strings.ToUpper(name), "_"), "_")
	if n == "" {
		n = "IMPORTED"
	}
	if len(n) > 44 {
		n = n[:44]
	}
	return "GIT_" + strings.TrimRight(n, "_") + "_CREDENTIAL"
}

// checkStopped refuses a copy while the old project still runs containers: copying live data
// gives a torn copy.
func (s *Service) checkStopped(ctx context.Context, envID, project string) (i18n.MsgCode, error) {
	if s.d.Docker == nil {
		return ErrImporterCopyFailed, errors.New("no Docker access for the copy")
	}
	d, err := s.d.Docker(ctx, envID)
	if err != nil {
		return ErrImporterCopyFailed, err
	}
	usage, err := projectUsage(ctx, d)
	if err != nil {
		return ErrImporterCopyFailed, err
	}
	if usage[project] > 0 {
		return ErrImporterCopyNeedsStop, nil
	}
	return "", nil
}

// copyMount copies one relative bind's folder into the new stack's data folder.
func (s *Service) copyMount(ctx context.Context, envID, stack string, m BindMount) error {
	if s.d.Copier == nil {
		return errors.New("no copier configured")
	}
	src, err := checkHostPath(m.HostPath)
	if err != nil {
		return err
	}
	dir, err := s.d.Env.DataDir(ctx, stack)
	if err != nil {
		return err
	}
	if dir == "" {
		return errors.New("the stack has no data folder")
	}
	rel := path.Clean(m.Source)
	if strings.HasPrefix(rel, "..") {
		return fmt.Errorf("%w: %s lies outside the stack folder", ErrPathRefused, m.Source)
	}
	return s.d.Copier.Copy(ctx, envID, src, dir, rel)
}

// describeOrigin is the stack description that records where an imported stack came from.
func describeOrigin(sess Session, it storedItem) string {
	desc := fmt.Sprintf("Imported from %s (%s), stack %s", sess.SourceKind, sess.SourceLabel, it.OriginalName)
	if g := it.Meta.Git; g != nil {
		desc += fmt.Sprintf("; Git %s, ref %s, file %s", g.URL, g.Branch, g.Path)
	}
	return desc
}

// Purge deletes every session not updated for 24 hours; it runs on the leader only.
func (s *Service) Purge(ctx context.Context) {
	n, err := s.d.Store.purgeOlderThan(ctx, time.Now().Add(-sessionLifetime))
	if err != nil {
		s.d.Log.Error("purging old import sessions failed", "error", err)
		return
	}
	if n > 0 {
		s.d.Log.Info("purged old import sessions", "count", n)
	}
}
