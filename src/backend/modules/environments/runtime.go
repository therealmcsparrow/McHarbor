// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/docker"
)

// runtimeColumns is one environment's stored runtime facts.
type runtimeColumns struct {
	runtime  string
	rootless bool
	version  string
}

// applyRuntime fills the runtime fields and the capability table a UI gates on.
func applyRuntime(env *Environment, rc runtimeColumns) {
	env.Runtime = rc.runtime
	if env.Runtime == "" {
		env.Runtime = docker.RuntimeDocker
	}
	env.RuntimeRootless = rc.rootless
	env.RuntimeVersion = rc.version
	env.Capabilities = docker.CapabilitiesFor(env.Runtime)
}

// runtimeFor loads one environment's stored runtime.
func (s *Service) runtimeFor(ctx context.Context, id string) (runtimeColumns, error) {
	var rc runtimeColumns
	var rootless int
	err := s.db.QueryRowContext(ctx,
		`SELECT runtime, runtime_rootless, runtime_version FROM environments WHERE id = ?`, id,
	).Scan(&rc.runtime, &rootless, &rc.version)
	if err != nil && err != sql.ErrNoRows {
		return rc, fmt.Errorf("reading runtime of environment %s: %w", id, err)
	}
	rc.rootless = rootless == 1
	return rc, nil
}

// runtimesByEnv loads every environment's runtime in one query for the list view.
func (s *Service) runtimesByEnv(ctx context.Context) (map[string]runtimeColumns, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, runtime, runtime_rootless, runtime_version FROM environments LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("reading environment runtimes: %w", err)
	}
	defer func() { logCloseErr(rows.Close()) }()
	out := map[string]runtimeColumns{}
	for rows.Next() {
		var id string
		var rc runtimeColumns
		var rootless int
		if err := rows.Scan(&id, &rc.runtime, &rootless, &rc.version); err != nil {
			return nil, fmt.Errorf("scanning environment runtime: %w", err)
		}
		rc.rootless = rootless == 1
		out[id] = rc
	}
	return out, rows.Err()
}

// setRuntime stores a runtime chosen by the operator or detected from the daemon.
func (s *Service) setRuntime(ctx context.Context, id string, rc runtimeColumns) error {
	rootless := 0
	if rc.rootless {
		rootless = 1
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE environments SET runtime = ?, runtime_rootless = ?, runtime_version = ? WHERE id = ?`,
		rc.runtime, rootless, rc.version, id); err != nil {
		return fmt.Errorf("storing runtime of environment %s: %w", id, err)
	}
	return nil
}

// setRuntimeHint stores only the runtime name from a create or update request, leaving the
// detected rootless flag and version to the next probe.
func (s *Service) setRuntimeHint(ctx context.Context, id, runtime string) error {
	if runtime == "" {
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE environments SET runtime = ? WHERE id = ?`, runtime, id); err != nil {
		return fmt.Errorf("storing runtime hint of environment %s: %w", id, err)
	}
	return nil
}

// recordProbe persists what a connection test learned, so the next list shows the detected runtime
// without another round trip to the daemon.
func (s *Service) recordProbe(ctx context.Context, id string, info docker.RuntimeInfo) {
	if err := s.setRuntime(ctx, id, runtimeColumns{runtime: info.Runtime, rootless: info.Rootless, version: info.Version}); err != nil {
		slog.Error("environments: storing detected runtime", "error", err, "id", id)
	}
}

// applyRuntimeChoice stores the runtime an update request names. An explicit "auto" clears the
// stored runtime, so the next probe or agent connect detects it again, whereas an omitted or empty
// value leaves it alone.
func (s *Service) applyRuntimeChoice(ctx context.Context, id, value string) error {
	hint, ok := docker.NormalizeRuntime(value)
	if !ok {
		return nil
	}
	if hint != "" {
		return s.setRuntimeHint(ctx, id, hint)
	}
	if strings.EqualFold(strings.TrimSpace(value), "auto") {
		return s.setRuntime(ctx, id, runtimeColumns{})
	}
	return nil
}
