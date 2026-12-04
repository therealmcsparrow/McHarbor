// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package configsync exports McHarbor configuration as YAML documents and imports
// them back through a reviewed plan, the no-Terraform path to configuration as code.
package configsync

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// APIVersion is the only document version this build reads and writes.
const APIVersion = "mcharbor.io/v1"

// Step actions. Unmanaged is a resource McHarbor holds that the files do not
// mention; without prune it is reported and never touched.
const (
	ActionCreate    = "create"
	ActionChange    = "change"
	ActionDelete    = "delete"
	ActionUnmanaged = "unmanaged"
	ActionInvalid   = "invalid"
	ActionReadOnly  = "readonly"
)

// Reasons a step is invalid or read-only. They are codes the UI translates.
const (
	ReasonSecretLiteral      = "secret_literal"
	ReasonMaskedValue        = "masked_value"
	ReasonUnknownEnvironment = "unknown_environment"
	ReasonUnknownChannel     = "unknown_channel"
	ReasonInvalidSpec        = "invalid_spec"
	ReasonBuiltinRole        = "builtin_role"
	ReasonAmbiguousName      = "ambiguous_name"
	ReasonDuplicateDocument  = "duplicate_document"
	ReasonUnknownKind        = "unknown_kind"
	ReasonAPIVersion         = "api_version"
	ReasonMissingName        = "missing_name"
	ReasonExportOnly         = "export_only"
	ReasonImmutableField     = "immutable_field"
	ReasonUnresolvedSecret   = "unresolved_secret"
	ReasonProtected          = "protected"
	ReasonDenyPreserved      = "deny_preserved"
)

// Doc is one resource document: the unit of a file and of a plan step.
type Doc struct {
	APIVersion string         `yaml:"apiVersion" json:"apiVersion"`
	Kind       string         `yaml:"kind" json:"kind"`
	Metadata   Metadata       `yaml:"metadata" json:"metadata"`
	Spec       map[string]any `yaml:"spec" json:"spec"`
}

// Metadata names a document. The name is the identity a resource is matched on,
// because ids differ between the instance that exported and the one importing.
type Metadata struct {
	Name string `yaml:"name" json:"name"`
}

// Resource is one existing object of a kind, in exported form.
type Resource struct {
	ID            string
	Name          string
	EnvironmentID string
	Spec          map[string]any
}

// Prepared is a desired document after the kind normalised it: defaults filled,
// names resolved, secret fields checked.
type Prepared struct {
	Spec          map[string]any
	EnvironmentID string
}

// Permissions are the keys a kind's own routes use. Apply re-checks them per
// step, so config_sync.manage never grants more than the kind already allows.
type Permissions struct {
	View   rbac.Permission
	Manage rbac.Permission
	Delete rbac.Permission
}

// Operation is one step handed to a kind to carry out.
type Operation struct {
	Action        string
	ID            string
	Name          string
	EnvironmentID string
	Spec          map[string]any
	Current       map[string]any
}

// Kind adapts one resource type to export and import. Implementations live in
// internal/bootstrap so this module imports none of the owning modules.
type Kind interface {
	// Name is the document kind, e.g. "UpdatePolicy".
	Name() string
	// Dir is the folder the kind's files take in a zip export.
	Dir() string
	// AuditEntity is the entity type an applied step is audited under.
	AuditEntity() string
	// Permissions are the kind's own view, manage and delete keys.
	Permissions() Permissions
	// ExportOnly kinds are written but never imported.
	ExportOnly() bool
	// Current lists every resource of the kind in exported form.
	Current(ctx context.Context) ([]Resource, error)
	// Prepare validates and normalises a desired spec; a *SpecError marks the document invalid.
	Prepare(ctx context.Context, name string, spec map[string]any) (Prepared, error)
	// Apply carries out a create, change or delete and returns the entity id.
	Apply(ctx context.Context, op Operation) (string, error)
}

// ImmutableFields is implemented by a kind with spec fields an existing resource
// cannot change; a change touching one is invalid rather than half-applied.
type ImmutableFields interface {
	Immutable() []string
}

// AccessGuard is implemented by a kind whose resources decide access, such as
// ABAC policies, so a plan can say which steps widen it and who may make them.
type AccessGuard interface {
	// Assess reports whether a step widens access and the keys the caller must
	// also hold; before is nil on create, after is nil on delete.
	Assess(action string, before, after map[string]any) (widens bool, also []rbac.Permission)
	// Preserve names the reason an unmanaged resource is never deleted by prune, or "".
	Preserve(r Resource) string
}

// SpecError rejects one document. Reason is a code, Field the spec path.
type SpecError struct {
	Reason string
	Field  string
	Detail string
}

func (e *SpecError) Error() string {
	if e.Field != "" {
		return e.Reason + ": " + e.Field
	}
	return e.Reason
}

// Invalid builds a SpecError, so kinds read as one line per rule.
func Invalid(reason, field, detail string) *SpecError {
	return &SpecError{Reason: reason, Field: field, Detail: detail}
}

// Errors the service returns for the handler to map onto i18n codes.
var (
	ErrStalePlan    = errors.New("configsync: the plan fingerprint no longer matches the current state")
	ErrPlanInvalid  = errors.New("configsync: the plan contains invalid documents")
	ErrUnknownKind  = errors.New("configsync: unknown resource kind")
	ErrBundle       = errors.New("configsync: the bundle could not be read")
	ErrBundleTooBig = errors.New("configsync: the bundle exceeds the size limits")
	// ErrWideningNotAccepted refuses a plan that widens access when the caller
	// did not say they reviewed exactly that.
	ErrWideningNotAccepted = errors.New("configsync: the plan widens access and widening was not accepted")
)

// FieldDiff is one changed spec path. Values are JSON so a list or a map reads
// the same in the UI and the CLI.
type FieldDiff struct {
	Path   string `json:"path"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// Step is one row of a plan.
type Step struct {
	Action        string      `json:"action"`
	Kind          string      `json:"kind"`
	Name          string      `json:"name"`
	ID            string      `json:"id,omitempty"`
	EnvironmentID string      `json:"environmentId,omitempty"`
	Diff          []FieldDiff `json:"diff,omitempty"`
	Reason        string      `json:"reason,omitempty"`
	Field         string      `json:"field,omitempty"`
	Detail        string      `json:"detail,omitempty"`
	// Permission is the key the caller needs to apply this step; Allowed says
	// whether they hold it. A step they do not is shown, and skipped on apply.
	Permission string `json:"permission,omitempty"`
	Allowed    bool   `json:"allowed"`
	// Widens marks a step that grants access someone does not have today; apply
	// refuses it unless the caller accepted widening for this plan.
	Widens bool `json:"widens,omitempty"`
	// AlsoRequires are keys the caller must hold globally besides Permission,
	// so a step can never hand out a permission its author lacks.
	AlsoRequires []string `json:"alsoRequires,omitempty"`
}

// Applicable reports whether the step changes anything when applied.
func (s Step) Applicable() bool {
	return s.Action == ActionCreate || s.Action == ActionChange || s.Action == ActionDelete
}

// Summary counts a plan's steps by action.
type Summary struct {
	Create    int `json:"create"`
	Change    int `json:"change"`
	Delete    int `json:"delete"`
	Unmanaged int `json:"unmanaged"`
	Invalid   int `json:"invalid"`
	ReadOnly  int `json:"readonly"`
	Unchanged int `json:"unchanged"`
	Denied    int `json:"denied"`
	Widening  int `json:"widening"`
}

// SkippedKind is a kind in the bundle the caller may not read, so nothing of it
// is planned and no current state of it is revealed.
type SkippedKind struct {
	Kind       string `json:"kind"`
	Permission string `json:"permission"`
}

// Plan is what an import would do. Fingerprint covers the desired documents and
// the current state they were compared with, so apply refuses a stale plan.
type Plan struct {
	Fingerprint  string        `json:"fingerprint"`
	Prune        bool          `json:"prune"`
	Kinds        []string      `json:"kinds"`
	Steps        []Step        `json:"steps"`
	Summary      Summary       `json:"summary"`
	SkippedKinds []SkippedKind `json:"skippedKinds"`
	// Warnings never block an apply: a secret reference may be satisfied later.
	Warnings []Warning `json:"warnings"`
}

// StepResult is what happened to one applicable step.
type StepResult struct {
	Step
	Status   string `json:"status"`
	EntityID string `json:"entityId,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Step result statuses.
const (
	StatusApplied = "applied"
	StatusSkipped = "skipped"
	StatusFailed  = "failed"
	StatusPending = "not_run"
)

// ApplyResult reports an apply. It stops at the first failed step, so the steps
// after it are listed as not_run rather than guessed at.
type ApplyResult struct {
	Fingerprint string       `json:"fingerprint"`
	Applied     int          `json:"applied"`
	Skipped     int          `json:"skipped"`
	Failed      int          `json:"failed"`
	Results     []StepResult `json:"results"`
}

// KindInfo describes a registered kind for the UI and the CLI.
type KindInfo struct {
	Name             string `json:"name"`
	Dir              string `json:"dir"`
	ExportOnly       bool   `json:"exportOnly"`
	ViewPermission   string `json:"viewPermission"`
	ManagePermission string `json:"managePermission,omitempty"`
	DeletePermission string `json:"deletePermission,omitempty"`
}

// Bundle formats an import accepts.
const (
	FormatYAML = "yaml"
	FormatZip  = "zip"
)

// PlanRequest is an uploaded bundle: a YAML stream, or a base64 zip of files.
type PlanRequest struct {
	Format  string `json:"format"`
	Content string `json:"content"`
	Prune   bool   `json:"prune"`
}

// ApplyRequest re-sends the bundle with the fingerprint of the reviewed plan.
type ApplyRequest struct {
	Format      string `json:"format"`
	Content     string `json:"content"`
	Prune       bool   `json:"prune"`
	Fingerprint string `json:"fingerprint"`
	// AcceptWidening confirms the caller reviewed the plan's widening steps.
	AcceptWidening bool `json:"acceptWidening,omitempty"`
}
