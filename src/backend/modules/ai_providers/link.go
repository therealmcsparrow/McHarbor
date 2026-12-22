// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_providers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ErrLinkAndValue means one request carried both an own value and a vault
// secret for the same field; the caller must pick one.
var ErrLinkAndValue = errors.New("a field takes an own value or a secret link, not both")

const (
	connectionsTable   = "ai_provider_connections"
	fieldAPIKey        = "api_key"
	fieldClientSecret  = "oauth_client_secret" //nolint:gosec // G101: a marker, field name or script text, not a credential
	resourceLinkPrefix = "link:"
)

// LinkChange reports what an update did to one field's link, for the audit
// trail: the secret now linked, and whether a link was dropped (explicitly or
// because an own value replaced it).
type LinkChange struct {
	LinkedSecretID string
	Unlinked       bool
}

// UpdateLinkChanges is the LinkChange of each linkable field of a connection.
type UpdateLinkChanges struct {
	APIKey, ClientSecret LinkChange
}

// WithAuthorizer gives the service the permission check Link needs; reads and
// own-value writes work without it.
func (s *Service) WithAuthorizer(a secrets.Authorizer) *Service {
	if a != nil && s.db != nil && s.enc != nil {
		s.vault = secrets.NewService(s.db, s.enc, a)
	}
	return s
}

func linkTarget(id, name, field string) secrets.LinkTarget {
	return secrets.LinkTarget{Table: connectionsTable, RowID: id, Field: field, RowName: name}
}

// linkView resolves one field's link for a response. A vanished secret yields
// a missing marker rather than failing the whole response.
func (s *Service) linkView(ctx context.Context, id, name, field, pointer string) (*secrets.LinkView, error) {
	if s.vault == nil || pointer == "" {
		return nil, nil
	}
	view, err := s.vault.LinkViewOf(ctx, linkTarget(id, name, field))
	if err != nil {
		return nil, fmt.Errorf("reading %s link of connection %s: %w", field, id, err)
	}
	return view, nil
}

// attachLinks fills the link views of one connection from its recorded pointers.
func (s *Service) attachLinks(ctx context.Context, conn *AIProviderConnection) error {
	link, err := s.linkView(ctx, conn.ID, conn.Name, fieldAPIKey, conn.apiKeyPointer)
	if err != nil {
		return err
	}
	conn.APIKeyLink = link
	secretLink, err := s.linkView(ctx, conn.ID, conn.Name, fieldClientSecret, conn.clientSecretPointer)
	if err != nil {
		return err
	}
	if secretLink != nil {
		if conn.OAuth == nil {
			conn.OAuth = &AIProviderOAuth{HasClientSecret: true}
		}
		conn.OAuth.ClientSecretLink = secretLink
	}
	return nil
}

// readLinked is the one send-out read of a linkable column: it follows the
// vault link and fails loudly when the linked secret is gone.
func (s *Service) readLinked(ctx context.Context, id, name, field string, pointer sql.NullString, legacy string) (string, error) {
	if s.vault == nil {
		if legacy == "" {
			return "", nil
		}
		return s.enc.Decrypt(legacy)
	}
	return s.vault.ReadCredential(ctx, linkTarget(id, name, field), pointer, legacy)
}

// readClientSecret reads a loaded OAuth row's client secret through its link.
func (s *Service) readClientSecret(ctx context.Context, row *oauthRow) (string, error) {
	return s.readLinked(ctx, row.id, row.name, fieldClientSecret,
		sql.NullString{String: row.clientSecretPointer, Valid: row.clientSecretPointer != ""}, row.clientSecret)
}

// linkNewRow links the credential fields of a row Create just inserted. Any
// failure unlinks what was linked and deletes the row, so no half-created
// connection stays behind.
func (s *Service) linkNewRow(ctx context.Context, userID, id, name, apiKeySecretID string, oauthCfg *AIProviderOAuthInput) error {
	err := s.linkFields(ctx, userID, id, name, apiKeySecretID, oauthCfg)
	if err == nil {
		return nil
	}
	for _, field := range []string{fieldAPIKey, fieldClientSecret} {
		if uerr := s.vault.Unlink(ctx, linkTarget(id, name, field)); uerr != nil {
			slog.Error("unlinking a connection whose link failed", "id", id, "field", field, "error", uerr)
		}
	}
	if _, derr := s.db.ExecContext(ctx, `DELETE FROM ai_provider_connections WHERE id = ?`, id); derr != nil {
		slog.Error("removing a connection whose link failed", "id", id, "error", derr)
	}
	return err
}

func (s *Service) linkFields(ctx context.Context, userID, id, name, apiKeySecretID string, oauthCfg *AIProviderOAuthInput) error {
	if apiKeySecretID != "" {
		if err := s.vault.Link(ctx, userID, linkTarget(id, name, fieldAPIKey), apiKeySecretID); err != nil {
			return fmt.Errorf("linking %s: %w", fieldAPIKey, err)
		}
	}
	if oauthCfg != nil && oauthCfg.ClientSecretSecretID != "" {
		if err := s.vault.Link(ctx, userID, linkTarget(id, name, fieldClientSecret), oauthCfg.ClientSecretSecretID); err != nil {
			return fmt.Errorf("linking %s: %w", fieldClientSecret, err)
		}
	}
	return nil
}

// promoteDefault makes a freshly linked connection the default once its links
// held, clearing the previous default in the same transaction.
func (s *Service) promoteDefault(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer db.RollbackTx(tx)
	if _, err := tx.ExecContext(ctx,
		`UPDATE ai_provider_connections SET is_default = 0 WHERE is_default = 1`); err != nil {
		return fmt.Errorf("clearing existing default: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE ai_provider_connections SET is_default = 1 WHERE id = ?`, id); err != nil {
		return fmt.Errorf("setting new default: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}
	return nil
}

// fieldPlan is one linkable field's part of an update: what the request asks
// for and what the row holds now.
type fieldPlan struct {
	target     secrets.LinkTarget
	secretID   string
	unlink     bool
	own        bool
	linked     bool
	oldPointer string
}

type updatePlan struct{ key, secret fieldPlan }

// planUpdate runs every check that can refuse an update, writing nothing, and
// returns what applyPlan must do afterwards. It returns nil, nil when the
// connection does not exist.
func (s *Service) planUpdate(ctx context.Context, userID, id string, input UpdateAIProviderInput) (*updatePlan, error) {
	var name, providerType string
	var currentDefault, currentEnabled bool
	var keyPointer, secretPointer string
	if err := s.db.QueryRowContext(ctx,
		`SELECT name, provider_type, is_default, enabled,
		        COALESCE(api_key_secret_id, ''), COALESCE(oauth_client_secret_secret_id, '')
		 FROM ai_provider_connections WHERE id = ?`, id,
	).Scan(&name, &providerType, &currentDefault, &currentEnabled, &keyPointer, &secretPointer); errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("checking AI provider connection existence: %w", err)
	}

	plan := &updatePlan{
		key: fieldPlan{
			target: linkTarget(id, name, fieldAPIKey), secretID: input.APIKeySecretID,
			unlink: input.APIKeyUnlink, oldPointer: keyPointer,
		},
		secret: fieldPlan{target: linkTarget(id, name, fieldClientSecret), oldPointer: secretPointer},
	}
	if input.APIKey != nil {
		plan.key.own = *input.APIKey != ""
	}
	if input.OAuth != nil {
		plan.secret.secretID = strings.TrimSpace(input.OAuth.ClientSecretSecretID)
		plan.secret.unlink = input.OAuth.ClientSecretUnlink
		plan.secret.own = strings.TrimSpace(input.OAuth.ClientSecret) != ""
	}
	for _, f := range []fieldPlan{plan.key, plan.secret} {
		if f.own && f.secretID != "" || f.unlink && (f.own || f.secretID != "") {
			return nil, ErrLinkAndValue
		}
	}
	if input.APIKey != nil {
		if err := secrets.CheckNotReference(fieldAPIKey, *input.APIKey); err != nil {
			return nil, err
		}
	}
	if input.OAuth != nil {
		if err := secrets.CheckNotReference(fieldClientSecret, input.OAuth.ClientSecret); err != nil {
			return nil, err
		}
	}

	willBeDefault, willBeEnabled := currentDefault, currentEnabled
	if input.IsDefault != nil {
		willBeDefault = *input.IsDefault
	}
	if input.Enabled != nil {
		willBeEnabled = *input.Enabled
	}
	if willBeDefault && !willBeEnabled {
		return nil, fmt.Errorf("%w: default connection must be enabled", ErrInvalidConnection)
	}
	if currentDefault && input.IsDefault != nil && !*input.IsDefault {
		return nil, fmt.Errorf("%w: select another default before clearing this connection", ErrInvalidConnection)
	}
	if input.AuthMethod != nil {
		if _, err := normalizeAuthMethod(*input.AuthMethod); err != nil {
			return nil, err
		}
	}
	if input.IsDefault != nil && *input.IsDefault {
		if _, ok := s.lookupAIAdapter(providerType); !ok {
			return nil, ErrPluginNotLoaded
		}
	}

	if s.vault == nil {
		return plan, nil
	}
	for _, f := range []*fieldPlan{&plan.key, &plan.secret} {
		if f.secretID != "" {
			if err := s.vault.CheckLink(ctx, userID, f.target, f.secretID); err != nil {
				return nil, fmt.Errorf("linking %s: %w", f.target.Field, err)
			}
		}
		// Only a user secret is a link: an adopted system pointer is an own value.
		view, err := s.vault.LinkViewOf(ctx, f.target)
		if err != nil {
			return nil, fmt.Errorf("reading %s link: %w", f.target.Field, err)
		}
		f.linked = view != nil
	}
	return plan, nil
}

// applyPlan performs the link steps of an update once its column writes are
// committed: a link, an explicit unlink, or the reference drop of a link an own
// value replaced (the column write already cleared its pointer).
func (s *Service) applyPlan(ctx context.Context, userID string, plan *updatePlan) (UpdateLinkChanges, error) {
	var changes UpdateLinkChanges
	var err error
	if changes.APIKey, err = s.applyField(ctx, userID, plan.key); err != nil {
		return changes, err
	}
	changes.ClientSecret, err = s.applyField(ctx, userID, plan.secret)
	return changes, err
}

func (s *Service) applyField(ctx context.Context, userID string, f fieldPlan) (LinkChange, error) {
	if s.vault == nil {
		return LinkChange{}, nil
	}
	switch {
	case f.secretID != "":
		if err := s.vault.Link(ctx, userID, f.target, f.secretID); err != nil {
			return LinkChange{}, fmt.Errorf("linking %s: %w", f.target.Field, err)
		}
		return LinkChange{LinkedSecretID: f.secretID}, nil
	case f.unlink && f.linked:
		if err := s.vault.Unlink(ctx, f.target); err != nil {
			return LinkChange{}, fmt.Errorf("unlinking %s: %w", f.target.Field, err)
		}
		return LinkChange{Unlinked: true}, nil
	case f.own && f.linked:
		if err := s.vault.DeleteReference(ctx, f.oldPointer, resourceLinkPrefix+connectionsTable, f.target.RowID, f.target.Field); err != nil {
			return LinkChange{}, fmt.Errorf("dropping the replaced %s link reference: %w", f.target.Field, err)
		}
		return LinkChange{Unlinked: true}, nil
	}
	return LinkChange{}, nil
}

// validateCredentialInput refuses a request naming both an own value and a
// secret for one field.
func validateCredentialInput(value, secretID string) error {
	if value != "" && secretID != "" {
		return ErrLinkAndValue
	}
	return secrets.CheckNotReference("credential", value)
}

// linkErrorStatus maps a link failure onto its i18n code and HTTP status;
// ok is false for any other error.
func linkErrorStatus(err error) (i18n.MsgCode, int, bool) {
	switch {
	case errors.Is(err, secrets.ErrLinkScopeDenied):
		return ErrAIProviderLinkScopeDenied, http.StatusForbidden, true
	case errors.Is(err, secrets.ErrLinkSystemSecret), errors.Is(err, secrets.ErrNotLinkable):
		return ErrAIProviderLinkInvalid, http.StatusBadRequest, true
	case errors.Is(err, ErrLinkAndValue):
		return ErrAIProviderLinkAndValue, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrReferenceText):
		return ErrAIProviderReferenceText, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrLinkedSecretMissing):
		return ErrAIProviderLinkedSecretMissing, http.StatusConflict, true
	case errors.Is(err, secrets.ErrNotFound):
		return ErrAIProviderSecretNotFound, http.StatusNotFound, true
	}
	return "", 0, false
}
