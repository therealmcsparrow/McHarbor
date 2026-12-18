// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

// errNotCompose marks a file that is not a compose mapping with a services map.
var errNotCompose = errors.New("importer: not a compose file")

// analyzeInput is what a compose file is judged against: the folder it lived in, the project
// name the old tool ran it under, and the name it will have in McHarbor.
type analyzeInput struct {
	OriginalDir string
	Project     string
	Name        string
}

// analysis is what the review shows about a compose file.
type analysis struct {
	Findings []Finding
	Mounts   []BindMount
}

// parseComposeRoot decodes text and returns its top-level mapping and its services mapping.
func parseComposeRoot(text string) (*yaml.Node, *yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, nil, fmt.Errorf("%w: %w", errNotCompose, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, errNotCompose
	}
	root := doc.Content[0]
	services := mapValue(root, "services")
	if services == nil || services.Kind != yaml.MappingNode {
		return nil, nil, errNotCompose
	}
	return &doc, services, nil
}

// mapValue returns the value under key in a mapping node, or nil.
func mapValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// isRelativeSource reports whether a bind source resolves against the project folder.
func isRelativeSource(src string) bool {
	return src == "." || src == ".." || strings.HasPrefix(src, "./") || strings.HasPrefix(src, "../")
}

// isNamedVolume reports whether a short-syntax source names a volume rather than a path.
func isNamedVolume(src string) bool {
	return src != "" && !strings.ContainsAny(src, "/~.$") && !strings.HasPrefix(src, ".")
}

// shortSource splits "src:dst[:mode]" into the source and the rest.
func shortSource(v string) (string, string) {
	i := strings.IndexByte(v, ':')
	if i < 0 {
		return "", v
	}
	return v[:i], v[i:]
}

// analyzeCompose names every field the review must show and every relative bind the operator
// decides on. A file that is not a compose mapping is one blocking finding, never an error.
func analyzeCompose(text string, in analyzeInput) *analysis {
	out := &analysis{}
	doc, services, perr := parseComposeRoot(text)
	if doc == nil || perr != nil {
		out.Findings = append(out.Findings, Finding{Code: "invalid_compose", Severity: SeverityBlocking})
		return out
	}
	root := doc.Content[0]
	namedVolumes := false
	if v := mapValue(root, "volumes"); v != nil && v.Kind == yaml.MappingNode && len(v.Content) > 0 {
		namedVolumes = true
	}
	for i := 0; i+1 < len(services.Content); i += 2 {
		name, svc := services.Content[i].Value, services.Content[i+1]
		if svc.Kind != yaml.MappingNode {
			continue
		}
		if namedInService(out, name, svc, in) {
			namedVolumes = true
		}
	}
	for _, key := range []string{"configs", "secrets"} {
		if m := mapValue(root, key); m != nil && m.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(m.Content); i += 2 {
				if f := mapValue(m.Content[i+1], "file"); f != nil {
					out.Findings = append(out.Findings, Finding{Code: "external_file", Severity: SeverityWarning, Detail: key + "." + m.Content[i].Value + ": " + f.Value})
				}
			}
		}
	}
	if namedVolumes && in.Project != "" && in.Name != in.Project {
		out.Findings = append(out.Findings, Finding{Code: "named_volume_prefix", Severity: SeverityWarning, Detail: in.Project + " → " + in.Name})
	}
	return out
}

// namedInService adds one service's findings and mounts, and reports whether it uses a named volume.
func namedInService(out *analysis, name string, svc *yaml.Node, in analyzeInput) bool {
	if v := mapValue(svc, "container_name"); v != nil {
		out.Findings = append(out.Findings, Finding{Code: "container_name", Severity: SeverityWarning, Service: name, Detail: v.Value})
	}
	if v := mapValue(svc, "privileged"); v != nil && v.Value == "true" {
		out.Findings = append(out.Findings, Finding{Code: "privileged", Severity: SeverityWarning, Service: name})
	}
	if v := mapValue(svc, "network_mode"); v != nil && v.Value == "host" {
		out.Findings = append(out.Findings, Finding{Code: "host_network", Severity: SeverityWarning, Service: name})
	}
	if v := mapValue(svc, "build"); v != nil {
		out.Findings = append(out.Findings, Finding{Code: "build_context", Severity: SeverityWarning, Service: name})
	}
	if v := mapValue(svc, "extends"); v != nil {
		out.Findings = append(out.Findings, Finding{Code: "unsupported_field", Severity: SeverityWarning, Service: name, Detail: "extends"})
	}
	if v := mapValue(svc, "ports"); v != nil && v.Kind == yaml.SequenceNode {
		for _, p := range v.Content {
			if port := publishedPort(p); port != "" {
				out.Findings = append(out.Findings, Finding{Code: "host_port", Severity: SeverityWarning, Service: name, Detail: port})
			}
		}
	}
	envFiles(out, name, mapValue(svc, "env_file"))
	named := false
	if v := mapValue(svc, "volumes"); v != nil && v.Kind == yaml.SequenceNode {
		for idx, m := range v.Content {
			src, target := volumeSource(m)
			switch {
			case isRelativeSource(src):
				mt := BindMount{ID: fmt.Sprintf("%s#%d", name, idx), Service: name, Source: src, Target: target, SizeKiB: -1, Choice: MountFresh}
				if in.OriginalDir != "" {
					mt.HostPath = path.Join(in.OriginalDir, src)
				}
				out.Mounts = append(out.Mounts, mt)
				out.Findings = append(out.Findings, Finding{Code: "relative_bind", Severity: SeverityInfo, Service: name, Detail: src})
			case strings.HasPrefix(src, "~"):
				out.Findings = append(out.Findings, Finding{Code: "home_bind", Severity: SeverityWarning, Service: name, Detail: src})
			case m.Kind == yaml.ScalarNode && isNamedVolume(src):
				named = true
			case m.Kind == yaml.MappingNode && mapValue(m, "type") != nil && mapValue(m, "type").Value == "volume":
				named = true
			}
		}
	}
	return named
}

// envFiles names env_file entries: one outside the folder is never imported, and any file but
// .env is not carried either, because McHarbor writes the stack's own .env.
func envFiles(out *analysis, service string, v *yaml.Node) {
	if v == nil {
		return
	}
	var paths []string
	switch v.Kind {
	case yaml.ScalarNode:
		paths = append(paths, v.Value)
	case yaml.SequenceNode:
		for _, e := range v.Content {
			if e.Kind == yaml.ScalarNode {
				paths = append(paths, e.Value)
			} else if p := mapValue(e, "path"); p != nil {
				paths = append(paths, p.Value)
			}
		}
	}
	for _, p := range paths {
		clean := path.Clean(p)
		switch {
		case strings.HasPrefix(p, "/") || clean == ".." || strings.HasPrefix(clean, "../"):
			out.Findings = append(out.Findings, Finding{Code: "env_file_outside", Severity: SeverityWarning, Service: service, Detail: p})
		case clean != ".env":
			out.Findings = append(out.Findings, Finding{Code: "env_file_extra", Severity: SeverityWarning, Service: service, Detail: p})
		}
	}
}

// publishedPort returns the host side of a port entry, or "" when it publishes nothing.
func publishedPort(p *yaml.Node) string {
	if p.Kind == yaml.MappingNode {
		if v := mapValue(p, "published"); v != nil && v.Value != "" {
			return v.Value
		}
		return ""
	}
	v := strings.TrimSpace(p.Value)
	i := strings.LastIndexByte(v, ':')
	if i <= 0 {
		return ""
	}
	return v[:i]
}

// volumeSource returns the source and target of a volume entry in either syntax.
func volumeSource(m *yaml.Node) (string, string) {
	if m.Kind == yaml.MappingNode {
		src, dst := "", ""
		if v := mapValue(m, "source"); v != nil {
			src = v.Value
		}
		if v := mapValue(m, "target"); v != nil {
			dst = v.Value
		}
		if t := mapValue(m, "type"); t != nil && t.Value != "bind" {
			return "", dst
		}
		return src, dst
	}
	src, rest := shortSource(m.Value)
	return src, strings.TrimPrefix(rest, ":")
}

// rewriteBinds points every mount whose choice is keep at its folder under originalDir and
// leaves the rest of the file as written.
func rewriteBinds(text, originalDir string, mounts []BindMount, choices map[string]string) (string, error) {
	keep := map[string]bool{}
	for _, m := range mounts {
		if choices[m.ID] == MountKeep {
			keep[m.ID] = true
		}
	}
	if len(keep) == 0 || originalDir == "" {
		return text, nil
	}
	doc, services, err := parseComposeRoot(text)
	if err != nil {
		return "", err
	}
	for i := 0; i+1 < len(services.Content); i += 2 {
		name, svc := services.Content[i].Value, services.Content[i+1]
		vols := mapValue(svc, "volumes")
		if vols == nil || vols.Kind != yaml.SequenceNode {
			continue
		}
		for idx, m := range vols.Content {
			if !keep[fmt.Sprintf("%s#%d", name, idx)] {
				continue
			}
			if m.Kind == yaml.MappingNode {
				if v := mapValue(m, "source"); v != nil && isRelativeSource(v.Value) {
					v.Value = path.Join(originalDir, v.Value)
					v.Style = 0
				}
				continue
			}
			src, rest := shortSource(m.Value)
			if isRelativeSource(src) {
				m.Value = path.Join(originalDir, src) + rest
			}
		}
	}
	return encodeYAML(doc)
}

// encodeYAML writes a node back with two-space indentation.
func encodeYAML(n *yaml.Node) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(n); err != nil {
		return "", fmt.Errorf("writing compose file: %w", err)
	}
	if err := enc.Close(); err != nil {
		return "", fmt.Errorf("writing compose file: %w", err)
	}
	return buf.String(), nil
}

// mergeCompose applies override files to base in order, the way compose combines -f files:
// mappings merge, scalars are replaced, and sequences are appended without duplicates.
func mergeCompose(base string, overrides []string) (string, error) {
	if len(overrides) == 0 {
		return base, nil
	}
	doc, _, err := parseComposeRoot(base)
	if err != nil {
		return "", err
	}
	for _, o := range overrides {
		var od yaml.Node
		if err := yaml.Unmarshal([]byte(o), &od); err != nil {
			return "", fmt.Errorf("%w: override: %w", errNotCompose, err)
		}
		if od.Kind != yaml.DocumentNode || len(od.Content) == 0 {
			continue
		}
		if od.Content[0].Kind != yaml.MappingNode {
			return "", fmt.Errorf("%w: override is not a mapping", errNotCompose)
		}
		mergeNode(doc.Content[0], od.Content[0])
	}
	return encodeYAML(doc)
}

// mergeNode merges src into dst in place.
func mergeNode(dst, src *yaml.Node) {
	switch {
	case dst.Kind == yaml.MappingNode && src.Kind == yaml.MappingNode:
		for i := 0; i+1 < len(src.Content); i += 2 {
			key, val := src.Content[i], src.Content[i+1]
			if existing := mapValue(dst, key.Value); existing != nil {
				if existing.Kind == val.Kind && (val.Kind == yaml.MappingNode || val.Kind == yaml.SequenceNode) {
					mergeNode(existing, val)
					continue
				}
				*existing = *val
				continue
			}
			dst.Content = append(dst.Content, key, val)
		}
	case dst.Kind == yaml.SequenceNode && src.Kind == yaml.SequenceNode:
		seen := map[string]bool{}
		for _, e := range dst.Content {
			seen[nodeKey(e)] = true
		}
		for _, e := range src.Content {
			if !seen[nodeKey(e)] {
				dst.Content = append(dst.Content, e)
				seen[nodeKey(e)] = true
			}
		}
	default:
		*dst = *src
	}
}

// nodeKey is a node's identity for de-duplicating sequence entries.
func nodeKey(n *yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		return n.Value
	}
	b, err := yaml.Marshal(n)
	if err != nil {
		return fmt.Sprintf("%p", n)
	}
	return string(b)
}
