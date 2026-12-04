// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

// Authorizer answers whether the caller holds perm on envID ("" is global).
// The handler builds it from the request so API keys and elevations count.
type Authorizer func(ctx context.Context, envID string, perm rbac.Permission) (bool, error)

// StepAuditor records one applied step; the handler turns it into an audit row.
type StepAuditor func(kind Kind, result StepResult)

// Service plans and applies configuration bundles over the registered kinds.
type Service struct {
	kinds []Kind
	byKey map[string]Kind
	runs  *RunStore
	envs  EnvironmentLister
	// secrets is nil when no vault checker was wired, which turns warnings off.
	secrets SecretChecker
}

// SetOptions attaches the optional environment lister and secret checker.
func (s *Service) SetOptions(o Options) {
	s.envs, s.secrets = o.Environments, o.Secrets
}

func normalizeKind(name string) string { return strings.ToLower(name) }

// SetRuns attaches the store every apply is recorded in; without one nothing is recorded.
func (s *Service) SetRuns(r *RunStore) { s.runs = r }

// Runs returns the attached run store, which is nil when none was set.
func (s *Service) Runs() *RunStore { return s.runs }

// NewService registers kinds in the order they are planned and applied. Roles
// come before what might reference them, so the order is the caller's to set.
func NewService(kinds ...Kind) *Service {
	s := &Service{byKey: map[string]Kind{}}
	for _, k := range kinds {
		if k == nil {
			continue
		}
		s.kinds = append(s.kinds, k)
		s.byKey[strings.ToLower(k.Name())] = k
	}
	return s
}

// Kinds describes the registered kinds.
func (s *Service) Kinds() []KindInfo {
	out := make([]KindInfo, 0, len(s.kinds))
	for _, k := range s.kinds {
		p := k.Permissions()
		info := KindInfo{Name: k.Name(), Dir: k.Dir(), ExportOnly: k.ExportOnly(), ViewPermission: string(p.View)}
		if !k.ExportOnly() {
			info.ManagePermission, info.DeletePermission = string(p.Manage), string(p.Delete)
		}
		out = append(out, info)
	}
	return out
}

// Dir returns the zip folder of a kind name, for EncodeZip.
func (s *Service) Dir(kind string) string {
	if k, ok := s.byKey[strings.ToLower(kind)]; ok {
		return k.Dir()
	}
	return "other"
}

// resolveKinds maps requested names (kind or dir, any case) to kinds; none means all.
func (s *Service) resolveKinds(names []string) ([]Kind, error) {
	if len(names) == 0 {
		return s.kinds, nil
	}
	want := map[string]bool{}
	for _, n := range names {
		found := false
		for _, k := range s.kinds {
			if strings.EqualFold(n, k.Name()) || strings.EqualFold(n, k.Dir()) {
				want[k.Name()] = true
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("%w: %s", ErrUnknownKind, n)
		}
	}
	var out []Kind
	for _, k := range s.kinds {
		if want[k.Name()] {
			out = append(out, k)
		}
	}
	return out, nil
}

// visible lists a kind's current resources the caller may read. A kind the
// caller cannot view at all returns ok=false so it is skipped, not half-shown.
//
// A caller holding the key only on some environments is still let through when
// no resource of the kind is visible to them, so they can create the first one:
// the decision is RBAC's answer per environment, never inferred from resources.
func (s *Service) visible(ctx context.Context, k Kind, can Authorizer) ([]Resource, bool, error) {
	all, err := k.Current(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("listing %s: %w", k.Name(), err)
	}
	view := k.Permissions().View
	global, err := can(ctx, "", view)
	if err != nil {
		return nil, false, err
	}
	if global {
		return all, true, nil
	}
	var out []Resource
	seen := false
	for _, r := range all {
		if r.EnvironmentID == "" {
			continue
		}
		ok, err := can(ctx, r.EnvironmentID, view)
		if err != nil {
			return nil, false, err
		}
		if ok {
			out = append(out, r)
			seen = true
		}
	}
	if !seen && s.envs != nil {
		ids, err := s.envs.EnvironmentIDs(ctx)
		if err != nil {
			return nil, false, fmt.Errorf("listing environments: %w", err)
		}
		for _, id := range ids {
			ok, err := can(ctx, id, view)
			if err != nil {
				return nil, false, err
			}
			if ok {
				return out, true, nil
			}
		}
	}
	return out, seen, nil
}

// Export returns the documents of the requested kinds the caller may read,
// sorted by kind order then name.
func (s *Service) Export(ctx context.Context, kindNames []string, can Authorizer) ([]Doc, error) {
	kinds, err := s.resolveKinds(kindNames)
	if err != nil {
		return nil, err
	}
	var docs []Doc
	for _, k := range kinds {
		list, ok, err := s.visible(ctx, k, can)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		for _, r := range list {
			docs = append(docs, Doc{APIVersion: APIVersion, Kind: k.Name(), Metadata: Metadata{Name: r.Name}, Spec: r.Spec})
		}
	}
	return docs, nil
}

// Plan compares docs with the current state. Only kinds that appear in docs are
// in scope, so a bundle of roles never reports or prunes alert rules.
func (s *Service) Plan(ctx context.Context, docs []Doc, prune bool, can Authorizer) (Plan, error) {
	in := planInput{Current: map[string][]Resource{}, Immutable: map[string][]string{}, Prune: prune, Preserve: map[string]func(Resource) string{}}
	var skipped []SkippedKind
	var unknown []desiredDoc
	present := map[string]bool{}
	for _, d := range docs {
		if k, ok := s.byKey[strings.ToLower(d.Kind)]; ok {
			present[k.Name()] = true
		}
	}
	allowedKind := map[string]bool{}
	for _, k := range s.kinds {
		if !present[k.Name()] {
			continue
		}
		list, ok, err := s.visible(ctx, k, can)
		if err != nil {
			return Plan{}, err
		}
		if !ok {
			// A caller with no view of the kind gets no step and no diff for it.
			skipped = append(skipped, SkippedKind{Kind: k.Name(), Permission: string(k.Permissions().View)})
			continue
		}
		allowedKind[k.Name()] = true
		in.Scope = append(in.Scope, k.Name())
		in.Current[k.Name()] = list
		if im, ok := k.(ImmutableFields); ok {
			in.Immutable[k.Name()] = im.Immutable()
		}
		if g, ok := k.(AccessGuard); ok {
			in.Preserve[k.Name()] = g.Preserve
		}
	}
	for _, d := range docs {
		dd, inScope := s.prepare(ctx, d, allowedKind)
		if !inScope {
			if dd.Err != nil && dd.Err.Reason == ReasonUnknownKind {
				unknown = append(unknown, dd)
			}
			continue
		}
		in.Desired = append(in.Desired, dd)
	}
	plan := buildPlan(in)
	s.assessSteps(&plan, in)
	for _, u := range unknown {
		plan.Summary.Invalid++
		plan.Steps = append(plan.Steps, Step{Action: ActionInvalid, Kind: u.Kind, Name: u.Name, Reason: u.Err.Reason, Detail: u.Err.Detail})
	}
	plan.SkippedKinds = append(plan.SkippedKinds, skipped...)
	warnings, err := s.secretWarnings(ctx, in.Desired)
	if err != nil {
		return Plan{}, err
	}
	if len(warnings) > 0 {
		plan.Warnings = warnings
	}
	if err := s.authorizeSteps(ctx, &plan, can); err != nil {
		return Plan{}, err
	}
	return plan, nil
}

// prepare runs one document through its kind. inScope is false for a document
// whose kind is unknown or the caller cannot view.
func (s *Service) prepare(ctx context.Context, d Doc, allowed map[string]bool) (desiredDoc, bool) {
	k, ok := s.byKey[strings.ToLower(d.Kind)]
	if !ok {
		return desiredDoc{Kind: d.Kind, Name: d.Metadata.Name, Err: Invalid(ReasonUnknownKind, "kind", d.Kind)}, false
	}
	dd := desiredDoc{Kind: k.Name(), Name: strings.TrimSpace(d.Metadata.Name), ExportOnly: k.ExportOnly()}
	if !allowed[k.Name()] {
		return dd, false
	}
	switch {
	case d.APIVersion != APIVersion:
		dd.Err = Invalid(ReasonAPIVersion, "apiVersion", d.APIVersion)
	case dd.Name == "" || len(dd.Name) > maxNameLength:
		dd.Err = Invalid(ReasonMissingName, "metadata.name", "")
	case k.ExportOnly():
	default:
		p, err := k.Prepare(ctx, dd.Name, d.Spec)
		var se *SpecError
		switch {
		case errors.As(err, &se):
			dd.Err = se
		case err != nil:
			dd.Err = Invalid(ReasonInvalidSpec, "", redact.ErrorDetail(err.Error()))
		default:
			spec, cerr := canonicalSpec(p.Spec)
			if cerr != nil {
				dd.Err = Invalid(ReasonInvalidSpec, "", redact.ErrorDetail(cerr.Error()))
				break
			}
			p.Spec = spec
			dd.Prepared = p
		}
	}
	return dd, true
}

// stepPermission is the key a step needs: delete takes the kind's delete key.
func stepPermission(k Kind, action string) rbac.Permission {
	if action == ActionDelete {
		return k.Permissions().Delete
	}
	return k.Permissions().Manage
}

// assessSteps asks each guarded kind whether its applicable steps widen access
// and which keys they also need, from the current and desired specs.
func (s *Service) assessSteps(plan *Plan, in planInput) {
	for i := range plan.Steps {
		st := &plan.Steps[i]
		if !st.Applicable() {
			continue
		}
		g, ok := s.byKey[strings.ToLower(st.Kind)].(AccessGuard)
		if !ok {
			continue
		}
		var before, after map[string]any
		for _, r := range in.Current[st.Kind] {
			if r.ID == st.ID && st.ID != "" {
				before = r.Spec
			}
		}
		if st.Action != ActionDelete {
			for _, d := range in.Desired {
				if d.Kind == st.Kind && d.Name == st.Name && d.Err == nil {
					after = d.Prepared.Spec
				}
			}
		}
		widens, also := g.Assess(st.Action, before, after)
		st.Widens = widens
		for _, p := range also {
			st.AlsoRequires = append(st.AlsoRequires, string(p))
		}
		sort.Strings(st.AlsoRequires)
		if widens {
			plan.Summary.Widening++
		}
	}
	narrowingFirst(plan.Steps, s.byKey)
}

// narrowingFirst moves each guarded kind's widening steps after its other steps,
// keeping their slots, so a deny lands before the allow beside it and a failed
// narrowing step stops the apply before anything is widened.
func narrowingFirst(steps []Step, byKey map[string]Kind) {
	slots := map[string][]int{}
	for i, st := range steps {
		if _, ok := byKey[strings.ToLower(st.Kind)].(AccessGuard); ok {
			slots[st.Kind] = append(slots[st.Kind], i)
		}
	}
	for _, idx := range slots {
		ordered := make([]Step, 0, len(idx))
		for _, widening := range []bool{false, true} {
			for _, i := range idx {
				if steps[i].Widens == widening {
					ordered = append(ordered, steps[i])
				}
			}
		}
		for n, i := range idx {
			steps[i] = ordered[n]
		}
	}
}

// authorizeSteps marks each applicable step with the key it needs and whether
// the caller holds it on the step's environment. AlsoRequires keys are checked
// globally, because what they guard (a policy) applies in every environment.
func (s *Service) authorizeSteps(ctx context.Context, plan *Plan, can Authorizer) error {
	for i := range plan.Steps {
		st := &plan.Steps[i]
		if !st.Applicable() {
			continue
		}
		k := s.byKey[strings.ToLower(st.Kind)]
		perm := stepPermission(k, st.Action)
		st.Permission = string(perm)
		ok, err := can(ctx, st.EnvironmentID, perm)
		if err != nil {
			return err
		}
		for _, extra := range st.AlsoRequires {
			if !ok {
				break
			}
			if ok, err = can(ctx, "", rbac.Permission(extra)); err != nil {
				return err
			}
		}
		st.Allowed = ok
		if !ok {
			plan.Summary.Denied++
		}
	}
	return nil
}

// Apply re-plans docs, refuses when the fingerprint differs from the reviewed
// one or any document is invalid, then runs every allowed step in plan order.
// It stops at the first failure; later steps are reported as not run.
func (s *Service) Apply(ctx context.Context, docs []Doc, prune bool, fp string, can Authorizer, audit StepAuditor) (ApplyResult, error) {
	return s.ApplyAccepting(ctx, docs, prune, fp, false, can, audit)
}

// ApplyAccepting is Apply for a caller who may accept widening steps. An
// allowed step that widens access is refused unless acceptWidening is set, so
// a plan that grants access is never applied by a caller who did not say so.
func (s *Service) ApplyAccepting(ctx context.Context, docs []Doc, prune bool, fp string, acceptWidening bool, can Authorizer, audit StepAuditor) (ApplyResult, error) {
	plan, err := s.Plan(ctx, docs, prune, can)
	if err != nil {
		return ApplyResult{}, err
	}
	if fp == "" || plan.Fingerprint != fp {
		return ApplyResult{}, ErrStalePlan
	}
	if plan.Summary.Invalid > 0 {
		return ApplyResult{}, ErrPlanInvalid
	}
	if !acceptWidening {
		for _, st := range plan.Steps {
			if st.Widens && st.Allowed {
				return ApplyResult{}, ErrWideningNotAccepted
			}
		}
	}
	desired := map[string]map[string]any{}
	for _, d := range docs {
		k, ok := s.byKey[strings.ToLower(d.Kind)]
		if !ok {
			continue
		}
		dd, _ := s.prepare(ctx, d, map[string]bool{k.Name(): true})
		desired[k.Name()+"\x1f"+dd.Name] = dd.Prepared.Spec
	}
	current := map[string]map[string]any{}
	for _, name := range plan.Kinds {
		k := s.byKey[strings.ToLower(name)]
		list, err := k.Current(ctx)
		if err != nil {
			return ApplyResult{}, fmt.Errorf("listing %s: %w", k.Name(), err)
		}
		for _, r := range list {
			current[k.Name()+"\x1f"+r.ID] = r.Spec
		}
	}
	res := ApplyResult{Fingerprint: plan.Fingerprint, Results: []StepResult{}}
	failed := false
	for _, st := range plan.Steps {
		if !st.Applicable() {
			continue
		}
		r := StepResult{Step: st}
		k := s.byKey[strings.ToLower(st.Kind)]
		switch {
		case failed:
			r.Status = StatusPending
		case !st.Allowed:
			r.Status = StatusSkipped
			res.Skipped++
		default:
			op := Operation{Action: st.Action, ID: st.ID, Name: st.Name, EnvironmentID: st.EnvironmentID,
				Spec: desired[st.Kind+"\x1f"+st.Name], Current: current[st.Kind+"\x1f"+st.ID]}
			id, err := k.Apply(ctx, op)
			if err != nil {
				r.Status, r.Error = StatusFailed, redact.ErrorDetail(err.Error())
				res.Failed++
				failed = true
			} else {
				r.Status, r.EntityID = StatusApplied, id
				res.Applied++
			}
			if audit != nil {
				audit(k, r)
			}
		}
		res.Results = append(res.Results, r)
	}
	return res, nil
}
