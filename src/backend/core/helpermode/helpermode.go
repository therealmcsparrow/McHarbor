// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package helpermode lets a module run the McHarbor binary itself as a short-lived child process
// for work that must not run inside the server, such as parsing a hostile file whose reader can
// crash or hang. A module registers its entry from init(); main dispatches on the first argument.
//
// Layer: prims.
package helpermode

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
)

// Func is a helper entry: it reads its arguments and stdin, writes its answer to stdout and
// returns the process exit code.
type Func func(args []string, stdin io.Reader, stdout, stderr io.Writer) int

// Prefix starts every registered name, so a helper mode can never shadow an operator command.
const Prefix = "internal-"

// ErrInvalidName refuses a name without Prefix; ErrDuplicate refuses a name registered twice.
var (
	ErrInvalidName = errors.New("helpermode: a helper name must start with " + Prefix)
	ErrDuplicate   = errors.New("helpermode: helper name already registered")
)

var (
	mu      sync.RWMutex
	entries = map[string]Func{}
)

// Register adds a helper entry under name.
func Register(name string, fn Func) error {
	if !strings.HasPrefix(name, Prefix) || len(name) == len(Prefix) || fn == nil {
		return fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	mu.Lock()
	defer mu.Unlock()
	if _, ok := entries[name]; ok {
		return fmt.Errorf("%w: %q", ErrDuplicate, name)
	}
	entries[name] = fn
	return nil
}

// Lookup returns the entry registered under name; nothing registered is a valid answer.
func Lookup(name string) (Func, bool) {
	mu.RLock()
	defer mu.RUnlock()
	fn, ok := entries[name]
	return fn, ok
}
