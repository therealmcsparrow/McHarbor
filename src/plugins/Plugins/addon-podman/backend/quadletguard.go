// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// maxQuadletContent is core/agent's QuadletMaxContent: a unit file is a few dozen lines.
const maxQuadletContent = 64 << 10

// Quadlet validation errors, each mapped to its own i18n code by the handler.
var (
	ErrInvalidQuadletName = errors.New("podman: invalid quadlet unit name")
	ErrInvalidQuadlet     = errors.New("podman: the quadlet unit cannot be read")
	ErrQuadletPodUnusable = errors.New("podman: the pod the quadlet joins is missing or unreadable")
)

// quadletNamePattern is the agent's own grammar: a .container, .pod or .kube file with no
// path separator, so a name can never leave the quadlet directory.
var quadletNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}\.(container|pod|kube)$`)

func validQuadletName(name string) bool { return quadletNamePattern.MatchString(name) }

// quadletKind is the unit's kind, the file extension without its dot.
func quadletKind(name string) string { return strings.TrimPrefix(filepath.Ext(name), ".") }

// quadletSection is the main section each kind must carry, which is also the only kind
// section it may carry.
var quadletSection = map[string]string{"container": "Container", "pod": "Pod", "kube": "Kube"}

// quadletPlainKeys are the keys that cannot reach the host whatever their value. Anything
// not listed here or in quadletCheckedKeys is treated as host access, so a key Podman adds
// later is refused until someone has read what it does.
var quadletPlainKeys = map[string][]string{
	"Unit":    {"Description", "Documentation", "After", "Before", "StartLimitIntervalSec", "StartLimitBurst"},
	"Install": {"WantedBy"},
	"Service": {"Restart", "RestartSec", "TimeoutStartSec", "TimeoutStopSec"},
	"Quadlet": {"DefaultDependencies"},
	"Container": {"Image", "ContainerName", "Exec", "Entrypoint", "Environment", "PublishPort",
		"ExposeHostPort", "Label", "Annotation", "HostName", "AutoUpdate", "HealthCmd",
		"HealthInterval", "HealthRetries", "HealthStartPeriod", "HealthTimeout", "HealthOnFailure",
		"User", "Group", "WorkingDir", "ReadOnly", "ReadOnlyTmpfs", "Tmpfs", "Secret", "Pull",
		"StopSignal", "StopTimeout", "LogDriver", "Notify", "DNS", "DNSSearch", "DNSOption",
		"IP", "IP6", "NetworkAlias", "Timezone", "ShmSize", "Memory", "Ulimit", "RunInit",
		"StartWithPod", "DropCapability", "NoNewPrivileges"},
	"Pod": {"PodName", "PublishPort", "Label", "NetworkAlias", "IP", "IP6", "DNS", "DNSSearch",
		"DNSOption", "AddHost", "HostName", "ShmSize", "StopTimeout"},
	"Kube": {"PublishPort", "AutoUpdate", "ExitCodePropagation", "KubeDownForce", "LogDriver",
		"SetWorkingDirectory"},
}

// quadletCheckedKeys are allowed with a value that stays inside the container runtime.
var quadletCheckedKeys = map[string]map[string]func(string) bool{
	"Container": {"Volume": volumeStaysInside, "Mount": mountStaysInside, "Network": networkStaysInside,
		"UserNS": namespaceStaysInside, "LogOpt": logOptStaysInside},
	"Pod":  {"Volume": volumeStaysInside, "Network": networkStaysInside, "UserNS": namespaceStaysInside},
	"Kube": {"Yaml": siblingYAML, "ConfigMap": siblingYAML, "Network": networkStaysInside, "UserNS": namespaceStaysInside},
}

// quadletDependencyKeys pull in, stop, restart or join another unit. Each may name only a
// unit another quadlet in the same directory generates; Before and After only order, so
// they stay plain. Quadlet adds the .network and .volume dependencies itself.
var quadletDependencyKeys = map[string][]string{
	"Unit": {"Wants", "Requires", "Requisite", "BindsTo", "PartOf", "Upholds", "Conflicts", "OnFailure",
		"OnSuccess", "PropagatesReloadTo", "ReloadPropagatedFrom", "JoinsNamespaceOf"},
	"Install": {"RequiredBy", "UpheldBy"},
}

// quadletSyncTargets are the host targets a unit may pull in: network-online.target only
// waits for the network, and Podman's own examples want it.
var quadletSyncTargets = map[string][]string{
	"Wants": {"network-online.target"}, "Requires": {"network-online.target"},
}

// valueSyntax is what systemd or Podman rewrites before a value is used: quotes, C escapes,
// specifiers, and whitespace that word-splitting keys treat as a separator. A checked value
// carrying any of it is held to host_self.manage rather than unquoted here, so the guard
// never has to agree with two parsers about what the rewritten value is.
const valueSyntax = "\"'\\%"

// quadletUnsupportedKeys parse but break what the plugin does with the unit: a ServiceName
// renames the service start and stop act on.
var quadletUnsupportedKeys = map[string][]string{"Pod": {"ServiceName"}, "Container": {"ServiceName"}, "Kube": {"ServiceName"}}

// quadletRequiredKeys must be present, or the generator makes no service at all.
var quadletRequiredKeys = map[string]string{"container": "Image", "kube": "Yaml"}

// hostPathSource reports whether a volume or mount source names a path on the host: an
// absolute or relative path, a home directory, or a systemd specifier that expands to one.
func hostPathSource(src string) bool {
	if src == "" || strings.HasSuffix(src, ".volume") && !strings.Contains(src, "/") {
		return false
	}
	return strings.ContainsAny(src[:1], "/.~%") || strings.Contains(src, "/")
}

func volumeStaysInside(v string) bool {
	parts := strings.Split(v, ":")
	return len(parts) < 2 || !hostPathSource(parts[0])
}

func mountStaysInside(v string) bool {
	for _, kv := range strings.Split(v, ",") {
		k, val, _ := strings.Cut(kv, "=")
		switch strings.TrimSpace(k) {
		case "type":
			if val == "bind" || val == "glob" || val == "devpts" {
				return false
			}
		case "source", "src":
			if hostPathSource(val) {
				return false
			}
		}
	}
	return true
}

// namespaceStaysInside refuses the host's namespace, a namespace by path, and another
// container's, which may itself be on the host's.
func namespaceStaysInside(v string) bool {
	mode, _, _ := strings.Cut(strings.ToLower(v), ":")
	return mode != "host" && mode != "ns" && mode != "container"
}

// networkStaysInside adds the user-mode network options that open the host's loopback.
func networkStaysInside(v string) bool {
	if !namespaceStaysInside(v) {
		return false
	}
	mode, opts, hasOpts := strings.Cut(v, ":")
	switch strings.ToLower(mode) {
	case "slirp4netns":
		for _, opt := range strings.Split(opts, ",") {
			k, val, _ := strings.Cut(opt, "=")
			if strings.EqualFold(strings.TrimSpace(k), "allow_host_loopback") && !strings.EqualFold(strings.TrimSpace(val), "false") {
				return false
			}
		}
	case "pasta":
		return !hasOpts || !pastaReachesHost(opts)
	}
	return true
}

// pastaHostOptions are pasta's long options that forward to, or map an address onto, the
// host's loopback. pasta takes any unambiguous prefix, so a prefix of one counts too.
var pastaHostOptions = []string{"tcp-ns", "udp-ns", "map-host-loopback", "map-gw"}

// pastaReachesHost reads Podman's comma-separated pasta options. A short-option group
// holding T or U (-T, -U: forward from the namespace to the host) counts wherever it sits in
// the group, so an argument that happens to contain the letter is refused, never missed.
func pastaReachesHost(opts string) bool {
	for _, tok := range strings.Split(opts, ",") {
		tok = strings.TrimSpace(tok)
		switch {
		case tok == "--":
			return true
		case strings.HasPrefix(tok, "--"):
			name, _, _ := strings.Cut(tok[2:], "=")
			for _, h := range pastaHostOptions {
				if strings.HasPrefix(h, name) {
					return true
				}
			}
		case strings.HasPrefix(tok, "-") && strings.ContainsAny(tok[1:], "TU"):
			return true
		}
	}
	return false
}

// logOptStaysInside refuses path=, which points k8s-file's log at any file on the host.
func logOptStaysInside(v string) bool {
	k, _, _ := strings.Cut(v, "=")
	return !strings.EqualFold(strings.TrimSpace(k), "path")
}

// quadletUnitService is the service systemd's quadlet generator makes from a unit file,
// as the agent names it.
func quadletUnitService(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if quadletKind(name) == "pod" {
		return base + "-pod.service"
	}
	return base + ".service"
}

// siblingYAMLPattern is a YAML file next to the unit, which is all a .kube may name.
var siblingYAMLPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*\.ya?ml$`)

func siblingYAML(v string) bool { return siblingYAMLPattern.MatchString(v) }

// unitKeyPattern is a systemd key name.
var unitKeyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// unitEntry is one key=value assignment with the section and line it came from. A
// continued value is kept in both joins, with a space (systemd) and without, and every
// check must pass on each.
type unitEntry struct {
	section, key, value string
	values              []string
	line                int
}

// parseUnit reads a systemd unit file: sections, key=value lines, comments and backslash
// continuations. As in Podman's parser, only a key=value line continues: a comment ending in
// a backslash ends there. Anything else is refused, because a line the guard cannot read is
// a line it cannot vouch for.
func parseUnit(text string) ([]unitEntry, error) {
	if len(text) > maxQuadletContent || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return nil, fmt.Errorf("%w: over %d bytes or not text", ErrInvalidQuadlet, maxQuadletContent)
	}
	var out []unitEntry
	section := ""
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		lineNo := i + 1
		line := strings.TrimSpace(lines[i])
		switch {
		case line == "" || line[0] == '#' || line[0] == ';':
			continue
		case line[0] == '[':
			if !strings.HasSuffix(line, "]") || len(line) < 3 {
				return nil, fmt.Errorf("%w: line %d is not a section header", ErrInvalidQuadlet, lineNo)
			}
			section = line[1 : len(line)-1]
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || !unitKeyPattern.MatchString(key) {
			return nil, fmt.Errorf("%w: line %d is not key=value", ErrInvalidQuadlet, lineNo)
		}
		if section == "" {
			return nil, fmt.Errorf("%w: line %d comes before any section", ErrInvalidQuadlet, lineNo)
		}
		spaced, tight := value, value
		for strings.HasSuffix(spaced, `\`) && i+1 < len(lines) {
			i++
			next := strings.TrimSpace(lines[i])
			if next != "" && (next[0] == '#' || next[0] == ';') {
				return nil, fmt.Errorf("%w: line %d is a comment inside a continued value", ErrInvalidQuadlet, i+1)
			}
			spaced = strings.TrimSuffix(spaced, `\`) + " " + next
			tight = strings.TrimSuffix(tight, `\`) + next
		}
		e := unitEntry{section: section, key: key, value: strings.TrimSpace(spaced), line: lineNo}
		e.values = []string{e.value}
		if t := strings.TrimSpace(tight); t != e.value {
			e.values = append(e.values, t)
		}
		out = append(out, e)
	}
	return out, nil
}

// reservedServices are host units a quadlet must never replace, whoever asks: the
// generator's output outranks /usr/lib/systemd, and losing one of these cuts the host off.
// The agent refuses any other existing host unit; this list costs no round trip.
var reservedServices = []string{"sshd", "ssh", "dbus", "dbus-broker", "polkit", "networkmanager",
	"networking", "network", "getty", "serial-getty", "console-getty", "autovt", "emergency",
	"rescue", "cron", "crond", "auditd", "rsyslog", "chronyd", "chrony", "firewalld", "nftables",
	"iptables", "ip6tables", "docker", "containerd", "podman", "podman-restart",
	"podman-auto-update", "user", "user-runtime-dir", "login", "cloud-init", "cloud-config",
	"cloud-final", "multipathd", "apparmor", "kmod-static-nodes", "dm-event"}

// reservedServicePrefixes are whole families of host units: systemd's own, D-Bus
// activation, McHarbor and its agent, and the templated login and user managers.
var reservedServicePrefixes = []string{"systemd-", "dbus-", "mcharbor", "getty@", "serial-getty@",
	"user@", "user-runtime-dir@", "autovt@", "container-getty@"}

// reservedQuadletName reports whether name's service is a critical host unit. Unit names
// are case-sensitive, but the list is matched without case so a near-miss is refused too.
func reservedQuadletName(name string) bool {
	base := strings.ToLower(strings.TrimSuffix(quadletUnitService(name), ".service"))
	if slices.Contains(reservedServices, base) {
		return true
	}
	return slices.ContainsFunc(reservedServicePrefixes, func(p string) bool { return strings.HasPrefix(base, p) })
}

// quadletLookup is what the guard may ask the agent host: the directory's unit names and one
// unit's text. A nil member leaves what it would have decided to host_self.manage.
type quadletLookup struct {
	siblings func() ([]string, error)
	unit     func(name string) (string, error)
}

// quadletHostAccess is quadletHostAccessWith for a unit alone in its directory.
func quadletHostAccess(name, text string) ([]string, error) {
	return quadletHostAccessWith(name, text, nil)
}

// quadletHostAccessWith is quadletHostAccessIn with the directory listing only, so a Pod=
// line is held to host_self.manage.
func quadletHostAccessWith(name, text string, siblings func() ([]string, error)) ([]string, error) {
	return quadletHostAccessIn(name, text, quadletLookup{siblings: siblings})
}

// podAccess guards the pod a container joins: Pod= puts the container in that pod's
// namespaces, so a pod on the host network takes it there. A pod that is missing or does
// not parse is ErrQuadletPodUnusable, refused whatever the caller holds.
func (l quadletLookup) podAccess(e unitEntry) ([]string, error) {
	pod := e.value
	if len(e.values) > 1 || !validQuadletName(pod) || quadletKind(pod) != "pod" {
		return nil, fmt.Errorf("%w: line %d: Pod= names a .pod quadlet file", ErrInvalidQuadlet, e.line)
	}
	here := "Container.Pod (line " + strconv.Itoa(e.line) + ")"
	if l.unit == nil {
		return []string{here}, nil
	}
	text, err := l.unit(pod)
	if errors.Is(err, ErrQuadletNotFound) {
		return nil, fmt.Errorf("%w: %s does not exist", ErrQuadletPodUnusable, pod)
	}
	if err != nil {
		return nil, err
	}
	fields, err := quadletHostAccessIn(pod, text, quadletLookup{siblings: l.siblings})
	if errors.Is(err, ErrInvalidQuadlet) {
		return nil, fmt.Errorf("%w: %s: %v", ErrQuadletPodUnusable, pod, err)
	}
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, here+": "+pod+" "+f)
	}
	return out, nil
}

// quadletHostAccessIn returns every field of a unit that reaches the host it runs on, as
// "Section.Key (line n)". The lookup is asked only when a line needs it; its errors are
// returned as is. ErrInvalidQuadlet means the unit is malformed and is refused outright.
func quadletHostAccessIn(name, text string, lookup quadletLookup) ([]string, error) {
	siblings := lookup.siblings
	kind := quadletKind(name)
	own, ok := quadletSection[kind]
	if !ok {
		return nil, fmt.Errorf("%w: %q is not a quadlet kind", ErrInvalidQuadlet, kind)
	}
	entries, err := parseUnit(text)
	if err != nil {
		return nil, err
	}
	sections := map[string]bool{}
	var fields []string
	deps := dependencyChecker{own: quadletUnitService(name), siblings: siblings}
	for _, e := range entries {
		switch e.section {
		case own, "Unit", "Install", "Service", "Quadlet":
		default:
			return nil, fmt.Errorf("%w: a .%s unit takes no [%s] section", ErrInvalidQuadlet, kind, e.section)
		}
		sections[e.section] = true
		if slices.Contains(quadletUnsupportedKeys[e.section], e.key) {
			return nil, fmt.Errorf("%w: %s.%s is not supported here", ErrInvalidQuadlet, e.section, e.key)
		}
		if slices.Contains(quadletPlainKeys[e.section], e.key) {
			continue
		}
		if e.section == "Container" && e.key == "Pod" {
			podFields, err := lookup.podAccess(e)
			if err != nil {
				return nil, err
			}
			fields = append(fields, podFields...)
			continue
		}
		if slices.Contains(quadletDependencyKeys[e.section], e.key) {
			ok, err := deps.allowed(e)
			if err != nil {
				return nil, err
			}
			if ok {
				continue
			}
		} else if check, ok := quadletCheckedKeys[e.section][e.key]; ok && checkedValue(e.values, check) {
			continue
		}
		fields = append(fields, e.section+"."+e.key+" (line "+strconv.Itoa(e.line)+")")
	}
	if !sections[own] {
		return nil, fmt.Errorf("%w: a .%s unit needs a [%s] section", ErrInvalidQuadlet, kind, own)
	}
	if req := quadletRequiredKeys[kind]; req != "" && !slices.ContainsFunc(entries, func(e unitEntry) bool {
		return e.section == own && e.key == req
	}) {
		return nil, fmt.Errorf("%w: [%s] needs %s", ErrInvalidQuadlet, own, req)
	}
	return fields, nil
}

// checkedValue passes only when every reading of the value is plain and stays inside.
func checkedValue(values []string, check func(string) bool) bool {
	for _, v := range values {
		if strings.ContainsAny(v, valueSyntax+" \t") || !check(v) {
			return false
		}
	}
	return true
}

// dependencyChecker holds a unit's dependency keys to its own service, the directory's
// other quadlets, and the sync targets, listing the directory once and only when needed.
type dependencyChecker struct {
	own      string
	siblings func() ([]string, error)
	known    map[string]bool
}

func (d *dependencyChecker) allowed(e unitEntry) (bool, error) {
	for _, v := range e.values {
		if strings.ContainsAny(v, valueSyntax) {
			return false, nil
		}
		for _, target := range strings.Fields(v) {
			if target == d.own || slices.Contains(quadletSyncTargets[e.key], target) {
				continue
			}
			if d.known == nil {
				if d.siblings == nil {
					return false, nil
				}
				names, err := d.siblings()
				if err != nil {
					return false, err
				}
				d.known = map[string]bool{}
				for _, n := range names {
					if validQuadletName(n) {
						d.known[quadletUnitService(n)] = true
					}
				}
			}
			if !d.known[target] {
				return false, nil
			}
		}
	}
	return true, nil
}
