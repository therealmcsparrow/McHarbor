// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package git

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// ErrLinkAndValue means one request carried both an own value and a vault
// secret for the same field, or a secret together with an unlink; the caller
// must pick one.
var ErrLinkAndValue = errors.New("a field takes an own value or a secret link, not both")

// ErrUnlinkNeedsValue means an unlink would leave a credential empty on a
// repository whose auth type needs one.
var ErrUnlinkNeedsValue = errors.New("unlinking would leave the repository without a credential; send a new value or secret with it")

// ErrSidecarNeedsSSH means the API token or key passphrase was linked on a
// repository that is not an SSH-key repository, where neither is stored.
var ErrSidecarNeedsSSH = errors.New("the API token and key passphrase exist only beside an SSH key")

const (
	reposTable      = "git_repos"
	fieldCredential = "credential_ref" //nolint:gosec // G101: a column name, not a credential
	fieldAPIToken   = "api_token"      //nolint:gosec // G101: a column name, not a credential
	fieldPassphrase = "ssh_passphrase"
	linkResource    = "link:" + reposTable
)

// LinkChange reports what an update did to one field's link, for the audit
// trail: the secret now linked, and whether a link was dropped (explicitly or
// because an own value replaced it).
type LinkChange struct {
	LinkedSecretID string
	Unlinked       bool
}

// LinkChanges is the LinkChange of each linkable field of a repository.
type LinkChanges struct {
	Credential, APIToken, Passphrase LinkChange
}

// WithAuthorizer gives the service the permission check Link needs; reads and
// own-value writes work without it.
func (s *Service) WithAuthorizer(a secrets.Authorizer) *Service {
	if a != nil && s.db != nil && s.enc != nil {
		s.vault = secrets.NewService(s.db, s.enc, a)
	}
	return s
}

// repoPointers are the three vault pointer columns of one repository row.
type repoPointers struct{ credential, apiToken, passphrase string }

func linkTarget(id, name, field string) secrets.LinkTarget {
	return secrets.LinkTarget{Table: reposTable, RowID: id, Field: field, RowName: name}
}

// linkView resolves one field's link for a response. A vanished secret yields
// a missing marker rather than failing the whole response.
func (s *Service) linkView(ctx context.Context, id, name, field, pointer string) (*secrets.LinkView, error) {
	if s.vault == nil || pointer == "" {
		return nil, nil
	}
	view, err := s.vault.LinkViewOf(ctx, linkTarget(id, name, field))
	if err != nil {
		return nil, fmt.Errorf("reading %s link of repository %s: %w", field, id, err)
	}
	return view, nil
}

// attachLinks fills the link views of one repository from its recorded pointers.
func (s *Service) attachLinks(ctx context.Context, repo *Repo, p repoPointers) error {
	var err error
	if repo.CredentialRefLink, err = s.linkView(ctx, repo.ID, repo.Name, fieldCredential, p.credential); err != nil {
		return err
	}
	if repo.APITokenLink, err = s.linkView(ctx, repo.ID, repo.Name, fieldAPIToken, p.apiToken); err != nil {
		return err
	}
	if repo.SSHPassphraseLink, err = s.linkView(ctx, repo.ID, repo.Name, fieldPassphrase, p.passphrase); err != nil {
		return err
	}
	// A linked secret is a stored one even though the legacy column is empty.
	repo.APITokenSet = repo.APITokenSet || repo.APITokenLink != nil
	repo.SSHPassphraseSet = repo.SSHPassphraseSet || repo.SSHPassphraseLink != nil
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

// fieldPlan is one linkable field's part of a request: what it asks for and
// what the row holds now.
type fieldPlan struct {
	target     secrets.LinkTarget
	secretID   string
	unlink     bool
	own        bool
	linked     bool
	wrote      bool
	oldPointer string
}

// linkPlan is the checked link work of one create or update.
type linkPlan struct{ credential, apiToken, passphrase fieldPlan }

func (p *linkPlan) fields() []*fieldPlan {
	return []*fieldPlan{&p.credential, &p.apiToken, &p.passphrase}
}

// planLinks runs every check that can refuse the link side of a request,
// writing nothing: the request is coherent, the auth type takes the fields, and
// each secret passes Link's own checks. An existing repository's current links
// are read so an own value or unlink knows what it replaces.
func (s *Service) planLinks(
	ctx context.Context, userID, id, name, authType string, p repoPointers,
	want planRequest,
) (*linkPlan, error) {
	plan := &linkPlan{
		credential: fieldPlan{target: linkTarget(id, name, fieldCredential), secretID: want.credSecretID, unlink: want.credUnlink, own: want.credOwn, oldPointer: p.credential},
		apiToken:   fieldPlan{target: linkTarget(id, name, fieldAPIToken), secretID: want.tokenSecretID, unlink: want.tokenUnlink, own: want.tokenOwn, oldPointer: p.apiToken},
		passphrase: fieldPlan{target: linkTarget(id, name, fieldPassphrase), secretID: want.passSecretID, unlink: want.passUnlink, own: want.passOwn, oldPointer: p.passphrase},
	}
	for _, f := range plan.fields() {
		if f.secretID != "" && (f.own || f.unlink) {
			return nil, ErrLinkAndValue
		}
	}
	if authType != "ssh_key" && (plan.apiToken.secretID != "" || plan.passphrase.secretID != "") {
		return nil, ErrSidecarNeedsSSH
	}
	if s.vault == nil {
		for _, f := range plan.fields() {
			if f.secretID != "" {
				return nil, secrets.ErrNotLinkable
			}
		}
		return plan, nil
	}
	for _, f := range plan.fields() {
		if f.secretID != "" {
			if err := s.vault.CheckLink(ctx, userID, f.target, f.secretID); err != nil {
				return nil, fmt.Errorf("linking %s: %w", f.target.Field, err)
			}
		}
		if f.target.RowID == "" {
			continue
		}
		// Only a user secret is a link: an adopted system pointer is an own value.
		view, err := s.vault.LinkViewOf(ctx, f.target)
		if err != nil {
			return nil, fmt.Errorf("reading %s link: %w", f.target.Field, err)
		}
		f.linked = view != nil
	}
	if c := plan.credential; c.unlink && c.linked && !c.own && authType != "none" {
		return nil, ErrUnlinkNeedsValue
	}
	return plan, nil
}

// planRequest is the link-relevant part of a create or update body.
type planRequest struct {
	credSecretID, tokenSecretID, passSecretID string
	credUnlink, tokenUnlink, passUnlink       bool
	credOwn, tokenOwn, passOwn                bool
}

// applyPlan performs the link steps once the column writes are committed: a
// link, an explicit unlink, or the reference drop of a link an own value (or an
// auth type that discards the field) replaced, whose pointer the write cleared.
func (s *Service) applyPlan(ctx context.Context, userID string, plan *linkPlan) (LinkChanges, error) {
	var out LinkChanges
	var err error
	if out.Credential, err = s.applyField(ctx, userID, plan.credential); err != nil {
		return out, err
	}
	if out.APIToken, err = s.applyField(ctx, userID, plan.apiToken); err != nil {
		return out, err
	}
	out.Passphrase, err = s.applyField(ctx, userID, plan.passphrase)
	return out, err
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
	case f.wrote && f.linked:
		if err := s.vault.DeleteReference(ctx, f.oldPointer, linkResource, f.target.RowID, f.target.Field); err != nil {
			return LinkChange{}, fmt.Errorf("dropping the replaced %s link reference: %w", f.target.Field, err)
		}
		return LinkChange{Unlinked: true}, nil
	case f.unlink && f.linked:
		if err := s.vault.Unlink(ctx, f.target); err != nil {
			return LinkChange{}, fmt.Errorf("unlinking %s: %w", f.target.Field, err)
		}
		return LinkChange{Unlinked: true}, nil
	}
	return LinkChange{}, nil
}

// linkedValue reads the secret a request is about to link, so a key can be
// checked against it before anything is written. planLinks has already run
// CheckLink, so the caller's right to use the secret is settled.
func (s *Service) linkedValue(ctx context.Context, f fieldPlan) (string, error) {
	if s.vault == nil {
		return "", secrets.ErrNotLinkable
	}
	return s.vault.ReadCredential(ctx, f.target, sql.NullString{String: f.secretID, Valid: true}, "")
}

// linkNewRow links the credential fields of a row CreateRepo just inserted.
// Any failure unlinks what was linked and deletes the row, so no half-created
// repository stays behind.
func (s *Service) linkNewRow(ctx context.Context, userID string, plan *linkPlan) (LinkChanges, error) {
	changes, err := s.applyPlan(ctx, userID, plan)
	if err == nil {
		return changes, nil
	}
	id := plan.credential.target.RowID
	for _, f := range plan.fields() {
		if uerr := s.vault.Unlink(ctx, f.target); uerr != nil {
			slog.Error("unlinking a repository whose link failed", "id", id, "field", f.target.Field, "error", uerr)
		}
	}
	if _, derr := s.db.ExecContext(ctx, `DELETE FROM git_repos WHERE id = ?`, id); derr != nil {
		slog.Error("removing a repository whose link failed", "id", id, "error", derr)
	}
	return LinkChanges{}, err
}

// dropLinkReferences removes the link reference rows of a repository before it
// is deleted, so a failure leaves a row the operator can delete again.
func (s *Service) dropLinkReferences(ctx context.Context, id string, p repoPointers) error {
	if s.vault == nil {
		return nil
	}
	for field, pointer := range map[string]string{fieldCredential: p.credential, fieldAPIToken: p.apiToken, fieldPassphrase: p.passphrase} {
		if pointer == "" {
			continue
		}
		if err := s.vault.DeleteReference(ctx, pointer, linkResource, id, field); err != nil {
			return fmt.Errorf("removing %s link reference of repository %s: %w", field, id, err)
		}
	}
	return nil
}

// trimmedID normalises a secret id from a request body.
func trimmedID(id string) string { return strings.TrimSpace(id) }

// refuseReferenceText refuses `${secret:NAME}` text typed as the credential, API
// token or key passphrase: it would be stored as a literal value.
func refuseReferenceText(credential, apiToken, passphrase string) error {
	for field, value := range map[string]string{fieldCredential: credential, fieldAPIToken: apiToken, fieldPassphrase: passphrase} {
		if err := secrets.CheckNotReference(field, value); err != nil {
			return err
		}
	}
	return nil
}

func valueOf(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// linkErrorStatus maps a link failure onto its i18n code and HTTP status;
// ok is false for any other error.
func linkErrorStatus(err error) (i18n.MsgCode, int, bool) {
	switch {
	case errors.Is(err, secrets.ErrLinkScopeDenied):
		return ErrGitLinkScopeDenied, http.StatusForbidden, true
	case errors.Is(err, secrets.ErrLinkSystemSecret), errors.Is(err, secrets.ErrNotLinkable), errors.Is(err, ErrSidecarNeedsSSH):
		return ErrGitLinkInvalid, http.StatusBadRequest, true
	case errors.Is(err, ErrLinkAndValue):
		return ErrGitLinkAndValue, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrReferenceText):
		return ErrGitReferenceText, http.StatusBadRequest, true
	case errors.Is(err, ErrUnlinkNeedsValue):
		return ErrGitUnlinkNeedsValue, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrLinkedSecretMissing):
		return ErrGitLinkedSecretMissing, http.StatusConflict, true
	case errors.Is(err, secrets.ErrNotFound):
		return ErrGitSecretNotFound, http.StatusNotFound, true
	}
	return "", 0, false
}
