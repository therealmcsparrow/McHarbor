// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/therealmcsparrow/mcharbor/core/catalogindex"
	"github.com/therealmcsparrow/mcharbor/core/catalogtrust"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// trustFiles is the trust list this build carries: trust/floor always, trust/root.json once
// `catalog.sh pin` has copied a published root in before a host release.
//
//go:embed trust
var trustFiles embed.FS

// officialCatalogFallback is the catalog a build that pins trust but cannot read it is assumed to
// protect, so a broken pin refuses the official catalog instead of silently trusting it.
const officialCatalogFallback = "https://raw.githubusercontent.com/therealmcsparrow/McHarbor-Catalog/main/Plugins"

// Trust states a source reports through GET /appstore/plugins/catalog/trust.
const (
	TrustStateVerified   = "verified"
	TrustStateStoredCopy = "stored_copy"
	TrustStateRefused    = "refused"
	TrustStateUnverified = "unverified"
)

// CatalogTrustStatus is the trust state of every enabled plugin catalog source.
type CatalogTrustStatus struct {
	Sources []CatalogTrustSource `json:"sources"`
}

// CatalogTrustSource is one source's last refresh. Reason and Code are set on a refusal; Message
// is Code in the caller's language.
type CatalogTrustSource struct {
	Name             string     `json:"name"`
	URL              string     `json:"url"`
	State            string     `json:"state"`
	Reason           string     `json:"reason,omitempty"`
	Code             string     `json:"code,omitempty"`
	Message          string     `json:"message,omitempty"`
	RootVersion      int64      `json:"root_version"`
	IndexVersion     int64      `json:"index_version"`
	TimestampVersion int64      `json:"timestamp_version"`
	Expires          *time.Time `json:"expires,omitempty"`
	AcceptedAt       *time.Time `json:"accepted_at,omitempty"`
	UsingStoredCopy  bool       `json:"using_stored_copy"`
	CheckedAt        time.Time  `json:"checked_at"`
}

// catalogTrust holds the verifier for the official source and what its last refresh proved.
type catalogTrust struct {
	verifier *catalogtrust.Verifier
	indexURL string
	broken   error
	fetcher  func(base string) catalogtrust.Fetcher

	refreshMu sync.Mutex
	mu        sync.Mutex
	status    map[string]CatalogTrustSource
	verified  map[string]PluginVersion
	keys      []ed25519.PublicKey
}

func newCatalogTrust(db *sql.DB) *catalogTrust {
	var store catalogtrust.Store = &memTrustStore{states: map[string]catalogtrust.State{}}
	if db != nil {
		store = trustStore{db: db}
	}
	t := &catalogTrust{
		verifier: &catalogtrust.Verifier{Store: store, Now: time.Now},
		fetcher:  func(base string) catalogtrust.Fetcher { return httpTrustFetcher{base: base} },
		status:   map[string]CatalogTrustSource{},
	}
	t.configure(bakedPins())
	return t
}

// bakedPins reads the embedded trust list. A missing root.json is a dev build; anything that does
// not read is returned as an error so the official source fails closed.
func bakedPins() (catalogtrust.Pins, error) {
	var p catalogtrust.Pins
	raw, err := fs.ReadFile(trustFiles, "trust/floor")
	if err != nil {
		return p, fmt.Errorf("reading trust/floor: %w", err)
	}
	floor, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil || floor < 0 {
		return p, fmt.Errorf("trust/floor is not a non-negative integer: %q", strings.TrimSpace(string(raw)))
	}
	p.Floor = floor
	root, err := fs.ReadFile(trustFiles, "trust/root.json")
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, fmt.Errorf("reading trust/root.json: %w", err)
	}
	p.Root = root
	return p, nil
}

// configure decides which source is the official one. With no pinned root and floor 0 there is
// none, and every source reads exactly as before this package existed.
func (t *catalogTrust) configure(pins catalogtrust.Pins, pinErr error) {
	t.broken, t.indexURL = nil, ""
	if pinErr == nil && len(pins.Root) == 0 && pins.Floor == 0 {
		return
	}
	if pinErr == nil && len(pins.Root) == 0 {
		pinErr = errors.New("a floor is pinned but no root is")
	}
	catalog := ""
	if pinErr == nil {
		catalog, pinErr = pins.Catalog()
	}
	if pinErr != nil {
		t.broken = pinErr
		t.indexURL = officialCatalogFallback + "/index.json"
		return
	}
	t.indexURL = catalog + "/index.json"
	t.verifier.Pins = pins
}

// useTrust swaps the pins and the fetcher; tests use it with a dev/test root.
func (s *Service) useTrust(pins catalogtrust.Pins, fetch func(base string) catalogtrust.Fetcher) {
	s.trust.configure(pins, nil)
	s.trust.fetcher = fetch
}

// sourceIndexURL is the document readSource reads for src, the key trust status is recorded under.
func sourceIndexURL(src PluginSource) string {
	u := strings.TrimSpace(src.URL)
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		if indexURL, ok := catalogindex.Resolve(u); ok {
			return indexURL
		}
	}
	return u
}

// trustReason maps a refusal to its reason key and operator message code.
func trustReason(err error) (string, i18n.MsgCode) {
	switch {
	case err == nil:
		return "", ""
	case errors.Is(err, catalogtrust.ErrTrustUnreadable):
		return "trust_unreadable", ErrPluginCatalogTrustUnreadable
	case errors.Is(err, catalogtrust.ErrExpired):
		return "expired", ErrPluginCatalogExpired
	case errors.Is(err, catalogtrust.ErrReplayed):
		return "replayed", ErrPluginCatalogReplayed
	case errors.Is(err, catalogtrust.ErrUntrustedKey):
		return "untrusted_key", ErrPluginCatalogUntrustedKey
	case errors.Is(err, catalogtrust.ErrMetadataMissing):
		return "metadata_missing", ErrPluginCatalogMetadataMissing
	case errors.Is(err, catalogtrust.ErrIndexMismatch):
		return "index_mismatch", ErrPluginCatalogIndexMismatch
	}
	return "", ""
}

// readOfficial verifies the official source. A refusal that still has a valid stored copy serves
// that copy; one without contributes nothing, and Reconcile then keeps every installed build.
func (s *Service) readOfficial(ctx context.Context, src PluginSource, indexURL string) ([]PluginEntry, error) {
	t := s.trust
	var (
		res catalogtrust.Result
		err error
	)
	if t.broken != nil {
		err = fmt.Errorf("%w: %w", catalogtrust.ErrTrustUnreadable, t.broken)
	} else {
		t.refreshMu.Lock()
		res, err = t.verifier.Refresh(ctx, indexURL, t.fetcher(strings.TrimSuffix(indexURL, "/index.json")))
		t.refreshMu.Unlock()
	}
	t.record(src, indexURL, res, err)
	reason, _ := trustReason(err)
	if recErr := s.recordTrustReason(ctx, indexURL, reason); recErr != nil {
		slog.Warn("plugins: could not record the catalog trust reason", "source", src.Name, "error", recErr)
	}
	if res.Index == nil {
		t.setVerified(catalogtrust.Result{}, nil)
		return nil, err
	}
	entries, perr := entriesFromIndex(indexURL, res.Index)
	if perr != nil {
		t.setVerified(catalogtrust.Result{}, nil)
		return nil, perr
	}
	t.setVerified(res, entries)
	s.assignRemoteIcons(indexURL, entries)
	return entries, nil
}

// record keeps the source's status and logs a refusal in the shape the docs quote.
func (t *catalogTrust) record(src PluginSource, indexURL string, res catalogtrust.Result, err error) {
	reason, code := trustReason(err)
	st := CatalogTrustSource{Name: src.Name, URL: indexURL, Reason: reason, Code: string(code),
		RootVersion: res.RootVersion, IndexVersion: res.IndexVersion, TimestampVersion: res.TimestampVersion,
		UsingStoredCopy: res.FromStoredCopy, CheckedAt: time.Now().UTC()}
	if !res.Expires.IsZero() {
		e := res.Expires
		st.Expires = &e
	}
	if !res.AcceptedAt.IsZero() {
		a := res.AcceptedAt
		st.AcceptedAt = &a
	}
	switch {
	case err == nil && res.Verified:
		st.State = TrustStateVerified
	case err == nil:
		st.State = TrustStateUnverified
	case res.Index != nil:
		st.State = TrustStateStoredCopy
	default:
		st.State = TrustStateRefused
	}
	t.mu.Lock()
	t.status[indexURL] = st
	t.mu.Unlock()

	if err == nil {
		return
	}
	args := []any{"source", src.Name, "reason", reason, "code", string(code), "served", res.IndexVersion,
		"accepted", res.AcceptedAt.Format(time.RFC3339), "expires", res.Expires.Format(time.RFC3339), "error", err.Error()}
	if res.Index != nil {
		slog.Warn("plugins: catalog refused", args...)
		return
	}
	slog.Error("plugins: catalog refused", args...)
}

// recordUnverified marks a source no trust list covers.
func (t *catalogTrust) recordUnverified(src PluginSource, indexURL string) {
	t.mu.Lock()
	t.status[indexURL] = CatalogTrustSource{Name: src.Name, URL: indexURL, State: TrustStateUnverified, CheckedAt: time.Now().UTC()}
	t.mu.Unlock()
}

func (t *catalogTrust) setVerified(res catalogtrust.Result, entries []PluginEntry) {
	verified := map[string]PluginVersion{}
	if res.Verified {
		for _, e := range entries {
			for _, v := range e.Versions {
				if v.DownloadURL != "" {
					verified[v.DownloadURL] = v
				}
			}
		}
	}
	t.mu.Lock()
	t.verified, t.keys = verified, res.ReleaseKeys
	t.mu.Unlock()
}

// trustForURL reports whether downloadURL came from a verified index, and the release keys that
// verify its tarball and SBOM. Track A's SBOM check reads it.
func (s *Service) trustForURL(downloadURL string) (keys []ed25519.PublicKey, indexVerified bool) {
	_, keys, ok := s.verifiedRow(downloadURL)
	return keys, ok
}

// verifiedRow returns the signed index row a download URL came from.
func (s *Service) verifiedRow(downloadURL string) (PluginVersion, []ed25519.PublicKey, bool) {
	if s == nil || s.trust == nil || downloadURL == "" {
		return PluginVersion{}, nil, false
	}
	s.trust.mu.Lock()
	defer s.trust.mu.Unlock()
	row, ok := s.trust.verified[downloadURL]
	if !ok {
		return PluginVersion{}, nil, false
	}
	return row, append([]ed25519.PublicKey(nil), s.trust.keys...), true
}

// officialRefused reports whether the official source produced no usable index at its last read.
func (s *Service) officialRefused() bool {
	if s == nil || s.trust == nil || s.trust.indexURL == "" {
		return false
	}
	s.trust.mu.Lock()
	defer s.trust.mu.Unlock()
	st, ok := s.trust.status[s.trust.indexURL]
	return ok && st.State == TrustStateRefused
}

// CatalogTrust returns every enabled source's trust state, reading the catalog once when a source
// has not been read since start-up.
func (s *Service) CatalogTrust(ctx context.Context) (CatalogTrustStatus, error) {
	sources, err := s.resolveSources(ctx)
	if err != nil {
		return CatalogTrustStatus{}, err
	}
	lookup := func() ([]CatalogTrustSource, bool) {
		s.trust.mu.Lock()
		defer s.trust.mu.Unlock()
		out := make([]CatalogTrustSource, 0, len(sources))
		complete := true
		seen := map[string]bool{}
		for _, src := range sources {
			u := sourceIndexURL(src)
			if seen[u] {
				continue
			}
			seen[u] = true
			st, ok := s.trust.status[u]
			if !ok {
				complete = false
				st = CatalogTrustSource{Name: src.Name, URL: u, State: TrustStateUnverified}
			}
			out = append(out, st)
		}
		return out, complete
	}
	out, complete := lookup()
	if !complete {
		if _, err := s.listCatalogAll(ctx); err != nil {
			return CatalogTrustStatus{}, err
		}
		out, _ = lookup()
	}
	return CatalogTrustStatus{Sources: out}, nil
}

// trustStore persists catalogtrust.State in plugin_catalog_trust, one row per source.
type trustStore struct {
	db *sql.DB
}

func parseStamp(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// Load reads the accepted state; a row that only ever recorded a refusal counts as absent.
func (s trustStore) Load(ctx context.Context, source string) (catalogtrust.State, bool, error) {
	var (
		st                                                     catalogtrust.State
		rootJSON, tsJSON, snapJSON, indexJSON, expires, accept string
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT root_json, root_version, timestamp_version, timestamp_json, index_version, snapshot_json,
		       index_expires, index_sha256, index_json, accepted_at
		FROM plugin_catalog_trust WHERE source_url = ?`, source).Scan(
		&rootJSON, &st.RootVersion, &st.TimestampVersion, &tsJSON, &st.IndexVersion, &snapJSON,
		&expires, &st.IndexSHA256, &indexJSON, &accept)
	if errors.Is(err, sql.ErrNoRows) {
		return catalogtrust.State{}, false, nil
	}
	if err != nil {
		return catalogtrust.State{}, false, fmt.Errorf("loading catalog trust state: %w", err)
	}
	if rootJSON == "" && st.IndexVersion == 0 {
		return catalogtrust.State{}, false, nil
	}
	st.RootJSON, st.TimestampJSON, st.SnapshotJSON, st.IndexJSON = []byte(rootJSON), []byte(tsJSON), []byte(snapJSON), []byte(indexJSON)
	st.IndexExpires, st.AcceptedAt = parseStamp(expires), parseStamp(accept)
	return st, true, nil
}

// Save writes the whole accepted state in one statement, so a crash never leaves a version
// recorded without the index bytes it covers.
func (s trustStore) Save(ctx context.Context, source string, st catalogtrust.State) error {
	now := stamp(time.Now())
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO plugin_catalog_trust (id, source_url, root_json, root_version, timestamp_version, timestamp_json,
			index_version, snapshot_json, index_expires, index_sha256, index_json, last_reason, accepted_at, checked_at,
			created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?, ?, ?)
		ON CONFLICT(source_url) DO UPDATE SET
			root_json = excluded.root_json, root_version = excluded.root_version,
			timestamp_version = excluded.timestamp_version, timestamp_json = excluded.timestamp_json,
			index_version = excluded.index_version, snapshot_json = excluded.snapshot_json,
			index_expires = excluded.index_expires, index_sha256 = excluded.index_sha256,
			index_json = excluded.index_json, last_reason = '', accepted_at = excluded.accepted_at,
			checked_at = excluded.checked_at, updated_at = excluded.updated_at`,
		uuid.NewString(), source, string(st.RootJSON), st.RootVersion, st.TimestampVersion, string(st.TimestampJSON),
		st.IndexVersion, string(st.SnapshotJSON), stamp(st.IndexExpires), st.IndexSHA256, string(st.IndexJSON),
		stamp(st.AcceptedAt), now, now, now)
	if err != nil {
		return fmt.Errorf("saving catalog trust state: %w", err)
	}
	return nil
}

// recordTrustReason notes the last refusal reason ("" after an acceptance) without touching the
// accepted state, so the CLI and a later boot can see why the source was refused.
func (s *Service) recordTrustReason(ctx context.Context, source, reason string) error {
	if s.db == nil {
		return nil
	}
	now := stamp(time.Now())
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO plugin_catalog_trust (id, source_url, last_reason, checked_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(source_url) DO UPDATE SET last_reason = excluded.last_reason,
			checked_at = excluded.checked_at, updated_at = excluded.updated_at`,
		uuid.NewString(), source, reason, now, now, now)
	if err != nil {
		return fmt.Errorf("recording catalog trust reason: %w", err)
	}
	return nil
}

// memTrustStore keeps state for a Service built without a database (cmd/testmirror).
type memTrustStore struct {
	mu     sync.Mutex
	states map[string]catalogtrust.State
}

func (m *memTrustStore) Load(_ context.Context, source string) (catalogtrust.State, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.states[source]
	return st, ok, nil
}

func (m *memTrustStore) Save(_ context.Context, source string, st catalogtrust.State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.states[source] = st
	return nil
}

// httpTrustFetcher reads catalog files over the same egress-guarded client as the index.
type httpTrustFetcher struct {
	base string
}

func (f httpTrustFetcher) Fetch(ctx context.Context, path string) ([]byte, error) {
	body, err := fetchRemote(ctx, f.base+"/"+path, catalogtrust.MaxIndexBytes)
	if errors.Is(err, errRemoteNotFound) {
		return nil, catalogtrust.ErrNotFound
	}
	return body, err
}
