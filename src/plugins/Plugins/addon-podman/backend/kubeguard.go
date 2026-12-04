// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ErrKubeUnparsable is a play body the plugin cannot read; it is refused rather than
// forwarded, because a document the scan cannot read is a document it cannot vouch for.
var ErrKubeUnparsable = errors.New("podman: kube yaml could not be parsed")

// Permission keys the plugin consumes from the host (plugin.yaml consumes_permissions).
const (
	// permHostSelf is the global key the host's container create asks for before a
	// container may reach the host; a kube play is the same act through another door.
	permHostSelf = "host_self.manage"
	// permRevealEnv is the key the host's container inspect asks for before it reveals
	// env values, so generated YAML withholds them on the same terms.
	permRevealEnv = "containers.manage"
)

// redactedMarker is the host's envredact.Marker, repeated so the plugin does not link
// another host package for one string.
const redactedMarker = "••••••••"

// maxKubeNodes bounds the scan walk: aliases may share one subtree many times, and a
// document that expands past this is refused as unreadable rather than walked forever.
const maxKubeNodes = 200_000

// maxNamedFields caps the fields a refusal names; the first ones are enough to act on.
const maxNamedFields = 20

// truthy reads a scalar the way Podman's YAML 1.1 decoder does, where yes, on and y are
// true; reading only "true" would let `privileged: yes` through.
func truthy(n *yaml.Node) bool {
	if n == nil || n.Kind != yaml.ScalarNode {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(n.Value)) {
	case "true", "yes", "y", "on":
		return true
	}
	return false
}

func nonEmpty(n *yaml.Node) bool {
	switch {
	case n == nil:
		return false
	case n.Kind == yaml.ScalarNode:
		return n.Tag != "!!null" && strings.TrimSpace(n.Value) != ""
	default:
		return len(n.Content) > 0
	}
}

func parseKubeDocs(text string) ([]*yaml.Node, error) {
	dec := yaml.NewDecoder(strings.NewReader(text))
	var docs []*yaml.Node
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return docs, nil
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrKubeUnparsable, err)
		}
		docs = append(docs, &doc)
	}
}

// hostScan walks one document; fields collects the dotted path of every host-reaching field.
type hostScan struct {
	fields []string
	nodes  int
}

// kubeHostAccess returns the path of every field in a kube play body that reaches the
// host it runs on, mirroring the host's create-time reasons: privileged, host paths, host
// namespaces, added capabilities, privilege escalation, devices and relaxed security
// profiles. Keys match case-insensitively because Podman decodes through encoding/json.
func kubeHostAccess(text string) ([]string, error) {
	docs, err := parseKubeDocs(text)
	if err != nil {
		return nil, err
	}
	var out []string
	for i, doc := range docs {
		s := &hostScan{}
		root := doc
		if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
			root = root.Content[0]
		}
		if err := s.walk(root, "", true); err != nil {
			return nil, err
		}
		for _, f := range s.fields {
			if len(docs) > 1 {
				f = "document " + strconv.Itoa(i+1) + ": " + f
			}
			out = append(out, f)
		}
	}
	return out, nil
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func (s *hostScan) flag(path string) { s.fields = append(s.fields, path) }

func (s *hostScan) walk(n *yaml.Node, path string, top bool) error {
	if n == nil {
		return nil
	}
	s.nodes++
	if s.nodes > maxKubeNodes {
		return fmt.Errorf("%w: the document expands past %d nodes", ErrKubeUnparsable, maxKubeNodes)
	}
	switch n.Kind {
	case yaml.AliasNode:
		return s.walk(n.Alias, path, top)
	case yaml.SequenceNode:
		for i, c := range n.Content {
			if err := s.walk(c, path+"["+strconv.Itoa(i)+"]", false); err != nil {
				return err
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, val := n.Content[i], resolve(n.Content[i+1])
			if key.Value == "<<" {
				if err := s.walk(val, path, top); err != nil {
					return err
				}
				continue
			}
			if err := s.entry(key.Value, val, path, top); err != nil {
				return err
			}
		}
	}
	return nil
}

func resolve(n *yaml.Node) *yaml.Node {
	for depth := 0; n != nil && n.Kind == yaml.AliasNode && depth < 64; depth++ {
		n = n.Alias
	}
	return n
}

// entry judges one mapping entry and recurses where nothing was decided.
func (s *hostScan) entry(key string, val *yaml.Node, path string, top bool) error {
	at := join(path, key)
	lower := strings.ToLower(key)
	switch {
	case top && (lower == "data" || lower == "stringdata" || lower == "binarydata"):
		// ConfigMap and Secret payloads are opaque strings Podman never reads as a spec.
		return nil
	case lower == "privileged", lower == "allowprivilegeescalation", lower == "hostpid",
		lower == "hostnetwork", lower == "hostipc", lower == "hostprocess":
		if truthy(val) {
			s.flag(at)
		}
		return nil
	case lower == "hostpath", lower == "volumedevices":
		if nonEmpty(val) {
			s.flag(at)
		}
		return nil
	case strings.HasPrefix(lower, "podman.io/device"):
		s.flag(at)
		return nil
	case lower == "capabilities":
		if add, name := field(val, "add"); nonEmpty(add) {
			s.flag(join(at, name))
		}
		return nil
	case lower == "seccompprofile", lower == "apparmorprofile":
		if typ, name := field(val, "type"); typ != nil && unconfinedProfile(typ.Value) {
			s.flag(join(at, name))
		}
		return nil
	case lower == "selinuxoptions":
		if typ, name := field(val, "type"); nonEmpty(typ) {
			s.flag(join(at, name))
		}
		return nil
	case lower == "procmount":
		if val != nil && strings.EqualFold(strings.TrimSpace(val.Value), "unmasked") {
			s.flag(at)
		}
		return nil
	case lower == "annotations":
		s.annotations(val, at)
		return nil
	case lower == "labels":
		return nil
	}
	return s.walk(val, at, false)
}

// field finds name in mapping m case-insensitively, returning the value and the key as written.
func field(m *yaml.Node, name string) (*yaml.Node, string) {
	m = resolve(m)
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, name
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if strings.EqualFold(m.Content[i].Value, name) {
			return resolve(m.Content[i+1]), m.Content[i].Value
		}
	}
	return nil, name
}

// unconfinedProfile is a seccomp or AppArmor setting other than the runtime default:
// Unconfined, or a Localhost profile, which can allow anything.
func unconfinedProfile(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "unconfined" || v == "localhost" || strings.HasPrefix(v, "localhost/")
}

// annotations flags the annotation forms Podman reads as container settings.
func (s *hostScan) annotations(m *yaml.Node, path string) {
	m = resolve(m)
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, val := m.Content[i].Value, resolve(m.Content[i+1])
		lower := strings.ToLower(key)
		value := ""
		if val != nil {
			value = val.Value
		}
		switch {
		case strings.HasPrefix(lower, "seccomp.security.alpha.kubernetes.io/"),
			strings.HasPrefix(lower, "container.seccomp.security.alpha.kubernetes.io/"),
			strings.HasPrefix(lower, "container.apparmor.security.beta.kubernetes.io/"),
			strings.HasPrefix(lower, "io.podman.annotations.seccomp"),
			strings.HasPrefix(lower, "io.podman.annotations.apparmor"):
			if unconfinedProfile(value) {
				s.flag(join(path, key))
			}
		case strings.HasPrefix(lower, "io.podman.annotations.privileged"):
			if truthy(val) {
				s.flag(join(path, key))
			}
		case strings.HasPrefix(lower, "io.podman.annotations.volumes-from"),
			lower == "volume.podman.io/device":
			if strings.TrimSpace(value) != "" {
				s.flag(join(path, key))
			}
		}
	}
}

// redactKube replaces every env value and every Secret or ConfigMap payload value in
// generated YAML with the marker, keeping names and valueFrom references so the shape
// still reads. Comments survive; the layout is re-encoded at two-space indentation.
func redactKube(text string) (string, error) {
	docs, err := parseKubeDocs(text)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	for _, doc := range docs {
		root := doc
		if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
			root = root.Content[0]
		}
		redactPayload(root)
		redactEnv(root, 0)
		if err := enc.Encode(doc); err != nil {
			return "", fmt.Errorf("encoding redacted kube yaml: %w", err)
		}
	}
	if err := enc.Close(); err != nil {
		return "", fmt.Errorf("encoding redacted kube yaml: %w", err)
	}
	return buf.String(), nil
}

func masked() *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: redactedMarker}
}

// redactPayload masks the values of a Secret's or ConfigMap's payload maps.
func redactPayload(root *yaml.Node) {
	if root == nil || root.Kind != yaml.MappingNode {
		return
	}
	kind, _ := field(root, "kind")
	if kind == nil || (!strings.EqualFold(kind.Value, "Secret") && !strings.EqualFold(kind.Value, "ConfigMap")) {
		return
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		switch strings.ToLower(root.Content[i].Value) {
		case "data", "stringdata", "binarydata":
			m := resolve(root.Content[i+1])
			if m == nil || m.Kind != yaml.MappingNode {
				root.Content[i+1] = masked()
				continue
			}
			for j := 1; j < len(m.Content); j += 2 {
				m.Content[j] = masked()
			}
		}
	}
}

// redactEnv masks `value` in every entry of every env list, at any depth.
func redactEnv(n *yaml.Node, depth int) {
	if n == nil || depth > 64 {
		return
	}
	switch n.Kind {
	case yaml.SequenceNode:
		for _, c := range n.Content {
			redactEnv(c, depth+1)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			val := resolve(n.Content[i+1])
			if strings.EqualFold(n.Content[i].Value, "env") && val != nil && val.Kind == yaml.SequenceNode {
				for _, item := range val.Content {
					item = resolve(item)
					if item == nil || item.Kind != yaml.MappingNode {
						continue
					}
					for j := 0; j+1 < len(item.Content); j += 2 {
						if strings.EqualFold(item.Content[j].Value, "value") {
							item.Content[j+1] = masked()
						}
					}
				}
				continue
			}
			redactEnv(val, depth+1)
		}
	}
}
