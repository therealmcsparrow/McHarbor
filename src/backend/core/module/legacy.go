// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package module

import "context"

// legacy adapts an existing Mount(deps) function, so a module enters the host
// unchanged until it is converted to declare its own needs.
type legacy[D any] struct {
	name  string
	deps  *Key[D]
	mount func(D)
}

// Legacy wraps mount as a Module that requires deps and calls mount(deps) at
// its turn. The deps key is the caller's, which keeps this package below the router.
func Legacy[D any](name string, deps *Key[D], mount func(D)) Module {
	return &legacy[D]{name: name, deps: deps, mount: mount}
}

// Name returns the module name given to Legacy.
func (l *legacy[D]) Name() string { return l.name }

// Register requires the deps key and mounts through the wrapped function.
func (l *legacy[D]) Register(r Registrar) error {
	if l.mount == nil || l.deps == nil {
		return ErrNoMount
	}
	Require(r, l.deps)
	r.OnMount(func(_ context.Context, s *Scope) error {
		d, err := Get(s, l.deps)
		if err != nil {
			return err
		}
		l.mount(d)
		return nil
	})
	return nil
}

// declared is a module with a name and nothing else.
type declared struct{ name string }

// Declared returns a Module that only has a name: it mounts nothing. It lets a
// shadow plan order the modules main.go still mounts by hand.
func Declared(name string) Module { return declared{name: name} }

// Name returns the module name given to Declared.
func (d declared) Name() string { return d.name }

// Register declares nothing.
func (declared) Register(Registrar) error { return nil }
