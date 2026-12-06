// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/core/selfguard"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// Reasons a container under the data root is listed as not movable; each is an i18n reason
// key the move sheet translates.
const (
	ReasonComposeProject    = dr.ReasonComposeProject
	ReasonMcHarborContainer = dr.ReasonMcHarborContainer
	ReasonAgentContainer    = dr.ReasonAgentContainer
	ReasonAutoRemove        = dr.ReasonAutoRemove
	ReasonBindOptions       = dr.ReasonBindOptions
	ReasonMountUnsupported  = dr.ReasonMountUnsupported
	ReasonNamedVolume       = dr.ReasonNamedVolume
)

var (
	errBindOptionsLost      = errors.New("a mount option the recreate cannot carry over")
	errMountUnsupported     = errors.New("a mount type the recreate cannot carry over")
	errNamedVolumeUnderRoot = errors.New("a named volume's data lies under the root; the daemon keeps its old device")
	errComposeManaged       = errors.New("the container belongs to a compose project")
	errDataRootPrefix       = errors.New("a data-root prefix must be an absolute path other than /")
	participantCallLimit    = 30 * time.Second
)

// bindOptionsKept are the Binds options the recreate's mount edit list writes back.
var bindOptionsKept = map[string]bool{
	"ro": true, "rw": true, "private": true, "rprivate": true, "shared": true,
	"rshared": true, "slave": true, "rslave": true,
}

type containerParticipant struct {
	svc *Service
	mu  sync.Mutex
	// baselines is each workload's restart count at its first health sample, so Healthy can
	// tell a container that keeps restarting from one that stays up.
	baselines map[string]int
}

// NewDataRootParticipant lets a data-root move stop, repoint and restart standalone
// containers; the repoint is the editor's recreate, so its guards run on the final spec.
func NewDataRootParticipant(svc *Service) dr.Participant {
	return &containerParticipant{svc: svc, baselines: map[string]int{}}
}

// Kind names standalone containers in a move plan.
func (p *containerParticipant) Kind() string { return "container" }

// List returns every container on envID with a bind under root. A McHarbor stack's containers
// are left to the stacks participant; one a recreate cannot carry is listed, not movable.
func (p *containerParticipant) List(ctx context.Context, envID, root string) ([]dr.Workload, error) {
	root = cleanDataRootPrefix(root)
	if root == "" {
		return nil, errDataRootPrefix
	}
	cli, err := p.svc.getClient(ctx, envID)
	if err != nil {
		return nil, err
	}
	listCtx, cancel := context.WithTimeout(ctx, participantCallLimit)
	res, err := cli.ContainerList(listCtx, client.ContainerListOptions{All: true})
	cancel()
	if err != nil {
		return nil, fmt.Errorf("listing containers on %s: %w", envID, err)
	}
	stacks, err := p.stackProjects(ctx, envID)
	if err != nil {
		return nil, err
	}
	var out []dr.Workload
	for _, c := range res.Items {
		var paths []string
		namedVolume := false
		for _, m := range c.Mounts {
			src := path.Clean(filepath.ToSlash(m.Source))
			if (m.Type == mount.TypeBind || m.Type == mount.TypeVolume) && underDataRootPrefix(src, root) {
				paths = append(paths, src)
				namedVolume = namedVolume || m.Type == mount.TypeVolume
			}
		}
		if len(paths) == 0 || len(c.Names) == 0 {
			continue
		}
		name := strings.TrimPrefix(c.Names[0], "/")
		w := dr.Workload{Kind: p.Kind(), Ref: name, Name: name, Paths: outermostDataRootPaths(paths), Movable: true}
		if project := c.Labels[composeProjectLabel]; project != "" {
			if stacks[strings.ToLower(project)] {
				continue
			}
			w.Movable, w.Reason = false, ReasonComposeProject
		} else if namedVolume {
			w.Movable, w.Reason = false, ReasonNamedVolume
		} else if reason, err := p.unmovable(ctx, cli, c.ID); err != nil {
			return nil, err
		} else if reason != "" {
			w.Movable, w.Reason = false, reason
		}
		out = append(out, w)
	}
	return out, nil
}

// stackProjects names the compose projects of McHarbor's stacks on envID: each stack runs as
// its folder name, lower-cased by compose.
func (p *containerParticipant) stackProjects(ctx context.Context, envID string) (map[string]bool, error) {
	out := map[string]bool{}
	if p.svc.db == nil {
		return out, nil
	}
	rows, err := p.svc.db.QueryContext(ctx, "SELECT project_path FROM stacks WHERE environment_id = ? LIMIT 1000", envID)
	if err != nil {
		return nil, fmt.Errorf("listing the stacks on %s: %w", envID, err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	for rows.Next() {
		var projectPath string
		if err := rows.Scan(&projectPath); err != nil {
			return nil, fmt.Errorf("reading a stack row: %w", err)
		}
		out[strings.ToLower(path.Base(filepath.ToSlash(projectPath)))] = true
	}
	return out, rows.Err()
}

// unmovable inspects one candidate and names why a repoint must not recreate it, or "".
func (p *containerParticipant) unmovable(ctx context.Context, cli *client.Client, id string) (string, error) {
	info, err := inspectWithin(ctx, cli, id)
	if err != nil {
		return "", err
	}
	var labels map[string]string
	image := ""
	if info.Config != nil {
		labels, image = info.Config.Labels, info.Config.Image
	}
	switch {
	case docker.ClassifyContainer(info) != docker.SelfTargetNone:
		return ReasonMcHarborContainer, nil
	case docker.IsAgentContainer([]string{info.Name}, image, labels):
		return ReasonAgentContainer, nil
	case info.HostConfig != nil && info.HostConfig.AutoRemove:
		return ReasonAutoRemove, nil
	}
	_, _, mountErr := repointMounts(info, "/", "/")
	return mountReason(mountErr), nil
}

// mountReason maps repointMounts' refusal to the reason key a plan shows, "" for none.
func mountReason(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errBindOptionsLost):
		return ReasonBindOptions
	default:
		return ReasonMountUnsupported
	}
}

// Stop stops the container so its data is quiescent before the copy.
func (p *containerParticipant) Stop(ctx context.Context, envID string, w dr.Workload) error {
	return p.svc.Stop(ctx, envID, w.Ref, 0)
}

// Start starts the container again after the switch or a rollback.
func (p *containerParticipant) Start(ctx context.Context, envID string, w dr.Workload) error {
	p.forget(w.Ref)
	return p.svc.Start(ctx, envID, w.Ref)
}

// Repoint recreates the container with every bind under oldPrefix moved to newPrefix and its
// data-root label following the root. The host-access check runs on that final spec first and
// needs an attended host_self.manage decision, since a move runs with nobody behind it.
func (p *containerParticipant) Repoint(ctx context.Context, envID string, w dr.Workload, oldPrefix, newPrefix string) error {
	oldPrefix, newPrefix = cleanDataRootPrefix(oldPrefix), cleanDataRootPrefix(newPrefix)
	if oldPrefix == "" || newPrefix == "" {
		return errDataRootPrefix
	}
	cli, err := p.svc.getClient(ctx, envID)
	if err != nil {
		return err
	}
	info, err := inspectWithin(ctx, cli, w.Ref)
	if err != nil {
		return err
	}
	if info.Config == nil {
		return fmt.Errorf("container %s has no config", w.Ref)
	}
	if info.Config.Labels[composeProjectLabel] != "" {
		return fmt.Errorf("container %s: %w", w.Ref, errComposeManaged)
	}
	edits, changed, err := repointMounts(info, oldPrefix, newPrefix)
	if err != nil {
		return fmt.Errorf("container %s: %w", w.Ref, err)
	}
	labels := repointLabels(info.Config.Labels, oldPrefix, newPrefix)
	if !changed && maps.Equal(labels, info.Config.Labels) {
		return nil
	}
	req := RecreateEditRequest{RecreateRequest: RecreateRequest{Labels: labels}, Mounts: &edits}
	_, hc, _, err := replacementContainerSpec(info, req.RecreateRequest, info.Config.Image, req.Mounts)
	if err != nil {
		return fmt.Errorf("preparing the repointed spec of %s: %w", w.Ref, err)
	}
	if reasons := p.svc.pool.CreateHostAccessOn(ctx, envID, hc); len(reasons) > 0 {
		if err := selfguard.RequireAttended(ctx, i18n.ErrHostSelfHostAccessRequired, hostAccessTarget, reasons); err != nil {
			return err
		}
	}
	p.forget(w.Ref)
	if _, err := p.svc.RecreateWithMounts(ctx, envID, info.ID, req); err != nil {
		return fmt.Errorf("recreating %s on the new root: %w", w.Ref, err)
	}
	return nil
}

// Healthy samples the container once: running, healthy where it has a check, and restarted no
// more often than at the first sample since the last repoint or start.
func (p *containerParticipant) Healthy(ctx context.Context, envID string, w dr.Workload) (bool, error) {
	cli, err := p.svc.getClient(ctx, envID)
	if err != nil {
		return false, err
	}
	info, err := inspectWithin(ctx, cli, w.Ref)
	if err != nil {
		return false, err
	}
	if info.State == nil || !info.State.Running || info.State.Restarting {
		return false, nil
	}
	if info.State.Health != nil && info.State.Health.Status != "healthy" {
		return false, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	base, ok := p.baselines[w.Ref]
	if !ok {
		p.baselines[w.Ref] = info.RestartCount
		return true, nil
	}
	return info.RestartCount <= base, nil
}

func (p *containerParticipant) forget(ref string) {
	p.mu.Lock()
	delete(p.baselines, ref)
	p.mu.Unlock()
}

func inspectWithin(ctx context.Context, cli *client.Client, id string) (container.InspectResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, participantCallLimit)
	defer cancel()
	res, err := cli.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return container.InspectResponse{}, fmt.Errorf("inspecting container %s: %w", id, err)
	}
	return res.Container, nil
}

// repointMounts is info's mount list as the recreate's edit list, with each bind under
// oldPrefix moved. It refuses a mount whose options the edit list would silently drop.
func repointMounts(info container.InspectResponse, oldPrefix, newPrefix string) ([]MountEdit, bool, error) {
	hc := container.HostConfig{}
	if info.HostConfig != nil {
		hc = *info.HostConfig
	}
	if err := checkMountOptions(hc); err != nil {
		return nil, false, err
	}
	var edits []MountEdit
	seen := map[string]bool{}
	changed := false
	for _, m := range info.Mounts {
		if m.Destination == secrets.SecretMountPath {
			continue
		}
		seen[m.Destination] = true
		switch m.Type {
		case mount.TypeBind:
			src := path.Clean(filepath.ToSlash(m.Source))
			if underDataRootPrefix(src, oldPrefix) {
				src, changed = newPrefix+src[len(oldPrefix):], true
			}
			edits = append(edits, MountEdit{Type: "bind", Source: src, Target: m.Destination, ReadOnly: !m.RW, Propagation: string(m.Propagation)})
		case mount.TypeVolume:
			if underDataRootPrefix(path.Clean(filepath.ToSlash(m.Source)), oldPrefix) {
				return nil, false, fmt.Errorf("%w: %s", errNamedVolumeUnderRoot, m.Name)
			}
			edits = append(edits, MountEdit{Type: "volume", Source: m.Name, Target: m.Destination, ReadOnly: !m.RW})
		case mount.TypeTmpfs:
			edits = append(edits, MountEdit{Type: "tmpfs", Target: m.Destination})
		default:
			return nil, false, fmt.Errorf("%w: %s at %s", errMountUnsupported, m.Type, m.Destination)
		}
	}
	targets := slices.Sorted(maps.Keys(hc.Tmpfs))
	for _, target := range targets {
		if !seen[target] {
			edits = append(edits, MountEdit{Type: "tmpfs", Target: target})
		}
	}
	return edits, changed, nil
}

// checkMountOptions refuses a spec whose binds or structured mounts carry an option the edit
// list cannot write back (an SELinux relabel, nocopy, a volume driver, tmpfs sizing).
func checkMountOptions(hc container.HostConfig) error {
	for _, b := range hc.Binds {
		parts := strings.Split(b, ":")
		if len(parts) < 3 {
			continue
		}
		for _, opt := range strings.Split(parts[len(parts)-1], ",") {
			if !bindOptionsKept[opt] {
				return fmt.Errorf("%w: %q", errBindOptionsLost, b)
			}
		}
	}
	for _, m := range hc.Mounts {
		if m.Target == secrets.SecretMountPath {
			continue
		}
		bindExtra := m.BindOptions != nil && (m.BindOptions.NonRecursive || m.BindOptions.CreateMountpoint || m.BindOptions.ReadOnlyNonRecursive || m.BindOptions.ReadOnlyForceRecursive)
		if bindExtra || m.VolumeOptions != nil || m.TmpfsOptions != nil || m.Consistency != "" {
			return fmt.Errorf("%w: mount at %s", errBindOptionsLost, m.Target)
		}
	}
	return nil
}

// repointLabels returns a copy of labels with the data-root label moved when it names a root
// under oldPrefix; the folder-name label stays, because the folder keeps its name.
func repointLabels(labels map[string]string, oldPrefix, newPrefix string) map[string]string {
	out := maps.Clone(labels)
	if out == nil {
		out = map[string]string{}
	}
	if root := path.Clean(filepath.ToSlash(out[dataRootLabel])); out[dataRootLabel] != "" && underDataRootPrefix(root, oldPrefix) {
		out[dataRootLabel] = newPrefix + root[len(oldPrefix):]
	}
	return out
}

// cleanDataRootPrefix normalises a root for prefix tests; "" means it is not a usable root.
func cleanDataRootPrefix(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || (!strings.HasPrefix(p, "/") && !filepath.IsAbs(p)) {
		return ""
	}
	p = path.Clean(filepath.ToSlash(p))
	if p == "/" {
		return ""
	}
	return p
}

// underDataRootPrefix reports whether p is prefix or below it by whole path components, so
// /srv/data2 is never under /srv/data.
func underDataRootPrefix(p, prefix string) bool {
	return p != "" && prefix != "" && (p == prefix || strings.HasPrefix(p, prefix+"/"))
}

// outermostDataRootPaths sorts paths and drops each one under another listed path.
func outermostDataRootPaths(paths []string) []string {
	sorted := slices.Compact(slices.Sorted(slices.Values(paths)))
	var out []string
	for _, p := range sorted {
		if len(out) > 0 && underDataRootPrefix(p, out[len(out)-1]) {
			continue
		}
		out = append(out, p)
	}
	return out
}
