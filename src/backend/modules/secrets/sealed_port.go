// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/sealedsecrets"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// sealedPort is the sealedsecrets.Port the module provides; allowed and sudo are the same
// permission and step-up questions the handlers ask, held as fields so a test can answer them.
type sealedPort struct {
	store   *sealedStore
	allowed func(r *http.Request, envID string, perm rbac.Permission) (bool, error)
	sudo    func(r *http.Request) error
}

var _ sealedsecrets.Port = (*sealedPort)(nil)

// AtRest implements sealedsecrets.Port.
func (p *sealedPort) AtRest(ctx context.Context, envID string) (sealedsecrets.AtRest, error) {
	return p.store.AtRest(ctx, envID)
}

// ActiveBackupKey implements sealedsecrets.Port.
func (p *sealedPort) ActiveBackupKey(ctx context.Context) (string, []byte, error) {
	return p.store.ActiveBackupKey(ctx)
}

// PassphraseFor implements sealedsecrets.Port.
func (p *sealedPort) PassphraseFor(ctx context.Context, keyID string) ([]byte, error) {
	return p.store.PassphraseFor(ctx, keyID)
}

// AuthorizeView refuses an API-key caller, one without secrets.mount.view on envID, and one without a live step-up window.
func (p *sealedPort) AuthorizeView(r *http.Request, envID string) error {
	return AuthorizeSealed(r, envID, PermSecretsMountView, p.allowed, p.sudo)
}

// AuthorizeSealed is the check every sealed-mount route shares: an API key can never hold a step-up
// window, so it is refused with auth.ErrSudoRequired before anything else is asked.
func AuthorizeSealed(r *http.Request, envID string, perm rbac.Permission,
	allowed func(*http.Request, string, rbac.Permission) (bool, error), sudo func(*http.Request) error) error {
	if rbac.APIKeyFromContext(r.Context()) != nil {
		return auth.ErrSudoRequired
	}
	ok, err := allowed(r, envID, perm)
	if err != nil {
		return err
	}
	if !ok {
		return sealedsecrets.ErrForbidden
	}
	return sudo(r)
}

// newSealedPort builds the port from the app's database, encryption and the same
// permission and step-up checks the handlers use.
func newSealedPort(app *router.AppDeps) *sealedPort {
	return &sealedPort{
		store: newSealedStore(app.DB, app.Encryption),
		allowed: func(r *http.Request, envID string, perm rbac.Permission) (bool, error) {
			if app.RBACService == nil {
				return false, nil
			}
			return app.RBACService.AllowedOn(r, envID, perm)
		},
		sudo: func(r *http.Request) error { return requireSudoWindow(r, app.AuthService, app.Logger) },
	}
}

// PendingRematerialise implements sealedsecrets.Port.
func (p *sealedPort) PendingRematerialise(ctx context.Context, envID, volume string) (bool, error) {
	return p.store.PendingRematerialise(ctx, envID, volume)
}

// ClearRematerialise implements sealedsecrets.Port.
func (p *sealedPort) ClearRematerialise(ctx context.Context, envID, volume string) error {
	return p.store.ClearRematerialise(ctx, envID, volume)
}
