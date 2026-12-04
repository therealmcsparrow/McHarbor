// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composegen

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
)

var anonymousVolumeName = regexp.MustCompile(`^[0-9a-f]{64}$`)

// applyMounts converts binds, named and anonymous volumes and tmpfs. An anonymous volume keeps its
// generated name and is declared external, so the data follows the container into the stack.
func (g *gen) applyMounts(name string, svc *Service, in Input) {
	info := in.Inspect
	var vols []string
	tmpfs := map[string]string{}
	if info.HostConfig != nil {
		for target, opts := range info.HostConfig.Tmpfs {
			tmpfs[target] = opts
		}
		for _, m := range info.HostConfig.Mounts {
			if m.Type == mount.TypeTmpfs {
				opts := ""
				if m.TmpfsOptions != nil && m.TmpfsOptions.SizeBytes > 0 {
					opts = "size=" + strconv.FormatInt(m.TmpfsOptions.SizeBytes, 10)
				}
				if _, ok := tmpfs[m.Target]; !ok {
					tmpfs[m.Target] = opts
				}
			}
		}
	}
	for _, m := range info.Mounts {
		if g.opts.SecretMountPath != "" && m.Destination == g.opts.SecretMountPath {
			g.note(NoteSecretMount, SeverityInfo, name, "")
			continue
		}
		switch m.Type {
		case mount.TypeBind:
			vols = append(vols, m.Source+":"+m.Destination+mountSuffix(m.Mode, m.RW, string(m.Propagation)))
		case mount.TypeVolume:
			if anonymousVolumeName.MatchString(m.Name) {
				g.note(NoteAnonymousVolume, SeverityWarning, name, m.Destination)
			}
			g.volumes[m.Name] = true
			vols = append(vols, m.Name+":"+m.Destination+mountSuffix(m.Mode, m.RW, ""))
		case mount.TypeTmpfs:
			if _, ok := tmpfs[m.Destination]; !ok {
				tmpfs[m.Destination] = ""
			}
		default:
			g.note(NoteUnsupportedMount, SeverityWarning, name, string(m.Type)+" "+m.Destination)
		}
	}
	sort.Strings(vols)
	for _, v := range vols {
		svc.Volumes = append(svc.Volumes, quoted(v))
	}
	targets := make([]string, 0, len(tmpfs))
	for t := range tmpfs {
		targets = append(targets, t)
	}
	sort.Strings(targets)
	for _, t := range targets {
		spec := t
		if tmpfs[t] != "" {
			spec += ":" + tmpfs[t]
		}
		svc.Tmpfs = append(svc.Tmpfs, quoted(spec))
	}
	if info.HostConfig != nil {
		for _, from := range info.HostConfig.VolumesFrom {
			svc.VolumesFrom = append(svc.VolumesFrom, g.reference(from))
		}
	}
}

func mountSuffix(mode string, rw bool, propagation string) string {
	var opts []string
	for _, o := range strings.Split(mode, ",") {
		if o != "" && o != "rw" && o != "ro" {
			opts = append(opts, o)
		}
	}
	if !rw {
		opts = append(opts, "ro")
	}
	if propagation != "" && propagation != "rprivate" {
		opts = append(opts, propagation)
	}
	if len(opts) == 0 {
		return ""
	}
	return ":" + strings.Join(opts, ",")
}

// reference maps "name[:mode]" or "container:name" to the service name when that container is in
// the project, and leaves it as a container reference otherwise.
func (g *gen) reference(ref string) string {
	rest := strings.TrimPrefix(ref, "container:")
	namePart, mode, hasMode := strings.Cut(rest, ":")
	if svc, ok := g.byName[namePart]; ok {
		namePart = svc
	} else {
		namePart = "container:" + namePart
	}
	if hasMode {
		return namePart + ":" + mode
	}
	return namePart
}

func (g *gen) applyNetworks(name string, svc *Service, in Input) {
	info := in.Inspect
	host := info.HostConfig
	img := in.Image
	if img == nil {
		img = &ImageDefaults{}
	}
	mode := ""
	if host != nil {
		mode = string(host.NetworkMode)
	}
	svc.Links = g.links(name, host)
	switch {
	case mode == "host" || mode == "none":
		svc.NetworkMode = mode
		if host != nil && len(host.PortBindings) > 0 {
			g.note(NoteNetworkModePorts, SeverityWarning, name, mode)
		}
		return
	case strings.HasPrefix(mode, "container:"):
		target := strings.TrimPrefix(mode, "container:")
		if s, ok := g.byName[target]; ok {
			svc.NetworkMode = "service:" + s
		} else {
			svc.NetworkMode = mode
		}
		return
	}
	svc.Ports, svc.Expose = toQuoted(portSpecs(host, info.Config, img))
	nets := map[string]*ServiceNet{}
	droppedBridge := false
	if info.NetworkSettings != nil {
		for netName, ep := range info.NetworkSettings.Networks {
			if netName == "bridge" {
				droppedBridge = true
				continue
			}
			nets[netName] = endpointNet(ep, info.ID, strings.TrimPrefix(info.Name, "/"))
		}
	}
	if len(nets) == 0 && mode != "" && mode != "default" && mode != "bridge" {
		nets[mode] = nil
	}
	if len(nets) == 0 {
		svc.NetworkMode = "bridge"
		g.note(NoteDefaultBridge, SeverityInfo, name, "")
		return
	}
	if droppedBridge {
		g.note(NoteDefaultBridgeMixed, SeverityWarning, name, "")
	}
	for n := range nets {
		g.networks[n] = true
	}
	svc.Networks = nets
}

func endpointNet(ep *network.EndpointSettings, id, containerName string) *ServiceNet {
	if ep == nil {
		return nil
	}
	out := &ServiceNet{}
	for _, a := range ep.Aliases {
		if a == containerName || a == "" || strings.HasPrefix(id, a) {
			continue
		}
		out.Aliases = append(out.Aliases, a)
	}
	sort.Strings(out.Aliases)
	if ep.IPAMConfig != nil {
		if ep.IPAMConfig.IPv4Address.IsValid() {
			out.IPv4Address = ep.IPAMConfig.IPv4Address.String()
		}
		if ep.IPAMConfig.IPv6Address.IsValid() {
			out.IPv6Address = ep.IPAMConfig.IPv6Address.String()
		}
	}
	if len(out.Aliases) == 0 && out.IPv4Address == "" && out.IPv6Address == "" {
		return nil
	}
	return out
}

func toQuoted(a, b []string) (x, y []quoted) {
	for _, s := range a {
		x = append(x, quoted(s))
	}
	for _, s := range b {
		y = append(y, quoted(s))
	}
	return x, y
}

// links keeps a --link whose target is part of the project and reports every other one, because
// Compose can only link services of its own project.
func (g *gen) links(name string, host *container.HostConfig) []string {
	if host == nil {
		return nil
	}
	var kept, lost []string
	for _, l := range host.Links {
		target, alias, _ := strings.Cut(l, ":")
		target = strings.TrimPrefix(target, "/")
		alias = alias[strings.LastIndex(alias, "/")+1:]
		svc, ok := g.byName[target]
		if !ok {
			lost = append(lost, l)
			continue
		}
		if alias == "" || alias == svc {
			kept = append(kept, svc)
		} else {
			kept = append(kept, svc+":"+alias)
		}
	}
	if len(lost) > 0 {
		g.note(NoteLinksDropped, SeverityWarning, name, strings.Join(lost, ", "))
	}
	sort.Strings(kept)
	return kept
}
