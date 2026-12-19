// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	containersc "github.com/therealmcsparrow/mcharbor/core/contracts/containers"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ErrTargetNotEmpty is a run refusing to copy into a target volume or folder that already holds data.
var ErrTargetNotEmpty = errors.New("envmigrate: the target volume or folder is not empty")

// ErrVerifyFailed is a verification mismatch: counts, checksum, services, health or ports.
var ErrVerifyFailed = errors.New("envmigrate: verification failed")

// transient are the statuses an interrupted item can be left in.
var transient = map[string]bool{ItemImages: true, ItemStopping: true, ItemCopying: true, ItemRehoming: true, ItemStarting: true, ItemVerifying: true}

func terminal(status string) bool {
	return status == ItemDone || status == ItemFailed || status == ItemRolledBack || status == ItemSkipped
}

// Tick is the leader's loop body: it starts a worker for every migration that needs driving and that
// no worker on this node drives yet. life outlives the tick; the workers run on it.
func (s *Service) Tick(ctx, life context.Context) {
	ids, err := s.d.Store.pending(ctx)
	if err != nil {
		s.d.Log.Error("envmigrate: listing migrations to drive failed", "error", err)
		return
	}
	for _, id := range ids {
		s.mu.Lock()
		if s.running[id] {
			s.mu.Unlock()
			continue
		}
		s.running[id] = true
		s.mu.Unlock()
		s.wg.Add(1)
		// goroutine lifecycle: drive returns when the run ends, pauses or life is cancelled; Wait joins it.
		go func(id string) {
			defer s.wg.Done()
			defer func() {
				s.mu.Lock()
				delete(s.running, id)
				s.mu.Unlock()
			}()
			s.drive(life, id)
		}(id)
	}
}

// Wait blocks until every worker this node started has returned.
func (s *Service) Wait() { s.wg.Wait() }

// actor is the user a run acts as: whoever started it, else whoever planned it.
func actorOf(m *Migration) Actor {
	if m.StartedBy != "" {
		return Actor{ID: m.StartedBy, Username: m.StartedByName}
	}
	return Actor{ID: m.CreatedBy, Username: m.CreatedByName}
}

// drive runs one migration group by group until it finishes, is paused, or loses the lead.
func (s *Service) drive(ctx context.Context, id string) {
	m, err := s.d.Store.get(ctx, id)
	if err != nil {
		s.d.Log.Error("envmigrate: loading the migration failed", "migration", id, "error", err)
		return
	}
	user := actorOf(m)
	if m.Status == StatusCancelled {
		s.cancelRun(ctx, m, user)
		return
	}
	s.enterMaintenance(ctx, m, user)
	resumed := s.recover(ctx, m)
	for _, group := range groupsOf(m.Items) {
		current, err := s.d.Store.get(ctx, id)
		if err != nil {
			s.d.Log.Error("envmigrate: reloading the migration failed", "migration", id, "error", err)
			return
		}
		switch current.Status {
		case StatusPaused:
			return
		case StatusCancelled:
			s.cancelRun(ctx, current, user)
			return
		case StatusRunning:
		default:
			return
		}
		if s.d.Holds != nil && !s.d.Holds() {
			return
		}
		items := pendingIn(current.Items, group)
		if len(items) == 0 {
			continue
		}
		s.runGroup(ctx, current, user, items, resumed)
	}
	final, err := s.d.Store.get(ctx, id)
	if err != nil {
		s.d.Log.Error("envmigrate: reloading the migration failed", "migration", id, "error", err)
		return
	}
	if final.Status != StatusRunning {
		return
	}
	status, lastErr := outcome(final.Items)
	if err := s.d.Store.finish(ctx, id, status, s.stamp(), lastErr); err != nil {
		s.d.Log.Error("envmigrate: finishing the migration failed", "migration", id, "error", err)
	}
	s.exitMaintenance(ctx, final, user)
	s.publish(Event{MigrationID: id, Phase: "run", Status: status, Message: lastErr})
}

// groupsOf returns the group keys in run order.
func groupsOf(items []Item) []string {
	var out []string
	seen := map[string]bool{}
	for _, it := range items {
		if !seen[it.GroupKey] {
			seen[it.GroupKey] = true
			out = append(out, it.GroupKey)
		}
	}
	return out
}

// pendingIn returns pointers to the unfinished items of group.
func pendingIn(items []Item, group string) []*Item {
	var out []*Item
	for i := range items {
		if items[i].GroupKey == group && !terminal(items[i].Status) {
			out = append(out, &items[i])
		}
	}
	return out
}

// outcome is the run's final status: failed if any item failed, rolled_back if every moved item was
// rolled back, done otherwise.
func outcome(items []Item) (string, string) {
	rolled, moved := 0, 0
	for _, it := range items {
		switch it.Status {
		case ItemFailed:
			return StatusFailed, it.Error
		case ItemRolledBack:
			rolled++
			moved++
		case ItemDone:
			moved++
		}
	}
	if moved > 0 && rolled == moved {
		return StatusRolledBack, ""
	}
	return StatusDone, ""
}

// recover handles items an interrupted run left mid-step: a stack resumes from its copy step after
// its migration-labelled volumes are emptied; a container is restarted on the source and failed.
func (s *Service) recover(ctx context.Context, m *Migration) map[string]bool {
	resumed := map[string]bool{}
	for i := range m.Items {
		it := &m.Items[i]
		if !transient[it.Status] {
			continue
		}
		switch it.Kind {
		case KindStack:
			resumed[it.ID] = true
		case KindContainer:
			if err := s.d.Hosts.StartContainer(ctx, m.SourceEnv, it.Ref); err != nil {
				s.d.Log.Warn("envmigrate: restarting an interrupted container failed", "container", it.Ref, "error", err)
			}
			s.fail(ctx, m, it, errors.New("the move was interrupted; the source container was started again and a partial target container may remain"))
		case KindSecret:
			it.Status = ItemPending
			s.save(ctx, m, it)
		}
	}
	return resumed
}

// save writes the item; inside a lock-guarded step the write is owner-checked, and a lost lock marks
// the lease so the step stops at its next safe point.
func (s *Service) save(ctx context.Context, m *Migration, it *Item) {
	token := ""
	l := leaseFrom(ctx)
	if l != nil {
		token = l.token
	}
	if err := s.d.Store.saveItem(ctx, it, m.ID, token); err != nil {
		if l != nil && errors.Is(err, ErrLockLost) {
			l.lost.Store(true)
		}
		s.d.Log.Error("envmigrate: saving an item failed", "migration", m.ID, "item", it.ID, "error", err)
	}
	s.publish(Event{MigrationID: m.ID, ItemID: it.ID, Phase: it.Status, Status: it.Status, Message: it.Error,
		BytesTransferred: it.BytesDone, BytesTotal: it.BytesTotal})
}

func (s *Service) step(ctx context.Context, m *Migration, it *Item, status string) {
	it.Status = status
	if it.StartedAt == "" {
		it.StartedAt = s.stamp()
	}
	s.save(ctx, m, it)
}

func (s *Service) fail(ctx context.Context, m *Migration, it *Item, err error) {
	it.Status = ItemFailed
	it.Error = err.Error()
	it.FinishedAt = s.stamp()
	s.save(ctx, m, it)
}

// runGroup runs one group: secret copies, one standalone container, or stacks that move together.
func (s *Service) runGroup(ctx context.Context, m *Migration, user Actor, items []*Item, resumed map[string]bool) {
	switch items[0].Kind {
	case KindSecret:
		for _, it := range items {
			s.copySecret(ctx, m, user, it)
		}
	case KindContainer:
		for _, it := range items {
			s.moveContainer(ctx, m, user, it)
		}
	default:
		s.runStacks(ctx, m, user, items, resumed)
	}
}

// copySecret copies one environment-scoped secret to the target, vault to vault.
func (s *Service) copySecret(ctx context.Context, m *Migration, user Actor, it *Item) {
	s.step(ctx, m, it, ItemCopying)
	for _, perm := range []stringPerm{permSecretsManage, permSecretsUse} {
		if err := s.require(ctx, user.ID, m.TargetEnv, perm); err != nil {
			s.fail(ctx, m, it, err)
			return
		}
	}
	if s.d.Vault == nil {
		s.fail(ctx, m, it, errors.New("the vault is not available"))
		return
	}
	copied, err := s.d.Vault.CopyToEnvironment(ctx, user.ID, it.Ref, m.TargetEnv)
	switch {
	case errors.Is(err, secrets.ErrDuplicate):
		it.Verify.Detail = "already present at the target"
	case err != nil:
		s.fail(ctx, m, it, err)
		return
	default:
		it.Verify.CopiedID = copied.ID
	}
	it.Status, it.FinishedAt = ItemDone, s.stamp()
	s.save(ctx, m, it)
	s.auditRun(ctx, user, m, "envmigrate.secret_copied", secretName(m, it.Ref),
		"environment-scoped secret copied server-side to "+m.Plan.TargetName+"; "+firstNonEmpty(it.Verify.Detail, "new copy"))
}

// secretName is the plan's name for a secret id; plans and audit rows name secrets, never values.
func secretName(m *Migration, id string) string {
	for _, sec := range m.Plan.Secrets {
		if sec.ID == id {
			return sec.Name
		}
	}
	return id
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// hold takes every stack of the group for the move; on a refusal it gives back what it took.
// The hold is taken in the migration's name, so a run resumed after a restart takes it back.
func (s *Service) hold(ctx context.Context, m *Migration, items []*Item) ([]string, error) {
	var held []string
	for _, it := range items {
		if err := s.d.Stacks.Hold(ctx, it.Ref, m.ID); err != nil {
			s.release(ctx, m, held)
			return nil, err
		}
		held = append(held, it.Ref)
	}
	return held, nil
}

func (s *Service) release(ctx context.Context, m *Migration, names []string) {
	for _, n := range names {
		s.d.Stacks.Release(context.WithoutCancel(ctx), n, m.ID)
	}
}

func planStack(m *Migration, name string) (PlanStack, bool) {
	for _, st := range m.Plan.Stacks {
		if st.Name == name {
			return st, true
		}
	}
	return PlanStack{}, false
}

func planContainer(m *Migration, id string) (PlanContainer, bool) {
	for _, c := range m.Plan.Containers {
		if c.ID == id {
			return c, true
		}
	}
	return PlanContainer{}, false
}

// projectContainers returns the ids of a compose project's containers in an inventory.
func projectContainers(inv HostInventory, project string) []string {
	var ids []string
	for _, c := range inv.Containers {
		if c.Project == project {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// runStacks moves a group of stacks: images, stop, copy and data check, rehome, up, verify. A failure
// anywhere rolls the whole group back to a running source when the run allows it.
func (s *Service) runStacks(ctx context.Context, m *Migration, user Actor, items []*Item, resumed map[string]bool) {
	// The group is held from before the stop until after the start or the rollback, so no deploy,
	// GitOps push, schedule, autoscaler, sleep or wake starts either copy in between.
	held, err := s.hold(ctx, m, items)
	if err == nil {
		defer s.release(ctx, m, held)
		err = s.moveStacks(ctx, m, user, items, resumed)
	}
	if err == nil {
		for _, it := range items {
			it.Status, it.FinishedAt = ItemDone, s.stamp()
			s.save(ctx, m, it)
			s.auditRun(ctx, user, m, "envmigrate.stack_moved", it.Ref, "moved to "+m.Plan.TargetName)
		}
		return
	}
	s.d.Log.Warn("envmigrate: a stack group failed", "migration", m.ID, "error", err)
	for _, it := range items {
		if it.Error == "" {
			it.Error = err.Error()
		}
		if !m.AutoRollback {
			it.Status, it.FinishedAt = ItemFailed, s.stamp()
			s.save(ctx, m, it)
			continue
		}
		if rbErr := s.rollback(ctx, m, it, it.Error); rbErr != nil {
			s.d.Log.Error("envmigrate: automatic rollback failed", "stack", it.Ref, "error", rbErr)
			continue
		}
		s.auditRun(ctx, user, m, "envmigrate.stack_rolled_back", it.Ref, "automatic rollback: "+it.Error)
	}
}

func (s *Service) moveStacks(ctx context.Context, m *Migration, user Actor, items []*Item, resumed map[string]bool) error {
	if s.d.Copier == nil {
		return ErrCopyUnavailable
	}
	plans := map[string]PlanStack{}
	for _, it := range items {
		st, ok := planStack(m, it.Ref)
		if !ok {
			return fmt.Errorf("stack %s is not in the plan", it.Ref)
		}
		plans[it.ID] = st
		if err := s.requireBoth(ctx, user.ID, m.SourceEnv, m.TargetEnv, permStacksManage); err != nil {
			it.Error = err.Error()
			return err
		}
	}
	for _, it := range items {
		if it.Verify.Rehomed {
			continue
		}
		s.step(ctx, m, it, ItemImages)
		if err := s.ensureImages(ctx, m, it, plans[it.ID]); err != nil {
			it.Error = err.Error()
			return err
		}
	}
	for _, it := range items {
		if it.Verify.Rehomed {
			continue
		}
		s.step(ctx, m, it, ItemStopping)
		if err := s.d.Stacks.Stop(ctx, stacksc.Ref{EnvironmentID: m.SourceEnv, Name: it.Ref}); err != nil {
			it.Error = err.Error()
			return err
		}
		it.Verify.Stopped = true
		s.save(ctx, m, it)
	}
	src, err := s.d.Hosts.Inventory(ctx, m.SourceEnv)
	if err != nil {
		return err
	}
	// A container still running after the stop means something started the stack meanwhile (a deploy
	// on another node that passed its hold check just before the hold); copying now would copy live
	// data, so the group stops here and the rollback brings the source back as it was.
	for _, it := range items {
		if it.Verify.Rehomed {
			continue
		}
		for _, c := range src.Containers {
			if c.Project == it.Ref && c.Running {
				err := fmt.Errorf("container %s of stack %s is still running on %s after the stop; the move was stopped",
					c.Name, it.Ref, m.Plan.SourceName)
				it.Error = err.Error()
				return err
			}
		}
	}
	// compose stop keeps restart policies, so a reboot of the old host would start the stale copy:
	// each source container is set to "no" and its policy recorded for a rollback.
	for _, it := range items {
		if it.Verify.Rehomed || it.Verify.RestartPolicies != nil {
			continue
		}
		policies, err := s.d.Hosts.DisableRestart(ctx, m.SourceEnv, projectContainers(src, it.Ref))
		it.Verify.RestartPolicies = policies
		s.save(ctx, m, it)
		if err != nil {
			it.Error = err.Error()
			return err
		}
	}
	copiedFolders := map[string]bool{}
	for _, it := range items {
		if it.Verify.Rehomed {
			continue
		}
		s.step(ctx, m, it, ItemCopying)
		if err := s.copyStack(ctx, m, user, it, plans[it.ID], src, resumed[it.ID], copiedFolders); err != nil {
			it.Error = err.Error()
			return err
		}
	}
	for _, it := range items {
		if it.Verify.Rehomed {
			continue
		}
		s.step(ctx, m, it, ItemRehoming)
		if err := s.d.Stacks.Rehome(ctx, it.Ref, m.SourceEnv, m.TargetEnv); err != nil {
			it.Error = err.Error()
			return err
		}
		it.Verify.Rehomed = true
		s.save(ctx, m, it)
	}
	for _, it := range items {
		s.step(ctx, m, it, ItemStarting)
		if err := s.d.Stacks.Up(ctx, stacksc.Ref{EnvironmentID: m.TargetEnv, Name: it.Ref}); err != nil {
			it.Error = err.Error()
			return err
		}
	}
	for _, it := range items {
		s.step(ctx, m, it, ItemVerifying)
		if err := s.waitHealthy(ctx, m.TargetEnv, it, plans[it.ID]); err != nil {
			it.Error = err.Error()
			return err
		}
	}
	return nil
}

// ensureImages puts every image the stack runs on the target while the source still runs: a pull for
// a registry image, the container move's transfer for a local-only one.
func (s *Service) ensureImages(ctx context.Context, m *Migration, it *Item, st PlanStack) error {
	for _, img := range st.Images {
		have, err := s.d.Hosts.Image(ctx, m.TargetEnv, img.Ref)
		if err != nil {
			return err
		}
		if have.Present {
			continue
		}
		if img.LocalOnly {
			if err := s.d.Copier.TransferImage(ctx, m.SourceEnv, m.TargetEnv, img.Ref, s.progress(m, it)); err != nil {
				return fmt.Errorf("transferring image %s: %w", img.Ref, err)
			}
			continue
		}
		if err := s.d.Hosts.PullImage(ctx, m.TargetEnv, img.Ref); err != nil {
			// compose up pulls again with the stack's own registry credentials
			s.d.Log.Warn("envmigrate: pre-pull failed; compose up will pull", "image", img.Ref, "error", err)
		}
	}
	return nil
}

func (s *Service) progress(m *Migration, it *Item) func(containersc.Progress) {
	base := it.BytesDone
	return func(p containersc.Progress) {
		s.publish(Event{MigrationID: m.ID, ItemID: it.ID, Phase: it.Status, Status: "progress", Message: p.Message,
			BytesTransferred: base + p.Bytes, BytesTotal: it.BytesTotal})
	}
}

// copyStack copies every volume and copied folder of one stack and compares counts on both sides.
func (s *Service) copyStack(ctx context.Context, m *Migration, user Actor, it *Item, st PlanStack, src HostInventory, resumed bool, copiedFolders map[string]bool) error {
	it.Verify.Volumes = nil
	it.BytesDone, it.SrcFiles, it.DstFiles = 0, 0, 0
	for _, v := range st.Volumes {
		if err := s.prepareVolume(ctx, m, it, src, v.Name, resumed); err != nil {
			return err
		}
		if err := s.copyOne(ctx, m, it, containersc.Source{Volume: v.Name}, v.Name, v.Bytes); err != nil {
			return err
		}
	}
	for _, f := range m.Plan.Folders {
		if f.Refused || (!f.DataRoot && !f.Selected) || !containsString(f.Stacks, st.Name) || copiedFolders[f.Path] {
			continue
		}
		// A link on the new host could send the copy outside the folder; checked here, at write time.
		linked, err := s.d.Hosts.Symlinked(ctx, m.TargetEnv, f.Path)
		if err != nil {
			return fmt.Errorf("folder %s refused: it could not be checked for symbolic links on the new host: %w", f.Path, err)
		}
		if linked {
			return fmt.Errorf("folder %s refused: a part of it is a symbolic link on the new host", f.Path)
		}
		if bad, why := s.linkRefusal(ctx, m.TargetEnv, f.Path); bad {
			return fmt.Errorf("folder %s refused on the new host: %s", f.Path, why)
		}
		if !resumed {
			empty, err := s.d.Hosts.FolderEmpty(ctx, m.TargetEnv, f.Path)
			if err != nil {
				return err
			}
			if !empty {
				return fmt.Errorf("%w: %s", ErrTargetNotEmpty, f.Path)
			}
		}
		if err := s.copyOne(ctx, m, it, containersc.Source{Path: f.Path}, f.Path, f.Bytes); err != nil {
			return err
		}
		copiedFolders[f.Path] = true
		s.auditRun(ctx, user, m, "envmigrate.folder_copied", f.Path, "stack "+st.Name+" folder "+f.Path)
	}
	s.save(ctx, m, it)
	return nil
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// prepareVolume creates the target volume labelled with the migration, or, on a resume, empties one
// this migration created; any other volume that holds data is refused, never overwritten.
func (s *Service) prepareVolume(ctx context.Context, m *Migration, it *Item, src HostInventory, name string, resumed bool) error {
	exists, empty, label, err := s.d.Hosts.VolumeState(ctx, m.TargetEnv, name)
	if err != nil {
		return err
	}
	switch {
	case exists && label == m.ID && resumed:
		return s.d.Hosts.EmptyVolume(ctx, m.TargetEnv, name)
	case exists && !empty:
		return fmt.Errorf("%w: %s", ErrTargetNotEmpty, name)
	case exists:
		return nil
	}
	like, ok := src.Volumes[name]
	if !ok {
		like = VolumeInfo{Name: name, Driver: "local"}
	}
	if err := s.d.Hosts.CreateVolume(ctx, m.TargetEnv, like, m.ID); err != nil {
		return err
	}
	it.Verify.CreatedVolume = append(it.Verify.CreatedVolume, name)
	return nil
}

// copyOne copies one volume or folder and checks file count and bytes (and, for a deep run, the
// checksum) between the stopped source and the target.
func (s *Service) copyOne(ctx context.Context, m *Migration, it *Item, src containersc.Source, label string, bytes int64) error {
	// The copy, the counts and the checksum share one deadline sized to the data, so a large volume
	// is never cut off by a fixed helper timeout.
	ctx, cancel := context.WithTimeout(ctx, s.stepTimeout(bytes, m.Plan.ThroughputBps))
	defer cancel()
	res, err := s.d.Copier.Copy(ctx, containersc.CopySpec{SourceEnv: m.SourceEnv, TargetEnv: m.TargetEnv, From: src, To: src, Label: label}, s.progress(m, it))
	if err != nil {
		return err
	}
	check := VolumeCheck{Name: label}
	if check.SrcFiles, check.SrcBytes, err = s.d.Copier.Measure(ctx, m.SourceEnv, src); err != nil {
		return err
	}
	if check.DstFiles, check.DstBytes, err = s.d.Copier.Measure(ctx, m.TargetEnv, src); err != nil {
		return err
	}
	check.OK = check.SrcFiles == check.DstFiles && check.SrcBytes == check.DstBytes
	if m.DeepVerify && check.OK {
		a, err := s.d.Copier.Checksum(ctx, m.SourceEnv, src)
		if err != nil {
			return err
		}
		b, err := s.d.Copier.Checksum(ctx, m.TargetEnv, src)
		if err != nil {
			return err
		}
		same := a == b
		check.Checksum = &same
		check.OK = same
	}
	it.Verify.Volumes = append(it.Verify.Volumes, check)
	it.BytesDone += max(res.Bytes, check.DstBytes)
	it.SrcFiles += check.SrcFiles
	it.DstFiles += check.DstFiles
	s.save(ctx, m, it)
	if !check.OK {
		return fmt.Errorf("%w: %s has %d files and %d bytes on the source, %d files and %d bytes on the target",
			ErrVerifyFailed, label, check.SrcFiles, check.SrcBytes, check.DstFiles, check.DstBytes)
	}
	return nil
}

// assumedBps is the throughput a timeout assumes when the plan measured none (10 MiB/s).
const assumedBps = 10 << 20

// stepTimeout is the deadline of one copy with its checks: three times the copy at the measured (or
// assumed) throughput, at least MinStepTimeout and at most MaxStepTimeout.
func (s *Service) stepTimeout(bytes, bps int64) time.Duration {
	if bps <= 0 {
		bps = assumedBps
	}
	d := time.Duration(float64(bytes)/float64(bps)*3) * time.Second
	if d < s.d.MinStepTimeout {
		d = s.d.MinStepTimeout
	}
	if d > s.d.MaxStepTimeout {
		d = s.d.MaxStepTimeout
	}
	return d
}

// waitHealthy waits until every service of the stack runs, is healthy (or has no healthcheck) and
// publishes the ports it published on the source.
func (s *Service) waitHealthy(ctx context.Context, envID string, it *Item, st PlanStack) error {
	deadline := s.now().Add(s.d.VerifyTimeout)
	var last string
	for {
		servicesOK, portsOK, detail, err := s.health(ctx, envID, st)
		if err != nil {
			last = err.Error()
		} else {
			last = detail
			it.Verify.ServicesOK, it.Verify.PortsOK = &servicesOK, &portsOK
			if servicesOK && portsOK {
				it.Verify.Detail = ""
				return nil
			}
		}
		if !s.now().Before(deadline) {
			it.Verify.Detail = last
			return fmt.Errorf("%w: %s", ErrVerifyFailed, last)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.d.PollInterval):
		}
	}
}

func (s *Service) health(ctx context.Context, envID string, st PlanStack) (bool, bool, string, error) {
	inv, err := s.d.Hosts.Inventory(ctx, envID)
	if err != nil {
		return false, false, "", err
	}
	count := 0
	ports := map[string]bool{}
	var bad []string
	for _, c := range inv.Containers {
		if c.Project != st.Name {
			continue
		}
		count++
		if !c.Running || c.Health == "unhealthy" || c.Health == "starting" {
			bad = append(bad, c.Name+" "+strings.TrimSpace(c.Health))
		}
		for _, p := range c.Ports {
			ports[p] = true
		}
	}
	servicesOK := count >= st.Services && count > 0 && len(bad) == 0
	portsOK := true
	var missing []string
	for _, p := range st.Ports {
		if !ports[p] {
			portsOK = false
			missing = append(missing, p)
		}
	}
	detail := ""
	if !servicesOK {
		detail = fmt.Sprintf("%d of %d services running; not ready: %s", count, st.Services, strings.Join(bad, ", "))
	}
	if !portsOK {
		detail = strings.TrimSpace(detail + " ports not bound: " + strings.Join(missing, ", "))
	}
	return servicesOK, portsOK, detail, nil
}

// moveContainer moves one standalone container through the container move and checks it runs.
func (s *Service) moveContainer(ctx context.Context, m *Migration, user Actor, it *Item) {
	if err := s.requireBoth(ctx, user.ID, m.SourceEnv, m.TargetEnv, permContainersManage); err != nil {
		s.fail(ctx, m, it, err)
		return
	}
	if s.d.Mover == nil {
		s.fail(ctx, m, it, errors.New("the container move is not available"))
		return
	}
	pc, _ := planContainer(m, it.Ref)
	s.step(ctx, m, it, ItemCopying)
	it.Verify.Stopped = true
	targetID, err := s.d.Mover.MoveWithProgress(ctx, containersc.MoveSpec{SourceEnv: m.SourceEnv, TargetEnv: m.TargetEnv, ContainerID: it.Ref}, s.progress(m, it))
	if err == nil {
		it.Verify.TargetID = targetID
		// The stopped source keeps its restart policy; a reboot of the old host would start it again.
		var policies map[string]RestartPolicy
		policies, err = s.d.Hosts.DisableRestart(ctx, m.SourceEnv, []string{it.Ref})
		it.Verify.RestartPolicies = policies
	}
	if err == nil {
		s.step(ctx, m, it, ItemVerifying)
		err = s.waitContainer(ctx, m.TargetEnv, targetID, pc)
	}
	if err != nil {
		it.Error = err.Error()
		if !m.AutoRollback {
			it.Status, it.FinishedAt = ItemFailed, s.stamp()
			s.save(ctx, m, it)
			return
		}
		if rbErr := s.rollback(ctx, m, it, it.Error); rbErr != nil {
			s.d.Log.Error("envmigrate: container rollback failed", "container", it.Ref, "error", rbErr)
		}
		return
	}
	it.Status, it.FinishedAt = ItemDone, s.stamp()
	s.save(ctx, m, it)
	s.auditRun(ctx, user, m, "envmigrate.stack_moved", pc.Name, "standalone container moved to "+m.Plan.TargetName)
}

// waitContainer waits for the moved container to run and become healthy within the verify window.
func (s *Service) waitContainer(ctx context.Context, envID, id string, pc PlanContainer) error {
	deadline := s.now().Add(s.d.VerifyTimeout)
	for {
		inv, err := s.d.Hosts.Inventory(ctx, envID)
		if err == nil {
			for _, c := range inv.Containers {
				if c.ID == id && c.Running && c.Health != "unhealthy" && c.Health != "starting" {
					return nil
				}
			}
		}
		if !s.now().Before(deadline) {
			return fmt.Errorf("%w: container %s is not running on the target", ErrVerifyFailed, pc.Name)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.d.PollInterval):
		}
	}
}

// rollback returns one stack or container to its source: stop it on the target, rehome the record
// back and start it on the source. The source containers and volumes were never removed; the target
// volumes keep their migration label for cleanup.
func (s *Service) rollback(ctx context.Context, m *Migration, it *Item, reason string) error {
	// The new copy is only stopped or removed once the old one is known to be whole on the old host;
	// otherwise the rollback would leave the workload on neither host.
	if it.Verify.Stopped || it.Verify.Rehomed || it.Verify.TargetID != "" {
		if err := s.sourcePresent(ctx, m, it); err != nil {
			s.fail(ctx, m, it, err)
			return err
		}
	}
	if err := s.stillHeld(ctx); err != nil {
		return err
	}
	switch it.Kind {
	case KindStack:
		if it.Verify.Rehomed {
			// Two running copies of one stack would write to two volumes; if the new copy cannot be
			// stopped, the old one is left stopped and the operator is told both hosts need a look.
			if err := s.d.Stacks.Stop(ctx, stacksc.Ref{EnvironmentID: m.TargetEnv, Name: it.Ref}); err != nil {
				s.fail(ctx, m, it, fmt.Errorf("%w: %w", ErrBothHostsAtRisk, err))
				return err
			}
			if err := s.d.Stacks.Rehome(ctx, it.Ref, m.TargetEnv, m.SourceEnv); err != nil {
				s.fail(ctx, m, it, fmt.Errorf("rollback could not rehome the stack back: %w", err))
				return err
			}
			it.Verify.Rehomed = false
		}
		if err := s.restorePolicies(ctx, m, it); err != nil {
			return err
		}
		if it.Verify.Stopped {
			if err := s.stillHeld(ctx); err != nil {
				return err
			}
			if err := s.d.Stacks.Up(ctx, stacksc.Ref{EnvironmentID: m.SourceEnv, Name: it.Ref}); err != nil {
				s.fail(ctx, m, it, fmt.Errorf("rollback could not start the stack on the source: %w", err))
				return err
			}
		}
	case KindContainer:
		if it.Verify.TargetID != "" {
			if err := s.d.Hosts.RemoveContainer(ctx, m.TargetEnv, it.Verify.TargetID); err != nil {
				s.fail(ctx, m, it, fmt.Errorf("%w: %w", ErrBothHostsAtRisk, err))
				return err
			}
			it.Verify.TargetID = ""
		}
		if err := s.restorePolicies(ctx, m, it); err != nil {
			return err
		}
		if it.Verify.Stopped {
			if err := s.stillHeld(ctx); err != nil {
				return err
			}
			if err := s.d.Hosts.StartContainer(ctx, m.SourceEnv, it.Ref); err != nil {
				s.fail(ctx, m, it, fmt.Errorf("rollback could not start the source container: %w", err))
				return err
			}
		}
	default:
		return ErrWrongState
	}
	it.Status, it.Error, it.FinishedAt = ItemRolledBack, reason, s.stamp()
	it.Verify.Stopped = false
	s.save(ctx, m, it)
	return nil
}

// sourcePresent confirms the old copy is whole on the old host: a stack's containers and every volume
// it carried, or a standalone container itself. A commit's removal mark refuses at once.
func (s *Service) sourcePresent(ctx context.Context, m *Migration, it *Item) error {
	if it.Verify.SourceRemoved {
		return fmt.Errorf("%w: %s", ErrSourceRemoved, it.Ref)
	}
	inv, err := s.d.Hosts.Inventory(ctx, m.SourceEnv)
	if err != nil {
		return fmt.Errorf("%w: the old host could not be read: %w", ErrSourceGone, err)
	}
	switch it.Kind {
	case KindStack:
		if len(projectContainers(inv, it.Ref)) == 0 {
			return fmt.Errorf("%w: no container of %s on %s", ErrSourceGone, it.Ref, m.Plan.SourceName)
		}
		for _, v := range volumesOf(m, *it) {
			if _, ok := inv.Volumes[v]; !ok {
				return fmt.Errorf("%w: volume %s is not on %s", ErrSourceGone, v, m.Plan.SourceName)
			}
		}
	case KindContainer:
		for _, c := range inv.Containers {
			if c.ID == it.Ref {
				return nil
			}
		}
		return fmt.Errorf("%w: container %s is not on %s", ErrSourceGone, it.Ref, m.Plan.SourceName)
	}
	return nil
}

// restorePolicies puts back the restart policies the run replaced, before the old copy starts.
func (s *Service) restorePolicies(ctx context.Context, m *Migration, it *Item) error {
	if len(it.Verify.RestartPolicies) == 0 {
		return nil
	}
	if err := s.d.Hosts.RestoreRestart(ctx, m.SourceEnv, it.Verify.RestartPolicies); err != nil {
		s.fail(ctx, m, it, fmt.Errorf("rollback could not restore the restart policies: %w", err))
		return err
	}
	it.Verify.RestartPolicies = nil
	s.save(ctx, m, it)
	return nil
}

// rollbackHeld is a rollback outside a running group (a manual rollback or a cancel): it holds the
// stack for the rollback, so no deploy starts a copy while it switches back.
func (s *Service) rollbackHeld(ctx context.Context, m *Migration, it *Item, reason string) error {
	if it.Kind != KindStack {
		return s.rollback(ctx, m, it, reason)
	}
	held, err := s.hold(ctx, m, []*Item{it})
	if err != nil {
		return err
	}
	defer s.release(ctx, m, held)
	return s.rollback(ctx, m, it, reason)
}

// cancelRun rolls back every moved item in reverse order and closes the migration as cancelled.
func (s *Service) cancelRun(ctx context.Context, m *Migration, user Actor) {
	for i := len(m.Items) - 1; i >= 0; i-- {
		if err := s.cancelItem(ctx, m.ID, m.Items[i].ID, user); err != nil {
			s.d.Log.Error("envmigrate: rollback on cancel failed", "item", m.Items[i].Ref, "error", err)
		}
	}
	if err := s.d.Store.finish(ctx, m.ID, StatusCancelled, s.stamp(), m.LastError); err != nil {
		s.d.Log.Error("envmigrate: closing the cancelled migration failed", "migration", m.ID, "error", err)
	}
	s.exitMaintenance(ctx, m, user)
	s.publish(Event{MigrationID: m.ID, Phase: "run", Status: StatusCancelled})
}

// cancelItem rolls one item back for a cancel under the operation lock, so a manual rollback of the same
// item is refused as busy meanwhile. The item is re-read under the lock: what a manual rollback finished
// first is left alone. A busy lock is waited for, at most as long as a silent holder keeps it.
func (s *Service) cancelItem(ctx context.Context, id, itemID string, user Actor) error {
	lctx, release, err := s.acquireOp(ctx, id, nil)
	for deadline := s.now().Add(s.d.OpLockStale); errors.Is(err, ErrOpBusy) && s.now().Before(deadline); {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(s.d.PollInterval):
		}
		lctx, release, err = s.acquireOp(ctx, id, nil)
	}
	if err != nil {
		return err
	}
	defer release()
	m, err := s.d.Store.get(lctx, id)
	if err != nil {
		return err
	}
	for i := range m.Items {
		it := &m.Items[i]
		if it.ID != itemID {
			continue
		}
		if it.Kind == KindSecret || it.Status == ItemRolledBack || it.Status == ItemSkipped {
			return nil
		}
		if it.Status == ItemPending {
			it.Status = ItemSkipped
			s.save(lctx, m, it)
			return nil
		}
		if err := s.rollbackHeld(lctx, m, it, "cancelled"); err != nil {
			return err
		}
		s.auditRun(lctx, user, m, "envmigrate.stack_rolled_back", it.Ref, "cancelled")
		return nil
	}
	return nil
}

// enterMaintenance puts both environments in maintenance for the run and records the ones it entered.
func (s *Service) enterMaintenance(ctx context.Context, m *Migration, user Actor) {
	if s.d.Maint == nil {
		return
	}
	changed := false
	for _, env := range []string{m.SourceEnv, m.TargetEnv} {
		if containsString(m.Plan.Maintenance, env) {
			continue
		}
		entered, err := s.d.Maint.Enter(ctx, env, "Environment migration "+m.ID, user.Username)
		if err != nil {
			s.d.Log.Warn("envmigrate: entering maintenance failed", "environment", env, "error", err)
			continue
		}
		if entered {
			m.Plan.Maintenance = append(m.Plan.Maintenance, env)
			changed = true
		}
	}
	if changed {
		if err := s.d.Store.savePlan(ctx, m.ID, m.Plan); err != nil {
			s.d.Log.Error("envmigrate: recording maintenance failed", "migration", m.ID, "error", err)
		}
	}
}

// exitMaintenance ends only the maintenance this run started.
func (s *Service) exitMaintenance(ctx context.Context, m *Migration, user Actor) {
	if s.d.Maint == nil || len(m.Plan.Maintenance) == 0 {
		return
	}
	for _, env := range m.Plan.Maintenance {
		if err := s.d.Maint.Exit(ctx, env, user.Username); err != nil {
			s.d.Log.Warn("envmigrate: ending maintenance failed", "environment", env, "error", err)
		}
	}
	m.Plan.Maintenance = nil
	if err := s.d.Store.savePlan(ctx, m.ID, m.Plan); err != nil {
		s.d.Log.Error("envmigrate: recording maintenance failed", "migration", m.ID, "error", err)
	}
}
