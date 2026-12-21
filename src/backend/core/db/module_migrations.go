// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// ErrBadModuleName refuses a module name that could not be a ledger prefix: the ledger row is
// "<module>/<file>", so a slash or an empty name would collide with another owner's rows.
var ErrBadModuleName = errors.New("db: module migrations need a lowercase module name without a slash")

// ErrNoModuleMigrations refuses a registration whose file system holds no *.sql file, which is
// almost always an embed pattern that matched the wrong directory.
var ErrNoModuleMigrations = errors.New("db: module registered migrations but none were found")

// DuplicateModuleMigrationsError refuses a second registration under one module name, so one
// ledger prefix is never fed by two file systems.
type DuplicateModuleMigrationsError struct {
	Module string
}

// Error names the module registered twice.
func (e *DuplicateModuleMigrationsError) Error() string {
	return fmt.Sprintf("db: migrations for module %s are registered twice", e.Module)
}

var moduleNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// ModuleMigrationRegistry holds the migrations a module embeds for schema it owns (decision D1:
// existing tables stay in core/migrations). They run after the core set, modules in name order,
// each file once, ledgered in schema_migrations as "<module>/<file>".
type ModuleMigrationRegistry struct {
	mu   sync.RWMutex
	byID map[string]fs.FS
}

// NewModuleMigrationRegistry returns an empty registry; with nothing registered Migrate runs
// exactly the core set.
func NewModuleMigrationRegistry() *ModuleMigrationRegistry {
	return &ModuleMigrationRegistry{byID: map[string]fs.FS{}}
}

// ModuleMigrations is the host's registry; a module registers its embedded migrations/ from
// init() today and through module.Contribute once the module host boots modules.
var ModuleMigrations = NewModuleMigrationRegistry()

// RegisterModule records one file system whose root holds the module's *.sql files, typically
// fs.Sub of a //go:embed migrations/*.sql.
func (r *ModuleMigrationRegistry) RegisterModule(module string, sets ...fs.FS) error {
	if !moduleNameRE.MatchString(module) {
		return fmt.Errorf("%w: %q", ErrBadModuleName, module)
	}
	if len(sets) != 1 {
		return fmt.Errorf("db: module %s must register exactly one migrations file system, got %d", module, len(sets))
	}
	names, err := sqlFiles(sets[0])
	if err != nil {
		return fmt.Errorf("db: module %s migrations: %w", module, err)
	}
	if len(names) == 0 {
		return fmt.Errorf("%w: module %s", ErrNoModuleMigrations, module)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.byID[module]; dup {
		return &DuplicateModuleMigrationsError{Module: module}
	}
	r.byID[module] = sets[0]
	return nil
}

// moduleMigration is one file, with the ledger name it is recorded under.
type moduleMigration struct {
	module string
	file   string
	fsys   fs.FS
}

func (m moduleMigration) ledgerName() string { return m.module + "/" + m.file }

// list returns every registered file, modules in name order and files in name order.
func (r *ModuleMigrationRegistry) list() ([]moduleMigration, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	mods := make([]string, 0, len(r.byID))
	for m := range r.byID {
		mods = append(mods, m)
	}
	slices.Sort(mods)
	var out []moduleMigration
	for _, m := range mods {
		names, err := sqlFiles(r.byID[m])
		if err != nil {
			return nil, fmt.Errorf("db: module %s migrations: %w", m, err)
		}
		for _, n := range names {
			out = append(out, moduleMigration{module: m, file: n, fsys: r.byID[m]})
		}
	}
	return out, nil
}

// Names returns every ledger name the registry would apply, in application order.
func (r *ModuleMigrationRegistry) Names() ([]string, error) {
	list, err := r.list()
	if err != nil {
		return nil, err
	}
	out := make([]string, len(list))
	for i, m := range list {
		out[i] = m.ledgerName()
	}
	return out, nil
}

// sql returns the contents of one ledger name, and false when no registered module owns it.
func (r *ModuleMigrationRegistry) sql(name string) (string, bool, error) {
	module, file, ok := strings.Cut(name, "/")
	if !ok {
		return "", false, nil
	}
	r.mu.RLock()
	fsys, ok := r.byID[module]
	r.mu.RUnlock()
	if !ok {
		return "", false, nil
	}
	raw, err := fs.ReadFile(fsys, file)
	if err != nil {
		return "", true, fmt.Errorf("reading module migration %s: %w", name, err)
	}
	return string(raw), true, nil
}

// Apply runs every registered file the ledger has not seen, each in its own transaction with
// its ledger row, so a second run applies nothing.
func (r *ModuleMigrationRegistry) Apply(ctx context.Context, db *sql.DB, driver Driver) error {
	list, err := r.list()
	if err != nil {
		return err
	}
	if driver != DriverSQLite {
		if err := noteModuleCorpus(list); err != nil {
			return err
		}
	}
	// bounded by the registered module migration files, once at start-up
	for _, m := range list {
		name := m.ledgerName()
		var count int
		if err := db.QueryRowContext(ctx, migrationLookupSQL(driver), name).Scan(&count); err != nil {
			return fmt.Errorf("checking migration %s: %w", name, err)
		}
		if count > 0 {
			continue
		}
		raw, err := fs.ReadFile(m.fsys, m.file)
		if err != nil {
			return fmt.Errorf("reading migration %s: %w", name, err)
		}
		if err := applyMigration(ctx, db, driver, name, string(raw)); err != nil {
			return err
		}
		slog.Info("migration applied", "name", name, "module", m.module, "driver", driver)
	}
	return nil
}

// noteModuleCorpus tells the dialect translator about every module file before the first one
// runs, so a column one module indexes is created as a keyable type even when another file adds it.
func noteModuleCorpus(list []moduleMigration) error {
	bodies := make([]string, 0, len(list))
	for _, m := range list {
		raw, err := fs.ReadFile(m.fsys, m.file)
		if err != nil {
			return fmt.Errorf("reading migration %s: %w", m.ledgerName(), err)
		}
		bodies = append(bodies, string(raw))
	}
	NoteMigrationCorpus(bodies...)
	return nil
}

// sqlFiles lists the *.sql files at the root of fsys, sorted.
func sqlFiles(fsys fs.FS) ([]string, error) {
	if fsys == nil {
		return nil, errors.New("nil file system")
	}
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			out = append(out, e.Name())
		}
	}
	slices.Sort(out)
	return out, nil
}
