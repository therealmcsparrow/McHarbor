// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	leakscanc "github.com/therealmcsparrow/mcharbor/core/contracts/leakscan"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// leakComposeMax bounds one compose or .env file the leak scan reads.
const leakComposeMax int64 = 16 << 20

// leakStack is one managed stack as the leak sources see it.
type leakStack struct {
	id, name, env, projectPath, composeFile string
}

// leakStacks lists every managed stack for the leak sources.
func (s *Service) leakStacks(ctx context.Context) ([]leakStack, error) {
	rows, err := s.db.QueryContext(ctx, // No LIMIT: a stack left out of the sweep is a leak never found
		"SELECT id, name, COALESCE(environment_id, ''), COALESCE(project_path, ''), COALESCE(compose_file, '') FROM stacks ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("listing stacks for the leak scan: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var out []leakStack
	for rows.Next() {
		var st leakStack
		if err := rows.Scan(&st.id, &st.name, &st.env, &st.projectPath, &st.composeFile); err != nil {
			return nil, fmt.Errorf("reading a stack for the leak scan: %w", err)
		}
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing stacks for the leak scan: %w", err)
	}
	return out, nil
}

// stackEnvLeakSource hands the leak scan each stored stack variable's value, one chunk per
// variable, so a finding names the variable. A `${secret:NAME}` reference never matches; only a
// literal pasted value does.
type stackEnvLeakSource struct{ svc *Service }

// Kind implements leakscanc.Source.
func (stackEnvLeakSource) Kind() string { return leakscanc.KindStackEnv }

// Scan implements leakscanc.Source.
func (l stackEnvLeakSource) Scan(ctx context.Context, scope leakscanc.Scope, emit func(leakscanc.Chunk) error) error {
	stacks, err := l.svc.leakStacks(ctx)
	if err != nil {
		return err
	}
	// bounded by the stacks of this installation.
	for _, st := range stacks {
		if !scope.Reads(st.env, false) {
			continue
		}
		vars, err := l.svc.loadEnvVarRows(ctx, st.id)
		if err != nil {
			return fmt.Errorf("reading variables of stack %s: %w", st.name, err)
		}
		for _, v := range vars {
			if err := emit(leakscanc.Chunk{
				EnvironmentID: st.env, ResourceType: "stack", ResourceID: st.id, ResourceName: st.name,
				Location: v.Key, Field: v.Key, Stack: st.name, Text: []byte(v.Value),
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// composeLeakSource hands the leak scan each managed stack's compose file and its .env file.
type composeLeakSource struct{ svc *Service }

// Kind implements leakscanc.Source.
func (composeLeakSource) Kind() string { return leakscanc.KindCompose }

// Scan implements leakscanc.Source.
func (l composeLeakSource) Scan(ctx context.Context, scope leakscanc.Scope, emit func(leakscanc.Chunk) error) error {
	stacks, err := l.svc.leakStacks(ctx)
	if err != nil {
		return err
	}
	limit := leakComposeMax
	if scope.MaxBytes > 0 {
		limit = scope.MaxBytes
	}
	// bounded by the stacks of this installation.
	for _, st := range stacks {
		if st.projectPath == "" || !scope.Reads(st.env, false) {
			continue
		}
		for _, name := range []string{st.composeFile, ".env"} {
			if name == "" {
				continue
			}
			text, err := readBounded(filepath.Join(st.projectPath, name), limit)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return fmt.Errorf("reading %s of stack %s: %w", name, st.name, err)
			}
			if err := emit(leakscanc.Chunk{
				EnvironmentID: st.env, ResourceType: "stack", ResourceID: st.id, ResourceName: st.name,
				Location: name, Stack: st.name, Text: text,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

// readBounded reads at most limit bytes of path.
func readBounded(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // G304: the path is a managed stack's own project directory
	if err != nil {
		return nil, err
	}
	defer func() { closeutil.Report(f.Close(), "compose file") }()
	return io.ReadAll(io.LimitReader(f, limit))
}

// registerLeakSources gives the leak scan the stack env and compose sources.
func registerLeakSources(svc *Service) {
	leakscanc.Register(stackEnvLeakSource{svc: svc})
	leakscanc.Register(composeLeakSource{svc: svc})
}
