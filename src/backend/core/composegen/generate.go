// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composegen

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/moby/moby/api/types/container"
	"gopkg.in/yaml.v3"
)

// ErrNoContainers is returned when Generate gets nothing to convert.
var ErrNoContainers = errors.New("composegen: no containers to convert")

var invalidServiceChar = regexp.MustCompile(`[^a-z0-9_.-]+`)

// gen holds the project-wide state shared by every service of one Generate call.
type gen struct {
	opts     Options
	file     File
	notes    []Note
	vars     map[string]string
	volumes  map[string]bool
	networks map[string]bool
	byName   map[string]string
	fileMode bool
	envNoted map[string]bool
}

// Generate converts every input into one Compose project. Shared networks and named volumes are
// declared once at the top level as external, so `compose down` can never delete data or a
// network the containers had before.
func Generate(inputs []Input, opts Options) (*Result, error) {
	if len(inputs) == 0 {
		return nil, ErrNoContainers
	}
	g := &gen{
		opts:     opts,
		file:     File{Services: map[string]*Service{}},
		vars:     map[string]string{},
		volumes:  map[string]bool{},
		networks: map[string]bool{},
		byName:   map[string]string{},
		envNoted: map[string]bool{},
	}
	names := make([]string, len(inputs))
	used := map[string]bool{}
	for i, in := range inputs {
		names[i] = uniqueName(serviceName(strings.TrimPrefix(in.Inspect.Name, "/")), used)
		g.byName[strings.TrimPrefix(in.Inspect.Name, "/")] = names[i]
	}
	res := &Result{Services: names, ContainerNames: map[string]string{}}
	for i, in := range inputs {
		svc := g.service(names[i], in)
		g.file.Services[names[i]] = svc
		res.ContainerNames[names[i]] = strings.TrimPrefix(in.Inspect.Name, "/")
	}
	g.declareShared()
	out, err := yaml.Marshal(&g.file)
	if err != nil {
		return nil, fmt.Errorf("composegen: encoding the project: %w", err)
	}
	res.YAML = string(out)
	res.Variables = g.vars
	for name := range g.vars {
		res.VariableNames = append(res.VariableNames, name)
	}
	sort.Strings(res.VariableNames)
	res.SecretFileMode = g.fileMode
	res.Notes = g.notes
	if res.Notes == nil {
		res.Notes = []Note{}
	}
	return res, nil
}

func (g *gen) note(code string, sev Severity, service, detail string) {
	g.notes = append(g.notes, Note{Code: code, Severity: sev, Service: service, Detail: detail})
}

func (g *gen) declareShared() {
	if len(g.volumes) > 0 {
		g.file.Volumes = map[string]*External{}
		names := sortedKeys(g.volumes)
		for _, n := range names {
			g.file.Volumes[n] = &External{External: true}
		}
		g.note(NoteExternalVolumes, SeverityInfo, "", strings.Join(names, ", "))
	}
	if len(g.networks) > 0 {
		g.file.Networks = map[string]*External{}
		names := sortedKeys(g.networks)
		for _, n := range names {
			g.file.Networks[n] = &External{External: true}
		}
		g.note(NoteExternalNetworks, SeverityInfo, "", strings.Join(names, ", "))
	}
}

func (g *gen) service(name string, in Input) *Service {
	info := in.Inspect
	svc := &Service{ContainerName: strings.TrimPrefix(info.Name, "/")}
	cfg, host := info.Config, info.HostConfig
	img := in.Image
	if img == nil {
		img = &ImageDefaults{}
	}
	if cfg != nil {
		g.applyConfig(name, svc, info.ID, cfg, img)
	}
	if host != nil {
		g.applyHost(name, svc, host)
		g.applyResources(name, svc, host)
	}
	g.applyMounts(name, svc, in)
	g.applyNetworks(name, svc, in)
	if cfg != nil {
		if project := cfg.Labels["com.docker.compose.project"]; project != "" {
			g.note(NoteAlreadyCompose, SeverityWarning, name, project)
		}
	}
	return svc
}

func (g *gen) applyConfig(name string, svc *Service, id string, cfg *container.Config, img *ImageDefaults) {
	svc.Image = cfg.Image
	if cfg.Hostname != "" && !strings.HasPrefix(id, cfg.Hostname) {
		svc.Hostname = cfg.Hostname
	}
	svc.Domainname = cfg.Domainname
	if cfg.User != img.User {
		svc.User = cfg.User
	}
	if cfg.WorkingDir != img.WorkingDir {
		svc.WorkingDir = cfg.WorkingDir
	}
	if !equalStrings(cfg.Cmd, img.Cmd) {
		svc.Command = cfg.Cmd
	}
	if !equalStrings(cfg.Entrypoint, img.Entrypoint) {
		ep := append([]string{}, cfg.Entrypoint...)
		svc.Entrypoint = &ep
	}
	svc.TTY, svc.StdinOpen = cfg.Tty, cfg.OpenStdin
	if cfg.StopSignal != img.StopSignal {
		svc.StopSignal = cfg.StopSignal
	}
	if cfg.StopTimeout != nil {
		svc.StopGrace = fmt.Sprintf("%ds", *cfg.StopTimeout)
	}
	svc.Labels = g.labels(cfg.Labels, img.Labels)
	svc.Healthcheck = healthcheck(cfg.Healthcheck, img)
	svc.Environment = g.environment(name, svc, cfg, img)
}

func (g *gen) labels(labels, imageLabels map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range labels {
		if runtimeLabel(k) || imageLabels[k] == v && hasKey(imageLabels, k) {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func runtimeLabel(k string) bool {
	return strings.HasPrefix(k, "com.docker.compose.") || strings.HasPrefix(k, "com.docker.stack.") ||
		strings.HasPrefix(k, "com.docker.swarm.") || strings.HasPrefix(k, "desktop.docker.io/") || k == SecretRefsLabel
}

func (g *gen) environment(service string, svc *Service, cfg *container.Config, img *ImageDefaults) map[string]*string {
	refs := decodeRefs(cfg.Labels[SecretRefsLabel])
	skip := map[string]bool{}
	for k := range refs {
		skip[k] = true
		if hasEnv(cfg.Env, k+"_FILE") {
			skip[k+"_FILE"] = true
			g.fileMode = true
		}
	}
	imageEnv := map[string]bool{}
	for _, e := range img.Env {
		imageEnv[e] = true
	}
	env := map[string]*string{}
	for _, entry := range cfg.Env {
		key, value, has := strings.Cut(entry, "=")
		if skip[key] || imageEnv[entry] {
			continue
		}
		if !has {
			env[key] = nil
			continue
		}
		v := g.envValue(service, key, value)
		env[key] = &v
	}
	for k, ref := range refs {
		r := ref
		env[k] = &r
	}
	if len(env) == 0 {
		return nil
	}
	return env
}

func (g *gen) envValue(service, key, value string) string {
	if g.opts.WithholdEnv == nil || !g.opts.WithholdEnv(key, value) {
		return strings.ReplaceAll(value, "$", "$$")
	}
	name := varName(key)
	if existing, taken := g.vars[name]; taken && existing != value {
		name = varName(service + "_" + key)
	}
	g.vars[name] = value
	if !g.envNoted[service] {
		g.envNoted[service] = true
		g.note(NoteEnvVariables, SeverityInfo, service, "")
	}
	return "${" + name + "}"
}

func varName(s string) string {
	return strings.ToUpper(regexp.MustCompile(`[^A-Za-z0-9_]`).ReplaceAllString(s, "_"))
}

func decodeRefs(raw string) map[string]string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	refs := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &refs); err != nil {
		return nil
	}
	return refs
}

func serviceName(container string) string {
	n := invalidServiceChar.ReplaceAllString(strings.ToLower(container), "-")
	n = strings.Trim(n, "-_.")
	if n == "" {
		return "service"
	}
	return n
}

func uniqueName(base string, used map[string]bool) string {
	name := base
	for i := 2; used[name]; i++ {
		name = fmt.Sprintf("%s-%d", base, i)
	}
	used[name] = true
	return name
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func hasKey(m map[string]string, k string) bool { _, ok := m[k]; return ok }

func hasEnv(env []string, key string) bool {
	for _, e := range env {
		if strings.HasPrefix(e, key+"=") {
			return true
		}
	}
	return false
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
