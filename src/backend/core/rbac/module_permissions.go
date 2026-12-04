// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package rbac

import (
	"errors"
	"fmt"
	"slices"
	"sync"
)

// ErrNoModuleName is returned when a module registers permissions without saying who it is,
// which would leave the catalog unable to name the owner of a duplicate.
var ErrNoModuleName = errors.New("rbac: module permissions registered without a module name")

// DuplicatePermissionError refuses a module key that core or another module already owns, so
// two owners can never disagree about one key's scope.
type DuplicatePermissionError struct {
	Key    Permission
	Module string
	Owner  string
}

// Error names the key, the module that tried to register it and the owner that holds it.
func (e *DuplicatePermissionError) Error() string {
	return fmt.Sprintf("rbac: module %s registers permission %s, already owned by %s", e.Module, e.Key, e.Owner)
}

// ModulePermission is one catalog entry together with the module that declared it.
type ModulePermission struct {
	Module string
	Entry  PermissionEntry
}

// ModulePermissionRegistry holds the permissions modules declare beside their own constants. It
// is ordered by module name, then declaration order, so init() order never changes the catalog.
type ModulePermissionRegistry struct {
	mu       sync.RWMutex
	byModule map[string][]PermissionEntry
	owner    map[Permission]string
}

// NewModulePermissionRegistry returns an empty registry; an empty registry is a valid catalog.
func NewModulePermissionRegistry() *ModulePermissionRegistry {
	return &ModulePermissionRegistry{byModule: map[string][]PermissionEntry{}, owner: map[Permission]string{}}
}

// ModulePermissions is the host's registry; a module registers into it from init() today and
// through module.Contribute once the module host boots modules (Phase 6).
var ModulePermissions = NewModulePermissionRegistry()

// RegisterModule adds a module's entries, or none of them: a key core, another module or this
// same call already holds is refused with a *DuplicatePermissionError.
func (r *ModulePermissionRegistry) RegisterModule(module string, entries ...PermissionEntry) error {
	if module == "" {
		return ErrNoModuleName
	}
	core := map[Permission]bool{}
	for _, e := range coreCatalog() {
		core[e.Key] = true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	pending := make(map[Permission]bool, len(entries))
	for _, e := range entries {
		switch {
		case core[e.Key]:
			return &DuplicatePermissionError{Key: e.Key, Module: module, Owner: "core"}
		case r.owner[e.Key] != "":
			return &DuplicatePermissionError{Key: e.Key, Module: module, Owner: r.owner[e.Key]}
		case pending[e.Key]:
			return &DuplicatePermissionError{Key: e.Key, Module: module, Owner: module}
		}
		pending[e.Key] = true
	}
	for _, e := range entries {
		r.owner[e.Key] = module
	}
	r.byModule[module] = append(r.byModule[module], entries...)
	return nil
}

// Entries returns every registered entry, modules in name order and each module's entries in
// the order it declared them.
func (r *ModulePermissionRegistry) Entries() []ModulePermission {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.byModule))
	for m := range r.byModule {
		names = append(names, m)
	}
	slices.Sort(names)
	var out []ModulePermission
	for _, m := range names {
		for _, e := range r.byModule[m] {
			out = append(out, ModulePermission{Module: m, Entry: e})
		}
	}
	return out
}

// Owner returns the module that registered key, or "" when no module did.
func (r *ModulePermissionRegistry) Owner(key Permission) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.owner[key]
}

// modulePermissionEntries is the host registry's entries without their owners.
func modulePermissionEntries() []PermissionEntry {
	mods := ModulePermissions.Entries()
	out := make([]PermissionEntry, len(mods))
	for i, m := range mods {
		out[i] = m.Entry
	}
	return out
}
