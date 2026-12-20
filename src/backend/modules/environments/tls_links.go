// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ErrTLSLinkAndValue means one request gave a TLS field more than one of an own value,
// a vault secret and an unlink; the caller must pick one.
var ErrTLSLinkAndValue = errors.New("a TLS field takes an own value, a secret link or an unlink, not two")

// tlsLinkResourceType is the resource_type of an environment's link reference rows.
const tlsLinkResourceType = "link:environments"

// tlsEdit is what one update asks of one TLS field: column is the catalogue's ValueColumn.
type tlsEdit struct {
	column   string
	value    *string
	secretID string
	unlink   bool
}

// tlsEdits lists the three linkable TLS fields of req, in a fixed order.
func tlsEdits(req *UpdateRequest) []*tlsEdit {
	return []*tlsEdit{
		{column: "tls_ca", value: req.TLSCa, secretID: req.TLSCaSecretID, unlink: req.TLSCaUnlink},
		{column: "tls_cert", value: req.TLSCert, secretID: req.TLSCertSecretID, unlink: req.TLSCertUnlink},
		{column: "tls_key", value: req.TLSKey, secretID: req.TLSKeySecretID, unlink: req.TLSKeyUnlink},
	}
}

// TLSLinkChange is what an update did to the TLS links, by column, for the audit trail.
type TLSLinkChange struct {
	// Linked maps a column to the secret it now links.
	Linked map[string]string
	// Unlinked lists the columns whose link was dropped, explicitly or by an own value.
	Unlinked []string
}

// WithAuthorizer gives the service the vault the TLS links need; reads work without it,
// but then no response carries a link view and a link request is refused.
func (s *Service) WithAuthorizer(a secrets.Authorizer) *Service {
	if a != nil && s.db != nil && s.enc != nil {
		s.vault = secrets.NewService(s.db, s.enc, a)
	}
	return s
}

func tlsTarget(id, name, column string) secrets.LinkTarget {
	return secrets.LinkTarget{Table: "environments", RowID: id, Field: column, RowName: name, EnvironmentID: id}
}

// attachTLSLinks fills the three link views of env from the vault. A broken link reads as
// a Missing view, so one deleted secret never fails a list.
func (s *Service) attachTLSLinks(ctx context.Context, env *Environment) error {
	if s.vault == nil || env == nil {
		return nil
	}
	slots := map[string]**secrets.LinkView{"tls_ca": &env.TLSCaLink, "tls_cert": &env.TLSCertLink, "tls_key": &env.TLSKeyLink}
	for _, column := range []string{"tls_ca", "tls_cert", "tls_key"} {
		view, err := s.vault.LinkViewOf(ctx, tlsTarget(env.ID, env.Name, column))
		if err != nil {
			return fmt.Errorf("reading %s link of environment %s: %w", column, env.ID, err)
		}
		*slots[column] = view
	}
	return nil
}

// validateTLSEdits refuses a field asked for two things at once, and reference text typed
// as a value, before anything is read or written.
func validateTLSEdits(edits []*tlsEdit) error {
	for _, e := range edits {
		typed := e.value != nil && *e.value != ""
		if (typed && e.secretID != "") || (e.unlink && (typed || e.secretID != "")) {
			return fmt.Errorf("%w: %s", ErrTLSLinkAndValue, e.column)
		}
		if typed {
			if err := secrets.CheckNotReference(e.column, *e.value); err != nil {
				return err
			}
		}
	}
	return nil
}

// UpdateAs modifies an environment for userID and applies its TLS links. Every link is
// checked before anything is written, then the links are written first, the row second,
// and the dropped links last, so a request that fails early keeps the links it had. The
// change comes back beside an error too, so the caller can audit a link that committed.
func (s *Service) UpdateAs(ctx context.Context, userID, id string, req UpdateRequest) (*Environment, TLSLinkChange, error) {
	change := TLSLinkChange{Linked: map[string]string{}}
	edits := tlsEdits(&req)
	if err := validateTLSEdits(edits); err != nil {
		return nil, change, err
	}
	existing, err := s.ByID(ctx, id)
	if err != nil || existing == nil {
		return existing, change, err
	}

	for _, e := range edits {
		if e.secretID == "" {
			continue
		}
		if s.vault == nil {
			return nil, change, fmt.Errorf("%w: no authorizer", secrets.ErrLinkScopeDenied)
		}
		if err := s.vault.CheckLink(ctx, userID, tlsTarget(id, existing.Name, e.column), e.secretID); err != nil {
			return nil, change, fmt.Errorf("checking %s link: %w", e.column, err)
		}
	}
	current := map[string]*secrets.LinkView{"tls_ca": existing.TLSCaLink, "tls_cert": existing.TLSCertLink, "tls_key": existing.TLSKeyLink}

	for _, e := range edits {
		if e.secretID == "" {
			continue
		}
		if err := s.vault.Link(ctx, userID, tlsTarget(id, existing.Name, e.column), e.secretID); err != nil {
			return nil, change, fmt.Errorf("linking %s: %w", e.column, err)
		}
		change.Linked[e.column] = e.secretID
	}

	// An empty value never overwrites a linked field, and a field being linked or unlinked
	// takes no value: the row write must keep the pointer the link steps own.
	clearValue := func(column string) {
		switch column {
		case "tls_ca":
			req.TLSCa = nil
		case "tls_cert":
			req.TLSCert = nil
		case "tls_key":
			req.TLSKey = nil
		}
	}
	for _, e := range edits {
		empty := e.value != nil && *e.value == ""
		if e.secretID != "" || e.unlink || (empty && current[e.column] != nil) {
			clearValue(e.column)
		}
	}

	env, err := s.updateRow(ctx, id, req)
	if err != nil {
		return nil, change, err
	}

	for _, e := range edits {
		was := current[e.column]
		if was == nil || e.secretID != "" {
			continue
		}
		switch {
		case e.value != nil && *e.value != "":
			// updateRow cleared the pointer with the new own value; only the reference is left.
			if err := s.vault.DeleteReference(ctx, was.SecretID, tlsLinkResourceType, id, e.column); err != nil {
				return nil, change, fmt.Errorf("dropping the replaced %s link reference: %w", e.column, err)
			}
			change.Unlinked = append(change.Unlinked, e.column)
		case e.unlink:
			if err := s.vault.Unlink(ctx, tlsTarget(id, existing.Name, e.column)); err != nil {
				return nil, change, fmt.Errorf("unlinking %s: %w", e.column, err)
			}
			change.Unlinked = append(change.Unlinked, e.column)
		}
	}
	if len(change.Unlinked) > 0 {
		// Reread, so the response shows the link the last step dropped.
		env, err = s.ByID(ctx, id)
	}
	return env, change, err
}

// tlsLinkErrorStatus maps a TLS link failure onto its i18n code and HTTP status; ok is
// false for any other error.
func tlsLinkErrorStatus(err error) (i18n.MsgCode, int, bool) {
	switch {
	case errors.Is(err, secrets.ErrLinkScopeDenied):
		return ErrEnvTLSLinkScopeDenied, http.StatusForbidden, true
	case errors.Is(err, secrets.ErrLinkSystemSecret), errors.Is(err, secrets.ErrNotLinkable):
		return ErrEnvTLSLinkInvalid, http.StatusBadRequest, true
	case errors.Is(err, ErrTLSLinkAndValue):
		return ErrEnvTLSLinkAndValue, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrReferenceText):
		return ErrEnvTLSReferenceText, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrLinkedSecretMissing):
		return ErrEnvTLSLinkedSecretMissing, http.StatusConflict, true
	case errors.Is(err, secrets.ErrNotFound):
		return ErrEnvTLSSecretNotFound, http.StatusNotFound, true
	}
	return "", 0, false
}

// respondTLSLinkError answers a TLS link failure with its i18n code and reports whether it
// was one; a 403 carries no cause, every other status does.
func (h *Handler) respondTLSLinkError(w http.ResponseWriter, r *http.Request, err error) bool {
	code, status, ok := tlsLinkErrorStatus(err)
	if !ok {
		return false
	}
	h.app.Logger.Warn("environment TLS link refused", "error", err)
	switch status {
	case http.StatusForbidden:
		response.ForbiddenCode(w, r, code)
	case http.StatusBadRequest:
		response.BadRequestCause(w, r, code, err)
	case http.StatusNotFound:
		response.NotFoundCause(w, r, code, err)
	default:
		response.ConflictCause(w, r, code, err)
	}
	return true
}

// auditTLSLinkChange records each TLS link and unlink an update made, by field and secret id.
func (h *Handler) auditTLSLinkChange(r *http.Request, env *Environment, change TLSLinkChange) {
	if env == nil {
		return
	}
	for _, column := range []string{"tls_ca", "tls_cert", "tls_key"} {
		if secretID, ok := change.Linked[column]; ok {
			h.auditTLSLink(r, "link_environment_tls", env, "field="+column+" secret="+secretID)
		}
	}
	for _, column := range change.Unlinked {
		h.auditTLSLink(r, "unlink_environment_tls", env, "field="+column)
	}
}

func (h *Handler) auditTLSLink(r *http.Request, action string, env *Environment, details string) {
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     action,
		EntityType: "environment",
		EntityID:   env.ID,
		EntityName: env.Name,
		Details:    details,
	})
}
