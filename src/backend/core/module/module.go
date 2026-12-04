// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package module is the backend module contract: a Module declares what it
// provides and requires through typed keys, and a Host orders, mounts, starts
// and stops modules from those declarations instead of a hand-kept list.
//
// It imports nothing above core/hooks (prims), so any core package may use it, and it
// must never be imported from core/plugin/** or a plugin-linked package.
//
// Layer: prims.
package module

import (
	"context"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

// Module is one feature the host boots. Register only declares; work that
// needs another module's value happens in the OnMount callback it registers.
type Module interface {
	Name() string
	Register(r Registrar) error
}

// KeyRef is the untyped view of a Key, for declarations and error messages.
type KeyRef interface {
	Name() string
	keyRef()
}

// Key names a value of type T one module provides and others require. The
// pointer is the identity, so two keys with the same name never collide.
type Key[T any] struct {
	name string
}

// NewKey declares a key; the owning package keeps it in a var.
func NewKey[T any](name string) *Key[T] {
	return &Key[T]{name: name}
}

// Name is the key's name, used only in logs and errors.
func (k *Key[T]) Name() string { return k.name }

func (k *Key[T]) keyRef() {}

// MountFunc runs once, in resolved order, after every provider it depends on
// has mounted; routes are mounted and provided values are set here.
type MountFunc func(ctx context.Context, s *Scope) error

// LifecycleFunc starts or stops a module's background work.
type LifecycleFunc func(ctx context.Context) error

// Registrar is what a Module declares itself through. Only this package
// implements it, so a declaration always reaches the resolver.
//
// Permissions, codes and migrations are declared through Contribute into the registries
// rbac.ModulePermissions, i18n.ModuleMessages and db.ModuleMigrations.
//
// Stub: Settings, ResourceTypes and Reports registries are not built yet.
type Registrar interface {
	// Module is the name of the module being registered.
	Module() string
	// Hooks is the host's hook bus; nil when the host was built without one.
	Hooks() *hooks.Bus
	// OnMount sets the callback that mounts routes and sets provided values.
	OnMount(fn MountFunc)
	// OnStart sets the callback run after every module has mounted, in order.
	OnStart(fn LifecycleFunc)
	// OnStop sets the callback run at shutdown, in reverse order.
	OnStop(fn LifecycleFunc)

	declare(k KeyRef, kind depKind)
}

type depKind int

const (
	provides depKind = iota + 1
	requires
	optional
)

// Provide declares that the module sets k during its mount.
func Provide[T any](r Registrar, k *Key[T]) { r.declare(k, provides) }

// Require declares that the module cannot boot without a provider of k.
func Require[T any](r Registrar, k *Key[T]) { r.declare(k, requires) }

// Optional declares that the module uses k when some module provides it, and
// mounts after that provider; with no provider the module still boots.
func Optional[T any](r Registrar, k *Key[T]) { r.declare(k, optional) }

// Scope is one module's view of the host's values during its mount.
type Scope struct {
	h *Host
	e *entry
}

// Module is the name of the module this scope belongs to.
func (s *Scope) Module() string { return s.e.name }

// Set records the value of k; the module must have declared Provide(k).
func Set[T any](s *Scope, k *Key[T], v T) error {
	if s.e.deps[k] != provides {
		return fmt.Errorf("module %s: set %s: %w", s.e.name, k.name, ErrUndeclared)
	}
	return s.h.set(k, v, s.e.name)
}

// Get returns the value of a key the module declared with Require; a missing
// value is an error, never a zero value used by accident.
func Get[T any](s *Scope, k *Key[T]) (T, error) {
	var zero T
	if kind, ok := s.e.deps[k]; !ok || kind == provides {
		return zero, fmt.Errorf("module %s: get %s: %w", s.e.name, k.name, ErrUndeclared)
	}
	raw, ok := s.h.value(k)
	if !ok {
		return zero, &MissingValueError{Module: s.e.name, Key: k.name}
	}
	if raw == nil {
		// A provider may set a nil interface value (a plugin runtime that did not boot):
		// the key is set, and its value is T's zero value.
		return zero, nil
	}
	v, ok := raw.(T)
	if !ok {
		return zero, fmt.Errorf("module %s: get %s: %w", s.e.name, k.name, ErrUndeclared)
	}
	return v, nil
}

// Lookup returns the value of an Optional key and whether any module set it.
func Lookup[T any](s *Scope, k *Key[T]) (T, bool) {
	v, err := Get(s, k)
	return v, err == nil
}

// Sink is a registry a module contributes declarations to: rbac.ModulePermissions,
// i18n.ModuleMessages and db.ModuleMigrations each satisfy it for their own item type.
type Sink[T any] interface {
	RegisterModule(module string, items ...T) error
}

// Contribute registers items into sink under the registering module's name; the error it
// returns fails the module's Register, so the host refuses to boot with a named cause.
func Contribute[T any](r Registrar, sink Sink[T], items ...T) error {
	if sink == nil {
		return fmt.Errorf("module %s: %w", r.Module(), ErrNoSink)
	}
	if err := sink.RegisterModule(r.Module(), items...); err != nil {
		return fmt.Errorf("module %s: %w", r.Module(), err)
	}
	return nil
}

// Need reads k like Get and records the first failure in *err, so a mount that
// reads several keys checks once: a := Need(s, ka, &err); b := Need(s, kb, &err).
func Need[T any](s *Scope, k *Key[T], err *error) T {
	v, e := Get(s, k)
	if e != nil && *err == nil {
		*err = e
	}
	return v
}

// fn is a Module built from a name and a Register function.
type fn struct {
	name     string
	register func(Registrar) error
}

func (f fn) Name() string               { return f.name }
func (f fn) Register(r Registrar) error { return f.register(r) }

// New returns a Module named name whose Register is register; a module package
// passes it to Register from init().
func New(name string, register func(Registrar) error) Module {
	return fn{name: name, register: register}
}
