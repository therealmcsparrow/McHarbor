// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package configsync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// desiredDoc is one uploaded document after its kind prepared it.
type desiredDoc struct {
	Kind       string
	Name       string
	Prepared   Prepared
	Err        *SpecError
	ExportOnly bool
}

// planInput is everything buildPlan compares, gathered by the service so the
// comparison itself is pure and testable without a database.
type planInput struct {
	Scope     []string
	Desired   []desiredDoc
	Current   map[string][]Resource
	Immutable map[string][]string
	Prune     bool
	// Preserve names, per kind, why an unmanaged resource must survive prune.
	Preserve map[string]func(Resource) string
}

// canonicalSpec passes a spec through JSON so a YAML int and a JSON float, or a
// typed struct and a decoded map, compare equal.
func canonicalSpec(spec map[string]any) (map[string]any, error) {
	if spec == nil {
		return map[string]any{}, nil
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("spec is not plain data: %w", err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("spec is not a mapping: %w", err)
	}
	return out, nil
}

// SpecFrom converts a typed value into a canonical spec map. Kinds use it so
// their exported form and their prepared form share one encoding.
func SpecFrom(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encoding spec: %w", err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decoding spec: %w", err)
	}
	return out, nil
}

// SpecInto decodes a spec map into a typed value, refusing fields the type does not have.
func SpecInto(spec map[string]any, v any) error {
	raw, err := json.Marshal(spec)
	if err != nil {
		return fmt.Errorf("encoding spec: %w", err)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("decoding spec: %w", err)
	}
	return nil
}

// flatten maps every leaf of a spec to its JSON. Lists are leaves: an element
// moving is a change of the list, which is how an operator reads it.
func flatten(prefix string, v any, out map[string]string) {
	if m, ok := v.(map[string]any); ok {
		for k, child := range m {
			p := k
			if prefix != "" {
				p = prefix + "." + k
			}
			flatten(p, child, out)
		}
		return
	}
	raw, err := json.Marshal(v)
	if err != nil {
		raw = []byte(fmt.Sprint(v))
	}
	out[prefix] = string(raw)
}

// diffSpecs lists the paths that differ between before and after, sorted.
func diffSpecs(before, after map[string]any) []FieldDiff {
	b, a := map[string]string{}, map[string]string{}
	flatten("", before, b)
	flatten("", after, a)
	paths := map[string]bool{}
	for p := range b {
		paths[p] = true
	}
	for p := range a {
		paths[p] = true
	}
	var out []FieldDiff
	for p := range paths {
		if b[p] != a[p] {
			out = append(out, FieldDiff{Path: p, Before: b[p], After: a[p]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// touchesImmutable returns the first immutable field a diff changes.
func touchesImmutable(diff []FieldDiff, immutable []string) string {
	for _, d := range diff {
		for _, f := range immutable {
			if d.Path == f || strings.HasPrefix(d.Path, f+".") {
				return f
			}
		}
	}
	return ""
}

// fingerprint hashes the desired documents and the current state of every kind
// in scope, so a plan made against one state cannot be applied to another.
func fingerprint(in planInput) string {
	inScope := map[string]bool{}
	for _, k := range in.Scope {
		inScope[k] = true
	}
	var lines []string
	for _, d := range in.Desired {
		body := ""
		if d.Err != nil {
			body = "!" + d.Err.Reason + ":" + d.Err.Field
		} else {
			raw, err := json.Marshal(d.Prepared.Spec)
			if err != nil {
				raw = []byte("!unencodable")
			}
			body = d.Prepared.EnvironmentID + "\x1f" + string(raw)
		}
		lines = append(lines, "d\x1f"+d.Kind+"\x1f"+d.Name+"\x1f"+body)
	}
	for kind, list := range in.Current {
		if !inScope[kind] {
			continue
		}
		for _, r := range list {
			raw, err := json.Marshal(r.Spec)
			if err != nil {
				raw = []byte("!unencodable")
			}
			lines = append(lines, "c\x1f"+kind+"\x1f"+r.Name+"\x1f"+r.ID+"\x1f"+r.EnvironmentID+"\x1f"+string(raw))
		}
	}
	sort.Strings(lines)
	lines = append(lines, fmt.Sprintf("prune\x1f%t", in.Prune))
	sum := sha256.Sum256([]byte(strings.Join(lines, "\x1e")))
	return hex.EncodeToString(sum[:])
}

// buildPlan compares desired documents with current resources, kind by kind in
// scope order. A resource the files do not mention is deleted only with prune;
// otherwise it is reported unmanaged and left alone.
func buildPlan(in planInput) Plan {
	plan := Plan{Fingerprint: fingerprint(in), Prune: in.Prune, Kinds: in.Scope, Steps: []Step{}, SkippedKinds: []SkippedKind{}, Warnings: []Warning{}}
	for _, kind := range in.Scope {
		desiredByName := map[string][]desiredDoc{}
		exportOnly := false
		for _, d := range in.Desired {
			if d.Kind == kind {
				desiredByName[d.Name] = append(desiredByName[d.Name], d)
				exportOnly = exportOnly || d.ExportOnly
			}
		}
		currentByName := map[string][]Resource{}
		for _, r := range in.Current[kind] {
			currentByName[r.Name] = append(currentByName[r.Name], r)
		}
		for _, name := range sortedKeys(desiredByName) {
			plan.Steps = append(plan.Steps, planDesired(kind, name, desiredByName[name], currentByName[name], in.Immutable[kind], &plan.Summary)...)
		}
		if exportOnly {
			continue
		}
		for _, name := range sortedKeys(currentByName) {
			if _, ok := desiredByName[name]; ok {
				continue
			}
			for _, r := range currentByName[name] {
				if keep := in.Preserve[kind]; in.Prune && keep != nil {
					if reason := keep(r); reason != "" {
						plan.Summary.ReadOnly++
						plan.Steps = append(plan.Steps, Step{Action: ActionReadOnly, Kind: kind, Name: name, ID: r.ID, EnvironmentID: r.EnvironmentID, Reason: reason})
						continue
					}
				}
				action := ActionUnmanaged
				if in.Prune {
					action = ActionDelete
					plan.Summary.Delete++
				} else {
					plan.Summary.Unmanaged++
				}
				plan.Steps = append(plan.Steps, Step{Action: action, Kind: kind, Name: name, ID: r.ID, EnvironmentID: r.EnvironmentID})
			}
		}
	}
	return plan
}

// planDesired plans one name of one kind. ds holds every uploaded document of
// that name, cur every existing resource of it.
func planDesired(kind, name string, ds []desiredDoc, cur []Resource, immutable []string, sum *Summary) []Step {
	d := ds[0]
	invalid := func(reason, field, detail string) []Step {
		sum.Invalid++
		return []Step{{Action: ActionInvalid, Kind: kind, Name: name, Reason: reason, Field: field, Detail: detail}}
	}
	switch {
	case len(ds) > 1:
		return invalid(ReasonDuplicateDocument, "", "")
	case d.Err != nil:
		return invalid(d.Err.Reason, d.Err.Field, d.Err.Detail)
	case d.ExportOnly:
		sum.ReadOnly++
		return []Step{{Action: ActionReadOnly, Kind: kind, Name: name, Reason: ReasonExportOnly}}
	case len(cur) > 1:
		return invalid(ReasonAmbiguousName, "", "")
	case len(cur) == 0:
		sum.Create++
		return []Step{{Action: ActionCreate, Kind: kind, Name: name, EnvironmentID: d.Prepared.EnvironmentID,
			Diff: diffSpecs(nil, d.Prepared.Spec)}}
	}
	diff := diffSpecs(cur[0].Spec, d.Prepared.Spec)
	if len(diff) == 0 {
		sum.Unchanged++
		return nil
	}
	if field := touchesImmutable(diff, immutable); field != "" {
		return invalid(ReasonImmutableField, field, "")
	}
	sum.Change++
	return []Step{{Action: ActionChange, Kind: kind, Name: name, ID: cur[0].ID, EnvironmentID: cur[0].EnvironmentID, Diff: diff}}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
