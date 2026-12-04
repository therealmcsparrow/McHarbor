// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package module

import (
	"cmp"
	"slices"
	"sync"
)

// registry is the process-wide list modules add themselves to from init(); the
// binary's composition root hands Registered() to a Host.
var registry = struct {
	mu   sync.Mutex
	mods []Module
	dup  error
}{}

// Register adds m to the modules the binary boots. It is called from a module
// package's init(), so linking the package is what enables the module; a second
// module with the same name is kept as an error Registered returns.
func Register(m Module) {
	if m == nil {
		return
	}
	registry.mu.Lock()
	defer registry.mu.Unlock()
	name := m.Name()
	for _, have := range registry.mods {
		if have.Name() == name && registry.dup == nil {
			registry.dup = &DuplicateError{What: "module", Name: name, First: name, Then: name}
		}
	}
	registry.mods = append(registry.mods, m)
}

// Registered returns every registered module sorted by name, so boot order never
// depends on package init order, or the first duplicate name Register saw.
func Registered() ([]Module, error) {
	registry.mu.Lock()
	defer registry.mu.Unlock()
	if registry.dup != nil {
		return nil, registry.dup
	}
	out := slices.Clone(registry.mods)
	slices.SortStableFunc(out, func(a, b Module) int { return cmp.Compare(a.Name(), b.Name()) })
	return out, nil
}

// Info describes one module of a planned host: what it provides, requires and
// uses when present, each as sorted key names.
type Info struct {
	Name     string   `json:"name"`
	Provides []string `json:"provides"`
	Requires []string `json:"requires"`
	Optional []string `json:"optional"`
}

// Describe plans the host if it has not been planned and returns its modules
// in boot order.
func (h *Host) Describe() ([]Info, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.planLocked(); err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(h.order))
	for _, e := range h.order {
		info := Info{Name: e.name, Provides: []string{}, Requires: []string{}, Optional: []string{}}
		for _, k := range e.sortedDeps() {
			switch e.deps[k] {
			case provides:
				info.Provides = append(info.Provides, k.Name())
			case requires:
				info.Requires = append(info.Requires, k.Name())
			case optional:
				info.Optional = append(info.Optional, k.Name())
			}
		}
		out = append(out, info)
	}
	return out, nil
}

// Supplied returns the names of the keys the host itself supplied, sorted.
func (h *Host) Supplied() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, 0, len(h.supplied))
	for k := range h.supplied {
		out = append(out, k.Name())
	}
	slices.Sort(out)
	return out
}
