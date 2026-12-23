// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor-agent/compute/storage"
)

// poolUnknownCode is the errorCode a guest storage message carries when it names a pool
// the registry does not hold; addon-kvm and addon-lxc map it to their pool_required message.
const poolUnknownCode = "pool_unknown"

// poolRegistryFile is the registry's name beside the rest of the compute state.
const poolRegistryFile = "pool-registry.json"

// errPoolUnknown is a guest storage message naming a pool id the owner never registered.
var errPoolUnknown = errors.New("compute: this host has no registered storage pool by that id; " +
	"McHarbor re-registers its pools when the agent connects, so retry once it has")

// poolIDPattern bounds a pool id to what addon-compute mints, so an id cannot smuggle a path.
var poolIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)

// poolRegistryEntry is one pool as its owner described it.
type poolRegistryEntry struct {
	Backend      string    `json:"backend"`
	Target       string    `json:"target"`
	RegisteredAt time.Time `json:"registeredAt"`
}

// poolRegistryState is the file format. Armed records that a registrant has spoken at
// least once: until then the agent keeps the old behaviour, so a server whose compute
// plugin predates the registry is not locked out of every guest it already runs.
type poolRegistryState struct {
	Armed bool                         `json:"armed"`
	Pools map[string]poolRegistryEntry `json:"pools"`
}

// poolRegistry maps pool ids to the backend and target the agent will act on. Only
// pool_register_request writes it; every guest storage message only reads it.
type poolRegistry struct {
	path     string
	validate func(backend, target string) error

	mu    sync.Mutex
	state poolRegistryState
}

// newPoolRegistry loads dir/pool-registry.json. A missing file is an empty, unarmed
// registry; an unreadable one is reported and replaced on the next registration rather
// than refusing to start compute.
func newPoolRegistry(dir string) (*poolRegistry, error) {
	r := &poolRegistry{
		path:     filepath.Join(dir, poolRegistryFile),
		validate: validateRegisteredPool,
		state:    poolRegistryState{Pools: map[string]poolRegistryEntry{}},
	}
	data, err := os.ReadFile(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, fmt.Errorf("compute: read %s: %w", r.path, err)
	}
	var state poolRegistryState
	if err := json.Unmarshal(data, &state); err != nil {
		return r, fmt.Errorf("compute: decode %s: %w", r.path, err)
	}
	if state.Pools == nil {
		state.Pools = map[string]poolRegistryEntry{}
	}
	// A file edited by hand is held to the same rules a registration is.
	for id, entry := range state.Pools {
		if !poolIDPattern.MatchString(id) || r.validate(entry.Backend, entry.Target) != nil {
			delete(state.Pools, id)
		}
	}
	r.state = state
	return r, nil
}

// validateRegisteredPool applies resolvePool's rules: a known backend, and for the two
// path backends a normalized absolute target outside the system directories.
func validateRegisteredPool(backend, target string) error {
	switch backend {
	case storage.BackendDir, storage.BackendBtrfs:
		return storage.ValidatePoolTarget(target)
	case storage.BackendZFS, storage.BackendLVM:
		if target == "" {
			return fmt.Errorf("storage: a %s pool needs a target", backend)
		}
		return nil
	default:
		return fmt.Errorf("storage: %q is not a pool backend", backend)
	}
}

// register records or drops one pool and persists the result before answering, so an
// acknowledged registration survives an agent restart.
func (r *poolRegistry) register(req *ComputePoolPayload) error {
	if req == nil || !poolIDPattern.MatchString(req.PoolID) {
		return errors.New("compute: a pool registration needs a valid pool id")
	}
	if !req.Removed {
		if err := r.validate(req.Backend, req.Target); err != nil {
			return err
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	next := poolRegistryState{Armed: true, Pools: make(map[string]poolRegistryEntry, len(r.state.Pools)+1)}
	for id, entry := range r.state.Pools {
		next.Pools[id] = entry
	}
	if req.Removed {
		delete(next.Pools, req.PoolID)
	} else {
		next.Pools[req.PoolID] = poolRegistryEntry{Backend: req.Backend, Target: req.Target, RegisteredAt: time.Now().UTC()}
	}
	if err := r.save(next); err != nil {
		return err
	}
	r.state = next
	return nil
}

// save writes state through a temporary file, so a crash mid-write leaves the previous
// registry rather than a truncated one.
func (r *poolRegistry) save(state poolRegistryState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("compute: encode pool registry: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(r.path), 0o700); err != nil {
		return fmt.Errorf("compute: create %s: %w", filepath.Dir(r.path), err)
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("compute: write %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, r.path); err != nil {
		return errors.Join(fmt.Errorf("compute: replace %s: %w", r.path, err), os.Remove(tmp))
	}
	return nil
}

// resolve rewrites one pool reference from the registry. Unarmed, it leaves the client's
// values alone. Armed, the client's backend and target are ignored: a known id gets the
// registered pair, an unknown id is refused, and a reference with no id but a backend or
// target is refused too, because that is the way around the registry.
func (r *poolRegistry) resolve(id string, backend, target *string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.state.Armed {
		return nil
	}
	if id == "" {
		if *backend == "" && *target == "" {
			return nil
		}
		return errPoolUnknown
	}
	entry, ok := r.state.Pools[id]
	if !ok {
		return errPoolUnknown
	}
	*backend, *target = entry.Backend, entry.Target
	return nil
}

// pathTargets returns the folders of the registered pools that are one, in a stable order.
func (r *poolRegistry) pathTargets() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, entry := range r.state.Pools {
		if entry.Backend == storage.BackendDir || entry.Backend == storage.BackendBtrfs {
			out = append(out, entry.Target)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// applyToVM resolves every pool reference a VM message carries.
func (r *poolRegistry) applyToVM(p *VMPayload) error {
	if p == nil {
		return nil
	}
	var errs []error
	disks := func(list []VMDiskSpec) {
		for i := range list {
			errs = append(errs, r.resolve(list[i].PoolID, &list[i].PoolBackend, &list[i].PoolTarget))
		}
	}
	if p.Spec != nil {
		disks(p.Spec.Disks)
	}
	if p.Disk != nil {
		errs = append(errs, r.resolve(p.Disk.PoolID, &p.Disk.PoolBackend, &p.Disk.PoolTarget))
	}
	if p.Hotplug != nil && p.Hotplug.Disk != nil {
		d := p.Hotplug.Disk
		errs = append(errs, r.resolve(d.PoolID, &d.PoolBackend, &d.PoolTarget))
	}
	if p.Clone != nil && p.Clone.Spec != nil {
		disks(p.Clone.Spec.Disks)
	}
	if p.Import != nil {
		errs = append(errs, r.resolve(p.Import.PoolID, &p.Import.PoolBackend, &p.Import.PoolTarget))
	}
	if p.Migrate != nil {
		for i := range p.Migrate.Disks {
			d := &p.Migrate.Disks[i]
			errs = append(errs, r.resolve(d.PoolID, &d.PoolBackend, &d.PoolTarget))
		}
	}
	disks(p.Disks)
	return firstPoolError(errs)
}

// applyToCT resolves every pool reference a system container message carries.
func (r *poolRegistry) applyToCT(p *CTPayload) error {
	if p == nil {
		return nil
	}
	var errs []error
	spec := func(s *CTSpec) {
		if s != nil {
			errs = append(errs, r.resolve(s.PoolID, &s.PoolBackend, &s.PoolTarget))
		}
	}
	spec(p.Spec)
	if p.Clone != nil {
		spec(p.Clone.Spec)
	}
	if p.Backup != nil {
		errs = append(errs, r.resolve(p.Backup.PoolID, &p.Backup.PoolBackend, &p.Backup.PoolTarget))
	}
	if p.Restore != nil {
		// A restore carries no target of its own; the backend still must not come
		// from the client once the registry is armed.
		target := ""
		errs = append(errs, r.resolve(p.Restore.PoolID, &p.Restore.PoolBackend, &target))
	}
	return firstPoolError(errs)
}

// poolErrorCode is the errorCode a refused guest message carries.
func poolErrorCode(err error) string {
	if errors.Is(err, errPoolUnknown) {
		return poolUnknownCode
	}
	return ""
}

func firstPoolError(errs []error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
