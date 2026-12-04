// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package bootstrap

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/modules/configsync"
	"github.com/therealmcsparrow/mcharbor/modules/workflows"
)

// workflowStore is the slice of workflows.Service the Workflow kind uses.
type workflowStore interface {
	List(ctx context.Context, status string, page, perPage int) ([]workflows.Workflow, int64, error)
	Import(ctx context.Context, input workflows.WorkflowExport) (*workflows.Workflow, error)
	Update(ctx context.Context, id string, input workflows.UpdateInput) (*workflows.Workflow, error)
	Delete(ctx context.Context, id string) (bool, error)
}

// secretExistence answers whether a vault secret of that name exists at any scope.
type secretExistence interface {
	SecretExists(ctx context.Context, name string) (bool, error)
}

// workflowKind syncs workflow definitions; it is the Workflow half of the
// configuration-as-code bridge (see NewConfigSyncKinds), kept in its own file with the
// canvas redaction it needs. Node parameters that look like
// credentials are exported as ${secret:NAME} references, never in clear, and an
// import is refused for any reference that neither the vault nor the workflow's
// own stored value can answer.
type workflowKind struct {
	svc     workflowStore
	secrets secretExistence
}

// workflowSpec is a workflow as a file carries it. Canvas is the editor's own
// document, so a file round-trips everything the canvas stores.
type workflowSpec struct {
	Description string         `json:"description"`
	Status      string         `json:"status"`
	Canvas      map[string]any `json:"canvas"`
	Variables   map[string]any `json:"variables"`
}

var workflowStatuses = map[string]bool{"draft": true, "active": true, "inactive": true, "paused": true}

func (workflowKind) Name() string        { return "Workflow" }
func (workflowKind) Dir() string         { return "workflows" }
func (workflowKind) AuditEntity() string { return "workflow" }
func (workflowKind) ExportOnly() bool    { return false }
func (workflowKind) Permissions() configsync.Permissions {
	return configsync.Permissions{View: rbac.PermWorkflowsView, Manage: rbac.PermWorkflowsManage, Delete: rbac.PermWorkflowsDelete}
}

// stored decodes a workflow's canvas and variables; an empty field reads as an empty object.
func storedWorkflow(wf workflows.Workflow) (map[string]any, map[string]any, error) {
	canvas, vars := map[string]any{}, map[string]any{}
	if strings.TrimSpace(wf.CanvasData) != "" {
		if err := json.Unmarshal([]byte(wf.CanvasData), &canvas); err != nil {
			return nil, nil, fmt.Errorf("workflow %s: canvas is not a JSON object: %w", wf.Name, err)
		}
	}
	if strings.TrimSpace(wf.Variables) != "" {
		if err := json.Unmarshal([]byte(wf.Variables), &vars); err != nil {
			return nil, nil, fmt.Errorf("workflow %s: variables are not a JSON object: %w", wf.Name, err)
		}
	}
	return canvas, vars, nil
}

func (k workflowKind) all(ctx context.Context) ([]workflows.Workflow, error) {
	list, _, err := k.svc.List(ctx, "", 1, 1000)
	if err != nil {
		return nil, fmt.Errorf("listing workflows: %w", err)
	}
	return list, nil
}

func (k workflowKind) Current(ctx context.Context) ([]configsync.Resource, error) {
	list, err := k.all(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]configsync.Resource, 0, len(list))
	for _, wf := range list {
		canvas, vars, err := storedWorkflow(wf)
		if err != nil {
			return nil, err
		}
		canvas, vars, _ = redactWorkflow(wf.Name, canvas, vars)
		spec, err := configsync.SpecFrom(workflowSpec{Description: wf.Description, Status: wf.Status, Canvas: canvas, Variables: vars})
		if err != nil {
			return nil, err
		}
		out = append(out, configsync.Resource{ID: wf.ID, Name: wf.Name, Spec: spec})
	}
	return out, nil
}

// storedPlaintext returns, for the one workflow named name, the plaintext behind
// each placeholder its export writes; none when the name is new or ambiguous.
func (k workflowKind) storedPlaintext(ctx context.Context, name string) (map[string]string, error) {
	list, err := k.all(ctx)
	if err != nil {
		return nil, err
	}
	var match *workflows.Workflow
	for i := range list {
		if list[i].Name == name {
			if match != nil {
				return map[string]string{}, nil
			}
			match = &list[i]
		}
	}
	if match == nil {
		return map[string]string{}, nil
	}
	canvas, vars, err := storedWorkflow(*match)
	if err != nil {
		return nil, err
	}
	_, _, plain := redactWorkflow(name, canvas, vars)
	return plain, nil
}

func (k workflowKind) Prepare(ctx context.Context, name string, spec map[string]any) (configsync.Prepared, error) {
	var s workflowSpec
	if err := configsync.SpecInto(spec, &s); err != nil {
		return configsync.Prepared{}, configsync.Invalid(configsync.ReasonInvalidSpec, "spec", err.Error())
	}
	if s.Status == "" {
		s.Status = "draft"
	}
	if !workflowStatuses[s.Status] {
		return configsync.Prepared{}, configsync.Invalid(configsync.ReasonInvalidSpec, "status", s.Status)
	}
	if s.Canvas == nil {
		s.Canvas = map[string]any{"nodes": []any{}, "edges": []any{}}
	}
	if _, ok := s.Canvas["nodes"].([]any); !ok && s.Canvas["nodes"] != nil {
		return configsync.Prepared{}, configsync.Invalid(configsync.ReasonInvalidSpec, "canvas.nodes", "")
	}
	if s.Variables == nil {
		s.Variables = map[string]any{}
	}
	plain, err := k.storedPlaintext(ctx, name)
	if err != nil {
		return configsync.Prepared{}, err
	}
	var specErr *configsync.SpecError
	refs := map[string]string{}
	walkWorkflow(s.Canvas, s.Variables, func(path, key, value string) string {
		if specErr == nil && sensitiveLeaf(key, value) {
			specErr = configsync.Invalid(configsync.ReasonSecretLiteral, path, "")
		}
		if _, kept := plain[path]; kept && value == workflowPlaceholder(name, path) {
			return value
		}
		for _, ref := range secretReferenceAny.FindAllString(value, -1) {
			if _, seen := refs[ref]; !seen {
				refs[ref] = path
			}
		}
		return value
	})
	if specErr != nil {
		return configsync.Prepared{}, specErr
	}
	if err := k.checkReferences(ctx, refs); err != nil {
		return configsync.Prepared{}, err
	}
	out, err := configsync.SpecFrom(s)
	return configsync.Prepared{Spec: out}, err
}

// checkReferences refuses the first reference no vault secret answers, in path
// order so the same file always names the same field.
func (k workflowKind) checkReferences(ctx context.Context, refs map[string]string) error {
	if len(refs) == 0 {
		return nil
	}
	ordered := make([]string, 0, len(refs))
	for ref := range refs {
		ordered = append(ordered, ref)
	}
	sort.Slice(ordered, func(i, j int) bool { return refs[ordered[i]] < refs[ordered[j]] })
	for _, ref := range ordered {
		name := strings.TrimSuffix(strings.TrimPrefix(ref, "${secret:"), "}")
		ok := false
		if k.secrets != nil {
			exists, err := k.secrets.SecretExists(ctx, name)
			if err != nil {
				return err
			}
			ok = exists
		}
		if !ok {
			return configsync.Invalid(configsync.ReasonUnresolvedSecret, refs[ref], name)
		}
	}
	return nil
}

// restoreWorkflow puts the stored plaintext back wherever the file still holds
// that path's own placeholder, so an edit elsewhere never discards a credential.
func restoreWorkflow(name string, s workflowSpec, plain map[string]string) (string, string, error) {
	canvas, vars := walkWorkflow(s.Canvas, s.Variables, func(path, _, value string) string {
		if p, ok := plain[path]; ok && value == workflowPlaceholder(name, path) {
			return p
		}
		return value
	})
	rawCanvas, err := json.Marshal(canvas)
	if err != nil {
		return "", "", fmt.Errorf("encoding canvas: %w", err)
	}
	if vars == nil {
		vars = map[string]any{}
	}
	rawVars, err := json.Marshal(vars)
	if err != nil {
		return "", "", fmt.Errorf("encoding variables: %w", err)
	}
	return string(rawCanvas), string(rawVars), nil
}

func (k workflowKind) Apply(ctx context.Context, op configsync.Operation) (string, error) {
	if op.Action == configsync.ActionDelete {
		ok, err := k.svc.Delete(ctx, op.ID)
		if err == nil && !ok {
			err = fmt.Errorf("workflow %s no longer exists", op.Name)
		}
		return op.ID, err
	}
	var s workflowSpec
	if err := configsync.SpecInto(op.Spec, &s); err != nil {
		return "", err
	}
	plain := map[string]string{}
	if op.Action == configsync.ActionChange {
		var err error
		if plain, err = k.storedPlaintext(ctx, op.Name); err != nil {
			return "", err
		}
	}
	canvas, vars, err := restoreWorkflow(op.Name, s, plain)
	if err != nil {
		return "", err
	}
	if op.Action == configsync.ActionCreate {
		wf, err := k.svc.Import(ctx, workflows.WorkflowExport{Kind: "mcharbor.workflow", Version: 1, Workflow: workflows.WorkflowExportRecord{
			Name: op.Name, Description: s.Description, CanvasData: canvas, Variables: vars,
		}})
		if err != nil {
			return "", err
		}
		if s.Status != wf.Status {
			if _, err := k.svc.Update(ctx, wf.ID, workflows.UpdateInput{Status: &s.Status}); err != nil {
				return wf.ID, err
			}
		}
		return wf.ID, nil
	}
	updated, err := k.svc.Update(ctx, op.ID, workflows.UpdateInput{
		Description: &s.Description, Status: &s.Status, CanvasData: &canvas, Variables: &vars,
	})
	if err != nil {
		return op.ID, err
	}
	if updated == nil {
		return op.ID, fmt.Errorf("workflow %s no longer exists", op.Name)
	}
	return op.ID, nil
}

// The backend has no per-node list of secret fields: `secret: true` lives only in
// the frontend node definitions and plugin bundles. So a workflow export decides
// by key name and by value shape, and errs toward withholding: a field that only
// looks secret is exported as a reference too, never in clear.
var (
	workflowSecretKeyRe = regexp.MustCompile(`(?i)(pass(word|wd|phrase)|secret|token|api[_-]?key|private[_-]?key|access[_-]?key|credential|authorization|bearer|cookie|signing[_-]?key|webhook[_-]?key)`)
	urlCredentialsRe    = regexp.MustCompile(`://[^/\s:@]+:[^/\s@]+@`)
	secretReferenceAny  = regexp.MustCompile(`\$\{secret:[A-Z][A-Z0-9_]{0,63}\}`)
)

// sensitiveLeaf reports whether a string under key must never be exported in clear.
func sensitiveLeaf(key, value string) bool {
	if value == "" || configsync.IsSecretReference(value) {
		return false
	}
	return workflowSecretKeyRe.MatchString(key) || urlCredentialsRe.MatchString(value)
}

// workflowPlaceholder is the reference an export writes for the secret at path of
// workflow name. It is deterministic, so a re-export of an unchanged workflow is
// no change, and hashed, so two long paths cannot truncate into one name.
func workflowPlaceholder(workflow, path string) string {
	sum := sha256.Sum256([]byte(workflow + "\x1f" + path))
	key := path
	if i := strings.LastIndex(key, "."); i >= 0 {
		key = key[i+1:]
	}
	return configsync.SecretReference("WF_" + strings.ToUpper(hex.EncodeToString(sum[:4])) + "_" + key)
}

// stringVisitor sees one string leaf: its path, the nearest map key above it and
// its value, and returns the value to keep.
type stringVisitor func(path, key, value string) string

// walkStrings rebuilds v with every string leaf passed through fn. Maps and
// slices are copied, so the tree a caller read from the service is never edited.
func walkStrings(path, key string, v any, fn stringVisitor) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out[k] = walkStrings(path+"."+k, k, t[k], fn)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, child := range t {
			out[i] = walkStrings(path+"."+strconv.Itoa(i), key, child, fn)
		}
		return out
	case string:
		return fn(path, key, t)
	default:
		return v
	}
}

// walkWorkflow applies fn to the parts of a workflow that can hold a credential:
// each node's config, addressed by node id so reordering nodes moves nothing,
// and the variables. Everything else in the canvas is layout and is left alone.
func walkWorkflow(canvas, variables map[string]any, fn stringVisitor) (map[string]any, map[string]any) {
	outCanvas := make(map[string]any, len(canvas))
	for k, v := range canvas {
		outCanvas[k] = v
	}
	if nodes, ok := canvas["nodes"].([]any); ok {
		rebuilt := make([]any, len(nodes))
		for i, n := range nodes {
			node, ok := n.(map[string]any)
			if !ok {
				rebuilt[i] = n
				continue
			}
			copyNode := make(map[string]any, len(node))
			for k, v := range node {
				copyNode[k] = v
			}
			id, _ := node["id"].(string)
			if id == "" {
				id = "#" + strconv.Itoa(i)
			}
			if cfg, ok := node["config"]; ok {
				copyNode["config"] = walkStrings("canvas.nodes."+id+".config", "config", cfg, fn)
			}
			rebuilt[i] = copyNode
		}
		outCanvas["nodes"] = rebuilt
	}
	var outVars map[string]any
	if variables != nil {
		outVars, _ = walkStrings("variables", "variables", variables, fn).(map[string]any)
	}
	return outCanvas, outVars
}

// redactWorkflow replaces every sensitive literal with its placeholder, and
// returns the plaintext each placeholder stood for, by path.
func redactWorkflow(name string, canvas, variables map[string]any) (map[string]any, map[string]any, map[string]string) {
	plain := map[string]string{}
	c, v := walkWorkflow(canvas, variables, func(path, key, value string) string {
		if !sensitiveLeaf(key, value) {
			return value
		}
		plain[path] = value
		return workflowPlaceholder(name, path)
	})
	return c, v, plain
}
