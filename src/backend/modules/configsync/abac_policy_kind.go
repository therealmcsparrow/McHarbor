// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Limits that mirror rbac.validatePolicyInput, so a document the policy service
// would refuse is invalid in the plan rather than a failed apply step.
const (
	maxPolicyExpression = 8192
	maxPolicyPriority   = 10000
)

// PolicyStore is the slice of rbac.PolicyService the ABAC kind uses.
type PolicyStore interface {
	List(ctx context.Context) ([]rbac.ABACPolicy, error)
	Create(ctx context.Context, in rbac.CreateInput) (*rbac.ABACPolicy, error)
	Update(ctx context.Context, id string, in rbac.UpdateInput) (*rbac.ABACPolicy, error)
	Delete(ctx context.Context, id, actorID string) error
}

// PolicyFacts answers the two questions the policy service does not: which
// policies a plugin owns, and whether a permission key exists in the catalog.
type PolicyFacts interface {
	PluginPolicyNames(ctx context.Context) (map[string]bool, error)
	PermissionKnown(ctx context.Context, key string) (bool, error)
}

// abacPolicyKind syncs admin-authored ABAC policies. A matching enabled allow
// grants a permission outright, so every step is assessed for widening, deny
// policies are never deleted by prune, and an effect never flips in place.
type abacPolicyKind struct {
	svc   PolicyStore
	facts PolicyFacts
}

// NewABACPolicyKind returns the AbacPolicy kind over the policy service and facts; it
// lives here, not with a feature module, because both sides are core RBAC.
func NewABACPolicyKind(svc PolicyStore, facts PolicyFacts) Kind {
	return abacPolicyKind{svc: svc, facts: facts}
}

// abacPolicySpec is a policy as a file carries it. Enabled defaults to off, as
// a policy created in the editor does, so a file cannot switch one on by omission.
type abacPolicySpec struct {
	Description  string   `json:"description"`
	Effect       string   `json:"effect"`
	ResourceType string   `json:"resourceType"`
	Expression   string   `json:"expression"`
	Priority     int      `json:"priority"`
	Enabled      *bool    `json:"enabled,omitempty"`
	Permissions  []string `json:"permissions"`
}

func (abacPolicyKind) Name() string        { return "AbacPolicy" }
func (abacPolicyKind) Dir() string         { return "abac-policies" }
func (abacPolicyKind) AuditEntity() string { return "rbac_policy" }
func (abacPolicyKind) ExportOnly() bool    { return false }
func (abacPolicyKind) Permissions() Permissions {
	return Permissions{View: rbac.PermRbacPoliciesView, Manage: rbac.PermRbacPoliciesManage, Delete: rbac.PermRbacPoliciesManage}
}

// Immutable keeps an allow from becoming a deny or back in place; flipping an
// effect is a delete and a create in the policy editor, reviewed as such.
func (abacPolicyKind) Immutable() []string { return []string{"effect"} }

func (k abacPolicyKind) Current(ctx context.Context) ([]Resource, error) {
	list, err := k.svc.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing abac policies: %w", err)
	}
	plugin, err := k.facts.PluginPolicyNames(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Resource, 0, len(list))
	for _, p := range list {
		if plugin[p.Name] {
			continue
		}
		spec, err := SpecFrom(abacPolicySpec{
			Description: p.Description, Effect: p.Effect, ResourceType: p.ResourceType, Expression: p.Expression,
			Priority: p.Priority, Enabled: ptr(p.Enabled), Permissions: sortedUnique(p.Permissions),
		})
		if err != nil {
			return nil, err
		}
		out = append(out, Resource{ID: p.ID, Name: p.Name, Spec: spec})
	}
	return out, nil
}

func (k abacPolicyKind) Prepare(ctx context.Context, name string, spec map[string]any) (Prepared, error) {
	var s abacPolicySpec
	if err := SpecInto(spec, &s); err != nil {
		return Prepared{}, Invalid(ReasonInvalidSpec, "spec", err.Error())
	}
	plugin, err := k.facts.PluginPolicyNames(ctx)
	if err != nil {
		return Prepared{}, err
	}
	if plugin[name] {
		return Prepared{}, Invalid(ReasonProtected, "metadata.name", "")
	}
	s.Effect = strings.TrimSpace(s.Effect)
	s.ResourceType = strings.TrimSpace(s.ResourceType)
	s.Permissions = sortedUnique(s.Permissions)
	if s.Enabled == nil {
		s.Enabled = ptr(false)
	}
	switch {
	case s.Effect != "allow" && s.Effect != "deny":
		return Prepared{}, Invalid(ReasonInvalidSpec, "effect", "allow or deny")
	case strings.TrimSpace(s.Expression) == "" || len(s.Expression) > maxPolicyExpression:
		return Prepared{}, Invalid(ReasonInvalidSpec, "expression", "")
	case len(s.Permissions) == 0:
		return Prepared{}, Invalid(ReasonInvalidSpec, "permissions", "")
	case s.Priority < 0 || s.Priority > maxPolicyPriority:
		return Prepared{}, Invalid(ReasonInvalidSpec, "priority", "")
	}
	for _, p := range s.Permissions {
		known, err := k.facts.PermissionKnown(ctx, p)
		if err != nil {
			return Prepared{}, err
		}
		if !known {
			return Prepared{}, Invalid(ReasonInvalidSpec, "permissions", p)
		}
	}
	out, err := SpecFrom(s)
	return Prepared{Spec: out}, err
}

// ruleOf reads the deciding part of a spec, or nil when there is none.
func ruleOf(spec map[string]any) *rbac.PolicyRule {
	if spec == nil {
		return nil
	}
	var s abacPolicySpec
	if err := SpecInto(spec, &s); err != nil {
		return nil
	}
	return &rbac.PolicyRule{Effect: s.Effect, ResourceType: s.ResourceType, Expression: s.Expression, Priority: s.Priority,
		Enabled: s.Enabled != nil && *s.Enabled, Permissions: s.Permissions}
}

// Assess is rbac.AssessPolicyChange, the rule the interactive policy editor applies too:
// any rule change to an enabled allow, and any weakening of an enabled deny, widens, and
// the caller must also hold every permission the allow grants or the deny guards.
func (abacPolicyKind) Assess(action string, before, after map[string]any) (bool, []rbac.Permission) {
	if action == ActionChange {
		action = rbac.PolicyChangeUpdate
	}
	return rbac.AssessPolicyChange(action, ruleOf(before), ruleOf(after))
}

// Preserve keeps every deny out of prune: a deny is removed only in the policy
// editor, never because a file stopped mentioning it.
func (abacPolicyKind) Preserve(r Resource) string {
	if effect, _ := r.Spec["effect"].(string); effect == "deny" {
		return ReasonDenyPreserved
	}
	return ""
}

func (k abacPolicyKind) Apply(ctx context.Context, op Operation) (string, error) {
	user := auth.UserFromContext(ctx)
	if user == nil || user.ID == "" {
		return "", errors.New("an ABAC policy change needs a signed-in user to record as its author")
	}
	if op.Action == ActionDelete {
		if effect, _ := op.Current["effect"].(string); effect == "deny" {
			return "", fmt.Errorf("deny policy %s is preserved and cannot be deleted by an import", op.Name)
		}
		return op.ID, k.svc.Delete(ctx, op.ID, user.ID)
	}
	var s abacPolicySpec
	if err := SpecInto(op.Spec, &s); err != nil {
		return "", err
	}
	enabled := s.Enabled != nil && *s.Enabled
	if op.Action == ActionCreate {
		p, err := k.svc.Create(ctx, rbac.CreateInput{
			Name: op.Name, Description: s.Description, Effect: s.Effect, ResourceType: s.ResourceType,
			Expression: s.Expression, Priority: s.Priority, Enabled: enabled, Permissions: s.Permissions, CreatedBy: user.ID,
		})
		if err != nil {
			return "", err
		}
		return p.ID, nil
	}
	if cur, _ := op.Current["effect"].(string); cur != "" && cur != s.Effect {
		return "", fmt.Errorf("policy %s cannot change its effect in place", op.Name)
	}
	if _, err := k.svc.Update(ctx, op.ID, rbac.UpdateInput{
		Name: op.Name, Description: s.Description, Effect: s.Effect, ResourceType: s.ResourceType,
		Expression: s.Expression, Priority: s.Priority, Enabled: enabled, Permissions: s.Permissions, ActorID: user.ID,
	}); err != nil {
		return "", err
	}
	return op.ID, nil
}

// sqlPolicyFacts reads plugin ownership and the permission catalog directly; the
// policy service exposes neither, and both are existence checks over two columns.
type sqlPolicyFacts struct{ db *sql.DB }

// NewSQLPolicyFacts answers PolicyFacts from the plugin permission and catalog tables.
func NewSQLPolicyFacts(db *sql.DB) PolicyFacts { return sqlPolicyFacts{db: db} }

// PluginPolicyNames returns the names of policies a plugin installed, which an
// import never exports, changes or deletes.
func (f sqlPolicyFacts) PluginPolicyNames(ctx context.Context) (map[string]bool, error) {
	rows, err := f.db.QueryContext(ctx, `SELECT name FROM rbac_policies WHERE origin <> '' LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing plugin policies: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "plugin policy rows") }()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, fmt.Errorf("scanning plugin policy: %w", err)
		}
		out[n] = true
	}
	return out, rows.Err()
}

// PermissionKnown reports whether key is in the permission catalog, which a
// policy binding references by foreign key.
func (f sqlPolicyFacts) PermissionKnown(ctx context.Context, key string) (bool, error) {
	var one int
	err := f.db.QueryRowContext(ctx, `SELECT 1 FROM permission_catalog WHERE key = ? LIMIT 1`, key).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking permission %s: %w", key, err)
	}
	return true, nil
}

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

func ptr[T any](v T) *T { return &v }
