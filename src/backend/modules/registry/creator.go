// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import (
	"context"
	"fmt"
	"log/slog"

	regc "github.com/therealmcsparrow/mcharbor/core/contracts/registries"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// creator is the registry module's side of the registries contract.
type creator struct{ svc *Service }

// NewCreator wraps svc as the registry creator other modules reach through the contract.
func NewCreator(svc *Service) regc.Creator { return creator{svc: svc} }

// Exists reports whether a registry of that name is configured.
func (c creator) Exists(ctx context.Context, name string) (bool, error) {
	var n int
	if err := c.svc.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM registries WHERE name = ?", name).Scan(&n); err != nil {
		return false, fmt.Errorf("checking registry name: %w", err)
	}
	return n > 0, nil
}

// CreateWithVaultPassword stores the password as a global vault secret, then creates the
// registry linked to it; a failed create removes the secret it just made.
func (c creator) CreateWithVaultPassword(ctx context.Context, userID string, in regc.Import) (*regc.Imported, error) {
	if c.svc.vault == nil {
		return nil, fmt.Errorf("registry vault is not configured")
	}
	exists, err := c.Exists(ctx, in.Name)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, regc.ErrExists
	}
	if in.Password == "" {
		reg, err := c.svc.Create(ctx, userID, CreateRegistryInput{Name: in.Name, URL: in.URL, Username: in.Username})
		if err != nil {
			return nil, fmt.Errorf("creating registry %s: %w", in.Name, err)
		}
		return &regc.Imported{ID: reg.ID}, nil
	}
	sec, _, err := c.svc.vault.Create(ctx, userID, "", secrets.CreateRequest{
		Name: in.SecretName, Kind: secrets.KindPassword, Scope: secrets.ScopeGlobal, Value: in.Password,
		Description: "Registry password for " + in.Name,
	})
	if err != nil {
		return nil, fmt.Errorf("creating the registry password secret: %w", err)
	}
	reg, err := c.svc.Create(ctx, userID, CreateRegistryInput{Name: in.Name, URL: in.URL, Username: in.Username, PasswordSecretID: sec.ID})
	if err != nil {
		if derr := c.svc.vault.Delete(context.WithoutCancel(ctx), sec.ID, true); derr != nil {
			slog.Error("removing the registry password secret after a failed create failed", "secret_id", sec.ID, "error", derr)
		}
		return nil, fmt.Errorf("creating registry %s: %w", in.Name, err)
	}
	return &regc.Imported{ID: reg.ID, SecretID: sec.ID}, nil
}
