// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package sealedsecrets is the contract sealed secret mounts are reached through: the secrets
// module owns the backup keys and the per-environment storage choice, and stacks, containers,
// backups, terminals and workflows read them here without importing it.
//
// Layer: platform.
package sealedsecrets

import (
	"context"
	"errors"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ErrNoBackupKey means no sealed-backup passphrase is stored, or the asked key id is unknown.
var ErrNoBackupKey = errors.New("no sealed backup key is stored")

// ErrSudoRequired means the caller holds no live step-up window, or is an API key that can never hold one.
var ErrSudoRequired = auth.ErrSudoRequired

// ErrForbidden means the caller lacks the permission the view needs.
var ErrForbidden = errors.New("not permitted to view sealed mounts")

// AtRest says where an environment keeps sealed volumes: Mode is "plain" or "tpm" and Root is the
// TPM-unlocked folder. It mirrors docker.AtRest so this contract stays free of core/docker; callers convert.
type AtRest struct {
	Mode string
	Root string
}

// Port is what the secrets module offers the features that create, back up and open sealed volumes.
type Port interface {
	// AtRest returns where an environment's sealed volumes live; plain when none is configured.
	AtRest(ctx context.Context, envID string) (AtRest, error)
	// ActiveBackupKey returns the key id and passphrase new sealed backups are made under.
	ActiveBackupKey(ctx context.Context) (keyID string, passphrase []byte, err error)
	// PassphraseFor returns the stored passphrase of keyID, so a rotated key still restores.
	PassphraseFor(ctx context.Context, keyID string) ([]byte, error)
	// AuthorizeView checks secrets.mount.view on envID plus a live step-up window; API keys are refused.
	AuthorizeView(r *http.Request, envID string) error
}

// Key is the typed key the secrets module provides Port under.
var Key = module.NewKey[Port]("sealedsecrets")
