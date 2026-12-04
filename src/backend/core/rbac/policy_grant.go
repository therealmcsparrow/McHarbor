// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"
)

// Policy change actions AssessPolicyChange understands; config-as-code's "change" step
// is PolicyChangeUpdate.
const (
	PolicyChangeCreate = "create"
	PolicyChangeUpdate = "update"
	PolicyChangeDelete = "delete"
)

// ErrPolicyGrantNotHeld is returned when an author changes a policy that grants or guards a
// key they do not hold themselves; PolicyGrantError carries the key.
var ErrPolicyGrantNotHeld = errors.New("rbac: a policy cannot grant or guard a permission its author does not hold")

// PolicyGrantError names the first key the author lacks, so the refusal can say which.
type PolicyGrantError struct {
	Permission Permission
}

// Error names the missing key.
func (e *PolicyGrantError) Error() string {
	return ErrPolicyGrantNotHeld.Error() + ": " + string(e.Permission)
}

// Unwrap lets errors.Is match ErrPolicyGrantNotHeld.
func (e *PolicyGrantError) Unwrap() error { return ErrPolicyGrantNotHeld }

// PolicyRule is the part of an ABAC policy that decides access; the name and the
// description never do, so an edit to either alone changes nothing here.
type PolicyRule struct {
	Effect       string
	ResourceType string
	Expression   string
	Priority     int
	Enabled      bool
	Permissions  []string
}

// RuleOf returns the deciding part of a stored policy.
func RuleOf(p ABACPolicy) PolicyRule {
	return PolicyRule{Effect: p.Effect, ResourceType: p.ResourceType, Expression: p.Expression,
		Priority: p.Priority, Enabled: p.Enabled, Permissions: p.Permissions}
}

func (r PolicyRule) normalized() PolicyRule {
	r.Effect = strings.TrimSpace(r.Effect)
	r.ResourceType = strings.TrimSpace(r.ResourceType)
	r.Permissions = sortedPolicyKeys(r.Permissions)
	return r
}

func sameDecision(a, b PolicyRule) bool {
	return a.Effect == b.Effect && a.ResourceType == b.ResourceType && a.Expression == b.Expression &&
		a.Priority == b.Priority && a.Enabled == b.Enabled && reflect.DeepEqual(a.Permissions, b.Permissions)
}

// AssessPolicyChange is the one "cannot grant what you do not hold" rule the policy editor
// and the config-as-code import share. widens marks a change that may grant access nobody
// has today; keys are the permissions the author must hold globally for the change at all.
// A changed expression is opaque JavaScript, so any rule change counts as possibly wider.
func AssessPolicyChange(action string, before, after *PolicyRule) (widens bool, keys []Permission) {
	var b, a PolicyRule
	if before != nil {
		b = before.normalized()
	}
	if after != nil {
		a = after.normalized()
	}
	switch action {
	case PolicyChangeCreate:
		if after != nil && a.Effect == "allow" {
			return a.Enabled, policyKeys(a, a)
		}
		return false, nil
	case PolicyChangeDelete:
		if before != nil && b.Effect == "deny" && b.Enabled {
			return true, policyKeys(b, b)
		}
		return false, nil
	}
	if before == nil || after == nil || sameDecision(a, b) {
		return false, nil
	}
	if a.Effect == "allow" || b.Effect == "allow" {
		return a.Enabled, policyKeys(a, b)
	}
	return b.Enabled, policyKeys(a, b)
}

// FirstUnheldPolicyKey returns the first of keys holds answers false for, or "" when the
// author holds them all; a lookup error stops the walk and is returned.
func FirstUnheldPolicyKey(ctx context.Context, keys []Permission, holds func(context.Context, Permission) (bool, error)) (Permission, error) {
	for _, k := range keys {
		ok, err := holds(ctx, k)
		if err != nil {
			return "", err
		}
		if !ok {
			return k, nil
		}
	}
	return "", nil
}

func policyKeys(rules ...PolicyRule) []Permission {
	seen := map[string]bool{}
	var out []Permission
	for _, r := range rules {
		for _, p := range r.Permissions {
			if !seen[p] {
				seen[p] = true
				out = append(out, Permission(p))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func sortedPolicyKeys(in []string) []string {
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
