// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package leakscan is the contract between the leak scanner and the modules whose data it reads:
// each owning module registers a Source, and the scanner lists them, so the scanner imports none
// of them. Findings reach the alerts module through FindingsReader.
//
// Layer: platform.
package leakscan

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// The source kinds the host registers. A kind is also the key of its settings row and of every
// cursor and finding it produces.
const (
	KindStackEnv      = "stack_env"
	KindCompose       = "compose"
	KindContainerEnv  = "container_env"
	KindContainerLogs = "container_logs"
	KindBuildLogs     = "build_logs"
	KindStoredLogs    = "stored_logs"
)

// Chunk is one piece of text a source hands the matcher: where it came from and the text itself.
// Text is matched in memory and dropped; nothing in a Chunk but its location is ever stored.
type Chunk struct {
	EnvironmentID string
	ResourceType  string
	ResourceID    string
	ResourceName  string
	// Location names where in the resource, without text: an env key, a compose path, a log stream.
	Location string
	// Field is the variable name when the chunk is one env value, so a delivered reference to that
	// variable can be told from a literal paste.
	Field string
	// Stack is the compose project the resource belongs to, "" for none.
	Stack string
	// History marks text that is a record of the past (a log): a finding on it stays open until it
	// is acknowledged, instead of resolving when a later run no longer sees it.
	History bool
	// Timestamps says each line starts with an RFC 3339 timestamp (Docker's --timestamps), so a
	// hit's location can carry the time of its line.
	Timestamps bool
	Text       []byte
}

// Scope is what one run asks of a source.
type Scope struct {
	// Enabled says whether the source reads envID in this run; agent is whether that environment is
	// reached through a remote agent (container logs over an agent are opt-in). Nil means every one.
	Enabled func(envID string, agent bool) bool
	// MaxBytes bounds the text this source emits per resource; 0 means the source's own default.
	MaxBytes int64
	// Cursor and SetCursor read and record a per-resource position (a log timestamp, the end of
	// the last window read in full), so a run reads only what arrived since the last one. A source
	// advances a cursor only past what it actually read.
	Cursor    func(ctx context.Context, resourceKey string) string
	SetCursor func(ctx context.Context, resourceKey, cursor string) error
}

// Reads reports whether s covers envID; a Scope with no Enabled func covers every environment.
func (s Scope) Reads(envID string, agent bool) bool {
	return s.Enabled == nil || s.Enabled(envID, agent)
}

// Source reads one kind of text for the scanner. Scan calls emit once per chunk; an emit error
// (the run's byte budget, a cancelled context) stops the source, which returns it.
type Source interface {
	Kind() string
	Scan(ctx context.Context, s Scope, emit func(Chunk) error) error
}

// ErrBudget is what emit returns once a run's total byte budget is spent; the run is then partial.
var ErrBudget = errors.New("leak scan byte budget spent")

var (
	mu      sync.RWMutex
	sources = map[string]Source{}
)

// Register adds a source, replacing one of the same kind; a nil source is ignored. Owning modules
// call it when they mount, because a source needs the module's own dependencies.
func Register(s Source) {
	if s == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	sources[s.Kind()] = s
}

// Unregister removes the source of kind, for a test that must leave the registry as it found it.
func Unregister(kind string) {
	mu.Lock()
	defer mu.Unlock()
	delete(sources, kind)
}

// List returns the registered sources ordered by kind, so runs read them in a stable order. An
// empty registry is valid: a host without those modules has nothing to scan.
func List() []Source {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]Source, 0, len(sources))
	for _, s := range sources {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Kind() < out[j].Kind() })
	return out
}

// Finding is one open leak finding as the alerts module sees it: the secret and where, no text.
type Finding struct {
	ID            string
	SecretID      string
	SecretName    string
	Class         string
	Kind          string
	EnvironmentID string
	ResourceName  string
	FirstSeen     time.Time
	// Restricted marks a secret in a folder that carries grants; a broadcast must not name it.
	Restricted bool
}

// FindingsReader lists the open findings, for the alert condition.
type FindingsReader interface {
	OpenFindings(ctx context.Context) ([]Finding, error)
}

// FindingsKey names the FindingsReader the leak scan module provides.
var FindingsKey = module.NewKey[FindingsReader]("leakscan.findings")
