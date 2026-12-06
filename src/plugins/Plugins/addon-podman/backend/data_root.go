// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Names the data-root participant shares with the host: its route prefix, the hook event it
// follows, the host key a move runs under and the reason key the move sheet labels.
const (
	dataRootPath           = "/api/podman/data-root"
	eventDataRootChanged   = "environment.data_root_changed"
	permDataRootMove       = "data_root.move"
	permQuadletsManage     = "podman.quadlets.manage"
	reasonMountUnsupported = "mount_unsupported"
	// systemdUnitLabel marks a pod systemd runs (a quadlet or a generated unit); replaying it
	// from kube YAML would fight the unit that recreates it on the next start.
	systemdUnitLabel = "PODMAN_SYSTEMD_UNIT"
)

// Data-root errors, each mapped to its own i18n code by the handler.
var (
	ErrDataRootRef         = errors.New("podman: not a pod or quadlet reference")
	ErrDataRootUnsupported = errors.New("podman: a folder under the data root is named in a form the move cannot rewrite")
	ErrDataRootStopTimeout = errors.New("podman: the quadlet's service did not stop in time")
)

// quadletStopPoll and quadletStopWait bound the wait after a quadlet stop: systemd answers at
// once and stops in the background, and the copy must not start while the container writes.
var (
	quadletStopPoll = time.Second
	quadletStopWait = 3 * time.Minute
)

// DataRootWorkload is one row of the participant list, in the host's Workload shape. Ref is
// self-describing ("pod:<name>", "quadlet:<file>"), so every later step needs only the ref.
type DataRootWorkload struct {
	Kind    string   `json:"kind"`
	Ref     string   `json:"ref"`
	Name    string   `json:"name"`
	Paths   []string `json:"paths"`
	Movable bool     `json:"movable"`
	Reason  string   `json:"reason,omitempty"`
}

// cleanDataRootPrefix returns p cleaned, or "" when p is not an absolute path other than /.
func cleanDataRootPrefix(p string) string {
	if !strings.HasPrefix(p, "/") {
		return ""
	}
	c := path.Clean(p)
	if c == "/" {
		return ""
	}
	return c
}

// underPrefix reports whether p is prefix or lies below it; /srv/data2 is not under /srv/data.
func underPrefix(p, prefix string) bool {
	c := path.Clean(p)
	return c == prefix || strings.HasPrefix(c, prefix+"/")
}

// swapPrefix moves p from under oldPrefix to under newPrefix, and leaves anything else as written.
func swapPrefix(p, oldPrefix, newPrefix string) (string, bool) {
	if !strings.HasPrefix(p, "/") || !underPrefix(p, oldPrefix) {
		return p, false
	}
	return newPrefix + strings.TrimPrefix(path.Clean(p), oldPrefix), true
}

// mentionsPrefix reports whether text names prefix as a path of its own, which is all a value
// the scan cannot parse is judged on: %h/srv/data and /srv/data2 do not name /srv/data.
func mentionsPrefix(text, prefix string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], prefix)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(prefix)
		opens := start == 0 || strings.ContainsRune("=:,\"' \t\n", rune(text[start-1]))
		if opens && (end == len(text) || strings.ContainsRune("/:,\"' \t\r\n\\%", rune(text[end]))) {
			return true
		}
		i = end
	}
}

// parseDataRootRef splits a workload ref into its kind and a name the existing grammars accept.
func parseDataRootRef(ref string) (kind, name string, err error) {
	kind, name, _ = strings.Cut(ref, ":")
	switch {
	case kind == "pod" && validPodRef(name):
		return kind, name, nil
	case kind == "quadlet" && validQuadletName(name) && quadletKind(name) != "kube":
		return kind, name, nil
	}
	return "", "", fmt.Errorf("%w: %q", ErrDataRootRef, ref)
}

// visitHostPaths calls fn on the path scalar of every hostPath in kube YAML, at any depth.
func visitHostPaths(docs []*yaml.Node, fn func(*yaml.Node)) error {
	nodes := 0
	var walk func(n *yaml.Node) error
	walk = func(n *yaml.Node) error {
		n = resolve(n)
		if n == nil {
			return nil
		}
		if nodes++; nodes > maxKubeNodes {
			return fmt.Errorf("%w: the document expands past %d nodes", ErrKubeUnparsable, maxKubeNodes)
		}
		if n.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(n.Content); i += 2 {
				if strings.EqualFold(n.Content[i].Value, "hostPath") {
					if p, _ := field(n.Content[i+1], "path"); p != nil && p.Kind == yaml.ScalarNode {
						fn(p)
					}
					continue
				}
				if err := walk(n.Content[i+1]); err != nil {
					return err
				}
			}
			return nil
		}
		for _, c := range n.Content {
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}
	for _, d := range docs {
		if err := walk(d); err != nil {
			return err
		}
	}
	return nil
}

// kubeHostPaths lists every hostPath in kube YAML, in document order.
func kubeHostPaths(text string) ([]string, error) {
	docs, err := parseKubeDocs(text)
	if err != nil {
		return nil, err
	}
	var out []string
	err = visitHostPaths(docs, func(n *yaml.Node) { out = append(out, n.Value) })
	return out, err
}

// repointKube moves every hostPath under oldPrefix to newPrefix and leaves every other value,
// env values naming the same folder included, as written. Unchanged YAML is returned verbatim.
func repointKube(text, oldPrefix, newPrefix string) (string, bool, error) {
	docs, err := parseKubeDocs(text)
	if err != nil {
		return "", false, err
	}
	changed := false
	err = visitHostPaths(docs, func(n *yaml.Node) {
		if v, ok := swapPrefix(n.Value, oldPrefix, newPrefix); ok && v != n.Value {
			n.Value, changed = v, true
		}
	})
	if err != nil || !changed {
		return text, false, err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	for _, d := range docs {
		if err := enc.Encode(d); err != nil {
			return "", false, fmt.Errorf("encoding repointed kube yaml: %w", err)
		}
	}
	if err := enc.Close(); err != nil {
		return "", false, fmt.Errorf("encoding repointed kube yaml: %w", err)
	}
	return buf.String(), true, nil
}

// quadletMountKeys are the keys of a unit's main section whose value names a host folder.
var quadletMountKeys = map[string][]string{"container": {"Volume", "Mount"}, "pod": {"Volume"}}

// scanQuadletMounts finds every Volume= and Mount= source under prefix in a unit and, with
// newPrefix set, rewrites it in place, keeping every other byte. A mention it cannot read as a
// plain path (a continued line, quotes, escapes, a specifier, a non-bind mount) is
// ErrDataRootUnsupported, so a move never half-rewrites a unit.
func scanQuadletMounts(name, content, prefix, newPrefix string) (string, []string, bool, error) {
	kind := quadletKind(name)
	keys, own := quadletMountKeys[kind], quadletSection[kind]
	lines := strings.Split(content, "\n")
	var paths []string
	section, changed, continued, contMount := "", false, false, false
	for i, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		trimmed := strings.TrimSpace(line)
		if continued {
			if contMount && mentionsPrefix(trimmed, prefix) {
				return "", paths, false, fmt.Errorf("%w: line %d", ErrDataRootUnsupported, i+1)
			}
			continued = strings.HasSuffix(trimmed, `\`)
			continue
		}
		if trimmed == "" || trimmed[0] == '#' || trimmed[0] == ';' {
			continue
		}
		if trimmed[0] == '[' {
			section = strings.Trim(trimmed, "[]")
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		isMount := ok && section == own && containsString(keys, key)
		if strings.HasSuffix(trimmed, `\`) {
			continued, contMount = true, isMount
			if isMount && mentionsPrefix(trimmed, prefix) {
				return "", paths, false, fmt.Errorf("%w: line %d", ErrDataRootUnsupported, i+1)
			}
			continue
		}
		if !isMount {
			continue
		}
		v := strings.TrimSpace(value)
		if mentionsPrefix(v, prefix) && strings.ContainsAny(v, valueSyntax+" \t") {
			return "", paths, false, fmt.Errorf("%w: line %d", ErrDataRootUnsupported, i+1)
		}
		nv, found, err := rewriteMountValue(key, v, prefix, newPrefix)
		if err != nil {
			return "", paths, false, fmt.Errorf("%w: line %d", err, i+1)
		}
		paths = append(paths, found...)
		if newPrefix != "" && nv != v {
			lead := value[:len(value)-len(strings.TrimLeft(value, " \t"))]
			lines[i] = line[:strings.Index(line, "=")+1] + lead + nv + strings.TrimPrefix(raw, line)
			changed = true
		}
	}
	return strings.Join(lines, "\n"), paths, changed, nil
}

// rewriteMountValue reads one Volume (SOURCE:DEST[:OPTS]) or Mount (k=v,...) value and returns
// it with a source under prefix moved to newPrefix ("" keeps it), plus the sources it found.
func rewriteMountValue(key, v, prefix, newPrefix string) (string, []string, error) {
	if key == "Volume" {
		src, rest, ok := strings.Cut(v, ":")
		if !ok || !strings.HasPrefix(src, "/") || !underPrefix(src, prefix) {
			return v, nil, nil
		}
		found := []string{path.Clean(src)}
		if newPrefix == "" {
			return v, found, nil
		}
		ns, _ := swapPrefix(src, prefix, newPrefix)
		return ns + ":" + rest, found, nil
	}
	parts := strings.Split(v, ",")
	typ, at := "", -1
	for idx, kv := range parts {
		k, val, _ := strings.Cut(kv, "=")
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "type":
			typ = strings.ToLower(strings.TrimSpace(val))
		case "source", "src":
			if strings.HasPrefix(val, "/") && underPrefix(val, prefix) {
				at = idx
			}
		}
	}
	if at < 0 {
		return v, nil, nil
	}
	if typ != "bind" {
		return v, nil, ErrDataRootUnsupported
	}
	k, src, _ := strings.Cut(parts[at], "=")
	found := []string{path.Clean(src)}
	if newPrefix == "" {
		return v, found, nil
	}
	ns, _ := swapPrefix(src, prefix, newPrefix)
	parts[at] = k + "=" + ns
	return strings.Join(parts, ","), found, nil
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// quadletHostPaths lists a unit's host folders under root, with the reason key when the move
// cannot rewrite one of them.
func quadletHostPaths(name, content, root string) ([]string, string) {
	_, paths, _, err := scanQuadletMounts(name, content, root, "")
	if err != nil {
		return paths, reasonMountUnsupported
	}
	return paths, ""
}

// repointQuadlet rewrites a unit's sources under oldPrefix to newPrefix.
func repointQuadlet(name, content, oldPrefix, newPrefix string) (string, bool, error) {
	out, _, changed, err := scanQuadletMounts(name, content, oldPrefix, newPrefix)
	if err != nil || !changed {
		return content, false, err
	}
	return out, true, nil
}

// quadletPodName is the pod a .pod unit makes: PodName=, or Quadlet's systemd-<base>.
func quadletPodName(name, content string) string {
	if entries, err := parseUnit(content); err == nil {
		for _, e := range entries {
			if e.section == "Pod" && e.key == "PodName" && e.value != "" {
				return e.value
			}
		}
	}
	return "systemd-" + strings.TrimSuffix(name, ".pod")
}

// DataRootWorkloads lists envID's pods and quadlets with a host folder under root. An
// environment that is not Podman, or has no quadlets, contributes nothing rather than failing
// the move plan every environment gets.
func (s *Service) DataRootWorkloads(ctx context.Context, envID, root string) ([]DataRootWorkload, error) {
	quadlets, managed, err := s.dataRootQuadlets(ctx, envID, root)
	if err != nil {
		return nil, err
	}
	out := []DataRootWorkload{}
	pods, err := s.Pods(ctx, envID)
	if err != nil {
		if _, ok := refusalCode(err); ok {
			return append(out, quadlets...), nil
		}
		return nil, err
	}
	for _, p := range pods {
		if managed[p.Name] || p.Labels[systemdUnitLabel] != "" || !validPodRef(p.Name) {
			continue
		}
		y, err := s.GenerateKube(ctx, envID, p.Name)
		if errors.Is(err, ErrPodNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		w := DataRootWorkload{Kind: "pod", Ref: "pod:" + p.Name, Name: p.Name, Movable: true}
		all, err := kubeHostPaths(y)
		if err != nil {
			if !mentionsPrefix(y, root) {
				continue
			}
			w.Movable, w.Reason = false, reasonMountUnsupported
		}
		for _, hp := range all {
			if strings.HasPrefix(hp, "/") && underPrefix(hp, root) {
				w.Paths = append(w.Paths, path.Clean(hp))
			}
		}
		if len(w.Paths) == 0 && w.Movable {
			continue
		}
		if w.Movable {
			_, known, err := s.podSpec(ctx, envID, p.Name, p.ID)
			if err != nil {
				return nil, err
			}
			if !known {
				w.Movable, w.Reason = false, reasonPodSpecUnknown
			}
		}
		w.Paths = nonNil(w.Paths)
		out = append(out, w)
	}
	return append(out, quadlets...), nil
}

// dataRootQuadlets lists the agent host's container and pod units with a folder under root,
// and names every pod a .pod unit makes, which the pod list then leaves to the unit.
func (s *Service) dataRootQuadlets(ctx context.Context, envID, root string) ([]DataRootWorkload, map[string]bool, error) {
	managed := map[string]bool{}
	list, err := s.Quadlets(ctx, envID)
	if err != nil || !list.Available {
		if err != nil {
			if _, ok := quadletRefusalCode(err); !ok {
				return nil, nil, err
			}
		}
		return nil, managed, nil
	}
	var out []DataRootWorkload
	for _, u := range list.Units {
		if u.Kind != "container" && u.Kind != "pod" {
			continue
		}
		content, err := s.QuadletContent(ctx, envID, u.Name)
		if errors.Is(err, ErrQuadletNotFound) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if u.Kind == "pod" {
			managed[quadletPodName(u.Name, content)] = true
		}
		paths, reason := quadletHostPaths(u.Name, content, root)
		if len(paths) == 0 && (reason == "" || !mentionsPrefix(content, root)) {
			continue
		}
		out = append(out, DataRootWorkload{
			Kind: "quadlet", Ref: "quadlet:" + u.Name, Name: u.Name, Paths: nonNil(paths), Movable: reason == "", Reason: reason,
		})
	}
	return out, managed, nil
}

// DataRootStop stops a workload; a quadlet stop waits until systemd reports the service down.
func (s *Service) DataRootStop(ctx context.Context, envID, kind, name string) error {
	if kind == "pod" {
		return s.PodAction(ctx, envID, name, "stop")
	}
	if err := s.QuadletAction(ctx, envID, name, "stop"); err != nil {
		return err
	}
	deadline := time.Now().Add(quadletStopWait)
	for {
		state, found, err := s.quadletState(ctx, envID, name)
		if err != nil {
			return err
		}
		if !found || state == "inactive" || state == "failed" || state == "" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%w: %s is %s", ErrDataRootStopTimeout, name, state)
		}
		t := time.NewTimer(quadletStopPoll)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
	}
}

// DataRootStart starts a workload again after the switch or a rollback.
func (s *Service) DataRootStart(ctx context.Context, envID, kind, name string) error {
	if kind == "pod" {
		return s.PodAction(ctx, envID, name, "start")
	}
	return s.QuadletAction(ctx, envID, name, "start")
}

// DataRootHealthy samples a workload once: a pod Running, a quadlet's service active. A
// workload that is gone is unhealthy, not an error, so the health window fails it.
func (s *Service) DataRootHealthy(ctx context.Context, envID, kind, name string) (bool, error) {
	if kind == "pod" {
		d, err := s.Pod(ctx, envID, name)
		if errors.Is(err, ErrPodNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return d.State == "Running", nil
	}
	state, found, err := s.quadletState(ctx, envID, name)
	return found && state == "active", err
}

// quadletState reads one unit's ActiveState from the directory listing.
func (s *Service) quadletState(ctx context.Context, envID, name string) (string, bool, error) {
	reply, err := s.quadlet(ctx, envID, podmanWire{Operation: "list"})
	if err != nil {
		return "", false, err
	}
	for _, u := range reply.Units {
		if u.Name == name {
			return u.ActiveState, true, nil
		}
	}
	return "", false, nil
}

// ReplayKube replaces a pod with YAML and leaves it stopped; the move starts it as its own step.
func (s *Service) ReplayKube(ctx context.Context, envID, text string) (*KubeReport, error) {
	return s.kube(ctx, envID, http.MethodPost, KubeRequest{YAML: text}, url.Values{"replace": {"true"}, "start": {"false"}})
}
