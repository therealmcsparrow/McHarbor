// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// NewVaultSecretResolver returns the vault as the builds SecretResolver, so a build
// argument or Git token resolves server-side and is never stored in clear.
func NewVaultSecretResolver(db *sql.DB, enc *encryption.Service, rbacSvc *rbac.Service) SecretResolver {
	return vaultSecretResolver{Service: secrets.NewService(db, enc, rbacSvc)}
}

// vaultSecretResolver adds the environment-scope test the vault's own
// resolver lacks, since its lookup falls through to global secrets.
type vaultSecretResolver struct {
	*secrets.Service
}

// EnvironmentSecretExists reports whether a non-system secret named name is
// scoped to envID itself; a global or stack secret of that name does not count.
func (r vaultSecretResolver) EnvironmentSecretExists(ctx context.Context, envID, name string) (bool, error) {
	if envID == "" || name == "" {
		return false, nil
	}
	list, _, err := r.List(ctx, secrets.ListFilter{EnvironmentID: envID, Search: name}, 1, 1000)
	if err != nil {
		return false, fmt.Errorf("looking up secret %s: %w", name, err)
	}
	for _, sec := range list {
		if sec.Name == name && sec.Scope == secrets.ScopeEnvironment && sec.EnvironmentID != nil && *sec.EnvironmentID == envID {
			return true, nil
		}
	}
	return false, nil
}
