// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// ConfigEnvVar is one stored environment variable of a stack, decrypted.
type ConfigEnvVar struct {
	Key      string
	Value    string
	IsSecret bool
}

// ConfigRecord is the operator-owned definition of one managed stack: what a
// configuration export writes. It reads the database and the compose file only,
// never Docker, so an export does not cost a compose ps per stack.
type ConfigRecord struct {
	ID             string
	Name           string
	EnvironmentID  string
	Description    string
	SecretFileMode bool
	Compose        string
	Env            []ConfigEnvVar
}

// ConfigRecords lists every managed Compose stack an operator owns. Stacks a
// module or plugin deploys on its own behalf (managed_by set) and swarm stacks
// are left out: they are not the operator's to declare.
func (s *Service) ConfigRecords(ctx context.Context) ([]ConfigRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, COALESCE(environment_id, ''), project_path, COALESCE(compose_file, ''),
		       COALESCE(description, ''), secret_file_mode
		FROM stacks
		WHERE COALESCE(managed_by, '') = '' AND COALESCE(orchestrator, 'compose') = 'compose'
		ORDER BY name ASC LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing stacks for export: %w", err)
	}
	type row struct {
		id, path, file string
		rec            ConfigRecord
	}
	var list []row
	func() {
		defer func() { closeutil.Report(rows.Close(), "rows") }()
		for rows.Next() {
			var r row
			var mode sql.NullInt64
			if err = rows.Scan(&r.id, &r.rec.Name, &r.rec.EnvironmentID, &r.path, &r.file, &r.rec.Description, &mode); err != nil {
				return
			}
			r.rec.SecretFileMode = mode.Int64 == 1
			list = append(list, r)
		}
		err = rows.Err()
	}()
	if err != nil {
		return nil, fmt.Errorf("reading stacks for export: %w", err)
	}
	out := make([]ConfigRecord, 0, len(list))
	for _, r := range list { // bounded by the LIMIT above
		if r.file == "" {
			r.file = "docker-compose.yml"
		}
		data, readErr := os.ReadFile(filepath.Join(r.path, r.file))
		if readErr != nil {
			return nil, fmt.Errorf("reading compose file of stack %s: %w", r.rec.Name, readErr)
		}
		r.rec.ID = r.id
		r.rec.Compose = string(data)
		envRows, envErr := s.loadEnvVarRows(ctx, r.id)
		if envErr != nil {
			return nil, envErr
		}
		for _, e := range envRows {
			r.rec.Env = append(r.rec.Env, ConfigEnvVar(e))
		}
		out = append(out, r.rec)
	}
	return out, nil
}
