// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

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

const (
	locationsTable = "storage_locations"
	linkResource   = "link:" + locationsTable
)

// credField describes one linkable credential: its column and vault pointer
// column, and how to reach it in the request and response structs.
type credField struct {
	column      string
	pointer     string
	secretID    func(*CredentialLinks) *string
	unlink      func(*CredentialLinks) *bool
	view        func(*StorageLocation) **secrets.LinkView
	createValue func(*CreateStorageLocationInput) *string
	updateValue func(*UpdateStorageLocationInput) **string
}

// credFields is the nine operator-typed credentials; the OAuth token columns
// beside them are machine-rotated and deliberately absent.
var credFields = []credField{
	{"password", "password_secret_id",
		func(l *CredentialLinks) *string { return &l.PasswordSecretID }, func(l *CredentialLinks) *bool { return &l.PasswordUnlink },
		func(s *StorageLocation) **secrets.LinkView { return &s.PasswordLink },
		func(i *CreateStorageLocationInput) *string { return &i.Password }, func(i *UpdateStorageLocationInput) **string { return &i.Password }},
	{"private_key", "private_key_secret_id",
		func(l *CredentialLinks) *string { return &l.PrivateKeySecretID }, func(l *CredentialLinks) *bool { return &l.PrivateKeyUnlink },
		func(s *StorageLocation) **secrets.LinkView { return &s.PrivateKeyLink },
		func(i *CreateStorageLocationInput) *string { return &i.PrivateKey }, func(i *UpdateStorageLocationInput) **string { return &i.PrivateKey }},
	{"passphrase", "passphrase_secret_id",
		func(l *CredentialLinks) *string { return &l.PassphraseSecretID }, func(l *CredentialLinks) *bool { return &l.PassphraseUnlink },
		func(s *StorageLocation) **secrets.LinkView { return &s.PassphraseLink },
		func(i *CreateStorageLocationInput) *string { return &i.Passphrase }, func(i *UpdateStorageLocationInput) **string { return &i.Passphrase }},
	{"ca_certificate", "ca_certificate_secret_id",
		func(l *CredentialLinks) *string { return &l.CACertificateSecretID }, func(l *CredentialLinks) *bool { return &l.CACertificateUnlink },
		func(s *StorageLocation) **secrets.LinkView { return &s.CACertificateLink },
		func(i *CreateStorageLocationInput) *string { return &i.CACertificate }, func(i *UpdateStorageLocationInput) **string { return &i.CACertificate }},
	{"client_certificate", "client_certificate_secret_id",
		func(l *CredentialLinks) *string { return &l.ClientCertSecretID }, func(l *CredentialLinks) *bool { return &l.ClientCertUnlink },
		func(s *StorageLocation) **secrets.LinkView { return &s.ClientCertLink },
		func(i *CreateStorageLocationInput) *string { return &i.ClientCert }, func(i *UpdateStorageLocationInput) **string { return &i.ClientCert }},
	{"client_key", "client_key_secret_id",
		func(l *CredentialLinks) *string { return &l.ClientKeySecretID }, func(l *CredentialLinks) *bool { return &l.ClientKeyUnlink },
		func(s *StorageLocation) **secrets.LinkView { return &s.ClientKeyLink },
		func(i *CreateStorageLocationInput) *string { return &i.ClientKey }, func(i *UpdateStorageLocationInput) **string { return &i.ClientKey }},
	{"access_key_id", "access_key_id_secret_id",
		func(l *CredentialLinks) *string { return &l.AccessKeyIDSecretID }, func(l *CredentialLinks) *bool { return &l.AccessKeyIDUnlink },
		func(s *StorageLocation) **secrets.LinkView { return &s.AccessKeyIDLink },
		func(i *CreateStorageLocationInput) *string { return &i.AccessKeyID }, func(i *UpdateStorageLocationInput) **string { return &i.AccessKeyID }},
	{"secret_access_key", "secret_access_key_secret_id",
		func(l *CredentialLinks) *string { return &l.SecretAccessKeySecretID }, func(l *CredentialLinks) *bool { return &l.SecretAccessKeyUnlink },
		func(s *StorageLocation) **secrets.LinkView { return &s.SecretAccessKeyLink },
		func(i *CreateStorageLocationInput) *string { return &i.SecretAccessKey }, func(i *UpdateStorageLocationInput) **string { return &i.SecretAccessKey }},
	{"client_secret", "client_secret_secret_id",
		func(l *CredentialLinks) *string { return &l.ClientSecretSecretID }, func(l *CredentialLinks) *bool { return &l.ClientSecretUnlink },
		func(s *StorageLocation) **secrets.LinkView { return &s.ClientSecretLink },
		func(i *CreateStorageLocationInput) *string { return &i.ClientSecret }, func(i *UpdateStorageLocationInput) **string { return &i.ClientSecret }},
}

// pointerSelect lists the nine pointer columns in credFields order.
var pointerSelect = func() string {
	cols := make([]string, len(credFields))
	for i, f := range credFields {
		cols[i] = "COALESCE(" + f.pointer + ", '')"
	}
	return strings.Join(cols, ", ")
}()

// pointersQuery reads one location's pointer columns.
var pointersQuery = "SELECT " + pointerSelect + " FROM storage_locations WHERE id = ?" // SQL identifier: columns come from the compiled-in credFields table

// LinkChange reports what an update did to one field's link, for the audit
// trail: the secret now linked, and whether a link was dropped (explicitly or
// because an own value replaced it).
type LinkChange struct {
	LinkedSecretID string
	Unlinked       bool
}

// LinkChanges is the LinkChange of each linkable column that changed.
type LinkChanges map[string]LinkChange

// WithAuthorizer gives the service the permission check Link needs; reads and
// own-value writes work without it.
func (s *Service) WithAuthorizer(a secrets.Authorizer) *Service {
	if a != nil && s.db != nil && s.enc != nil {
		s.vault = secrets.NewService(s.db, s.enc, a)
	}
	return s
}

func linkTarget(id, name, column string) secrets.LinkTarget {
	return secrets.LinkTarget{Table: locationsTable, RowID: id, Field: column, RowName: name}
}

// pointers maps each linkable column to its vault pointer ("" when none).
type pointers map[string]string

func scanPointers(scan func(dest ...any) error, lead ...any) (pointers, error) {
	vals := make([]string, len(credFields))
	dest := append([]any{}, lead...)
	for i := range vals {
		dest = append(dest, &vals[i])
	}
	if err := scan(dest...); err != nil {
		return nil, err
	}
	out := make(pointers, len(credFields))
	for i, f := range credFields {
		out[f.column] = vals[i]
	}
	return out, nil
}

// pointersOf reads the nine vault pointer columns of one location.
func (s *Service) pointersOf(ctx context.Context, id string) (pointers, error) {
	row := s.db.QueryRowContext(ctx, pointersQuery, id)
	p, err := scanPointers(row.Scan)
	if err != nil {
		return nil, fmt.Errorf("reading storage location pointers: %w", err)
	}
	return p, nil
}

// attachLinks fills the link views of one location from its recorded pointers.
// A vanished secret yields a missing marker rather than failing the response.
func (s *Service) attachLinks(ctx context.Context, loc *StorageLocation, p pointers) error {
	if s.vault == nil {
		return nil
	}
	for _, f := range credFields {
		if p[f.column] == "" {
			continue
		}
		view, err := s.vault.LinkViewOf(ctx, linkTarget(loc.ID, loc.Name, f.column))
		if err != nil {
			return fmt.Errorf("reading %s link of storage location %s: %w", f.column, loc.ID, err)
		}
		*f.view(loc) = view
	}
	return nil
}

// readCredential is the one send-out read of a linkable column: it follows the
// vault link and fails loudly when the linked secret is gone.
func (s *Service) readCredential(ctx context.Context, id, name, column string, pointer sql.NullString, legacy string) (string, error) {
	if s.vault == nil {
		if legacy == "" {
			return "", nil
		}
		return s.enc.Decrypt(legacy)
	}
	return s.vault.ReadCredential(ctx, linkTarget(id, name, column), pointer, legacy)
}

// linkedColumn reports whether key names a credential column that loc links to a
// vault secret, so a config-blob key of that name must never override it.
func linkedColumn(loc *StorageLocation, key string) bool {
	for _, f := range credFields {
		if f.column == key {
			return *f.view(loc) != nil
		}
	}
	return false
}

// isUserLink reports whether the column holds a link to a user secret, as
// opposed to an own value or an adopted system pointer.
func (s *Service) isUserLink(ctx context.Context, id, name, column string, pointer sql.NullString) (bool, error) {
	if s.vault == nil || pointer.String == "" {
		return false, nil
	}
	view, err := s.vault.LinkViewOf(ctx, linkTarget(id, name, column))
	if err != nil {
		return false, fmt.Errorf("reading %s link: %w", column, err)
	}
	return view != nil, nil
}

// fieldRequest is what one request asks of one credential.
type fieldRequest struct {
	secretID string
	unlink   bool
	own      bool
}

// fieldPlan is one linkable field's part of a request: what it asks for and
// what the row holds now.
type fieldPlan struct {
	field      credField
	target     secrets.LinkTarget
	req        fieldRequest
	linked     bool
	wrote      bool
	oldPointer string
}

// linkPlan is the checked link work of one create or update.
type linkPlan []*fieldPlan

func (p linkPlan) byColumn(column string) *fieldPlan {
	for _, f := range p {
		if f.field.column == column {
			return f
		}
	}
	return nil
}

func (p linkPlan) setRowID(id string) {
	for _, f := range p {
		f.target.RowID = id
	}
}

// planLinks runs every check that can refuse the link side of a request,
// writing nothing: the request is coherent and each secret passes Link's own
// checks. An existing row's current links are read so an own value or unlink
// knows what it replaces.
func (s *Service) planLinks(ctx context.Context, userID, id, name string, ptrs pointers, reqs map[string]fieldRequest) (linkPlan, error) {
	plan := make(linkPlan, 0, len(credFields))
	for _, f := range credFields {
		r := reqs[f.column]
		if r.secretID != "" && (r.own || r.unlink) {
			return nil, ErrLinkAndValue
		}
		plan = append(plan, &fieldPlan{field: f, target: linkTarget(id, name, f.column), req: r, oldPointer: ptrs[f.column]})
	}
	for _, f := range plan {
		if s.vault == nil {
			if f.req.secretID != "" {
				return nil, secrets.ErrNotLinkable
			}
			continue
		}
		if f.req.secretID != "" {
			if err := s.vault.CheckLink(ctx, userID, f.target, f.req.secretID); err != nil {
				return nil, fmt.Errorf("linking %s: %w", f.field.column, err)
			}
		}
		if id == "" || f.oldPointer == "" {
			continue
		}
		// Only a user secret is a link: an adopted system pointer is an own value.
		view, err := s.vault.LinkViewOf(ctx, f.target)
		if err != nil {
			return nil, fmt.Errorf("reading %s link: %w", f.field.column, err)
		}
		f.linked = view != nil
	}
	return plan, nil
}

// linkedAfter lists the columns that will hold a link to a user secret once the
// request is applied: newly linked, or already linked and neither replaced by an
// own value nor unlinked.
func (p linkPlan) linkedAfter() map[string]bool {
	out := map[string]bool{}
	for _, f := range p {
		if f.req.secretID != "" || (f.linked && !f.req.own && !f.req.unlink) {
			out[f.field.column] = true
		}
	}
	return out
}

// dropLinkedKeys removes the keys of linked columns from a plugin config map and
// reports whether it removed any: the vault value must be the only copy, or a
// stale one in the blob would override it and a form save would mirror it back.
func dropLinkedKeys(cfg map[string]string, linked map[string]bool) bool {
	changed := false
	for col := range linked {
		if _, ok := cfg[col]; ok {
			delete(cfg, col)
			changed = true
		}
	}
	return changed
}

// rowReader is the read half of a transaction, so the config blob can be read
// inside the update that rewrites it.
type rowReader interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// storedConfigWithout decodes a location's stored config blob through q and
// strips the keys of linked columns; changed is false when the blob needs no
// rewrite. Update passes its own transaction, so a concurrent config save cannot
// be overwritten with a copy read before it.
func (s *Service) storedConfigWithout(ctx context.Context, q rowReader, id string, linked map[string]bool) (cfg map[string]string, changed bool, err error) {
	if len(linked) == 0 {
		return nil, false, nil
	}
	var raw sql.NullString
	if err := q.QueryRowContext(ctx, "SELECT config FROM storage_locations WHERE id = ?", id).Scan(&raw); err != nil {
		return nil, false, fmt.Errorf("reading storage location config: %w", err)
	}
	cfg, err = DecodeConfig(s.enc, raw.String)
	if err != nil {
		return nil, false, err
	}
	return cfg, dropLinkedKeys(cfg, linked), nil
}

// applyPlan performs the link steps once the column writes are committed: a
// link, an explicit unlink, or the reference drop of a link an own value
// replaced, whose pointer the write cleared.
func (s *Service) applyPlan(ctx context.Context, userID string, plan linkPlan) (LinkChanges, error) {
	out := LinkChanges{}
	if s.vault == nil {
		return out, nil
	}
	for _, f := range plan {
		change, err := s.applyField(ctx, userID, f)
		if err != nil {
			return out, err
		}
		if change != (LinkChange{}) {
			out[f.field.column] = change
		}
	}
	return out, nil
}

func (s *Service) applyField(ctx context.Context, userID string, f *fieldPlan) (LinkChange, error) {
	switch {
	case f.req.secretID != "":
		if err := s.vault.Link(ctx, userID, f.target, f.req.secretID); err != nil {
			return LinkChange{}, fmt.Errorf("linking %s: %w", f.field.column, err)
		}
		return LinkChange{LinkedSecretID: f.req.secretID}, nil
	case f.wrote && f.linked:
		if err := s.vault.DeleteReference(ctx, f.oldPointer, linkResource, f.target.RowID, f.field.column); err != nil {
			return LinkChange{}, fmt.Errorf("dropping the replaced %s link reference: %w", f.field.column, err)
		}
		return LinkChange{Unlinked: true}, nil
	case f.req.unlink && f.linked && !f.wrote:
		if err := s.vault.Unlink(ctx, f.target); err != nil {
			return LinkChange{}, fmt.Errorf("unlinking %s: %w", f.field.column, err)
		}
		return LinkChange{Unlinked: true}, nil
	}
	return LinkChange{}, nil
}

// linkNewRow links the credential fields of a row Create just inserted. Any
// failure unlinks what was linked and deletes the row, so no half-created
// location stays behind.
func (s *Service) linkNewRow(ctx context.Context, userID, id string, plan linkPlan) (LinkChanges, error) {
	changes, err := s.applyPlan(ctx, userID, plan)
	if err == nil {
		return changes, nil
	}
	for _, f := range plan {
		if f.req.secretID == "" {
			continue
		}
		if uerr := s.vault.Unlink(ctx, f.target); uerr != nil {
			slog.Error("unlinking a storage location whose link failed", "id", id, "field", f.field.column, "error", uerr)
		}
	}
	if _, derr := s.db.ExecContext(ctx, `DELETE FROM storage_locations WHERE id = ?`, id); derr != nil {
		slog.Error("removing a storage location whose link failed", "id", id, "error", derr)
	}
	return LinkChanges{}, err
}

// dropLinkReferences removes the link reference rows of a location before it is
// deleted, so a failure leaves a row the operator can delete again.
func (s *Service) dropLinkReferences(ctx context.Context, id string, p pointers) error {
	if s.vault == nil {
		return nil
	}
	for _, f := range credFields {
		pointer := p[f.column]
		if pointer == "" {
			continue
		}
		if err := s.vault.DeleteReference(ctx, pointer, linkResource, id, f.column); err != nil {
			return fmt.Errorf("removing %s link reference of storage location %s: %w", f.column, id, err)
		}
	}
	return nil
}

// createRequests reads the link-relevant part of a create body, trimming ids.
// It must run before config values are mirrored into the columns.
func createRequests(in *CreateStorageLocationInput) map[string]fieldRequest {
	out := make(map[string]fieldRequest, len(credFields))
	for _, f := range credFields {
		id := strings.TrimSpace(*f.secretID(&in.CredentialLinks))
		*f.secretID(&in.CredentialLinks) = id
		out[f.column] = fieldRequest{secretID: id, unlink: *f.unlink(&in.CredentialLinks), own: *f.createValue(in) != ""}
	}
	return out
}

// updateRequests is createRequests for an update body.
func updateRequests(in *UpdateStorageLocationInput) map[string]fieldRequest {
	out := make(map[string]fieldRequest, len(credFields))
	for _, f := range credFields {
		id := strings.TrimSpace(*f.secretID(&in.CredentialLinks))
		*f.secretID(&in.CredentialLinks) = id
		v := *f.updateValue(in)
		out[f.column] = fieldRequest{secretID: id, unlink: *f.unlink(&in.CredentialLinks), own: v != nil && *v != ""}
	}
	return out
}

// convertConfigReferences turns an exact `${secret:NAME}` a plugin form put in
// cfg for one of the nine credentials into that field's secret link, as if the
// request had carried <field>SecretId. Only a value the request changed converts
// (stored is the decrypted blob read before), and a value typed into the host's own
// top-level field is left for the reference-text refusal. The key leaves cfg so
// config mirroring never copies the text into the column.
func (s *Service) convertConfigReferences(
	ctx context.Context, userID string, cfg, stored map[string]string, reqs map[string]fieldRequest,
) error {
	for _, f := range credFields {
		v, present := cfg[f.column]
		if !present {
			continue
		}
		name, ok := secrets.ReferenceName(v)
		if !ok || strings.TrimSpace(v) == strings.TrimSpace(stored[f.column]) {
			continue
		}
		r := reqs[f.column]
		if r.own || r.secretID != "" {
			continue
		}
		if s.vault == nil {
			return fmt.Errorf("linking %s: %w", f.column, secrets.ErrNotLinkable)
		}
		id, err := s.vault.ResolveReferenceName(ctx, userID, name)
		if err != nil {
			return fmt.Errorf("linking %s: %w", f.column, err)
		}
		r.secretID = id
		reqs[f.column] = r
		delete(cfg, f.column)
	}
	return nil
}

// configHasReference reports whether cfg holds an exact reference in a credential key.
func configHasReference(cfg map[string]string) bool {
	for _, f := range credFields {
		if secrets.IsReferenceText(cfg[f.column]) {
			return true
		}
	}
	return false
}

// storedConfigOf reads and decodes a location's stored config blob.
func (s *Service) storedConfigOf(ctx context.Context, id string) (map[string]string, error) {
	var raw sql.NullString
	if err := s.db.QueryRowContext(ctx, "SELECT config FROM storage_locations WHERE id = ?", id).Scan(&raw); err != nil {
		return nil, fmt.Errorf("reading storage location config: %w", err)
	}
	return DecodeConfig(s.enc, raw.String)
}

// settleCreateOwn runs after config values are mirrored into the columns: a
// mirrored value on a linked field is dropped (an explicit link wins over the
// plugin form's copy), and an unlinked field's own flag follows its final value.
// A value the caller typed beside a link stays, so the plan refuses the pair.
func settleCreateOwn(in *CreateStorageLocationInput, reqs map[string]fieldRequest) {
	for _, f := range credFields {
		r := reqs[f.column]
		if r.secretID != "" {
			if !r.own {
				*f.createValue(in) = ""
			}
			delete(in.Config, f.column)
		} else {
			r.own = *f.createValue(in) != ""
		}
		reqs[f.column] = r
	}
}

// settleUpdateOwn is settleCreateOwn for an update body.
func settleUpdateOwn(in *UpdateStorageLocationInput, reqs map[string]fieldRequest) {
	for _, f := range credFields {
		r := reqs[f.column]
		if r.secretID != "" {
			if !r.own {
				*f.updateValue(in) = nil
			}
			delete(in.Config, f.column)
		} else {
			v := *f.updateValue(in)
			r.own = v != nil && *v != ""
		}
		reqs[f.column] = r
	}
}

// refuseCreateReferenceText refuses `${secret:NAME}` text left in any of the nine
// credentials once config mirroring has settled them: stored, it would be a
// literal value that a later boot could mistake for a link.
func refuseCreateReferenceText(in *CreateStorageLocationInput) error {
	for _, f := range credFields {
		if err := secrets.CheckNotReference(f.column, *f.createValue(in)); err != nil {
			return err
		}
	}
	return nil
}

// refuseUpdateReferenceText is refuseCreateReferenceText for an update body.
func refuseUpdateReferenceText(in *UpdateStorageLocationInput) error {
	for _, f := range credFields {
		if v := *f.updateValue(in); v != nil {
			if err := secrets.CheckNotReference(f.column, *v); err != nil {
				return err
			}
		}
	}
	return nil
}

// linkErrorStatus maps a link failure onto its i18n code and HTTP status;
// ok is false for any other error.
func linkErrorStatus(err error) (i18n.MsgCode, int, bool) {
	switch {
	case errors.Is(err, secrets.ErrLinkScopeDenied):
		return ErrStorageLinkScopeDenied, http.StatusForbidden, true
	case errors.Is(err, secrets.ErrLinkSystemSecret), errors.Is(err, secrets.ErrNotLinkable), errors.Is(err, secrets.ErrConfigLinkUnresolved):
		return ErrStorageLinkInvalid, http.StatusBadRequest, true
	case errors.Is(err, ErrLinkAndValue):
		return ErrStorageLinkAndValue, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrReferenceText):
		return ErrStorageReferenceText, http.StatusBadRequest, true
	case errors.Is(err, secrets.ErrLinkedSecretMissing):
		return ErrStorageLinkedSecretMissing, http.StatusConflict, true
	case errors.Is(err, secrets.ErrNotFound):
		return ErrStorageSecretNotFound, http.StatusNotFound, true
	}
	return "", 0, false
}
