// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package module

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// SuppliedBy is the provider name reported for a value the host supplied itself.
const SuppliedBy = "host"

// ErrUndeclared is returned when a module sets or reads a key it did not declare.
var ErrUndeclared = errors.New("key not declared by this module")

// ErrNoMount is returned when a Legacy module is built without a mount function.
var ErrNoMount = errors.New("legacy module has no mount function")

// ErrBooted is returned when a module is added to, or a boot repeated on, a host that has booted.
var ErrBooted = errors.New("module host already booted")

// ErrNoSink is returned by Contribute when the registry it was given is nil.
var ErrNoSink = errors.New("contribution registry is nil")

// MissingProviderError names a module that requires a key nobody provides.
type MissingProviderError struct {
	Module string
	Key    string
}

// Error names both sides so the boot log says what to install or wire.
func (e *MissingProviderError) Error() string {
	return fmt.Sprintf("module %s requires %s, which no module provides", e.Module, e.Key)
}

// MissingValueError names a key whose provider mounted without setting it.
type MissingValueError struct {
	Module string
	Key    string
}

// Error names the module that asked and the key that was never set.
func (e *MissingValueError) Error() string {
	return fmt.Sprintf("module %s: %s has no value; its provider mounted without setting it", e.Module, e.Key)
}

// CycleError lists one dependency cycle in provider-to-consumer order, the first
// module repeated at the end.
type CycleError struct {
	Path []string
}

// Error renders the cycle as a -> b -> a.
func (e *CycleError) Error() string {
	return "module dependency cycle: " + strings.Join(e.Path, " -> ")
}

// DuplicateError names a module name or a provided key that was declared twice.
type DuplicateError struct {
	What  string
	Name  string
	First string
	Then  string
}

// Error names both declarers.
func (e *DuplicateError) Error() string {
	return fmt.Sprintf("duplicate %s %s: declared by %s and by %s", e.What, e.Name, e.First, e.Then)
}

// resolve orders entries so every provider precedes its consumers. Among
// modules that are ready at the same time registration order wins, so a set
// with no dependencies keeps exactly the order it was added in.
func resolve(entries []*entry, supplied map[KeyRef]bool) ([]*entry, error) {
	providers := map[KeyRef]int{}
	for i, e := range entries {
		for k, kind := range e.deps {
			if kind != provides {
				continue
			}
			if supplied[k] {
				return nil, &DuplicateError{What: "provider of", Name: k.Name(), First: SuppliedBy, Then: e.name}
			}
			if j, ok := providers[k]; ok {
				return nil, &DuplicateError{What: "provider of", Name: k.Name(), First: entries[j].name, Then: e.name}
			}
			providers[k] = i
		}
	}

	after := make([][]int, len(entries))
	indegree := make([]int, len(entries))
	for i, e := range entries {
		for _, k := range e.sortedDeps() {
			kind := e.deps[k]
			if kind == provides || supplied[k] {
				continue
			}
			p, ok := providers[k]
			if !ok {
				if kind == requires {
					return nil, &MissingProviderError{Module: e.name, Key: k.Name()}
				}
				continue
			}
			if !slices.Contains(after[p], i) {
				after[p] = append(after[p], i)
				indegree[i]++
			}
		}
	}

	order := make([]*entry, 0, len(entries))
	done := make([]bool, len(entries))
	for len(order) < len(entries) {
		next := -1
		for i := range entries {
			if !done[i] && indegree[i] == 0 {
				next = i
				break
			}
		}
		if next < 0 {
			return nil, &CycleError{Path: findCycle(entries, after, done)}
		}
		done[next] = true
		order = append(order, entries[next])
		for _, c := range after[next] {
			indegree[c]--
		}
	}
	return order, nil
}

// findCycle walks the unresolved modules until one repeats; every unresolved
// module has an unresolved predecessor, so the walk must close a loop.
func findCycle(entries []*entry, after [][]int, done []bool) []string {
	before := make([][]int, len(entries))
	for p, cs := range after {
		for _, c := range cs {
			before[c] = append(before[c], p)
		}
	}
	start := slices.Index(done, false)
	seenAt := map[int]int{}
	var walk []int
	for at := start; ; {
		if pos, ok := seenAt[at]; ok {
			loop := walk[pos:]
			slices.Reverse(loop)
			path := make([]string, 0, len(loop)+1)
			for _, i := range loop {
				path = append(path, entries[i].name)
			}
			return append(path, path[0])
		}
		seenAt[at] = len(walk)
		walk = append(walk, at)
		moved := false
		for _, p := range before[at] {
			if !done[p] {
				at, moved = p, true
				break
			}
		}
		if !moved {
			// Unreachable while indegrees are consistent; never loop forever on a bug.
			names := make([]string, 0, len(walk))
			for _, i := range walk {
				names = append(names, entries[i].name)
			}
			return names
		}
	}
}

// DiffOrder compares two module orders and returns one line per difference;
// an empty result means they agree.
func DiffOrder(want, got []string) []string {
	var out []string
	inGot := map[string]bool{}
	for _, n := range got {
		inGot[n] = true
	}
	inWant := map[string]bool{}
	for _, n := range want {
		inWant[n] = true
		if !inGot[n] {
			out = append(out, "missing from resolver order: "+n)
		}
	}
	for _, n := range got {
		if !inWant[n] {
			out = append(out, "not in reference order: "+n)
		}
	}
	for i := 0; i < len(want) && i < len(got); i++ {
		if want[i] != got[i] {
			out = append(out, fmt.Sprintf("position %d: reference %s, resolver %s", i, want[i], got[i]))
		}
	}
	return out
}
