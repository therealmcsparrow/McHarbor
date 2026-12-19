// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/client"
	"gopkg.in/yaml.v3"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Reasons a stack under the data root is listed as not movable; each is an i18n reason key
// the move sheet translates.
const (
	ReasonComposeUnparsed     = dr.ReasonComposeUnparsed
	ReasonComposeInclude      = dr.ReasonComposeInclude
	ReasonComposeInterpolated = dr.ReasonComposeInterpolated
	ReasonNamedVolume         = dr.ReasonNamedVolume
)

var (
	errComposeUnparsed      = errors.New("the compose file cannot be rewritten safely")
	errComposeInclude       = errors.New("the compose file pulls in another file the move cannot rewrite")
	errComposeInterpolated  = errors.New("a bind source is interpolated, so where it points is unknown")
	errNamedVolumeUnderRoot = errors.New("a named volume is bound to a folder under the root; the daemon keeps its old device")
	errBadPrefix            = errors.New("a data-root prefix must be an absolute path other than /")
)

// healthCallTimeout bounds each Docker call of one health sample.
const healthCallTimeout = 30 * time.Second

type stackParticipant struct {
	svc *Service
	mu  sync.Mutex
	// baselines holds each sampled container's restart count per workload, so Healthy can
	// tell a container that keeps restarting from one that stays up.
	baselines map[string]map[string]int
}

// NewDataRootParticipant lets a data-root move stop, repoint and restart McHarbor stacks; the
// redeploy runs the ordinary `up -d`, so the compose snapshot and host-access guard still apply.
func NewDataRootParticipant(svc *Service) dr.Participant {
	return &stackParticipant{svc: svc, baselines: map[string]map[string]int{}}
}

// Kind names stacks in a move plan.
func (p *stackParticipant) Kind() string { return "stack" }

type participantStack struct {
	id, name, projectPath, composeFile, dataDir string
}

func (r participantStack) composePath() string {
	if filepath.IsAbs(r.composeFile) {
		return r.composeFile
	}
	return filepath.Join(r.projectPath, r.composeFile)
}

// projectName is the compose project the stack runs as: its folder name, which a rename of
// the stack does not move.
func (r participantStack) projectName() string {
	return strings.ToLower(filepath.Base(r.projectPath))
}

const participantStackColumns = "id, name, project_path, compose_file, data_dir"

func scanParticipantStack(row interface{ Scan(...any) error }) (participantStack, error) {
	var r participantStack
	err := row.Scan(&r.id, &r.name, &r.projectPath, &r.composeFile, &r.dataDir)
	return r, err
}

func (p *stackParticipant) stacks(ctx context.Context, envID string) ([]participantStack, error) {
	rows, err := p.svc.db.QueryContext(ctx,
		"SELECT "+participantStackColumns+" FROM stacks WHERE environment_id = ? ORDER BY name LIMIT 1000", envID) // SQL identifier: participantStackColumns is a constant column list
	if err != nil {
		return nil, fmt.Errorf("listing stacks on %s: %w", envID, err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []participantStack
	for rows.Next() {
		r, err := scanParticipantStack(rows)
		if err != nil {
			return nil, fmt.Errorf("reading a stack row: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (p *stackParticipant) stack(ctx context.Context, envID, ref string) (participantStack, error) {
	r, err := scanParticipantStack(p.svc.db.QueryRowContext(ctx,
		"SELECT "+participantStackColumns+" FROM stacks WHERE id = ? AND environment_id = ?", ref, envID)) // SQL identifier: participantStackColumns is a constant column list
	if errors.Is(err, sql.ErrNoRows) {
		return r, fmt.Errorf("stack %s is not on environment %s", ref, envID)
	}
	if err != nil {
		return r, fmt.Errorf("reading stack %s: %w", ref, err)
	}
	return r, nil
}

// List returns every stack on envID whose data_dir or a bind source lies under root. One whose
// compose file the move cannot rewrite is still listed, not movable, so the operator sees it.
func (p *stackParticipant) List(ctx context.Context, envID, root string) ([]dr.Workload, error) {
	root = cleanPrefix(root)
	if root == "" {
		return nil, errBadPrefix
	}
	rows, err := p.stacks(ctx, envID)
	if err != nil {
		return nil, err
	}
	agent := p.svc.isAgentEnv(ctx, envID)
	var out []dr.Workload
	for _, r := range rows {
		var paths []string
		if underPrefix(r.dataDir, root) {
			paths = append(paths, slashPath(r.dataDir))
		}
		reason := ""
		content, err := readComposeInput(r.composePath())
		if err != nil {
			reason = ReasonComposeUnparsed
		} else {
			binds, scanErr := scanComposeBinds(content)
			reason = composeReason(scanErr)
			base := slashPath(composeGuardBase(r.projectPath, r.dataDir, agent))
			for _, b := range binds {
				if src := resolveBindSource(b.value, base); src != "" && underPrefix(src, root) {
					paths = append(paths, src)
				}
			}
			for _, dev := range composeVolumeDevices(content) {
				if dev = resolveBindSource(dev, base); dev != "" && underPrefix(dev, root) {
					paths = append(paths, dev)
					if reason == "" {
						reason = ReasonNamedVolume
					}
				}
			}
		}
		if len(paths) == 0 {
			continue
		}
		out = append(out, dr.Workload{Kind: p.Kind(), Ref: r.id, Name: r.name, Paths: outermostPaths(paths), Movable: reason == "", Reason: reason})
	}
	return out, nil
}

// Stop stops the stack's services with compose, leaving its containers to be recreated.
func (p *stackParticipant) Stop(ctx context.Context, envID string, w dr.Workload) error {
	return p.compose(ctx, envID, w, "stop")
}

// Start starts the stack's existing containers again, as after a rollback before the switch.
func (p *stackParticipant) Start(ctx context.Context, envID string, w dr.Workload) error {
	p.forget(w.Ref)
	return p.compose(ctx, envID, w, "start")
}

func (p *stackParticipant) compose(ctx context.Context, envID string, w dr.Workload, verb string) error {
	r, err := p.stack(ctx, envID, w.Ref)
	if err != nil {
		return err
	}
	if err := p.refuseMigrating(ctx, r); err != nil {
		return err
	}
	envVars, err := p.svc.loadEnvVars(ctx, r.id)
	if err != nil {
		return fmt.Errorf("reading the environment of stack %s: %w", r.name, err)
	}
	if res := p.svc.runDockerCompose(ctx, []string{verb}, r.projectPath, envVars, envID); !res.Success {
		return fmt.Errorf("compose %s of stack %s failed: %s", verb, r.name, res.Error)
	}
	return nil
}

// refuseMigrating stops a data-root move's stop, start or repoint of a stack an environment migration
// holds. The data-root move is not exempt: it does not go through the deploy hub, so nothing else
// serializes it with the migration, and two moves of one stack's data at once would copy a volume
// while the other run starts it. The migration never uses this participant, so it refuses nothing of its own.
func (p *stackParticipant) refuseMigrating(ctx context.Context, r participantStack) error {
	if p.svc.migrating(ctx, r.id) {
		return fmt.Errorf("stack %s: %w", r.name, stacksc.ErrStackMigrating)
	}
	return nil
}

// Repoint rewrites data_dir, the project folder of a local pinned stack, and every bind source
// under oldPrefix, then redeploys with `up -d`. A failed redeploy puts the file and the row
// back, so the stack is never left pointing at a copy it could not start from.
func (p *stackParticipant) Repoint(ctx context.Context, envID string, w dr.Workload, oldPrefix, newPrefix string) error {
	oldPrefix, newPrefix = cleanPrefix(oldPrefix), cleanPrefix(newPrefix)
	if oldPrefix == "" || newPrefix == "" {
		return errBadPrefix
	}
	r, err := p.stack(ctx, envID, w.Ref)
	if err != nil {
		return err
	}
	if err := p.refuseMigrating(ctx, r); err != nil {
		return err
	}
	original, err := readComposeInput(r.composePath())
	if err != nil {
		return fmt.Errorf("reading the compose file of stack %s: %w", r.name, err)
	}
	rewritten, err := rewriteComposeBinds(original, oldPrefix, newPrefix)
	if err != nil {
		return fmt.Errorf("stack %s: %w", r.name, err)
	}
	agent := p.svc.isAgentEnv(ctx, envID)
	base := slashPath(composeGuardBase(r.projectPath, r.dataDir, agent))
	for _, dev := range composeVolumeDevices(original) {
		if underPrefix(resolveBindSource(dev, base), oldPrefix) {
			return fmt.Errorf("stack %s: %w", r.name, errNamedVolumeUnderRoot)
		}
	}
	project, dataDir := repointStackPaths(r.projectPath, r.dataDir, agent, oldPrefix, newPrefix)
	moved := r
	moved.projectPath, moved.dataDir = project, dataDir
	target := moved.composePath()
	// A rollback points back at the sealed old copy, which already holds this content.
	if existing, rerr := readComposeInput(target); rerr != nil || !bytes.Equal(existing, rewritten) {
		if err := writeStackFile(target, rewritten, 0o644); err != nil {
			return fmt.Errorf("writing the rewritten compose file of stack %s: %w", r.name, err)
		}
	}
	if err := p.setPaths(ctx, r.id, project, dataDir); err != nil {
		p.restore(ctx, r, target, original)
		return err
	}
	p.forget(w.Ref)
	envVars, err := p.svc.loadEnvVars(ctx, r.id)
	if err != nil {
		p.restore(ctx, r, target, original)
		return fmt.Errorf("reading the environment of stack %s: %w", r.name, err)
	}
	res := p.svc.runDockerCompose(ctx, []string{"up", "-d"}, project, envVars, envID)
	if res.Success {
		return nil
	}
	p.restore(ctx, r, target, original)
	if res.Refusal != nil {
		return res.Refusal
	}
	return fmt.Errorf("redeploying stack %s failed: %s", r.name, res.Error)
}

func (p *stackParticipant) setPaths(ctx context.Context, id, project, dataDir string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := p.svc.db.ExecContext(ctx, "UPDATE stacks SET project_path = ?, data_dir = ?, updated_at = ? WHERE id = ?", project, dataDir, now, id); err != nil {
		return fmt.Errorf("recording the new paths of stack %s: %w", id, err)
	}
	return nil
}

// restore puts r's row and compose file back after a failed repoint. Best-effort: each
// failure is logged, because the caller is already returning the error that caused it.
func (p *stackParticipant) restore(ctx context.Context, r participantStack, written string, original []byte) {
	ctx = context.WithoutCancel(ctx)
	if err := p.setPaths(ctx, r.id, r.projectPath, r.dataDir); err != nil {
		slog.Error("stacks: restoring a stack's paths after a failed repoint failed", "stack", r.name, "error", err)
	}
	if written == r.composePath() {
		if err := writeStackFile(written, original, 0o644); err != nil {
			slog.Error("stacks: restoring a stack's compose file after a failed repoint failed", "stack", r.name, "error", err)
		}
	}
}

// Healthy samples the stack once: every container running, healthy where it has a check, and
// restarted no more often than at the first sample since the last repoint or start.
func (p *stackParticipant) Healthy(ctx context.Context, envID string, w dr.Workload) (bool, error) {
	r, err := p.stack(ctx, envID, w.Ref)
	if err != nil {
		return false, err
	}
	list, err := p.svc.StackContainers(ctx, envID, r.projectName())
	if err != nil {
		return false, err
	}
	if len(list) == 0 {
		return false, nil
	}
	cli, err := p.svc.dockerPool.GetContext(ctx, envID)
	if err != nil {
		return false, fmt.Errorf("docker connection failed: %w", err)
	}
	healthy := true
	for _, c := range list {
		callCtx, cancel := context.WithTimeout(ctx, healthCallTimeout)
		res, err := cli.ContainerInspect(callCtx, c.ID, client.ContainerInspectOptions{})
		cancel()
		if err != nil {
			return false, fmt.Errorf("inspecting container %s of stack %s: %w", c.ID, r.name, err)
		}
		info := res.Container
		if info.State == nil || !info.State.Running || info.State.Restarting {
			healthy = false
			continue
		}
		if info.State.Health != nil && info.State.Health.Status != "healthy" {
			healthy = false
		}
		if !p.steady(w.Ref, info.ID, info.RestartCount) {
			healthy = false
		}
	}
	return healthy, nil
}

// steady records count as id's baseline on first sight and reports whether it has not grown.
func (p *stackParticipant) steady(ref, id string, count int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	seen := p.baselines[ref]
	if seen == nil {
		seen = map[string]int{}
		p.baselines[ref] = seen
	}
	base, ok := seen[id]
	if !ok {
		seen[id] = count
		return true
	}
	return count <= base
}

func (p *stackParticipant) forget(ref string) {
	p.mu.Lock()
	delete(p.baselines, ref)
	p.mu.Unlock()
}

// repointStackPaths returns the project path and data_dir after a move from oldPrefix to
// newPrefix. A local pinned stack's files live in its data folder and move with it; an agent's
// mirror and a legacy stack's folder stay in McHarbor's own data dir.
func repointStackPaths(projectPath, dataDir string, agent bool, oldPrefix, newPrefix string) (string, string) {
	if !agent && underPrefix(projectPath, oldPrefix) {
		projectPath = rebasePath(projectPath, oldPrefix, newPrefix)
	}
	return projectPath, rebasePath(dataDir, oldPrefix, newPrefix)
}

// composeVolumeDevices lists the device of every top-level named volume declared with local
// driver options; an existing volume keeps the device it was created with, so a rewrite of the
// file would not move it.
func composeVolumeDevices(content []byte) []string {
	var file struct {
		Volumes map[string]*struct {
			DriverOpts map[string]string `yaml:"driver_opts"`
		} `yaml:"volumes"`
	}
	if yaml.Unmarshal(content, &file) != nil {
		return nil
	}
	var out []string
	for _, v := range file.Volumes {
		if v != nil && v.DriverOpts["device"] != "" {
			out = append(out, v.DriverOpts["device"])
		}
	}
	slices.Sort(out)
	return out
}

// composeBind is one path the compose file hands to the daemon or the compose client: a bind
// volume source, a secret or config file, an env_file or a build context.
type composeBind struct {
	node  *yaml.Node
	value string
}

// scanComposeBinds lists every path in content a move may have to rewrite, in document order.
// The error names the first thing that makes a rewrite unsafe; the list is still returned so
// a plan can show what the stack binds.
func scanComposeBinds(content []byte) ([]composeBind, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", errComposeUnparsed, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errComposeUnparsed
	}
	s := &composeScan{seen: map[*yaml.Node]bool{}}
	top := doc.Content[0]
	for i := 0; i+1 < len(top.Content); i += 2 {
		key, val := top.Content[i].Value, resolveAlias(top.Content[i+1])
		switch key {
		case "include":
			s.fail(errComposeInclude)
		case "services":
			if val.Kind != yaml.MappingNode {
				s.fail(errComposeUnparsed)
				continue
			}
			for j := 1; j < len(val.Content); j += 2 {
				s.service(resolveAlias(val.Content[j]), 0)
			}
		case "secrets", "configs":
			if val.Kind != yaml.MappingNode {
				continue
			}
			for j := 1; j < len(val.Content); j += 2 {
				s.mapValue(resolveAlias(val.Content[j]), "file")
			}
		}
	}
	return s.binds, s.err
}

type composeScan struct {
	binds []composeBind
	seen  map[*yaml.Node]bool
	err   error
}

func (s *composeScan) fail(err error) {
	if s.err == nil {
		s.err = err
	}
}

// maxMergeDepth bounds `<<` merges followed into a service, against a self-referencing anchor.
const maxMergeDepth = 8

func (s *composeScan) service(svc *yaml.Node, depth int) {
	if svc.Kind != yaml.MappingNode || depth > maxMergeDepth {
		return
	}
	for i := 0; i+1 < len(svc.Content); i += 2 {
		key, val := svc.Content[i].Value, resolveAlias(svc.Content[i+1])
		switch key {
		case "<<":
			if val.Kind == yaml.SequenceNode {
				for _, m := range val.Content {
					s.service(resolveAlias(m), depth+1)
				}
			} else {
				s.service(val, depth+1)
			}
		case "extends":
			if val.Kind == yaml.MappingNode && mappingValue(val, "file") != nil {
				s.fail(errComposeInclude)
			}
		case "volumes":
			if val.Kind != yaml.SequenceNode {
				continue
			}
			for _, item := range val.Content {
				s.volume(resolveAlias(item))
			}
		case "env_file":
			switch val.Kind {
			case yaml.ScalarNode:
				s.add(val, val.Value)
			case yaml.SequenceNode:
				for _, item := range val.Content {
					item = resolveAlias(item)
					if item.Kind == yaml.ScalarNode {
						s.add(item, item.Value)
					} else {
						s.mapValue(item, "path")
					}
				}
			}
		case "build":
			if val.Kind == yaml.ScalarNode {
				s.add(val, val.Value)
			} else {
				s.mapValue(val, "context")
			}
		}
	}
}

func (s *composeScan) volume(v *yaml.Node) {
	switch v.Kind {
	case yaml.ScalarNode:
		src, _, ok := strings.Cut(v.Value, ":")
		// An interpolated source may be a host path or a volume name; either way it is unknown.
		if ok && (isComposeBindSource(src) || strings.Contains(src, "$")) {
			s.add(v, src)
		}
	case yaml.MappingNode:
		src := mappingValue(v, "source")
		if src == nil {
			return
		}
		typ := ""
		if t := mappingValue(v, "type"); t != nil {
			typ = t.Value
		}
		if typ == "bind" || ((typ == "" || typ == "volume") && (isComposeBindSource(src.Value) || strings.Contains(src.Value, "$"))) {
			s.add(src, src.Value)
		}
	}
}

func (s *composeScan) mapValue(m *yaml.Node, key string) {
	if m.Kind != yaml.MappingNode {
		return
	}
	if v := mappingValue(m, key); v != nil && v.Kind == yaml.ScalarNode {
		s.add(v, v.Value)
	}
}

func (s *composeScan) add(n *yaml.Node, value string) {
	if s.seen[n] {
		return
	}
	s.seen[n] = true
	if strings.Contains(value, "$") {
		s.fail(errComposeInterpolated)
	}
	if n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		s.fail(errComposeUnparsed)
	}
	s.binds = append(s.binds, composeBind{node: n, value: value})
}

func resolveAlias(n *yaml.Node) *yaml.Node {
	for i := 0; n != nil && n.Kind == yaml.AliasNode && n.Alias != nil && i < maxMergeDepth; i++ {
		n = n.Alias
	}
	return n
}

func mappingValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return resolveAlias(m.Content[i+1])
		}
	}
	return nil
}

func isComposeBindSource(src string) bool {
	src = strings.TrimSpace(src)
	return strings.HasPrefix(src, "/") || strings.HasPrefix(src, ".") || strings.HasPrefix(src, "~")
}

// rewriteComposeBinds moves every absolute path under oldPrefix to newPrefix by editing the
// bytes at each node's position, so comments and layout survive; the result is parsed again
// and must list the same paths with only the expected ones moved, or nothing is returned.
func rewriteComposeBinds(content []byte, oldPrefix, newPrefix string) ([]byte, error) {
	binds, err := scanComposeBinds(content)
	if err != nil {
		return nil, err
	}
	type edit struct {
		line, col int
		quoted    bool
	}
	var edits []edit
	want := make([]string, len(binds))
	for i, b := range binds {
		want[i] = b.value
		if !strings.HasPrefix(b.value, "/") {
			continue
		}
		literal := underPrefix(b.value, oldPrefix)
		if literal != underPrefix(path.Clean(b.value), oldPrefix) {
			return nil, fmt.Errorf("%w: %q leaves or enters the root through a relative step", errComposeUnparsed, b.value)
		}
		if !literal {
			continue
		}
		want[i] = rebasePath(b.value, oldPrefix, newPrefix)
		edits = append(edits, edit{line: b.node.Line, col: b.node.Column, quoted: b.node.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0})
	}
	sort.Slice(edits, func(i, j int) bool {
		if edits[i].line != edits[j].line {
			return edits[i].line > edits[j].line
		}
		return edits[i].col > edits[j].col
	})
	lines := strings.SplitAfter(string(content), "\n")
	for _, e := range edits {
		if e.line < 1 || e.line > len(lines) {
			return nil, errComposeUnparsed
		}
		line := lines[e.line-1]
		off, ok := byteOffset(line, e.col-1)
		if ok && e.quoted {
			off++
		}
		if !ok || off > len(line) || !strings.HasPrefix(line[off:], oldPrefix) {
			return nil, fmt.Errorf("%w: a path on line %d is not written the way it reads", errComposeUnparsed, e.line)
		}
		lines[e.line-1] = line[:off] + newPrefix + line[off+len(oldPrefix):]
	}
	out := []byte(strings.Join(lines, ""))
	check, err := scanComposeBinds(out)
	if err != nil || len(check) != len(want) {
		return nil, fmt.Errorf("%w: the rewritten file no longer reads the same", errComposeUnparsed)
	}
	for i, b := range check {
		if b.value != want[i] {
			return nil, fmt.Errorf("%w: %q became %q", errComposeUnparsed, want[i], b.value)
		}
	}
	return out, nil
}

// byteOffset converts a 0-based rune column, as yaml reports it, into a byte offset in line.
func byteOffset(line string, col int) (int, bool) {
	if col < 0 {
		return 0, false
	}
	n := 0
	for i := range line {
		if n == col {
			return i, true
		}
		n++
	}
	return len(line), n == col
}

func composeReason(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errComposeInclude):
		return ReasonComposeInclude
	case errors.Is(err, errComposeInterpolated):
		return ReasonComposeInterpolated
	default:
		return ReasonComposeUnparsed
	}
}

// resolveBindSource makes a compose path absolute the way compose does against base; "~" and
// an interpolated value resolve to "", because neither names a path the move can see.
func resolveBindSource(src, base string) string {
	switch {
	case strings.Contains(src, "$"), strings.HasPrefix(src, "~"):
		return ""
	case strings.HasPrefix(src, "/"):
		return path.Clean(src)
	case base == "":
		return ""
	}
	return path.Join(base, src)
}

func slashPath(p string) string { return filepath.ToSlash(p) }

// cleanPrefix normalises a root for prefix tests; "" means it is not a usable absolute root.
func cleanPrefix(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || (!strings.HasPrefix(p, "/") && !filepath.IsAbs(p)) {
		return ""
	}
	p = path.Clean(slashPath(p))
	if p == "/" {
		return ""
	}
	return p
}

// underPrefix reports whether p is prefix or below it, by whole path components, so
// /srv/data2 is never under /srv/data.
func underPrefix(p, prefix string) bool {
	if p == "" || prefix == "" {
		return false
	}
	p = slashPath(p)
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

// rebasePath swaps prefix for newPrefix at the front of p, leaving p as it is when it is not
// under prefix.
func rebasePath(p, prefix, newPrefix string) string {
	if !underPrefix(p, prefix) {
		return p
	}
	return newPrefix + slashPath(p)[len(prefix):]
}

// outermostPaths sorts paths and drops every one that lies under another, since the copy of
// the outer folder already carries it.
func outermostPaths(paths []string) []string {
	sorted := slices.Clone(paths)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	var out []string
	for _, p := range sorted {
		if len(out) > 0 && underPrefix(p, out[len(out)-1]) {
			continue
		}
		out = append(out, p)
	}
	return out
}
