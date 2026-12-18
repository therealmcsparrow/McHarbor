// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package identity

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ErrLinkAndValue means one request carried both an own client secret and a
// vault secret for it; the caller must pick one.
var ErrLinkAndValue = errors.New("a field takes an own value or a secret link, not both")

const (
	providersTable     = "identity_providers"
	fieldClientSecret  = "client_secret"
	resourceLinkPrefix = "link:"
)

// ErrClientSecretRequired means an unlink would leave empty a client secret the
// provider's protocol needs; the same request must carry a value or a secret.
var ErrClientSecretRequired = errors.New("this provider type requires a client secret")

// LinkChange reports what an update did to the client secret's link, for the
// audit trail: the secret now linked, and the one dropped (explicitly, because
// an own value replaced it, or because another secret was linked over it).
type LinkChange struct {
	LinkedSecretID   string
	Unlinked         bool
	UnlinkedSecretID string
	// Config lists the plugin config fields whose link the update changed.
	Config []secrets.ConfigLinkChange
}

// WithAuthorizer gives the service the permission check Link needs; reads and
// own-value writes work without it.
func (s *Service) WithAuthorizer(a secrets.Authorizer) *Service {
	if a != nil && s.db != nil && s.encryption != nil {
		s.vault = secrets.NewService(s.db, s.encryption, a)
	}
	return s
}

func clientSecretTarget(id, name string) secrets.LinkTarget {
	return secrets.LinkTarget{Table: providersTable, RowID: id, Field: fieldClientSecret, RowName: name}
}

// withoutKey returns a copy of m without key, so a caller's map is never edited.
func withoutKey(m map[string]string, key string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if k != key {
			out[k] = v
		}
	}
	return out
}

// attachLink fills a provider's client-secret link view and, while linked,
// drops any copy of the secret the plugin config map kept, so no editor view
// can carry the value a link replaced.
func (s *Service) attachLink(ctx context.Context, p *Provider) error {
	if s.vault == nil {
		return nil
	}
	view, err := s.vault.LinkViewOf(ctx, clientSecretTarget(p.ID, p.Name))
	if err != nil {
		return fmt.Errorf("reading client secret link of provider %s: %w", p.ID, err)
	}
	p.ClientSecretLink = view
	if view != nil {
		delete(p.Config, fieldClientSecret)
	}
	if p.configLinksRaw != "" {
		info, err := s.vault.ConfigLinkInfo(ctx, map[string]string{secrets.ConfigLinksKey: p.configLinksRaw})
		if err != nil {
			return fmt.Errorf("reading config links of provider %s: %w", p.ID, err)
		}
		p.ConfigLinks = info
	}
	return nil
}

// readClientSecret is the one send-out read of the client secret: it follows
// the vault link and fails loudly when the linked secret is gone.
func (s *Service) readClientSecret(ctx context.Context, provider runtimeProvider) (string, error) {
	if s.vault == nil {
		if provider.EncryptedClientSecret == "" {
			return "", nil
		}
		return s.encryption.Decrypt(provider.EncryptedClientSecret)
	}
	return s.vault.ReadCredential(ctx, clientSecretTarget(provider.ID, provider.Name),
		provider.ClientSecretPointer, provider.EncryptedClientSecret)
}

// clientSecretLinked reports whether the client secret points at a user secret,
// as opposed to an own value or an adopted system pointer.
func (s *Service) clientSecretLinked(ctx context.Context, provider runtimeProvider) (bool, error) {
	if s.vault == nil || provider.ClientSecretPointer.String == "" {
		return false, nil
	}
	view, err := s.vault.LinkViewOf(ctx, clientSecretTarget(provider.ID, provider.Name))
	if err != nil {
		return false, fmt.Errorf("reading client secret link of provider %s: %w", provider.ID, err)
	}
	return view != nil, nil
}

// missingLinkedSecretID names the secret a broken client-secret link points at,
// or "" when the link is not broken, for the test report.
func (s *Service) missingLinkedSecretID(ctx context.Context, provider runtimeProvider) string {
	if s.vault == nil {
		return ""
	}
	view, err := s.vault.LinkViewOf(ctx, clientSecretTarget(provider.ID, provider.Name))
	if err != nil || view == nil || !view.Missing {
		return ""
	}
	return view.SecretID
}

// brokenConfigLinks names the plugin config fields whose linked secret is gone,
// as "field (secret id)", for the test report. Ids and field names only, so the
// report never needs the error text.
func (s *Service) brokenConfigLinks(ctx context.Context, provider runtimeProvider) []string {
	if s.vault == nil {
		return nil
	}
	info, err := s.vault.ConfigLinkInfo(ctx, decodeConfig(provider.ConfigJSON))
	if err != nil {
		return nil
	}
	var out []string
	for field, view := range info {
		switch {
		case !view.Missing:
		case field == secrets.ConfigLinksKey:
			out = append(out, "the stored link list (unreadable)")
		case view.SecretID == "":
			out = append(out, field+" (unreadable link)")
		default:
			out = append(out, field+" ("+view.SecretID+")")
		}
	}
	sort.Strings(out)
	return out
}

// checkCreateLink refuses a create that names both a value and a secret, or a
// secret the caller may not link, before the row exists.
func (s *Service) checkCreateLink(ctx context.Context, userID, id, name, secretID string, input CreateProviderInput) error {
	if secretID == "" {
		return nil
	}
	if input.ClientSecret != "" || strings.TrimSpace(input.Config[fieldClientSecret]) != "" {
		return ErrLinkAndValue
	}
	if s.vault == nil {
		return fmt.Errorf("%w: the vault is unavailable", secrets.ErrLinkScopeDenied)
	}
	if err := s.vault.CheckLink(ctx, userID, clientSecretTarget(id, name), secretID); err != nil {
		return fmt.Errorf("linking %s: %w", fieldClientSecret, err)
	}
	return nil
}

// linkNewRow links the client secret of a row Create just inserted. A failure
// unlinks and deletes the row, so no half-created provider stays behind.
func (s *Service) linkNewRow(ctx context.Context, userID, id, name, secretID string) error {
	err := s.vault.Link(ctx, userID, clientSecretTarget(id, name), secretID)
	if err == nil {
		return nil
	}
	if uerr := s.vault.Unlink(ctx, clientSecretTarget(id, name)); uerr != nil {
		slog.Error("unlinking a provider whose link failed", "id", id, "error", uerr)
	}
	if _, derr := s.db.ExecContext(ctx, `DELETE FROM identity_providers WHERE id = ?`, id); derr != nil {
		slog.Error("removing a provider whose link failed", "id", id, "error", derr)
	}
	return fmt.Errorf("linking %s: %w", fieldClientSecret, err)
}

// dropLinkReference removes the link reference of a provider about to be
// deleted, so the secret it pointed at can be deleted afterwards.
func (s *Service) dropLinkReference(ctx context.Context, id string) error {
	if s.vault == nil {
		return nil
	}
	view, err := s.vault.LinkViewOf(ctx, clientSecretTarget(id, ""))
	if errors.Is(err, secrets.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading client secret link before delete: %w", err)
	}
	if view == nil {
		return nil
	}
	if err := s.vault.DeleteReference(ctx, view.SecretID, resourceLinkPrefix+providersTable, id, fieldClientSecret); err != nil {
		return fmt.Errorf("dropping client secret link reference: %w", err)
	}
	return nil
}

// updatePlan is what a request asks of the client secret and what the row
// holds now, worked out before anything is written.
type updatePlan struct {
	target     secrets.LinkTarget
	secretID   string
	unlink     bool
	ownValue   bool
	linked     bool
	oldPointer string
	// configValue is a client_secret typed into the plugin form while the field
	// is linked: with no top-level decision it is an own value that replaces the link.
	configValue string
	// stripConfigCopy is set whenever the top-level fields decide the client
	// secret, so a copy in the plugin config map can neither override nor
	// resurrect it.
	stripConfigCopy bool
}

// writesOwnValue reports whether the update writes the legacy column. An empty
// value on a linked secret means "unchanged", never "blank the link".
func (p *updatePlan) writesOwnValue(input UpdateProviderInput) bool {
	if input.ClientSecret == nil || p.secretID != "" || p.unlink {
		return false
	}
	return *input.ClientSecret != "" || !p.linked
}

// requiresClientSecret reports whether the provider's adapter needs a client
// secret to work: an OIDC redirect flow, or a config field named client_secret
// marked required. An adapter that is not loaded cannot say, so it does not block.
func (s *Service) requiresClientSecret(providerType string) bool {
	_, spec, ok := s.identityAdapter(providerType)
	if !ok {
		return false
	}
	if spec.Capabilities.OIDCRedirect {
		return true
	}
	for _, field := range spec.ConfigSchema {
		if field.Key == fieldClientSecret && field.Required {
			return true
		}
	}
	return false
}

// planUpdate runs every check that can refuse an update, writing nothing.
func (s *Service) planUpdate(ctx context.Context, userID string, existing *Provider, input UpdateProviderInput) (*updatePlan, error) {
	typed := ""
	if input.ClientSecret != nil {
		typed = *input.ClientSecret
	}
	if err := refuseReferenceText(typed, input.Config[fieldClientSecret]); err != nil {
		return nil, err
	}
	plan := &updatePlan{
		target:   clientSecretTarget(existing.ID, existing.Name),
		secretID: strings.TrimSpace(input.ClientSecretSecretID),
		unlink:   input.ClientSecretUnlink,
		ownValue: input.ClientSecret != nil && *input.ClientSecret != "",
		linked:   existing.ClientSecretLink != nil,
	}
	if existing.ClientSecretLink != nil {
		plan.oldPointer = existing.ClientSecretLink.SecretID
	}
	if plan.ownValue && plan.secretID != "" || plan.unlink && (plan.ownValue || plan.secretID != "") {
		return nil, ErrLinkAndValue
	}
	if v := strings.TrimSpace(input.Config[fieldClientSecret]); v != "" && plan.linked && !plan.ownValue && plan.secretID == "" {
		// The editor view hides the key while linked, so a value here was just typed.
		if plan.unlink {
			return nil, ErrLinkAndValue
		}
		plan.configValue = v
		plan.ownValue = true
	}
	if plan.unlink && plan.linked && s.requiresClientSecret(existing.ProviderType) {
		return nil, ErrClientSecretRequired
	}
	plan.stripConfigCopy = plan.secretID != "" || plan.unlink || plan.linked || plan.ownValue

	if plan.secretID != "" {
		if s.vault == nil {
			return nil, fmt.Errorf("%w: the vault is unavailable", secrets.ErrLinkScopeDenied)
		}
		if err := s.vault.CheckLink(ctx, userID, plan.target, plan.secretID); err != nil {
			return nil, fmt.Errorf("linking %s: %w", fieldClientSecret, err)
		}
	}
	return plan, nil
}

// applyPlan performs the link step of an update once its column write is
// committed: a link, an explicit unlink, or the reference drop of a link an own
// value replaced (the column write already cleared its pointer).
func (s *Service) applyPlan(ctx context.Context, userID string, plan *updatePlan) (LinkChange, error) {
	if s.vault == nil {
		return LinkChange{}, nil
	}
	switch {
	case plan.secretID != "":
		if err := s.vault.Link(ctx, userID, plan.target, plan.secretID); err != nil {
			return LinkChange{}, fmt.Errorf("linking %s: %w", fieldClientSecret, err)
		}
		change := LinkChange{LinkedSecretID: plan.secretID}
		if plan.linked && plan.oldPointer != "" && plan.oldPointer != plan.secretID {
			change.Unlinked, change.UnlinkedSecretID = true, plan.oldPointer
		}
		return change, nil
	case plan.unlink && plan.linked:
		if err := s.vault.Unlink(ctx, plan.target); err != nil {
			return LinkChange{}, fmt.Errorf("unlinking %s: %w", fieldClientSecret, err)
		}
		return LinkChange{Unlinked: true, UnlinkedSecretID: plan.oldPointer}, nil
	case plan.ownValue && plan.linked:
		if err := s.vault.DeleteReference(ctx, plan.oldPointer, resourceLinkPrefix+providersTable, plan.target.RowID, fieldClientSecret); err != nil {
			return LinkChange{}, fmt.Errorf("dropping the replaced %s link reference: %w", fieldClientSecret, err)
		}
		return LinkChange{Unlinked: true, UnlinkedSecretID: plan.oldPointer}, nil
	}
	return LinkChange{}, nil
}

// configReferenceLink returns the id of the secret an exact `${secret:NAME}` in
// the plugin form's client_secret names, or "" when there is nothing to convert:
// the request typed or linked a client secret itself, the config holds no
// reference, or the reference is the stored value the save did not change. A typed
// top-level reference stays refused by refuseReferenceText.
func (s *Service) configReferenceLink(
	ctx context.Context, userID, typed, linkID string, cfg, stored map[string]string,
) (string, error) {
	name, ok := secrets.ReferenceName(cfg[fieldClientSecret])
	if !ok || typed != "" || strings.TrimSpace(linkID) != "" ||
		strings.TrimSpace(cfg[fieldClientSecret]) == strings.TrimSpace(stored[fieldClientSecret]) {
		return "", nil
	}
	if s.vault == nil {
		return "", fmt.Errorf("linking %s: %w", fieldClientSecret, secrets.ErrNotLinkable)
	}
	id, err := s.vault.ResolveReferenceName(ctx, userID, name)
	if err != nil {
		return "", fmt.Errorf("linking %s: %w", fieldClientSecret, err)
	}
	return id, nil
}

// refuseReferenceText refuses `${secret:NAME}` text as the client secret, whether
// it arrives in the typed field or through the plugin form's config copy, which
// is mirrored into the column. Stored, it would be a literal value that a later
// boot could mistake for a link.
func refuseReferenceText(typed, configCopy string) error {
	if err := secrets.CheckNotReference(fieldClientSecret, typed); err != nil {
		return err
	}
	return secrets.CheckNotReference(fieldClientSecret, configCopy)
}

// linkErrorStatus maps a link failure onto its i18n code and HTTP status;
// ok is false for any other error.
func linkErrorStatus(err error) (i18n.MsgCode, int, bool) {
	switch {
	case errors.Is(err, secrets.ErrLinkScopeDenied):
		return ErrIdentityLinkScopeDenied, http.StatusForbidden, true
	case errors.Is(err, secrets.ErrLinkSystemSecret), errors.Is(err, secrets.ErrNotLinkable):
		return ErrIdentityLinkInvalid, http.StatusBadRequest, true
	case errors.Is(err, ErrLinkAndValue), errors.Is(err, secrets.ErrConfigLinkConflict):
		return ErrIdentityLinkAndValue, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrReferenceText):
		return ErrIdentityReferenceText, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrConfigLinkUnresolved):
		return ErrIdentityLinkUnresolved, http.StatusBadRequest, true
	case errors.Is(err, ErrClientSecretRequired):
		return i18n.ErrIdentitySecretRequired, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrLinkedSecretMissing):
		return ErrIdentityLinkedSecretMissing, http.StatusConflict, true
	case errors.Is(err, secrets.ErrNotFound):
		return ErrIdentitySecretNotFound, http.StatusNotFound, true
	case errors.Is(err, ErrConfigUndecryptable):
		return ErrIdentityConfigUndecryptable, http.StatusConflict, true
	}
	return "", 0, false
}
