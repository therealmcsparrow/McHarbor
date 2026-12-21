// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/rs/xid"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// probeMiB is the size of the throughput probe copy.
const probeMiB = 64

// builtinNetworks are Docker's own networks, which exist on every host.
var builtinNetworks = map[string]bool{"bridge": true, "host": true, "none": true}

// refusedRoots are host paths a migration never copies; a path below one is refused too.
var refusedRoots = []string{"/etc", "/proc", "/sys", "/dev", "/run", "/var/run", "/var/lib/docker", "/boot", "/root", "/usr"}

// refusedExact are parents of refused roots: copying them whole would copy a refused root too, while
// a folder below them (/var/www) is fine.
var refusedExact = []string{"/var", "/var/lib"}

// refusedFolder reports whether p is a system path or a socket a migration never copies.
func refusedFolder(p string) bool {
	clean := path.Clean(p)
	if clean == "/" || !path.IsAbs(p) || strings.HasSuffix(clean, ".sock") {
		return true
	}
	for _, exact := range refusedExact {
		if clean == exact {
			return true
		}
	}
	for _, root := range refusedRoots {
		if clean == root || strings.HasPrefix(clean, root+"/") {
			return true
		}
	}
	return false
}

// linkRefusal resolves path's top-level link chain on envID and reports whether any landing place is a
// refused path, or the chain could not be followed; why names the place for the finding.
func (s *Service) linkRefusal(ctx context.Context, envID, p string) (bool, string) {
	places, err := s.d.Hosts.ResolveTop(ctx, envID, p)
	if err != nil {
		return true, "symlink chain could not be resolved: " + err.Error()
	}
	for _, place := range places {
		if refusedFolder(place) {
			return true, "symlink into a system path: " + place
		}
	}
	return false, ""
}

// underRoot reports whether p lies inside root.
func underRoot(p, root string) bool {
	if root == "" {
		return false
	}
	root = strings.TrimRight(path.Clean(root), "/")
	return strings.HasPrefix(path.Clean(p), root+"/")
}

// mcharborManaged reports whether a container carries a McHarbor or plugin label, and whether it is
// McHarbor or its agent itself.
func mcharborManaged(labels map[string]string) (managed, self bool) {
	for k := range labels {
		if k == "com.mcharbor.role" || k == "com.mcharbor.agent" {
			return true, true
		}
		if strings.HasPrefix(k, "com.mcharbor.") || strings.HasPrefix(k, "mcharbor.") || strings.HasPrefix(k, "io.mcharbor.") {
			managed = true
		}
	}
	return managed, false
}

// planner builds one plan; it holds the two inventories while it works.
type planner struct {
	s       *Service
	user    Actor
	req     PlanRequest
	plan    Plan
	src     HostInventory
	dst     HostInventory
	folders map[string]*PlanFolder
}

func (p *planner) find(code, severity, subject, detail string) {
	p.plan.Findings = append(p.plan.Findings, Finding{Code: code, Severity: severity, Subject: subject, Detail: detail})
}

// Plan builds the dry run for moving req.SourceEnv to req.TargetEnv and saves it as a planned
// migration. Nothing on either host changes except the short-lived probe volumes.
func (s *Service) Plan(ctx context.Context, user Actor, req PlanRequest) (*Migration, error) {
	if req.SourceEnv == "" || req.TargetEnv == "" {
		return nil, ErrInvalid
	}
	if req.SourceEnv == req.TargetEnv {
		return nil, ErrSameEnvironment
	}
	if req.Mode == "" {
		req.Mode = ModePerStack
	}
	if req.Mode != ModePerStack && req.Mode != ModeWindow {
		return nil, ErrInvalid
	}
	if err := s.requireBoth(ctx, user.ID, req.SourceEnv, req.TargetEnv, PermEnvironmentsMigrate); err != nil {
		return nil, err
	}
	srcName, err := s.d.Store.envName(ctx, req.SourceEnv)
	if err != nil {
		return nil, err
	}
	dstName, err := s.d.Store.envName(ctx, req.TargetEnv)
	if err != nil {
		return nil, err
	}
	p := &planner{s: s, user: user, req: req, folders: map[string]*PlanFolder{}, plan: Plan{
		SourceEnv: req.SourceEnv, TargetEnv: req.TargetEnv, SourceName: srcName, TargetName: dstName, Mode: req.Mode,
		Stacks: []PlanStack{}, Containers: []PlanContainer{}, Secrets: []PlanSecret{}, Folders: []PlanFolder{},
		NotMoved: []NotMoved{}, Findings: []Finding{},
	}}
	if err := p.build(ctx); err != nil {
		return nil, err
	}
	autoRollback := req.AutoRollback == nil || *req.AutoRollback
	m := &Migration{
		ID: xid.New().String(), SourceEnv: req.SourceEnv, TargetEnv: req.TargetEnv, Mode: req.Mode, Status: StatusPlanned,
		AutoRollback: autoRollback, DeepVerify: req.DeepVerify, Plan: p.plan, CreatedBy: user.ID, CreatedByName: user.Username,
		CreatedAt: s.now().UTC().Format(time.RFC3339),
	}
	m.Items = itemsFor(p.plan)
	if err := s.d.Store.create(ctx, m); err != nil {
		return nil, err
	}
	return m, nil
}

func (p *planner) build(ctx context.Context) error {
	var err error
	if p.src, err = p.s.d.Hosts.Inventory(ctx, p.req.SourceEnv); err != nil {
		return fmt.Errorf("%w: %w", ErrSourceUnreachable, err)
	}
	if p.dst, err = p.s.d.Hosts.Inventory(ctx, p.req.TargetEnv); err != nil {
		return fmt.Errorf("%w: %w", ErrTargetUnreachable, err)
	}
	p.plan.SourceArch, p.plan.TargetArch = p.src.Arch, p.dst.Arch
	if p.src.Arch != "" && p.dst.Arch != "" && p.src.Arch != p.dst.Arch {
		p.find(FindingArchDiffers, SeverityWarning, "", p.src.Arch+" -> "+p.dst.Arch)
	}
	p.dataRoots(ctx)
	if p.s.d.Copier == nil {
		p.plan.CopyAvailable = false
		p.find(FindingCopyUnavailable, SeverityBlocking, "", "")
	} else {
		p.plan.CopyAvailable = true
		p.plan.Route = p.s.d.Copier.Route(ctx, p.req.SourceEnv, p.req.TargetEnv)
		if p.plan.Route == containersc.RouteDockerCopy {
			p.find(FindingSlowCopy, SeverityWarning, "", "")
		}
	}
	managed, err := p.s.d.Stacks.MigratableStacks(ctx, p.req.SourceEnv)
	if err != nil {
		return err
	}
	if err := p.stacks(ctx, managed); err != nil {
		return err
	}
	if err := p.containers(ctx, managed); err != nil {
		return err
	}
	p.foldersAndFindings(ctx)
	if err := p.secrets(ctx); err != nil {
		return err
	}
	p.measure(ctx)
	p.group()
	p.dataRootMoves(ctx)
	return nil
}

// dataRootMoves blocks the plan while a running data-root move holds a workload it covers; a state
// that cannot be read blocks too, since the two moves would otherwise race on the same files.
func (p *planner) dataRootMoves(ctx context.Context) {
	moving, err := p.s.dataRootMoving(ctx, p.plan)
	if err != nil {
		p.s.d.Log.Error("envmigrate: reading running data-root moves failed", "environment", p.req.SourceEnv, "error", err)
		p.find(FindingDataRootMove, SeverityBlocking, "", "")
		return
	}
	for _, name := range moving {
		p.find(FindingDataRootMove, SeverityBlocking, name, "")
	}
}

// dataRoots reads both committed data roots when the data-root module is linked.
func (p *planner) dataRoots(ctx context.Context) {
	if p.s.d.DataRoot == nil {
		return
	}
	if r, err := dr.RootOf(ctx, p.s.d.DataRoot, p.req.SourceEnv); err == nil && r.Set {
		p.plan.SourceDataRoot = r.Path
	}
	if r, err := dr.RootOf(ctx, p.s.d.DataRoot, p.req.TargetEnv); err == nil && r.Set {
		p.plan.TargetDataRoot = r.Path
	}
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// stacks inventories every managed compose stack on the source and checks it against the target.
func (p *planner) stacks(ctx context.Context, managed []stacksc.MigratableStack) error {
	dstNames, dstPorts, dstProjects := p.targetIndex()
	for _, ms := range managed {
		if ms.Orchestrator == "swarm" {
			p.plan.NotMoved = append(p.plan.NotMoved, NotMoved{Kind: KindStack, Name: ms.Name, Reason: NotMovedSwarm})
			continue
		}
		st := PlanStack{ID: ms.ID, Name: ms.Name, Volumes: []PlanVolume{}, Folders: []string{}, Images: []PlanImage{},
			Ports: []string{}, ContainerNames: []string{}, ExternalNetworks: []string{}}
		devices := false
		sealedNoted := map[string]bool{}
		for _, c := range p.src.Containers {
			if c.Project != ms.Name {
				continue
			}
			st.Services++
			st.Running = st.Running || c.Running
			devices = devices || c.HasDevices
			st.ContainerNames = appendUnique(st.ContainerNames, c.Name)
			for _, port := range c.Ports {
				st.Ports = appendUnique(st.Ports, port)
			}
			for _, m := range c.Mounts {
				switch m.Type {
				case "volume":
					// A sealed volume never travels: the target deploy rematerialises it from the vault.
					if docker.IsSecretVolumeName(m.Name) {
						if !sealedNoted[m.Name] {
							sealedNoted[m.Name] = true
							p.find(FindingSealedVolume, SeverityWarning, ms.Name, m.Name)
						}
						continue
					}
					if !containsVolume(st.Volumes, m.Name) {
						st.Volumes = append(st.Volumes, PlanVolume{Name: m.Name})
					}
				case "bind":
					st.Folders = appendUnique(st.Folders, m.Source)
				}
			}
			for _, n := range c.Networks {
				if builtinNetworks[n] || p.src.Networks[n] == ms.Name {
					continue
				}
				st.ExternalNetworks = appendUnique(st.ExternalNetworks, n)
			}
			if !containsImage(st.Images, c.Image) {
				st.Images = append(st.Images, p.image(ctx, ms.Name, c.Image))
			}
		}
		if devices {
			p.plan.NotMoved = append(p.plan.NotMoved, NotMoved{Kind: KindStack, Name: ms.Name, Reason: NotMovedDevices})
			continue
		}
		if dstProjects[ms.Name] {
			p.find(FindingStackExists, SeverityBlocking, ms.Name, "")
		}
		for _, port := range st.Ports {
			if dstPorts[port] {
				p.find(FindingPortClash, SeverityBlocking, ms.Name, port)
			}
		}
		for _, n := range st.ContainerNames {
			if dstNames[n] {
				p.find(FindingContainerName, SeverityBlocking, ms.Name, n)
			}
		}
		for _, n := range st.ExternalNetworks {
			if _, ok := p.dst.Networks[n]; !ok {
				p.find(FindingNetworkMissing, SeverityBlocking, ms.Name, n)
			}
		}
		for _, v := range st.Volumes {
			p.checkVolume(ctx, ms.Name, v.Name)
		}
		if !st.Running {
			p.find(FindingStackNotRunning, SeverityWarning, ms.Name, "")
		}
		if err := p.requireItem(ctx, ms.Name, permStacksManage); err != nil {
			return err
		}
		p.plan.Stacks = append(p.plan.Stacks, st)
	}
	return nil
}

// targetIndex returns the target's container names, published ports of running containers and projects.
func (p *planner) targetIndex() (names, ports, projects map[string]bool) {
	names, ports, projects = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range p.dst.Containers {
		names[c.Name] = true
		if c.Project != "" {
			projects[c.Project] = true
		}
		if c.Running {
			for _, port := range c.Ports {
				ports[port] = true
			}
		}
	}
	return names, ports, projects
}

func containsVolume(vs []PlanVolume, name string) bool {
	for _, v := range vs {
		if v.Name == name {
			return true
		}
	}
	return false
}

func containsImage(is []PlanImage, ref string) bool {
	for _, i := range is {
		if i.Ref == ref {
			return true
		}
	}
	return false
}

// image reads one image on the source; a local-only image of another architecture blocks.
func (p *planner) image(ctx context.Context, subject, ref string) PlanImage {
	img, err := p.s.d.Hosts.Image(ctx, p.req.SourceEnv, ref)
	if err != nil || !img.Present {
		return PlanImage{Ref: ref}
	}
	if img.LocalOnly && img.Arch != "" && p.dst.Arch != "" && img.Arch != p.dst.Arch {
		p.find(FindingImageWrongArch, SeverityBlocking, subject, ref)
	}
	return PlanImage{Ref: ref, LocalOnly: img.LocalOnly, Arch: img.Arch}
}

// checkVolume refuses a volume driver the copy cannot recreate and a non-empty volume on the target.
func (p *planner) checkVolume(ctx context.Context, subject, name string) {
	if v, ok := p.src.Volumes[name]; ok && (v.Driver != "" && v.Driver != "local" || v.HasOptions) {
		p.find(FindingVolumeDriver, SeverityBlocking, subject, name)
	}
	if _, ok := p.dst.Volumes[name]; !ok {
		return
	}
	_, empty, _, err := p.s.d.Hosts.VolumeState(ctx, p.req.TargetEnv, name)
	if err != nil || !empty {
		p.find(FindingVolumeNotEmpty, SeverityBlocking, subject, name)
	}
}

// requireItem adds a blocking forbidden finding unless the user holds perm at both environments.
func (p *planner) requireItem(ctx context.Context, subject string, perms ...stringPerm) error {
	for _, perm := range perms {
		err := p.s.requireBoth(ctx, p.user.ID, p.req.SourceEnv, p.req.TargetEnv, perm)
		if errors.Is(err, ErrForbidden) {
			p.find(FindingForbidden, SeverityBlocking, subject, string(perm))
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// containers lists standalone containers and the workloads that are never moved.
func (p *planner) containers(ctx context.Context, managed []stacksc.MigratableStack) error {
	stackNames := map[string]bool{}
	for _, ms := range managed {
		stackNames[ms.Name] = true
	}
	dstNames, dstPorts, _ := p.targetIndex()
	for _, c := range p.src.Containers {
		if c.Project != "" && stackNames[c.Project] {
			continue
		}
		reason := ""
		managedLabel, self := mcharborManaged(c.Labels)
		switch {
		case self:
			reason = NotMovedSelf
		case managedLabel:
			reason = NotMovedPluginManaged
		case c.Labels[swarmNamespaceLabel] != "" || c.Labels[swarmServiceLabel] != "":
			reason = NotMovedSwarm
		case c.HasDevices:
			reason = NotMovedDevices
		case hasSealedVolume(c):
			reason = NotMovedSealed
		case c.Project != "":
			reason = NotMovedUnmanaged
		}
		if reason != "" {
			p.plan.NotMoved = append(p.plan.NotMoved, NotMoved{Kind: KindContainer, Name: c.Name, Reason: reason})
			continue
		}
		pc := PlanContainer{ID: c.ID, Name: c.Name, Image: c.Image, Volumes: []PlanVolume{}, Ports: c.Ports}
		if pc.Ports == nil {
			pc.Ports = []string{}
		}
		for _, m := range c.Mounts {
			if m.Type == "bind" && strings.HasSuffix(path.Clean(m.Source), ".sock") {
				// It controls Docker on whichever host it runs; moved, it controls the new one.
				p.find(FindingDockerSocket, SeverityWarning, c.Name, m.Source)
			}
			if m.Type == "volume" && !containsVolume(pc.Volumes, m.Name) {
				pc.Volumes = append(pc.Volumes, PlanVolume{Name: m.Name})
				p.checkVolume(ctx, c.Name, m.Name)
			}
		}
		if dstNames[c.Name] {
			p.find(FindingContainerName, SeverityBlocking, c.Name, c.Name)
		}
		for _, port := range c.Ports {
			if dstPorts[port] {
				p.find(FindingPortClash, SeverityBlocking, c.Name, port)
			}
		}
		if p.s.d.Mover == nil {
			p.find(FindingMoverUnavailable, SeverityBlocking, c.Name, "")
		}
		if err := p.requireItem(ctx, c.Name, permContainersManage); err != nil {
			return err
		}
		p.plan.Containers = append(p.plan.Containers, pc)
	}
	return nil
}

// foldersAndFindings sorts every bind into data-root, opted-in, refused or left behind, and checks
// the target for data a copy would overwrite.
func (p *planner) foldersAndFindings(ctx context.Context) {
	selected := map[string]bool{}
	for _, f := range p.req.Folders {
		selected[path.Clean(f)] = true
	}
	for _, st := range p.plan.Stacks {
		for _, f := range st.Folders {
			clean := path.Clean(f)
			pf, ok := p.folders[clean]
			if !ok {
				pf = &PlanFolder{Path: clean, Stacks: []string{}}
				switch {
				case refusedFolder(clean):
					pf.Refused = true
				case underRoot(clean, p.plan.SourceDataRoot):
					pf.DataRoot = true
				default:
					pf.Selected = selected[clean]
				}
				p.folders[clean] = pf
			}
			pf.Stacks = appendUnique(pf.Stacks, st.Name)
		}
	}
	for f := range selected {
		if pf, ok := p.folders[f]; !ok || pf.Refused {
			p.find(FindingFolderRefused, SeverityBlocking, f, "")
		}
	}
	paths := make([]string, 0, len(p.folders))
	for k := range p.folders {
		paths = append(paths, k)
	}
	sort.Strings(paths)
	for _, k := range paths {
		pf := p.folders[k]
		switch {
		case pf.DataRoot && p.plan.TargetDataRoot == "":
			p.find(FindingDataRootUnset, SeverityBlocking, pf.Path, "")
		case pf.DataRoot && path.Clean(p.plan.TargetDataRoot) != path.Clean(p.plan.SourceDataRoot):
			p.find(FindingDataRootDiffers, SeverityBlocking, pf.Path, p.plan.TargetDataRoot)
		case !pf.DataRoot && !pf.Refused && !pf.Selected:
			p.find(FindingFolderNotSelected, SeverityWarning, pf.Path, "")
		}
		if (pf.DataRoot || pf.Selected) && !pf.Refused {
			// A link below the folder could lead the copy anywhere on either host: refused.
			if linked, err := p.s.d.Hosts.Symlinked(ctx, p.req.SourceEnv, pf.Path); err != nil || linked {
				pf.Refused, pf.Selected = true, false
				p.find(FindingFolderRefused, SeverityBlocking, pf.Path, "symlink")
			} else if bad, why := p.s.linkRefusal(ctx, p.req.SourceEnv, pf.Path); bad {
				// The top-level folder itself may be a link, or a chain of them (/data -> /mnt -> /etc).
				pf.Refused, pf.Selected = true, false
				p.find(FindingFolderRefused, SeverityBlocking, pf.Path, why)
			} else if bad, why := p.s.linkRefusal(ctx, p.req.TargetEnv, pf.Path); bad {
				// The copy writes to the same path on the new host, so its links count too.
				pf.Refused, pf.Selected = true, false
				p.find(FindingFolderRefused, SeverityBlocking, pf.Path, "new host: "+why)
			}
		}
		if (pf.DataRoot || pf.Selected) && !pf.Refused {
			if empty, err := p.s.d.Hosts.FolderEmpty(ctx, p.req.TargetEnv, pf.Path); err != nil || !empty {
				p.find(FindingVolumeNotEmpty, SeverityBlocking, pf.Path, "")
			}
		}
		p.plan.Folders = append(p.plan.Folders, *pf)
	}
}

// secrets lists the secrets the moving stacks reference and what happens to each.
func (p *planner) secrets(ctx context.Context) error {
	if p.s.d.Vault == nil || len(p.plan.Stacks) == 0 {
		return nil
	}
	ids := make([]string, 0, len(p.plan.Stacks))
	names := map[string]string{}
	for _, st := range p.plan.Stacks {
		ids = append(ids, st.ID)
		names[st.ID] = st.Name
	}
	uses, err := p.s.d.Vault.ReferencedByStacks(ctx, ids)
	if err != nil {
		return err
	}
	byID := map[string]*PlanSecret{}
	var order []string
	for _, u := range uses {
		ps, ok := byID[u.SecretID]
		if !ok {
			ps = &PlanSecret{ID: u.SecretID, Name: u.Name, Stacks: []string{}}
			switch {
			case u.Scope == secrets.ScopeStack:
				ps.Action = SecretStack
			case u.Scope == secrets.ScopeEnvironment && u.EnvironmentID == p.req.SourceEnv:
				exists, err := p.s.d.Vault.EnvironmentSecretExists(ctx, u.Name, p.req.TargetEnv)
				if err != nil {
					return err
				}
				ps.Action = SecretCopy
				if exists {
					ps.Action = SecretExists
					p.find(FindingSecretExists, SeverityWarning, u.Name, "")
				} else if err := p.requireTarget(ctx, u.Name, permSecretsManage, permSecretsUse); err != nil {
					return err
				}
			default:
				ps.Action = SecretGlobal
			}
			byID[u.SecretID] = ps
			order = append(order, u.SecretID)
		}
		ps.Stacks = appendUnique(ps.Stacks, names[u.StackID])
	}
	for _, id := range order {
		p.plan.Secrets = append(p.plan.Secrets, *byID[id])
	}
	return nil
}

// requireTarget adds a blocking forbidden finding unless the user holds every perm at the target.
func (p *planner) requireTarget(ctx context.Context, subject string, perms ...stringPerm) error {
	for _, perm := range perms {
		ok, err := p.s.d.Authz.HasPermission(ctx, p.user.ID, p.req.TargetEnv, perm)
		if err != nil {
			return err
		}
		if !ok {
			p.find(FindingForbidden, SeverityBlocking, subject, string(perm))
		}
	}
	return nil
}

// measure sizes every volume and copied folder on the source and runs the throughput probe.
func (p *planner) measure(ctx context.Context) {
	if p.s.d.Copier == nil {
		return
	}
	sizes := map[string][2]int64{}
	size := func(src containersc.Source, key string) (int64, int64) {
		if v, ok := sizes[key]; ok {
			return v[0], v[1]
		}
		files, bytes, err := p.s.d.Copier.Measure(ctx, p.req.SourceEnv, src)
		if err != nil {
			p.s.d.Log.Warn("envmigrate: measuring failed", "subject", key, "error", err)
		}
		sizes[key] = [2]int64{files, bytes}
		return files, bytes
	}
	for i := range p.plan.Folders {
		f := &p.plan.Folders[i]
		if (f.DataRoot || f.Selected) && !f.Refused {
			f.Files, f.Bytes = size(containersc.Source{Path: f.Path}, "folder:"+f.Path)
		}
	}
	for i := range p.plan.Stacks {
		st := &p.plan.Stacks[i]
		for j := range st.Volumes {
			v := &st.Volumes[j]
			v.Files, v.Bytes = size(containersc.Source{Volume: v.Name}, "volume:"+v.Name)
			st.Bytes += v.Bytes
			st.Files += v.Files
		}
		for _, f := range st.Folders {
			if pf := p.folders[path.Clean(f)]; pf != nil && (pf.DataRoot || pf.Selected) && !pf.Refused {
				files, bytes := size(containersc.Source{Path: pf.Path}, "folder:"+pf.Path)
				st.Bytes += bytes
				st.Files += files
			}
		}
		p.plan.TotalBytes += st.Bytes
	}
	for i := range p.plan.Containers {
		c := &p.plan.Containers[i]
		for j := range c.Volumes {
			v := &c.Volumes[j]
			v.Files, v.Bytes = size(containersc.Source{Volume: v.Name}, "volume:"+v.Name)
			c.Bytes += v.Bytes
		}
		p.plan.TotalBytes += c.Bytes
	}
	if !p.req.SkipProbe {
		p.plan.ThroughputBps = p.s.probe(ctx, p.req.SourceEnv, p.req.TargetEnv, func(err error) {
			p.find(FindingProbeFailed, SeverityWarning, "", "")
			p.s.d.Log.Warn("envmigrate: throughput probe failed", "error", err)
		})
	}
}

// probe copies probeMiB of random data between two throw-away volumes and returns bytes per second.
func (s *Service) probe(ctx context.Context, srcEnv, dstEnv string, fail func(error)) int64 {
	name := "mcharbor-migrate-probe-" + xid.New().String()
	probeID := "probe"
	defer func() {
		for _, env := range []string{srcEnv, dstEnv} {
			if err := s.d.Hosts.RemoveVolume(context.WithoutCancel(ctx), env, name); err != nil {
				s.d.Log.Warn("envmigrate: removing the probe volume failed", "environment", env, "error", err)
			}
		}
	}()
	vol := VolumeInfo{Name: name, Driver: "local"}
	if err := s.d.Hosts.CreateVolume(ctx, srcEnv, vol, probeID); err != nil {
		fail(err)
		return 0
	}
	if err := s.d.Hosts.CreateVolume(ctx, dstEnv, vol, probeID); err != nil {
		fail(err)
		return 0
	}
	if err := s.d.Hosts.FillVolume(ctx, srcEnv, name, probeMiB); err != nil {
		fail(err)
		return 0
	}
	start := s.now()
	if _, err := s.d.Copier.Copy(ctx, containersc.CopySpec{SourceEnv: srcEnv, TargetEnv: dstEnv,
		From: containersc.Source{Volume: name}, To: containersc.Source{Volume: name}, Label: "probe"}, nil); err != nil {
		fail(err)
		return 0
	}
	elapsed := s.now().Sub(start)
	if elapsed <= 0 {
		elapsed = time.Millisecond
	}
	return int64(float64(probeMiB<<20) / elapsed.Seconds())
}

// group joins stacks that share a volume or an external network, so they stop and start together,
// and puts everything in one group in window mode; it then estimates each group's downtime.
func (p *planner) group() {
	parent := map[string]string{}
	var find func(string) string
	find = func(x string) string {
		if parent[x] == "" || parent[x] == x {
			parent[x] = x
			return x
		}
		parent[x] = find(parent[x])
		return parent[x]
	}
	union := func(a, b string) { parent[find(a)] = find(b) }
	owner := map[string]string{}
	for _, st := range p.plan.Stacks {
		find(st.Name)
		keys := make([]string, 0, len(st.Volumes)+len(st.ExternalNetworks))
		for _, v := range st.Volumes {
			keys = append(keys, "v:"+v.Name)
		}
		for _, n := range st.ExternalNetworks {
			keys = append(keys, "n:"+n)
		}
		// A copied host folder two stacks bind must be quiet while it copies, so they stop together.
		for _, f := range st.Folders {
			if pf := p.folders[path.Clean(f)]; pf != nil && (pf.DataRoot || pf.Selected) && !pf.Refused {
				keys = append(keys, "f:"+pf.Path)
			}
		}
		for _, k := range keys {
			if other, ok := owner[k]; ok {
				union(st.Name, other)
			} else {
				owner[k] = st.Name
			}
		}
	}
	groupBytes := map[string]int64{}
	for i := range p.plan.Stacks {
		st := &p.plan.Stacks[i]
		st.Group = find(st.Name)
		if p.plan.Mode == ModeWindow {
			st.Group = ModeWindow
		}
		groupBytes[st.Group] += st.Bytes
	}
	for i := range p.plan.Stacks {
		st := &p.plan.Stacks[i]
		if p.plan.ThroughputBps > 0 {
			st.DowntimeSeconds = (groupBytes[st.Group] + p.plan.ThroughputBps - 1) / p.plan.ThroughputBps
		}
		for _, v := range st.Volumes {
			p.warnTimeout(st.Name, v.Name, v.Bytes)
		}
		for _, f := range st.Folders {
			if pf := p.folders[path.Clean(f)]; pf != nil && (pf.DataRoot || pf.Selected) && !pf.Refused {
				p.warnTimeout(st.Name, pf.Path, pf.Bytes)
			}
		}
		for _, f := range p.plan.Findings {
			if f.Severity == SeverityBlocking && f.Subject == st.Name {
				st.Blocked = true
			}
		}
	}
	for i := range p.plan.Containers {
		for _, f := range p.plan.Findings {
			if f.Severity == SeverityBlocking && f.Subject == p.plan.Containers[i].Name {
				p.plan.Containers[i].Blocked = true
			}
		}
	}
}

// warnTimeout warns when one copy, at the measured (or assumed) throughput, would need more than the
// longest step the run allows, so the operator raises the limit or moves that data another way.
func (p *planner) warnTimeout(subject, what string, bytes int64) {
	bps := p.plan.ThroughputBps
	if bps <= 0 {
		bps = assumedBps
	}
	need := time.Duration(float64(bytes)/float64(bps)*3) * time.Second
	if need > p.s.d.MaxStepTimeout {
		p.find(FindingCopyTimeout, SeverityWarning, subject, what)
	}
}

// itemsFor turns a plan into run items: secret copies first, then stacks by group, then containers.
func itemsFor(plan Plan) []Item {
	items := []Item{}
	pos := 0
	add := func(kind, ref, group string, bytes int64) {
		items = append(items, Item{ID: xid.New().String(), Kind: kind, Ref: ref, GroupKey: group, Position: pos, Status: ItemPending, BytesTotal: bytes})
		pos++
	}
	for _, sec := range plan.Secrets {
		if sec.Action == SecretCopy {
			add(KindSecret, sec.ID, "secrets", 0)
		}
	}
	stacks := append([]PlanStack(nil), plan.Stacks...)
	sort.SliceStable(stacks, func(i, j int) bool { return stacks[i].Group < stacks[j].Group })
	for _, st := range stacks {
		add(KindStack, st.Name, st.Group, st.Bytes)
	}
	for _, c := range plan.Containers {
		add(KindContainer, c.ID, "container:"+c.ID, c.Bytes)
	}
	return items
}

// hasSealedVolume reports whether a container mounts a sealed secret volume.
func hasSealedVolume(c ContainerInfo) bool {
	for _, m := range c.Mounts {
		if m.Type == "volume" && docker.IsSecretVolumeName(m.Name) {
			return true
		}
	}
	return false
}
