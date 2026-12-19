// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package registry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ErrLinkAndValue means one request carried both an own value and a vault
// secret for the same field; the caller must pick one.
var ErrLinkAndValue = errors.New("a field takes an own value or a secret link, not both")

const (
	linkResourceType = "link:registries"
	passwordField    = "password"
)

// LinkChange reports what an update did to the password link, for the audit
// trail: the secret now linked, and whether a link was dropped (explicitly or
// because an own value replaced it).
type LinkChange struct {
	LinkedSecretID string
	Unlinked       bool
}

// WithAuthorizer gives the service the permission check Link needs; reads and
// own-value writes work without it.
func (s *Service) WithAuthorizer(a secrets.Authorizer) *Service {
	if a != nil && s.db != nil && s.enc != nil {
		s.vault = secrets.NewService(s.db, s.enc, a)
	}
	return s
}

// requireVault refuses a link request when the service was built without an
// authorizer, which would otherwise be a nil dereference.
func (s *Service) requireVault() error {
	if s.vault == nil {
		return fmt.Errorf("%w: no authorizer", secrets.ErrLinkScopeDenied)
	}
	return nil
}

// validateCredentialInput refuses a request that names both an own value and a
// secret for the password.
func validateCredentialInput(value, secretID string) error {
	if value != "" && secretID != "" {
		return ErrLinkAndValue
	}
	return secrets.CheckNotReference(passwordField, value)
}

func passwordTarget(id, name string) secrets.LinkTarget {
	return secrets.LinkTarget{Table: "registries", RowID: id, Field: "password", RowName: name}
}

// linkView builds the passwordLink of a response from the row's pointer. A
// vanished secret yields a missing marker rather than failing the response.
func (s *Service) linkView(ctx context.Context, id, name string, pointer sql.NullString) (*secrets.LinkView, error) {
	if s.vault == nil || pointer.String == "" {
		return nil, nil
	}
	view, err := s.vault.LinkViewOf(ctx, passwordTarget(id, name))
	if err != nil {
		return nil, fmt.Errorf("reading password link of registry %s: %w", id, err)
	}
	return view, nil
}

// readPassword is the one send-out read of the registry password: it follows
// the vault link and fails loudly when the linked secret is gone.
func (s *Service) readPassword(ctx context.Context, id, name string, pointer sql.NullString, legacy string) (string, error) {
	if s.vault == nil {
		if legacy == "" {
			return "", nil
		}
		if s.enc == nil {
			return "", errors.New("encryption service is not configured")
		}
		return s.enc.Decrypt(legacy)
	}
	return s.vault.ReadCredential(ctx, passwordTarget(id, name), pointer, legacy)
}

// linkErrorStatus maps a link failure onto its i18n code and HTTP status;
// ok is false for any other error.
func linkErrorStatus(err error) (i18n.MsgCode, int, bool) {
	switch {
	case errors.Is(err, secrets.ErrLinkScopeDenied):
		return ErrRegistryLinkScopeDenied, http.StatusForbidden, true
	case errors.Is(err, secrets.ErrLinkSystemSecret), errors.Is(err, secrets.ErrNotLinkable):
		return ErrRegistryLinkInvalid, http.StatusBadRequest, true
	case errors.Is(err, ErrLinkAndValue):
		return ErrRegistryLinkAndValue, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrReferenceText):
		return ErrRegistryReferenceText, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrLinkedSecretMissing):
		return ErrRegistryLinkedSecretMissing, http.StatusConflict, true
	case errors.Is(err, secrets.ErrNotFound):
		return ErrRegistrySecretNotFound, http.StatusNotFound, true
	}
	return "", 0, false
}
