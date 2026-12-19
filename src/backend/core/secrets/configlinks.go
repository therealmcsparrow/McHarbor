// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// ConfigLinksKey is the reserved key a JSON plugin config carries its vault
// links under, as a JSON-encoded {field: secret id} string so the config stays
// a map[string]string. It is stripped before a config reaches a plugin or a browser.
const ConfigLinksKey = "__vault_links"

var (
	// ErrConfigLinkUnresolved means a secret field holds `${secret:NAME}` that
	// does not name exactly one global user secret, or holds a reference
	// embedded in other text; it is never stored as literal text.
	ErrConfigLinkUnresolved = errors.New("secret reference does not resolve to one linkable secret")
	// ErrConfigLinkConflict means one save both typed a value for a field and
	// linked it, or both linked and unlinked it.
	ErrConfigLinkConflict = errors.New("a config field cannot take a value and a link at once")
)

// configLinkOwners are the tables whose rows keep plugin config as one JSON
// map and may hold config links. Neither has an environment, so both link
// global secrets only; the catalogue's Linkable flag covers columns, not these.
var configLinkOwners = map[string]bool{
	"communication_channels": true,
	"identity_providers":     true,
}

// ConfigLinkRequest is an explicit link change a save carries beside the
// config, for a form that links without typing `${secret:NAME}`. Link maps a
// field to a secret id; Unlink lists fields to unlink.
type ConfigLinkRequest struct {
	Link   map[string]string
	Unlink []string
}

// ConfigLinkChange is one field whose link a save changed, for the caller's
// audit: LinkedSecretID is the new link, UnlinkedSecretID the one it replaced.
type ConfigLinkChange struct {
	Field            string
	LinkedSecretID   string
	UnlinkedSecretID string
}

// ConfigLinkDB is what both *sql.DB and *sql.Tx offer, so a module can keep
// its config write and the reference rows in one transaction.
type ConfigLinkDB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// ConfigLinksOf decodes the links a stored config carries, an empty map when
// it has none. A malformed value is an error rather than "no links", since
// dropping it would silently unlink every field.
func ConfigLinksOf(cfg map[string]string) (map[string]string, error) {
	links := map[string]string{}
	raw := strings.TrimSpace(cfg[ConfigLinksKey])
	if raw == "" {
		return links, nil
	}
	if err := json.Unmarshal([]byte(raw), &links); err != nil {
		return nil, fmt.Errorf("decoding %s: %w", ConfigLinksKey, err)
	}
	for field, id := range links {
		if strings.TrimSpace(field) == "" || strings.TrimSpace(id) == "" {
			delete(links, field)
		}
	}
	return links, nil
}

// lenientConfigLinks is ConfigLinksOf for a read-only view: a field whose value
// is not a string is returned as broken rather than failing the decode, and a
// value that is not an object at all is reported as the reserved key itself.
func lenientConfigLinks(cfg map[string]string) (links map[string]string, broken []string) {
	links = map[string]string{}
	raw := strings.TrimSpace(cfg[ConfigLinksKey])
	if raw == "" {
		return links, nil
	}
	var generic map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &generic); err != nil {
		return links, []string{ConfigLinksKey}
	}
	for field, value := range generic {
		var id string
		if err := json.Unmarshal(value, &id); err != nil {
			broken = append(broken, field)
			continue
		}
		if strings.TrimSpace(field) != "" && strings.TrimSpace(id) != "" {
			links[field] = id
		}
	}
	sort.Strings(broken)
	return links, broken
}

func setConfigLinks(cfg, links map[string]string) error {
	if len(links) == 0 {
		delete(cfg, ConfigLinksKey)
		return nil
	}
	raw, err := json.Marshal(links)
	if err != nil {
		return fmt.Errorf("encoding %s: %w", ConfigLinksKey, err)
	}
	cfg[ConfigLinksKey] = string(raw)
	return nil
}

// ApplyConfigLinks is ApplyConfigLinksWith with no explicit link request: it
// converts `${secret:NAME}` in secret fields and keeps every other link.
func (s *Service) ApplyConfigLinks(
	ctx context.Context, userID string, owner LinkTarget, secretKeys []string, incoming, stored map[string]string,
) (map[string]string, error) {
	return s.ApplyConfigLinksWith(ctx, userID, owner, secretKeys, incoming, stored, ConfigLinkRequest{})
}

// ApplyConfigLinksWith returns the config map a save should store. incoming is
// the config as the save would write it, stored the one read before; links come
// from stored only. Every check runs before it returns, and it writes nothing:
// the caller stores the map and then calls SyncConfigLinkReferences.
//
// Per field: an explicit link wins and drops the field's value; `${secret:NAME}`
// in a secret field becomes a link; a non-empty value on a linked field replaces
// the link; an omitted or empty one keeps it.
func (s *Service) ApplyConfigLinksWith(
	ctx context.Context, userID string, owner LinkTarget, secretKeys []string,
	incoming, stored map[string]string, req ConfigLinkRequest,
) (map[string]string, error) {
	if !configLinkOwners[owner.Table] {
		return nil, fmt.Errorf("%w: %s does not hold config links", ErrNotLinkable, owner.Table)
	}
	links, err := ConfigLinksOf(stored)
	if err != nil {
		return nil, err
	}
	secretField := make(map[string]bool, len(secretKeys))
	for _, k := range secretKeys {
		secretField[k] = true
	}
	unlink := make(map[string]bool, len(req.Unlink))
	for _, f := range req.Unlink {
		unlink[strings.TrimSpace(f)] = true
	}

	out := make(map[string]string, len(incoming)+1)
	for k, v := range incoming {
		if k != ConfigLinksKey {
			out[k] = v
		}
	}
	for f := range unlink {
		delete(links, f)
	}

	for _, field := range sortedKeys(req.Link) {
		if unlink[field] {
			return nil, fmt.Errorf("%w: field %s is both linked and unlinked", ErrConfigLinkConflict, field)
		}
		if !secretField[field] {
			return nil, fmt.Errorf("%w: field %s of %s is not a secret field", ErrNotLinkable, field, owner.Table)
		}
		if v := strings.TrimSpace(out[field]); v != "" && v != strings.TrimSpace(stored[field]) {
			return nil, fmt.Errorf("%w: field %s", ErrConfigLinkConflict, field)
		}
		id := strings.TrimSpace(req.Link[field])
		if err := s.checkConfigLink(ctx, userID, owner, field, id); err != nil {
			return nil, err
		}
		links[field] = id
	}

	for _, field := range sortedKeys(out) {
		if _, explicit := req.Link[field]; explicit {
			continue
		}
		value := strings.TrimSpace(out[field])
		switch {
		case value == "":
			continue
		case secretField[field] && ContainsReference(value) && value == strings.TrimSpace(stored[field]):
			// A stored legacy literal the save did not touch is left for the boot
			// conversion: an unrelated edit must neither need secrets.use nor link.
			continue
		case secretField[field] && ContainsReference(value):
			// secrets.use comes before the name lookup, so a caller without it
			// cannot probe which secret names exist.
			if err := s.requireSecretsUse(ctx, userID, ""); err != nil {
				return nil, err
			}
			id, err := s.configSecretByName(ctx, field, value)
			if err != nil {
				return nil, err
			}
			if err := s.checkConfigLink(ctx, userID, owner, field, id); err != nil {
				return nil, err
			}
			links[field] = id
		default:
			// A typed value on a linked field is an own value: it replaces the
			// link rather than being discarded.
			delete(links, field)
		}
	}

	for field := range links {
		delete(out, field)
	}
	if err := setConfigLinks(out, links); err != nil {
		return nil, err
	}
	return out, nil
}

// checkConfigLink runs Link's secret checks for one config field. A config
// owner has no environment, so the scope rule admits global secrets only.
func (s *Service) checkConfigLink(ctx context.Context, userID string, owner LinkTarget, field, secretID string) error {
	if secretID == "" {
		return fmt.Errorf("%w: no secret given for field %s", ErrNotFound, field)
	}
	t := owner
	t.Field = field
	_, err := s.checkLinkSecret(ctx, userID, t, secretID, "")
	return err
}

// configSecretByName resolves an exact `${secret:NAME}` to the one global user
// secret of that name. Only global secrets are candidates: a config owner may
// not link anything narrower, and a system secret is never linkable.
func (s *Service) configSecretByName(ctx context.Context, field, value string) (string, error) {
	names, _ := parseReferences(value)
	if len(names) != 1 || value != referencePrefix+names[0]+"}" {
		return "", fmt.Errorf("%w: field %s must hold exactly one ${secret:NAME} and nothing else", ErrConfigLinkUnresolved, field)
	}
	name := names[0]
	ids, err := s.globalSecretIDsByName(ctx, name)
	if err != nil {
		return "", err
	}
	if len(ids) != 1 {
		return "", fmt.Errorf("%w: field %s: ${secret:%s} does not name exactly one linkable global secret",
			ErrConfigLinkUnresolved, field, name)
	}
	return ids[0], nil
}

// globalSecretIDsByName returns up to two ids of global user secrets named name,
// enough for a caller to tell none, one and several apart.
func (s *Service) globalSecretIDsByName(ctx context.Context, name string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id FROM secrets WHERE name = ? AND scope = ? AND system = 0 LIMIT 2", name, ScopeGlobal)
	if err != nil {
		return nil, fmt.Errorf("looking up secret %s: %w", name, err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			closeRows(rows)
			return nil, fmt.Errorf("scanning secret %s: %w", name, err)
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	closeRows(rows)
	if err != nil {
		return nil, fmt.Errorf("iterating secret %s: %w", name, err)
	}
	return ids, nil
}

// ReferenceName returns NAME when value is, after trimming, exactly one
// `${secret:NAME}` and nothing else, for a module that converts such text into a link.
func ReferenceName(value string) (string, bool) {
	return exactReference(value)
}

// ResolveReferenceName maps the NAME of a `${secret:NAME}` a form carried to the
// one global user secret of that name. secrets.use comes first, so a caller without
// it cannot probe which names exist, and every miss is the same unresolved error.
func (s *Service) ResolveReferenceName(ctx context.Context, userID, name string) (string, error) {
	if err := s.requireSecretsUse(ctx, userID, ""); err != nil {
		return "", err
	}
	ids, err := s.globalSecretIDsByName(ctx, name)
	if err != nil {
		return "", err
	}
	if len(ids) != 1 {
		return "", ErrConfigLinkUnresolved
	}
	return ids[0], nil
}

// ResolveConfigLinks returns the config a plugin is handed: each linked field
// holds its secret's current value and the reserved key is gone. A link whose
// secret was deleted is ErrLinkedSecretMissing naming the secret, field and row;
// one pointing at a system or non-global secret (a crafted blob) is refused.
func (s *Service) ResolveConfigLinks(ctx context.Context, owner LinkTarget, cfg map[string]string) (map[string]string, error) {
	links, err := ConfigLinksOf(cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(cfg))
	for k, v := range cfg {
		if k != ConfigLinksKey {
			out[k] = v
		}
	}
	for _, field := range sortedKeys(links) {
		id := links[field]
		var ciphertext, scope string
		var version, system int
		err := s.db.QueryRowContext(ctx,
			"SELECT value, version, system, scope FROM secrets WHERE id = ?", id,
		).Scan(&ciphertext, &version, &system, &scope)
		t := owner
		t.Field = field
		if errors.Is(err, sql.ErrNoRows) {
			return nil, missingLinked(t, id)
		}
		if err != nil {
			return nil, fmt.Errorf("reading linked secret %s for %s.%s: %w", id, owner.Table, field, err)
		}
		if system == 1 {
			return nil, fmt.Errorf("%w: secret %s linked by %s.%s", ErrLinkSystemSecret, id, owner.Table, field)
		}
		if scope != ScopeGlobal {
			return nil, fmt.Errorf("%w: %s secret %s linked by %s.%s", ErrLinkScopeDenied, scope, id, owner.Table, field)
		}
		if err := s.expiryBlocked(ctx, id, ""); err != nil {
			return nil, err
		}
		value, err := s.decryptValue(ciphertext, id)
		if err != nil {
			return nil, fmt.Errorf("reading linked secret %s for %s.%s: %w", id, owner.Table, field, err)
		}
		out[field] = value
		s.recordUse(ctx, id, version, ResolveScope{}, "")
	}
	return out, nil
}

// ConfigLinkInfo reports each linked field for a redacted view: the secret's
// id, name, version and scope, or Missing for a deleted one. Never a value;
// nil when the config links nothing. A malformed entry shows that field as
// Missing instead of failing the whole view, so the editor can still open and
// the operator can link another secret.
func (s *Service) ConfigLinkInfo(ctx context.Context, cfg map[string]string) (map[string]LinkView, error) {
	links, broken := lenientConfigLinks(cfg)
	if len(links) == 0 && len(broken) == 0 {
		return nil, nil
	}
	out := make(map[string]LinkView, len(links)+len(broken))
	for _, field := range broken {
		out[field] = LinkView{Missing: true}
	}
	for field, id := range links {
		view := LinkView{SecretID: id}
		err := s.db.QueryRowContext(ctx,
			"SELECT name, version, scope FROM secrets WHERE id = ?", id,
		).Scan(&view.Name, &view.Version, &view.Scope)
		if errors.Is(err, sql.ErrNoRows) {
			view = LinkView{SecretID: id, Missing: true}
		} else if err != nil {
			return nil, fmt.Errorf("reading linked secret %s: %w", id, err)
		}
		out[field] = view
	}
	return out, nil
}

// SyncConfigLinkReferences brings the `link:<table>` reference rows of one
// owner row in line with a save, from the links in before to those in after
// (nil after = the row is being deleted). Run it on the caller's transaction.
func (s *Service) SyncConfigLinkReferences(
	ctx context.Context, db ConfigLinkDB, owner LinkTarget, before, after map[string]string,
) ([]ConfigLinkChange, error) {
	if owner.RowID == "" {
		return nil, ErrNotFound
	}
	old, err := ConfigLinksOf(before)
	if err != nil {
		return nil, err
	}
	next, err := ConfigLinksOf(after)
	if err != nil {
		return nil, err
	}
	fields := map[string]string{}
	for f := range old {
		fields[f] = ""
	}
	for f := range next {
		fields[f] = ""
	}

	var changes []ConfigLinkChange
	for _, field := range sortedKeys(fields) {
		was, now := old[field], next[field]
		if was == now {
			continue
		}
		t := owner
		t.Field = field
		if was != "" {
			if err := deleteReference(ctx, db, was, linkResourcePrefix+owner.Table, owner.RowID, field); err != nil {
				return nil, err
			}
		}
		if now != "" {
			var version int
			err := db.QueryRowContext(ctx, "SELECT version FROM secrets WHERE id = ?", now).Scan(&version)
			if errors.Is(err, sql.ErrNoRows) {
				return nil, fmt.Errorf("%w: secret %s for %s.%s", ErrNotFound, now, owner.Table, field)
			}
			if err != nil {
				return nil, fmt.Errorf("reading linked secret version: %w", err)
			}
			if err := touchReference(ctx, db, linkReference(t, now, version)); err != nil {
				return nil, err
			}
		}
		changes = append(changes, ConfigLinkChange{Field: field, LinkedSecretID: now, UnlinkedSecretID: was})
	}
	return changes, nil
}

// ChannelLinkResolver resolves a communication channel's config links for a
// caller that knows the channel only by id and name. It satisfies core/notify's
// ConfigLinkResolver port structurally, so neither package imports the other.
type ChannelLinkResolver struct{ svc *Service }

// NewChannelLinkResolver builds the resolver a notification dispatcher is
// constructed with, from the same database and encryption service it reads.
func NewChannelLinkResolver(db *sql.DB, enc *encryption.Service) ChannelLinkResolver {
	return ChannelLinkResolver{svc: NewService(db, enc, nil)}
}

// ResolveConfigLinks is Service.ResolveConfigLinks for the communication_channels
// row channelID; a missing secret is ErrLinkedSecretMissing naming the channel.
func (r ChannelLinkResolver) ResolveConfigLinks(
	ctx context.Context, channelID, channelName string, cfg map[string]string,
) (map[string]string, error) {
	if r.svc == nil || r.svc.db == nil || r.svc.enc == nil {
		return nil, fmt.Errorf("no secrets vault to resolve the links of channel %q", channelName)
	}
	return r.svc.ResolveConfigLinks(ctx, LinkTarget{Table: "communication_channels", RowID: channelID, RowName: channelName}, cfg)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
