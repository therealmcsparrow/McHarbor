// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
)

// permSecretsReveal is the host key a requester must hold to have a vault value copied into a
// connector; the plugin declares it under consumes_permissions.
const permSecretsReveal = "secrets.reveal"

// permContainersManage is the host key that lets a user attach a container to a network; the plugin
// consumes it for environment-placed tunnels, which join each published container to their own network.
const permContainersManage = "containers.manage"

// vaultView is the host's secrets view as this plugin declares it. The host hands it over as `any`,
// and only when plugin.yaml lists secrets.read.
type vaultView interface {
	Available() bool
	Resolve(ctx context.Context, userID, environmentID, name, resourceID, resourceName, field string) (string, error)
	Release(ctx context.Context, resourceID string) error
}

// revealChecker is the slice of the host's RBAC handle the secret gate needs.
type revealChecker interface {
	HasPermission(userID, envID, perm string) (bool, error)
}

// Sentinel errors the handler maps onto the vault codes.
var (
	// ErrVaultUnavailable is a request that names a secret on a McHarbor giving the plugin no vault view.
	ErrVaultUnavailable = errors.New("this McHarbor gives the plugin no access to the secret vault")
	// ErrVaultDenied is a user without secrets.view where the secret is read.
	ErrVaultDenied = errors.New("the user may not read secrets in this environment")
	// ErrVaultNotFound is a name no secret visible in the environment has.
	ErrVaultNotFound = errors.New("no secret by that name is visible in this environment")
	// ErrVaultReveal is a secret value taken by someone without secrets.reveal: the value is written
	// into a container, and the host's own Resolve only checks secrets.view.
	ErrVaultReveal = errors.New("using a vault secret needs the secrets.reveal permission in this environment")
)

// newVault narrows the host handle to vaultView, nil when the host gave none.
func newVault(handle any) vaultView {
	view, ok := handle.(vaultView)
	if !ok || view == nil || !view.Available() {
		return nil
	}
	return view
}

// secret reads one vault secret as the requesting user. A check that cannot run is a refusal: a value
// must never leave the vault on the strength of an unanswered question.
func (s *Service) secret(ctx context.Context, userID string, t Tunnel, name, field string) (string, error) {
	if s.vault == nil || s.reveal == nil {
		return "", ErrVaultUnavailable
	}
	allowed, err := s.reveal.HasPermission(userID, t.EnvironmentID, permSecretsReveal)
	if err != nil {
		s.logError("tunnel: checking secrets.reveal", "error", err)
		return "", ErrVaultReveal
	}
	if !allowed {
		return "", ErrVaultReveal
	}
	value, err := s.vault.Resolve(ctx, userID, t.EnvironmentID, name, t.ID, t.Name, field)
	if err != nil {
		return "", vaultError(err)
	}
	if value == "" {
		return "", ErrVaultNotFound
	}
	return value, nil
}

// vaultError maps the host's coded refusal onto this plugin's sentinels.
func vaultError(err error) error {
	var coded interface{ SecretCode() string }
	if errors.As(err, &coded) {
		switch coded.SecretCode() {
		case "denied":
			return ErrVaultDenied
		case "not_found", "invalid_name":
			return ErrVaultNotFound
		}
	}
	return fmt.Errorf("reading a secret from the vault: %w", err)
}

// releaseVault forgets the vault references a tunnel recorded. Best effort: a stale reference only
// lingers in a secret's usage list.
func (s *Service) releaseVault(ctx context.Context, tunnelID string) {
	if s.vault == nil {
		return
	}
	if err := s.vault.Release(ctx, tunnelID); err != nil {
		s.logError("tunnel: forgetting vault references", "tunnel", tunnelID, "error", err)
	}
}
