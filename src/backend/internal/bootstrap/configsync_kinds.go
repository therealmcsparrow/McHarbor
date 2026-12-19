// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/envredact"
	corenotify "github.com/therealmcsparrow/mcharbor/core/notify"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/modules/alerts"
	"github.com/therealmcsparrow/mcharbor/modules/communications"
	"github.com/therealmcsparrow/mcharbor/modules/configsync"
	"github.com/therealmcsparrow/mcharbor/modules/environments"
	"github.com/therealmcsparrow/mcharbor/modules/git"
	"github.com/therealmcsparrow/mcharbor/modules/roles"
	"github.com/therealmcsparrow/mcharbor/modules/stacks"
	"github.com/therealmcsparrow/mcharbor/modules/updates"
	"github.com/therealmcsparrow/mcharbor/modules/workflows"
)

// ConfigSyncDeps are the owning modules' services the config-sync kinds adapt.
type ConfigSyncDeps struct {
	Updates      *updates.Service
	Alerts       *alerts.Service
	Roles        *roles.Service
	Stacks       *stacks.Service
	Environments *environments.Service
	Channels     *communications.Service
	// Workflows and Policies are optional: a nil one leaves its kind out.
	Workflows   workflowStore
	Policies    configsync.PolicyStore
	PolicyFacts configsync.PolicyFacts
	Secrets     secretExistence
	// Pinned are McHarbor's own key values, withheld from a compose export
	// whatever variable they were copied into.
	Pinned []string
}

// NewConfigSyncKinds builds the kinds in plan and apply order: environments
// (export only), roles, ABAC policies, update policies, alert rules, stacks,
// workflows. Access rules come first so nothing after them runs ungoverned.
//
// The kinds stay here, not in their provider modules, because each is written against
// the configsync engine's types and two of them (alert rules, stacks) name environments
// and channels too: moving them needs the engine's Kind surface as a contract whose only
// consumers are configsync and the GitOps backup below, which reuses the Stack kind.
func NewConfigSyncKinds(d ConfigSyncDeps) []configsync.Kind {
	names := nameIndex{envs: d.Environments, channels: d.Channels}
	kinds := []configsync.Kind{
		environmentKind{envs: d.Environments},
		roleKind{svc: d.Roles},
	}
	if d.Policies != nil && d.PolicyFacts != nil {
		kinds = append(kinds, configsync.NewABACPolicyKind(d.Policies, d.PolicyFacts))
	}
	kinds = append(kinds,
		policyKind{svc: d.Updates},
		alertKind{svc: d.Alerts, names: names},
		stackKind{svc: d.Stacks, names: names, pinned: d.Pinned},
	)
	if d.Workflows != nil {
		kinds = append(kinds, workflowKind{svc: d.Workflows, secrets: d.Secrets})
	}
	return kinds
}

// ConfigSyncSetup builds the configuration-as-code wiring over the owning modules'
// services. stackSvc is the one stacks.Mount returned, so the secret resolver and
// pinned values it was mounted with apply to an import too, and its deploys fire the stack
// deploy events and hooks. It is required: a second service built here would not.
func ConfigSyncSetup(app *router.AppDeps, alertsSvc *alerts.Service, stackSvc *stacks.Service) configsync.Setup {
	var extra []string
	if app.BackupCrypto != nil {
		extra = append(extra, app.BackupCrypto.KeyMaterialBase64())
	}
	envSvc := environments.NewService(app.DB, app.DockerPool, app.AgentPool, app.Encryption)
	vault := configsync.NewVaultSecrets(app.DB)
	// An imported workflow's node references are checked against the importer's secrets.use.
	workflowSvc := workflows.NewService(app.DB, app.DockerPool, app.Logger, app.Encryption,
		corenotify.NewDispatcher(app.DB, app.Encryption, secrets.NewChannelLinkResolver(app.DB, app.Encryption)), app.Config.DataDir, app.BackupCrypto)
	if app.RBACService != nil {
		workflowSvc.SetSecretAuthorizer(app.RBACService.DenyAware())
	}
	return configsync.Setup{Options: configsync.Options{
		Environments: envSvc,
		Secrets:      vault,
		Git:          configsync.NewGitReader(git.NewService(app.DB, app.Encryption)),
	}, Kinds: NewConfigSyncKinds(ConfigSyncDeps{
		Updates:      updates.NewService(app.DB),
		Alerts:       alertsSvc,
		Roles:        roles.NewService(app.DB),
		Stacks:       stackSvc,
		Environments: envSvc,
		Channels:     communications.NewService(app.DB, app.Encryption),
		Workflows:    workflowSvc,
		Policies:     rbac.NewPolicyService(app.DB),
		PolicyFacts:  configsync.NewSQLPolicyFacts(app.DB),
		Secrets:      vault,
		Pinned:       envredact.PinnedFromConfig(app.Config, extra...),
	})}
}

// idPrefix names an object that has no name (a deleted channel still on a
// rule), so the export stays faithful and re-imports as no change.
const idPrefix = "id:"

// nameIndex maps environment and channel names to ids and back. Files carry
// names because ids differ between the instance that exported and the importer.
type nameIndex struct {
	envs     *environments.Service
	channels *communications.Service
}

type names struct {
	byName map[string][]string
	byID   map[string]string
}

func (n names) name(id string) string {
	if v, ok := n.byID[id]; ok {
		return v
	}
	return idPrefix + id
}

// id resolves a name, or the id: form. ok is false for an unknown or ambiguous name.
func (n names) id(name string) (string, bool) {
	if strings.HasPrefix(name, idPrefix) {
		return strings.TrimPrefix(name, idPrefix), true
	}
	ids := n.byName[name]
	if len(ids) != 1 {
		return "", false
	}
	return ids[0], true
}

func (x nameIndex) environments(ctx context.Context) (names, error) {
	out := names{byName: map[string][]string{}, byID: map[string]string{}}
	if x.envs == nil {
		return out, nil
	}
	list, err := x.envs.ListContext(ctx)
	if err != nil {
		return out, fmt.Errorf("listing environments: %w", err)
	}
	for _, e := range list {
		out.byID[e.ID] = e.Name
		out.byName[e.Name] = append(out.byName[e.Name], e.ID)
	}
	return out, nil
}

func (x nameIndex) channelNames(ctx context.Context) (names, error) {
	out := names{byName: map[string][]string{}, byID: map[string]string{}}
	if x.channels == nil {
		return out, nil
	}
	list, err := x.channels.List(ctx)
	if err != nil {
		return out, fmt.Errorf("listing communication channels: %w", err)
	}
	for _, c := range list {
		out.byID[c.ID] = c.Name
		out.byName[c.Name] = append(out.byName[c.Name], c.ID)
	}
	return out, nil
}

// boolOr reads an optional flag, so a file that leaves a switch out gets the
// same default the form would.
func boolOr(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

func ptr[T any](v T) *T { return &v }

// sortedUnique trims, drops empties and duplicates, and sorts.
func sortedUnique(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// environmentKind exports environments with the connection redacted
// (security-patterns rule 9). It never imports: a connection is credentials.
type environmentKind struct{ envs *environments.Service }

// environmentSpec is what an environment exports: its type and its settings,
// never its socket path, host, port, TLS material, SSH details or agent token.
type environmentSpec struct {
	ConnectionType                      string `json:"connectionType"`
	Connection                          string `json:"connection"`
	IsDefault                           bool   `json:"isDefault"`
	Timezone                            string `json:"timezone"`
	ScheduledUpdateCheckEnabled         bool   `json:"scheduledUpdateCheckEnabled"`
	AutomaticImagePruningEnabled        bool   `json:"automaticImagePruningEnabled"`
	TrackContainerEventsEnabled         bool   `json:"trackContainerEventsEnabled"`
	CollectContainerMetricsEnabled      bool   `json:"collectContainerMetricsEnabled"`
	HighlightContainerChangesEnabled    bool   `json:"highlightContainerChangesEnabled"`
	DockerDiskUsageNotificationsEnabled bool   `json:"dockerDiskUsageNotificationsEnabled"`
	DockerDiskUsageThresholdPercent     int    `json:"dockerDiskUsageThresholdPercent"`
	LogRetentionDays                    int    `json:"logRetentionDays"`
	MetricRetentionHours                int    `json:"metricRetentionHours"`
	AutoUpdateEnabled                   bool   `json:"autoUpdateEnabled"`
	AutoUpdateWindowStart               string `json:"autoUpdateWindowStart"`
	AutoUpdateWindowEnd                 string `json:"autoUpdateWindowEnd"`
	AutoUpdateDays                      string `json:"autoUpdateDays"`
}

func (environmentKind) Name() string        { return "Environment" }
func (environmentKind) Dir() string         { return "environments" }
func (environmentKind) AuditEntity() string { return "environment" }
func (environmentKind) ExportOnly() bool    { return true }
func (environmentKind) Permissions() configsync.Permissions {
	return configsync.Permissions{View: rbac.PermEnvironmentsView, Manage: rbac.PermEnvironmentsManage, Delete: rbac.PermEnvironmentsManage}
}

func (k environmentKind) Current(ctx context.Context) ([]configsync.Resource, error) {
	list, err := k.envs.ListContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing environments: %w", err)
	}
	out := make([]configsync.Resource, 0, len(list))
	for _, e := range list {
		spec, err := configsync.SpecFrom(environmentSpec{
			ConnectionType: e.ConnectionType, Connection: "redacted", IsDefault: e.IsDefault, Timezone: e.Timezone,
			ScheduledUpdateCheckEnabled: e.ScheduledUpdateCheckEnabled, AutomaticImagePruningEnabled: e.AutomaticImagePruningEnabled,
			TrackContainerEventsEnabled: e.TrackContainerEventsEnabled, CollectContainerMetricsEnabled: e.CollectContainerMetricsEnabled,
			HighlightContainerChangesEnabled:    e.HighlightContainerChangesEnabled,
			DockerDiskUsageNotificationsEnabled: e.DockerDiskUsageNotificationsEnabled,
			DockerDiskUsageThresholdPercent:     e.DockerDiskUsageThresholdPercent,
			LogRetentionDays:                    e.LogRetentionDays, MetricRetentionHours: e.MetricRetentionHours,
			AutoUpdateEnabled: e.AutoUpdateEnabled, AutoUpdateWindowStart: e.AutoUpdateWindowStart,
			AutoUpdateWindowEnd: e.AutoUpdateWindowEnd, AutoUpdateDays: e.AutoUpdateDays,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, configsync.Resource{ID: e.ID, Name: e.Name, EnvironmentID: e.ID, Spec: spec})
	}
	return out, nil
}

func (environmentKind) Prepare(context.Context, string, map[string]any) (configsync.Prepared, error) {
	return configsync.Prepared{}, configsync.Invalid(configsync.ReasonExportOnly, "", "")
}

func (environmentKind) Apply(context.Context, configsync.Operation) (string, error) {
	return "", fmt.Errorf("environments are export-only")
}

// roleKind syncs custom roles. Built-in roles are never exported, changed or
// deleted, and a file cannot claim a built-in role's name.
type roleKind struct{ svc *roles.Service }

type roleSpec struct {
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

func (roleKind) Name() string        { return "Role" }
func (roleKind) Dir() string         { return "roles" }
func (roleKind) AuditEntity() string { return "role" }
func (roleKind) ExportOnly() bool    { return false }
func (roleKind) Permissions() configsync.Permissions {
	return configsync.Permissions{View: rbac.PermRolesView, Manage: rbac.PermRolesManage, Delete: rbac.PermRolesManage}
}

func (k roleKind) Current(ctx context.Context) ([]configsync.Resource, error) {
	list, err := k.svc.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing roles: %w", err)
	}
	var out []configsync.Resource
	for _, r := range list {
		if r.IsSystem {
			continue
		}
		spec, err := configsync.SpecFrom(roleSpec{Description: r.Description, Permissions: sortedUnique(r.Permissions)})
		if err != nil {
			return nil, err
		}
		out = append(out, configsync.Resource{ID: r.ID, Name: r.Name, Spec: spec})
	}
	return out, nil
}

func (k roleKind) Prepare(ctx context.Context, name string, spec map[string]any) (configsync.Prepared, error) {
	var s roleSpec
	if err := configsync.SpecInto(spec, &s); err != nil {
		return configsync.Prepared{}, configsync.Invalid(configsync.ReasonInvalidSpec, "spec", err.Error())
	}
	list, err := k.svc.List(ctx)
	if err != nil {
		return configsync.Prepared{}, fmt.Errorf("listing roles: %w", err)
	}
	for _, r := range list {
		if r.IsSystem && strings.EqualFold(r.Name, name) {
			return configsync.Prepared{}, configsync.Invalid(configsync.ReasonBuiltinRole, "metadata.name", "")
		}
	}
	s.Permissions = sortedUnique(s.Permissions)
	out, err := configsync.SpecFrom(s)
	return configsync.Prepared{Spec: out}, err
}

func (k roleKind) Apply(ctx context.Context, op configsync.Operation) (string, error) {
	if op.Action != configsync.ActionCreate {
		system, err := k.svc.IsSystem(ctx, op.ID)
		if err != nil {
			return "", err
		}
		if system {
			return "", fmt.Errorf("role %s is built in and cannot be changed", op.Name)
		}
	}
	var s roleSpec
	if op.Action != configsync.ActionDelete {
		if err := configsync.SpecInto(op.Spec, &s); err != nil {
			return "", err
		}
	}
	switch op.Action {
	case configsync.ActionCreate:
		role, err := k.svc.Create(ctx, &roles.CreateRoleInput{Name: op.Name, Description: s.Description, Permissions: s.Permissions})
		if err != nil {
			return "", err
		}
		return role.ID, nil
	case configsync.ActionChange:
		if _, err := k.svc.Update(ctx, op.ID, &roles.UpdateRoleInput{Description: ptr(s.Description), Permissions: s.Permissions}); err != nil {
			return "", err
		}
		return op.ID, nil
	default:
		return op.ID, k.svc.Delete(ctx, op.ID)
	}
}

// policyKind syncs container update policies.
type policyKind struct{ svc *updates.Service }

// policySpec is a policy as a file carries it. Enabled is optional and defaults
// to on, as a new policy from the form is.
type policySpec struct {
	ContainerMatch   string `json:"containerMatch"`
	ImageMatch       string `json:"imageMatch"`
	Schedule         string `json:"schedule"`
	Strategy         string `json:"strategy"`
	AutoRestart      bool   `json:"autoRestart"`
	Enabled          *bool  `json:"enabled,omitempty"`
	MinImageAgeHours int    `json:"minImageAgeHours"`
	ScanGate         string `json:"scanGate"`
	// The health wait after an update; a file without them gets the defaults (on, 120, 30).
	RollbackOnUnhealthy  *bool `json:"rollbackOnUnhealthy,omitempty"`
	HealthTimeoutSeconds int   `json:"healthTimeoutSeconds,omitempty"`
	SettleSeconds        int   `json:"settleSeconds,omitempty"`
}

func (policyKind) Name() string        { return "UpdatePolicy" }
func (policyKind) Dir() string         { return "update-policies" }
func (policyKind) AuditEntity() string { return "update_policy" }
func (policyKind) ExportOnly() bool    { return false }
func (policyKind) Permissions() configsync.Permissions {
	return configsync.Permissions{View: rbac.PermUpdatesView, Manage: rbac.PermUpdatesManage, Delete: rbac.PermUpdatesManage}
}

func (k policyKind) Current(ctx context.Context) ([]configsync.Resource, error) {
	list, _, err := k.svc.List(ctx, 1, 1000)
	if err != nil {
		return nil, err
	}
	out := make([]configsync.Resource, 0, len(list))
	for _, p := range list {
		spec, err := configsync.SpecFrom(policySpec{
			ContainerMatch: p.ContainerMatch, ImageMatch: p.ImageMatch, Schedule: p.Schedule, Strategy: p.Strategy,
			AutoRestart: p.AutoRestart, Enabled: ptr(p.Enabled), MinImageAgeHours: p.MinImageAgeHours, ScanGate: p.ScanGate,
			RollbackOnUnhealthy: ptr(p.RollbackOnUnhealthy), HealthTimeoutSeconds: p.HealthTimeoutSeconds, SettleSeconds: p.SettleSeconds,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, configsync.Resource{ID: p.ID, Name: p.Name, Spec: spec})
	}
	return out, nil
}

// normalize decodes and validates a policy spec exactly as the form's create does.
func (policyKind) normalize(name string, spec map[string]any) (updates.CreatePolicyInput, bool, error) {
	var s policySpec
	if err := configsync.SpecInto(spec, &s); err != nil {
		return updates.CreatePolicyInput{}, false, configsync.Invalid(configsync.ReasonInvalidSpec, "spec", err.Error())
	}
	in, code, ok := updates.NormalizePolicyInput(updates.CreatePolicyInput{
		Name: name, ContainerMatch: s.ContainerMatch, ImageMatch: s.ImageMatch, Schedule: s.Schedule,
		Strategy: s.Strategy, AutoRestart: s.AutoRestart, MinImageAgeHours: s.MinImageAgeHours, ScanGate: s.ScanGate,
		RollbackOnUnhealthy: s.RollbackOnUnhealthy, HealthTimeoutSeconds: s.HealthTimeoutSeconds, SettleSeconds: s.SettleSeconds,
	})
	if !ok {
		return in, false, configsync.Invalid(configsync.ReasonInvalidSpec, "spec", string(code))
	}
	return in, boolOr(s.Enabled, true), nil
}

func (k policyKind) Prepare(_ context.Context, name string, spec map[string]any) (configsync.Prepared, error) {
	in, enabled, err := k.normalize(name, spec)
	if err != nil {
		return configsync.Prepared{}, err
	}
	out, err := configsync.SpecFrom(policySpec{
		ContainerMatch: in.ContainerMatch, ImageMatch: in.ImageMatch, Schedule: in.Schedule, Strategy: in.Strategy,
		AutoRestart: in.AutoRestart, Enabled: ptr(enabled), MinImageAgeHours: in.MinImageAgeHours, ScanGate: in.ScanGate,
		RollbackOnUnhealthy: in.RollbackOnUnhealthy, HealthTimeoutSeconds: in.HealthTimeoutSeconds, SettleSeconds: in.SettleSeconds,
	})
	return configsync.Prepared{Spec: out}, err
}

func (k policyKind) Apply(ctx context.Context, op configsync.Operation) (string, error) {
	if op.Action == configsync.ActionDelete {
		_, err := k.svc.Delete(ctx, op.ID)
		return op.ID, err
	}
	in, enabled, err := k.normalize(op.Name, op.Spec)
	if err != nil {
		return "", err
	}
	id := op.ID
	if op.Action == configsync.ActionCreate {
		p, err := k.svc.Create(ctx, in)
		if err != nil {
			return "", err
		}
		id = p.ID
		if enabled {
			return id, nil
		}
	}
	updated, err := k.svc.Update(ctx, id, updates.UpdatePolicyInput{
		Name: ptr(in.Name), ContainerMatch: ptr(in.ContainerMatch), ImageMatch: ptr(in.ImageMatch),
		Schedule: ptr(in.Schedule), Strategy: ptr(in.Strategy), AutoRestart: ptr(in.AutoRestart),
		Enabled: ptr(enabled), MinImageAgeHours: ptr(in.MinImageAgeHours), ScanGate: ptr(in.ScanGate),
		RollbackOnUnhealthy: in.RollbackOnUnhealthy, HealthTimeoutSeconds: ptr(in.HealthTimeoutSeconds), SettleSeconds: ptr(in.SettleSeconds),
	})
	if err != nil {
		return id, err
	}
	if updated == nil {
		return id, fmt.Errorf("update policy %s no longer exists", op.Name)
	}
	return id, nil
}

// alertKind syncs alert rules. Environments and channels are written by name.
type alertKind struct {
	svc   *alerts.Service
	names nameIndex
}

type alertDestinationSpec struct {
	Channel     string `json:"channel"`
	MinSeverity string `json:"minSeverity,omitempty"`
}

type alertSpec struct {
	Severity         string                 `json:"severity"`
	Source           string                 `json:"source"`
	Condition        string                 `json:"condition"`
	Settings         alerts.ConditionConfig `json:"settings"`
	Target           string                 `json:"target"`
	Environments     []string               `json:"environments"`
	Destinations     []alertDestinationSpec `json:"destinations"`
	SendInApp        bool                   `json:"sendInApp"`
	CooldownSeconds  int                    `json:"cooldownSeconds"`
	NotifyOnRecovery *bool                  `json:"notifyOnRecovery,omitempty"`
	MessageTemplate  string                 `json:"messageTemplate"`
	Enabled          *bool                  `json:"enabled,omitempty"`
}

func (alertKind) Name() string        { return "AlertRule" }
func (alertKind) Dir() string         { return "alert-rules" }
func (alertKind) AuditEntity() string { return "alert" }
func (alertKind) ExportOnly() bool    { return false }
func (alertKind) Permissions() configsync.Permissions {
	return configsync.Permissions{View: rbac.PermAlertsView, Manage: rbac.PermAlertsManage, Delete: rbac.PermAlertsDelete}
}

// specOf writes a rule in file form, names resolved and lists sorted, so the
// exported and the prepared form of one rule compare equal.
func specOf(in alerts.CreateAlertInput, enabled bool, envs, chans names) (map[string]any, error) {
	s := alertSpec{
		Severity: in.Severity, Source: in.SourceType, Condition: in.ConditionKey, Settings: in.Condition,
		Target: in.Target, SendInApp: in.SendInApp, CooldownSeconds: in.CooldownSeconds,
		NotifyOnRecovery: ptr(boolOr(in.NotifyOnRecovery, true)), MessageTemplate: in.MessageTemplate, Enabled: ptr(enabled),
		Environments: []string{}, Destinations: []alertDestinationSpec{},
	}
	for _, id := range in.EnvironmentIDs {
		s.Environments = append(s.Environments, envs.name(id))
	}
	s.Environments = sortedUnique(s.Environments)
	seen := map[string]bool{}
	for _, d := range in.Destinations {
		ch := chans.name(d.ChannelID)
		if seen[ch] {
			continue
		}
		seen[ch] = true
		s.Destinations = append(s.Destinations, alertDestinationSpec{Channel: ch, MinSeverity: d.MinSeverity})
	}
	sort.Slice(s.Destinations, func(i, j int) bool { return s.Destinations[i].Channel < s.Destinations[j].Channel })
	return configsync.SpecFrom(s)
}

func (k alertKind) Current(ctx context.Context) ([]configsync.Resource, error) {
	envs, err := k.names.environments(ctx)
	if err != nil {
		return nil, err
	}
	chans, err := k.names.channelNames(ctx)
	if err != nil {
		return nil, err
	}
	list, _, err := k.svc.List(ctx, 1, 1000)
	if err != nil {
		return nil, err
	}
	out := make([]configsync.Resource, 0, len(list))
	for _, a := range list {
		in := alerts.CreateAlertInput{
			Name: a.Name, Severity: a.Severity, SourceType: a.SourceType, ConditionKey: a.ConditionKey,
			Condition: a.Condition, Target: a.Target, EnvironmentIDs: a.EnvironmentIDs, SendInApp: a.SendInApp,
			CooldownSeconds: a.CooldownSeconds, NotifyOnRecovery: ptr(a.NotifyOnRecovery), MessageTemplate: a.MessageTemplate,
		}
		for _, d := range a.Destinations {
			in.Destinations = append(in.Destinations, alerts.DestinationInput{ChannelID: d.ChannelID, MinSeverity: d.MinSeverity})
		}
		spec, err := specOf(in, a.Enabled, envs, chans)
		if err != nil {
			return nil, err
		}
		out = append(out, configsync.Resource{ID: a.ID, Name: a.Name, Spec: spec})
	}
	return out, nil
}

// input resolves a file's rule into the service's create input.
func (k alertKind) input(ctx context.Context, name string, spec map[string]any) (alerts.CreateAlertInput, bool, names, names, error) {
	var s alertSpec
	if err := configsync.SpecInto(spec, &s); err != nil {
		return alerts.CreateAlertInput{}, false, names{}, names{}, configsync.Invalid(configsync.ReasonInvalidSpec, "spec", err.Error())
	}
	envs, err := k.names.environments(ctx)
	if err != nil {
		return alerts.CreateAlertInput{}, false, envs, names{}, err
	}
	chans, err := k.names.channelNames(ctx)
	if err != nil {
		return alerts.CreateAlertInput{}, false, envs, chans, err
	}
	in := alerts.CreateAlertInput{
		Name: name, Severity: s.Severity, SourceType: s.Source, ConditionKey: s.Condition, Condition: s.Settings,
		Target: s.Target, EnvironmentIDs: []string{}, SendInApp: s.SendInApp, CooldownSeconds: s.CooldownSeconds,
		NotifyOnRecovery: ptr(boolOr(s.NotifyOnRecovery, true)), MessageTemplate: s.MessageTemplate,
	}
	for _, n := range s.Environments {
		id, ok := envs.id(n)
		if !ok {
			return in, false, envs, chans, configsync.Invalid(configsync.ReasonUnknownEnvironment, "environments", n)
		}
		in.EnvironmentIDs = append(in.EnvironmentIDs, id)
	}
	for _, d := range s.Destinations {
		id, ok := chans.id(d.Channel)
		if !ok {
			return in, false, envs, chans, configsync.Invalid(configsync.ReasonUnknownChannel, "destinations", d.Channel)
		}
		in.Destinations = append(in.Destinations, alerts.DestinationInput{ChannelID: id, MinSeverity: d.MinSeverity})
	}
	norm, err := alerts.NormalizeRuleInput(in)
	if err != nil {
		return in, false, envs, chans, configsync.Invalid(configsync.ReasonInvalidSpec, "spec", err.Error())
	}
	return norm, boolOr(s.Enabled, true), envs, chans, nil
}

func (k alertKind) Prepare(ctx context.Context, name string, spec map[string]any) (configsync.Prepared, error) {
	in, enabled, envs, chans, err := k.input(ctx, name, spec)
	if err != nil {
		return configsync.Prepared{}, err
	}
	out, err := specOf(in, enabled, envs, chans)
	return configsync.Prepared{Spec: out}, err
}

func (k alertKind) Apply(ctx context.Context, op configsync.Operation) (string, error) {
	if op.Action == configsync.ActionDelete {
		_, err := k.svc.Delete(ctx, op.ID)
		return op.ID, err
	}
	in, enabled, _, _, err := k.input(ctx, op.Name, op.Spec)
	if err != nil {
		return "", err
	}
	id := op.ID
	if op.Action == configsync.ActionCreate {
		a, err := k.svc.Create(ctx, in)
		if err != nil {
			return "", err
		}
		id = a.ID
		if enabled {
			return id, nil
		}
	}
	dests := in.Destinations
	if dests == nil {
		dests = []alerts.DestinationInput{}
	}
	envIDs := in.EnvironmentIDs
	_, err = k.svc.Update(ctx, id, alerts.UpdateAlertInput{
		Name: ptr(in.Name), Severity: ptr(in.Severity), SourceType: ptr(in.SourceType), ConditionKey: ptr(in.ConditionKey),
		Condition: ptr(in.Condition), Target: ptr(in.Target), EnvironmentIDs: &envIDs, Destinations: &dests,
		SendInApp: ptr(in.SendInApp), CooldownSeconds: ptr(in.CooldownSeconds), NotifyOnRecovery: in.NotifyOnRecovery,
		MessageTemplate: ptr(in.MessageTemplate), Enabled: ptr(enabled),
	})
	return id, err
}

// stackKind syncs operator-owned Compose stacks: the compose file, its
// environment variables and settings. It never deploys; an operator does.
type stackKind struct {
	svc    *stacks.Service
	names  nameIndex
	pinned []string
}

type stackSpec struct {
	Environment    string            `json:"environment"`
	Description    string            `json:"description"`
	SecretFileMode bool              `json:"secretFileMode"`
	Compose        string            `json:"compose"`
	Env            map[string]string `json:"env"`
}

// stackNameRe is the name a stack keeps after the stacks module sanitises it;
// any other name would be renamed on create and never match its file again.
var stackNameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// secretRefRe and secretTokenRe swap a ${secret:NAME} reference for an
// interpolation envredact already treats as harmless, and back, so a compose
// export keeps its vault references visible instead of masking them.
var (
	secretRefRe   = regexp.MustCompile(`\$\{secret:([A-Z][A-Z0-9_]{0,63})\}`)
	secretTokenRe = regexp.MustCompile(`\$\{MCHARBOR_CONFIGSYNC_SECRET__([A-Z][A-Z0-9_]{0,63})\}`)
)

func (stackKind) Name() string        { return StackKindName }
func (stackKind) Dir() string         { return "stacks" }
func (stackKind) AuditEntity() string { return "stack" }
func (stackKind) ExportOnly() bool    { return false }
func (stackKind) Immutable() []string { return []string{"environment"} }

// SecretStack is the stack scope a document resolves its ${secret:} references at.
func (stackKind) SecretStack(name string) string { return name }

func (stackKind) Permissions() configsync.Permissions {
	return configsync.Permissions{View: rbac.PermStacksView, Manage: rbac.PermStacksManage, Delete: rbac.PermStacksDelete}
}

// maskCompose withholds every literal credential in a compose file with the
// envredact marker, leaving ${secret:NAME} references readable.
func (k stackKind) maskCompose(text string) string {
	tokenised := secretRefRe.ReplaceAllStringFunc(text, func(m string) string {
		return "${MCHARBOR_CONFIGSYNC_SECRET__" + secretRefRe.FindStringSubmatch(m)[1] + "}"
	})
	masked, _ := envredact.Policy{Pinned: k.pinned}.Compose(tokenised, nil)
	return secretTokenRe.ReplaceAllStringFunc(masked, func(m string) string {
		return "${secret:" + secretTokenRe.FindStringSubmatch(m)[1] + "}"
	})
}

// envValue is how one stored variable exports: a reference stays, a secret
// becomes a reference named after its key, anything else is written as is.
func (k stackKind) envValue(key, value string, isSecret bool) string {
	if secrets.ContainsReference(value) {
		return value
	}
	if isSecret || (envredact.Policy{Pinned: k.pinned}).Withhold(key, value) {
		return configsync.SecretReference(key)
	}
	return value
}

func (k stackKind) Current(ctx context.Context) ([]configsync.Resource, error) {
	envs, err := k.names.environments(ctx)
	if err != nil {
		return nil, err
	}
	records, err := k.svc.ConfigRecords(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]configsync.Resource, 0, len(records))
	for _, rec := range records {
		s := stackSpec{Description: rec.Description, SecretFileMode: rec.SecretFileMode, Compose: k.maskCompose(rec.Compose), Env: map[string]string{}}
		if rec.EnvironmentID != "" {
			s.Environment = envs.name(rec.EnvironmentID)
		}
		for _, e := range rec.Env {
			s.Env[e.Key] = k.envValue(e.Key, e.Value, e.IsSecret)
		}
		spec, err := configsync.SpecFrom(s)
		if err != nil {
			return nil, err
		}
		out = append(out, configsync.Resource{ID: rec.ID, Name: rec.Name, EnvironmentID: rec.EnvironmentID, Spec: spec})
	}
	return out, nil
}

func (k stackKind) Prepare(ctx context.Context, name string, spec map[string]any) (configsync.Prepared, error) {
	var s stackSpec
	if err := configsync.SpecInto(spec, &s); err != nil {
		return configsync.Prepared{}, configsync.Invalid(configsync.ReasonInvalidSpec, "spec", err.Error())
	}
	if !stackNameRe.MatchString(name) {
		return configsync.Prepared{}, configsync.Invalid(configsync.ReasonInvalidSpec, "metadata.name", name)
	}
	if strings.TrimSpace(s.Compose) == "" {
		return configsync.Prepared{}, configsync.Invalid(configsync.ReasonInvalidSpec, "compose", "")
	}
	if k.maskCompose(s.Compose) != s.Compose {
		return configsync.Prepared{}, configsync.Invalid(configsync.ReasonSecretLiteral, "compose", "")
	}
	if strings.Contains(s.Compose, envredact.Marker) {
		id, _, err := k.svc.StackIdentity(ctx, name)
		if err != nil {
			return configsync.Prepared{}, err
		}
		if id == "" {
			return configsync.Prepared{}, configsync.Invalid(configsync.ReasonMaskedValue, "compose", "")
		}
	}
	if s.Env == nil {
		s.Env = map[string]string{}
	}
	for _, key := range sortedKeysOf(s.Env) {
		v := s.Env[key]
		switch {
		case strings.Contains(v, envredact.Marker):
			return configsync.Prepared{}, configsync.Invalid(configsync.ReasonMaskedValue, "env."+key, "")
		case !secrets.ContainsReference(v) && (envredact.Policy{Pinned: k.pinned}).Withhold(key, v):
			return configsync.Prepared{}, configsync.Invalid(configsync.ReasonSecretLiteral, "env."+key, "")
		}
	}
	envID := ""
	if s.Environment != "" {
		envs, err := k.names.environments(ctx)
		if err != nil {
			return configsync.Prepared{}, err
		}
		id, ok := envs.id(s.Environment)
		if !ok {
			return configsync.Prepared{}, configsync.Invalid(configsync.ReasonUnknownEnvironment, "environment", s.Environment)
		}
		envID = id
	}
	out, err := configsync.SpecFrom(s)
	return configsync.Prepared{Spec: out, EnvironmentID: envID}, err
}

// errSelfStack refuses a step on the stack McHarbor itself runs in.
var errSelfStack = errors.New("this stack runs McHarbor itself and is not changed by an import")

func (k stackKind) Apply(ctx context.Context, op configsync.Operation) (string, error) {
	if op.Action != configsync.ActionCreate {
		self, err := k.svc.TargetsMcHarbor(ctx, op.EnvironmentID, op.Name)
		if err != nil {
			return "", err
		}
		if self {
			return "", errSelfStack
		}
	}
	if op.Action == configsync.ActionDelete {
		return op.ID, k.svc.RemoveStack(ctx, op.EnvironmentID, op.Name)
	}
	var s, cur stackSpec
	if err := configsync.SpecInto(op.Spec, &s); err != nil {
		return "", err
	}
	if op.Action == configsync.ActionCreate {
		req := stacks.CreateRequest{Name: op.Name, Compose: s.Compose, EnvVars: s.Env, Description: ptr(s.Description), SecretFileMode: s.SecretFileMode}
		if op.EnvironmentID != "" {
			req.EnvironmentID = ptr(op.EnvironmentID)
		}
		st, err := k.svc.Create(ctx, req)
		if err != nil {
			return "", err
		}
		return st.ID, nil
	}
	if err := configsync.SpecInto(op.Current, &cur); err != nil {
		return "", err
	}
	req := stacks.UpdateRequest{}
	if s.Compose != cur.Compose {
		req.Compose = ptr(s.Compose)
	}
	if s.Description != cur.Description {
		req.Description = ptr(s.Description)
	}
	if s.SecretFileMode != cur.SecretFileMode {
		req.SecretFileMode = ptr(s.SecretFileMode)
	}
	if !equalEnv(s.Env, cur.Env) {
		// A variable whose exported form did not change keeps its stored value:
		// the marker tells the stacks module to leave it alone.
		env := make(map[string]string, len(s.Env))
		for key, v := range s.Env {
			if old, ok := cur.Env[key]; ok && old == v && configsync.IsSecretReference(v) {
				env[key] = envredact.Marker
				continue
			}
			env[key] = v
		}
		req.EnvVars = env
	}
	st, err := k.svc.Update(ctx, op.Name, req)
	if err != nil {
		return op.ID, err
	}
	if st == nil {
		return op.ID, fmt.Errorf("stack %s no longer exists", op.Name)
	}
	return op.ID, nil
}

func equalEnv(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func sortedKeysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// StackKindName is the Stack kind's name, which an export of stacks alone asks for.
const StackKindName = "Stack"

// NewStackConfigEngine returns a config-as-code engine holding only the Stack kind, for
// the GitOps stack backup, which exports and restores stacks and nothing else through the
// same exporter and redaction (secrets become ${secret:NAME}) the Configuration as code
// page uses. stackSvc is the one stacks.Mount returned, and is required, so a restore deploys
// through the service that fires the stack deploy events and hooks.
func NewStackConfigEngine(app *router.AppDeps, stackSvc *stacks.Service) *configsync.Service {
	var extra []string
	if app.BackupCrypto != nil {
		extra = append(extra, app.BackupCrypto.KeyMaterialBase64())
	}
	names := nameIndex{
		envs:     environments.NewService(app.DB, app.DockerPool, app.AgentPool, app.Encryption),
		channels: communications.NewService(app.DB, app.Encryption),
	}
	return configsync.NewService(stackKind{svc: stackSvc, names: names, pinned: envredact.PinnedFromConfig(app.Config, extra...)})
}
