// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Field-level diff of an Argo CD application, from managed-resources' liveState and
// targetState. Only fields the target declares are compared: the live object carries
// defaults and controller-written fields Git never mentions, and listing those would bury
// the real drift. A Secret is never rendered field by field (F5): its state is reported,
// its values are not.

// Caps that keep one drawer readable and one response bounded.
const (
	maxDiffResources      = 500
	maxDiffFieldsPerEntry = 200
	maxDiffValueRunes     = 512
)

// Resource diff states.
const (
	diffModified = "modified"
	diffMissing  = "missing"
	diffExtra    = "extra"
)

// ArgoFieldDiff is one leaf that differs: what Git wants and what runs.
type ArgoFieldDiff struct {
	Path   string `json:"path"`
	Target string `json:"target"`
	Live   string `json:"live"`
	// InLive is false when the live object lacks the field Git declares.
	InLive bool `json:"inLive"`
	// Redacted means the field holds Helm values, which routinely carry credentials:
	// the diff says the value changed and never what it is.
	Redacted bool `json:"redacted,omitempty"`
}

// Helm values live under these paths of an Argo CD Application and a Flux HelmRelease.
// They are redacted unless the operator holds kubernetes.gitops.manage and asks for a reveal.
var (
	reArgoHelmValues = regexp.MustCompile(`^spec\.(source|sources\[\d+\])\.helm\.(values|valuesObject|parameters|fileParameters)(\.|\[|$)`)
	reFluxHelmValues = regexp.MustCompile(`^spec\.(values|valuesFrom)(\.|\[|$)`)
)

// sensitiveDiffPath reports whether a field of this resource carries Helm values.
func sensitiveDiffPath(group, kind, path string) bool {
	switch {
	case group == "argoproj.io" && kind == "Application":
		return reArgoHelmValues.MatchString(path)
	case group == "helm.toolkit.fluxcd.io" && kind == "HelmRelease":
		return reFluxHelmValues.MatchString(path)
	}
	return false
}

// ArgoResourceDiff is one resource whose live state differs from Git.
type ArgoResourceDiff struct {
	Group     string          `json:"group"`
	Kind      string          `json:"kind"`
	Namespace string          `json:"namespace"`
	Name      string          `json:"name"`
	State     string          `json:"state"`
	Redacted  bool            `json:"redacted,omitempty"`
	Truncated bool            `json:"truncated,omitempty"`
	Fields    []ArgoFieldDiff `json:"fields"`
}

// ArgoDiff is the diff route's payload. Available false means no token is stored for
// the cluster, so only resource-level drift can be shown.
type ArgoDiff struct {
	Available bool               `json:"available"`
	Resources []ArgoResourceDiff `json:"resources"`
	Truncated bool               `json:"truncated,omitempty"`
}

// ignoredDiffPaths are written by the API server or controllers and are never drift.
var ignoredDiffPaths = []string{
	"status",
	"metadata.managedFields",
	"metadata.resourceVersion",
	"metadata.uid",
	"metadata.generation",
	"metadata.creationTimestamp",
	"metadata.selfLink",
	"metadata.ownerReferences",
	"metadata.annotations.kubectl.kubernetes.io/last-applied-configuration",
}

func ignoredDiffPath(path string) bool {
	for _, p := range ignoredDiffPaths {
		if path == p || strings.HasPrefix(path, p+".") || strings.HasPrefix(path, p+"[") {
			return true
		}
	}
	return false
}

// diffManagedResources turns managed-resources into the drawer's diff. Hooks are skipped,
// as in the resource-level drift.
func diffManagedResources(items []argoManagedResource) ArgoDiff { return diffManaged(items, false) }

// diffManaged is diffManagedResources with an optional reveal: Helm values are then shown, with the
// values under credential-named keys still hidden.
func diffManaged(items []argoManagedResource, reveal bool) ArgoDiff {
	out := ArgoDiff{Available: true, Resources: []ArgoResourceDiff{}}
	for _, item := range items {
		if item.Hook {
			continue
		}
		entry, differs := diffOne(item, reveal)
		if !differs {
			continue
		}
		if len(out.Resources) >= maxDiffResources {
			out.Truncated = true
			break
		}
		out.Resources = append(out.Resources, entry)
	}
	return out
}

func diffOne(item argoManagedResource, reveal bool) (ArgoResourceDiff, bool) {
	entry := ArgoResourceDiff{
		Group: item.Group, Kind: item.Kind, Namespace: item.Namespace, Name: item.Name, Fields: []ArgoFieldDiff{},
	}
	target, hasTarget := decodeState(item.TargetState)
	live, hasLive := decodeState(item.LiveState)
	switch {
	case !hasTarget && !hasLive:
		return entry, false
	case !hasLive:
		entry.State = diffMissing
	case !hasTarget:
		entry.State = diffExtra
	default:
		entry.State = diffModified
	}
	if item.Group == "" && item.Kind == "Secret" {
		entry.Redacted = true
		if entry.State != diffModified {
			return entry, true
		}
		// A Secret's fields are compared to know whether it differs, never returned.
		return entry, item.Modified || len(fieldDiffs(target, live)) > 0
	}
	if entry.State != diffModified {
		return entry, true
	}
	fields := fieldDiffs(target, live)
	var targetLeaves, liveLeaves map[string]any
	if reveal {
		targetLeaves, liveLeaves = map[string]any{}, map[string]any{}
		flatten("", target, targetLeaves)
		flatten("", live, liveLeaves)
	}
	for i := range fields {
		if !sensitiveDiffPath(item.Group, item.Kind, fields[i].Path) {
			continue
		}
		if reveal {
			revealField(&fields[i], targetLeaves, liveLeaves)
			continue
		}
		fields[i].Target, fields[i].Live, fields[i].Redacted = "", "", true
	}
	if len(fields) > maxDiffFieldsPerEntry {
		fields = fields[:maxDiffFieldsPerEntry]
		entry.Truncated = true
	}
	entry.Fields = fields
	return entry, item.Modified || len(fields) > 0
}

// decodeState parses one of managed-resources' JSON-string manifests; "" and "null" are absent.
func decodeState(raw string) (any, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil, false
	}
	var v any
	if json.Unmarshal([]byte(raw), &v) != nil || v == nil {
		return nil, false
	}
	return v, true
}

// fieldDiffs compares every leaf the target declares against the live object.
func fieldDiffs(target, live any) []ArgoFieldDiff {
	targetLeaves := map[string]any{}
	liveLeaves := map[string]any{}
	flatten("", target, targetLeaves)
	flatten("", live, liveLeaves)
	paths := make([]string, 0, len(targetLeaves))
	for p := range targetLeaves {
		if !ignoredDiffPath(p) {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	var out []ArgoFieldDiff
	for _, p := range paths {
		want := renderLeaf(targetLeaves[p])
		got, inLive := liveLeaves[p]
		if inLive && renderLeaf(got) == want {
			continue
		}
		d := ArgoFieldDiff{Path: p, Target: want, InLive: inLive}
		if inLive {
			d.Live = renderLeaf(got)
		}
		out = append(out, d)
	}
	return out
}

// flatten writes each scalar, empty map and empty list under its dotted path.
func flatten(prefix string, v any, into map[string]any) {
	switch node := v.(type) {
	case map[string]any:
		if len(node) == 0 && prefix != "" {
			into[prefix] = node
			return
		}
		for k, child := range node {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			flatten(key, child, into)
		}
	case []any:
		if len(node) == 0 {
			into[prefix] = node
			return
		}
		for i, child := range node {
			flatten(prefix+"["+strconv.Itoa(i)+"]", child, into)
		}
	default:
		into[prefix] = node
	}
}

// renderLeaf prints a leaf as JSON, capped so one long value cannot fill the drawer.
func renderLeaf(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	runes := []rune(string(raw))
	if len(runes) > maxDiffValueRunes {
		return string(runes[:maxDiffValueRunes]) + "…"
	}
	return string(raw)
}
