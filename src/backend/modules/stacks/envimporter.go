// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

// envImporter adapts the stacks service's .env import to the contract the importer module uses.
type envImporter struct{ svc *Service }

// NewEnvImporter wraps svc as the .env importer other modules reach through the contract.
func NewEnvImporter(svc *Service) stacksc.EnvImporter { return envImporter{svc: svc} }

// ManagedStackEnvironment reports where a managed stack of that name lives.
func (a envImporter) ManagedStackEnvironment(ctx context.Context, name string) (string, bool, error) {
	return a.svc.StackEnvironment(ctx, name)
}

// VaultName is EnvVaultName.
func (a envImporter) VaultName(stack, key string) string { return EnvVaultName(stack, key) }

// SecretLooking is the import's own masking rule.
func (a envImporter) SecretLooking(key, value string) bool { return a.svc.maskedForImport(key, value) }

// CheckVaultName looks the name up the way an import's plan does.
func (a envImporter) CheckVaultName(ctx context.Context, envID, stack, name string) (stacksc.VaultNameCheck, error) {
	sec, err := a.svc.vaultSecret(ctx, envID, stack, name)
	if err != nil || sec == nil {
		return stacksc.VaultNameCheck{}, err
	}
	return stacksc.VaultNameCheck{Exists: true, Linkable: !sec.System}, nil
}

// ImportEnv runs ImportEnv with the contract's types.
func (a envImporter) ImportEnv(ctx context.Context, userID, stack string, req stacksc.EnvImport, authz stacksc.EnvImportAuth) (*stacksc.EnvImportResult, error) {
	rows := make([]EnvImportVaultRow, 0, len(req.Vault))
	for _, v := range req.Vault {
		rows = append(rows, EnvImportVaultRow{Key: v.Key, Name: v.Name, Link: v.Link})
	}
	res, err := a.svc.ImportEnv(ctx, userID, stack, EnvImportRequest{
		Text: req.Text, Mode: req.Mode, VaultScope: req.VaultScope, Vault: rows,
	}, EnvImportAuth{Vault: authz.Vault, Use: authz.Use})
	if err != nil {
		return nil, err
	}
	return &stacksc.EnvImportResult{Added: res.Added, Vaulted: res.Vaulted, Linked: res.Linked}, nil
}

// DataDir returns the data-root folder the stack is pinned to, "" for a legacy stack.
func (a envImporter) DataDir(ctx context.Context, name string) (string, error) {
	if a.svc.db == nil {
		return "", nil
	}
	var dir sql.NullString
	err := a.svc.db.QueryRowContext(ctx, "SELECT data_dir FROM stacks WHERE name = ?", name).Scan(&dir)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the data folder of stack %s: %w", name, err)
	}
	return dir.String, nil
}
