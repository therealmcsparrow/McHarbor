// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// Leak-print domain labels. Both go through the ring's HMAC key (StableHash), so a print is
// useless without the key. The anchor seed is hashed as "\x00" + label and every digest input
// carries a NUL, so no StableHash of ordinary text can equal either.
const (
	leakAnchorLabel = "leak/anchor/v1"
	leakDigestLabel = "leak/full/v1\x00"
)

// LeakAnchorWidth is how many leading bytes of a value the anchor hashes, and the shortest value
// that is ever printed.
const LeakAnchorWidth = 8

// leakAnchorBits is the anchor's width: 20 bits of an 8-byte prefix reveal almost nothing.
const leakAnchorBits = 20

// LeakVariantWeak marks a version that was judged too weak to print; it carries no digest.
const LeakVariantWeak = "weak"

// The encodings a value is printed in, so a value pasted base64-, URL-, JSON- or hex-encoded is
// still found. Raw always comes first.
const (
	LeakVariantRaw    = "raw"
	LeakVariantB64    = "b64"
	LeakVariantB64URL = "b64url"
	LeakVariantURL    = "url"
	LeakVariantJSON   = "json"
	LeakVariantHex    = "hex"
	// LeakVariantHexUpper is upper-case hex, as many tools print a digest of bytes.
	LeakVariantHexUpper = "hexupper"
)

// WeakLeakValue reports whether a value is too short or too plain to fingerprint: under eight
// bytes, or under twelve and made of one character class ("changeme", "postgres", "12345678").
// Such values would match ordinary text, so they are listed as weak instead of scanned.
func WeakLeakValue(v string) bool {
	if len(v) < LeakAnchorWidth {
		return true
	}
	if len(v) >= 12 {
		return false
	}
	var lower, upper, digit, other bool
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z':
			lower = true
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= '0' && r <= '9':
			digit = true
		default:
			other = true
		}
	}
	classes := 0
	for _, b := range []bool{lower, upper, digit, other} {
		if b {
			classes++
		}
	}
	return classes <= 1
}

// leakVariants returns each distinct encoding of v, keyed by variant name, raw first.
func leakVariants(v string) [][2]string {
	out := [][2]string{{LeakVariantRaw, v}}
	seen := map[string]bool{v: true}
	add := func(name, enc string) {
		if len(enc) < LeakAnchorWidth || seen[enc] {
			return
		}
		seen[enc] = true
		out = append(out, [2]string{name, enc})
	}
	// Unpadded: the padded form contains it, so one print finds both.
	add(LeakVariantB64, base64.RawStdEncoding.EncodeToString([]byte(v)))
	add(LeakVariantB64URL, base64.RawURLEncoding.EncodeToString([]byte(v)))
	add(LeakVariantURL, url.QueryEscape(v))
	if raw, err := json.Marshal(v); err == nil && len(raw) >= 2 {
		add(LeakVariantJSON, string(raw[1:len(raw)-1]))
	}
	add(LeakVariantHex, hex.EncodeToString([]byte(v)))
	add(LeakVariantHexUpper, strings.ToUpper(hex.EncodeToString([]byte(v))))
	return out
}

// leakHasher holds the keyed rolling-hash parameters. They come from the ring's HMAC key, so the
// anchor of a prefix cannot be computed without it.
type leakHasher struct {
	base, add, mix uint64
	pow            uint64
	digest         func(string) string
}

// newLeakHasher derives the hasher from enc; nil when there is no key to derive from.
func newLeakHasher(enc *encryption.Service) *leakHasher {
	if enc == nil {
		return nil
	}
	// The leading NUL keeps the seed input out of reach of any StableHash use over typed text.
	seed, err := hex.DecodeString(enc.StableHash("\x00" + leakAnchorLabel))
	if err != nil || len(seed) < 24 {
		return nil
	}
	h := &leakHasher{
		base:   binary.BigEndian.Uint64(seed[0:8]) | 1,
		add:    binary.BigEndian.Uint64(seed[8:16]),
		mix:    binary.BigEndian.Uint64(seed[16:24]),
		digest: func(v string) string { return enc.StableHash(leakDigestLabel + v) },
	}
	h.pow = 1
	for i := 0; i < LeakAnchorWidth-1; i++ {
		h.pow *= h.base
	}
	return h
}

// roll computes the polynomial hash of one window from scratch.
func (h *leakHasher) roll(window []byte) uint64 {
	var acc uint64
	for _, b := range window {
		acc = acc*h.base + uint64(b) + h.add
	}
	return acc
}

// next slides the hash one byte: out leaves the window, in enters it.
func (h *leakHasher) next(acc uint64, out, in byte) uint64 {
	acc -= (uint64(out) + h.add) * h.pow
	return acc*h.base + uint64(in) + h.add
}

// anchorOf finalises a window hash into its 20-bit anchor (a keyed splitmix64 finaliser).
func (h *leakHasher) anchorOf(acc uint64) uint32 {
	z := acc ^ h.mix
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	z ^= z >> 31
	return uint32(z >> (64 - leakAnchorBits))
}

// LeakPrint is one stored fingerprint: never the value, only its length, anchor and keyed digest.
type LeakPrint struct {
	SecretID string
	Version  int
	Variant  string
	Length   int
	Anchor   uint32
	Digest   string
	// SourceID and Ref name an external source's sealed copy instead of a vault secret.
	SourceID string
	Ref      string
}

// fingerprint computes the prints of one secret version; a weak value yields one weak marker.
func (h *leakHasher) fingerprint(secretID string, version int, value string) []LeakPrint {
	if WeakLeakValue(value) {
		return []LeakPrint{{SecretID: secretID, Version: version, Variant: LeakVariantWeak}}
	}
	variants := leakVariants(value)
	out := make([]LeakPrint, 0, len(variants))
	for _, v := range variants {
		out = append(out, LeakPrint{
			SecretID: secretID, Version: version, Variant: v[0], Length: len(v[1]),
			Anchor: h.anchorOf(h.roll([]byte(v[1][:LeakAnchorWidth]))), Digest: h.digest(v[1]),
		})
	}
	return out
}

// leakPrintsReady reports whether the prints table exists. It is a module migration (secrets
// 185), so a test database built from the core set alone has none and simply records no prints.
func (s *Service) leakPrintsReady(ctx context.Context, q querier) bool {
	rows, err := q.QueryContext(ctx, "SELECT 1 FROM secret_leak_prints LIMIT 0")
	if err != nil {
		return false
	}
	closeRows(rows)
	return true
}

// writeLeakPrints stores the prints of value as secretID's version, replacing any it had. It is
// called where the plaintext is already in memory (create, rotate), so it opens no value itself.
func (s *Service) writeLeakPrints(ctx context.Context, q querier, secretID string, version int, value string) error {
	h := newLeakHasher(s.enc)
	if h == nil || !s.leakPrintsReady(ctx, q) {
		return nil
	}
	return storeLeakPrints(ctx, q, h.fingerprint(secretID, version, value))
}

// copyLeakPrints gives version to the prints of from: a rollback restores an archived value, whose
// prints already exist, so it needs no decrypt.
func (s *Service) copyLeakPrints(ctx context.Context, q querier, secretID string, from, to int) error {
	if !s.leakPrintsReady(ctx, q) {
		return nil
	}
	rows, err := q.QueryContext(ctx, `SELECT variant, length, anchor, digest FROM secret_leak_prints
		WHERE secret_id = ? AND version = ? LIMIT 1000`, secretID, from)
	if err != nil {
		return fmt.Errorf("reading leak prints to copy: %w", err)
	}
	var prints []LeakPrint
	for rows.Next() {
		p := LeakPrint{SecretID: secretID, Version: to}
		var anchor int64
		if err := rows.Scan(&p.Variant, &p.Length, &anchor, &p.Digest); err != nil {
			closeRows(rows)
			return fmt.Errorf("scanning a leak print: %w", err)
		}
		p.Anchor = uint32(anchor) //nolint:gosec // G115: an anchor is stored from a uint32
		prints = append(prints, p)
	}
	err = rows.Err()
	closeRows(rows)
	if err != nil {
		return fmt.Errorf("iterating leak prints: %w", err)
	}
	return storeLeakPrints(ctx, q, prints)
}

// storeLeakPrints replaces the prints of each (secret, version) in prints.
func storeLeakPrints(ctx context.Context, q querier, prints []LeakPrint) error {
	if len(prints) == 0 {
		return nil
	}
	if _, err := q.ExecContext(ctx, "DELETE FROM secret_leak_prints WHERE secret_id = ? AND version = ?",
		prints[0].SecretID, prints[0].Version); err != nil {
		return fmt.Errorf("clearing leak prints: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, p := range prints {
		if _, err := q.ExecContext(ctx, `INSERT INTO secret_leak_prints
			(id, secret_id, version, variant, length, anchor, digest, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			xid.New().String(), p.SecretID, p.Version, p.Variant, p.Length, int64(p.Anchor), p.Digest, now, now); err != nil {
			return fmt.Errorf("storing a leak print: %w", err)
		}
	}
	return nil
}

// pruneLeakPrints drops the prints of versions that fell out of the retention window, with the same
// bound archiveAndSet prunes secret_versions by.
func (s *Service) pruneLeakPrints(ctx context.Context, q querier, secretID string) error {
	if !s.leakPrintsReady(ctx, q) {
		return nil
	}
	if _, err := q.ExecContext(ctx, `
		DELETE FROM secret_leak_prints
		WHERE secret_id = ?
		  AND version <= (SELECT MAX(version) FROM secret_versions WHERE secret_id = ?) - ?`,
		secretID, secretID, versionRetention); err != nil {
		return fmt.Errorf("pruning leak prints: %w", err)
	}
	return nil
}

// LeakVariantUnopenable marks a version whose value did not open during a backfill. It is not a
// judgement on the value: the backfill tries it again on the next run, and it is never listed weak.
const LeakVariantUnopenable = "unopenable"

// LeakBackfill is what one backfill did: versions fingerprinted (weak ones included) and versions
// whose value did not open, which stay pending and are retried next time.
type LeakBackfill struct {
	Printed    int
	Unopenable int
}

type pendingVersion struct {
	id         string
	version    int
	ciphertext string
}

// unopenableRetryAfter is how long a version that did not open waits before it is tried again, so a
// ring that cannot open some values does not log the same failures on every run.
const unopenableRetryAfter = 24 * time.Hour

// unprintedVersionsSQL lists unprinted versions. The "tried" flag is a CASE over EXISTS because a
// bare EXISTS is not a value expression on SQL Server; the CASE form runs on all four dialects.
const unprintedVersionsSQL = `
		SELECT s.id, s.version, s.value,
		       CASE WHEN EXISTS (SELECT 1 FROM secret_leak_prints m WHERE m.secret_id = s.id AND m.version = s.version) THEN 1 ELSE 0 END AS tried
		  FROM secrets s
		 WHERE NOT EXISTS (SELECT 1 FROM secret_leak_prints p WHERE p.secret_id = s.id AND p.version = s.version
		                   AND (p.variant <> ? OR p.updated_at > ?))
		UNION ALL
		SELECT v.secret_id, v.version, v.value,
		       CASE WHEN EXISTS (SELECT 1 FROM secret_leak_prints m WHERE m.secret_id = v.secret_id AND m.version = v.version) THEN 1 ELSE 0 END AS tried
		  FROM secret_versions v
		 WHERE NOT EXISTS (SELECT 1 FROM secret_leak_prints p WHERE p.secret_id = v.secret_id AND p.version = v.version
		                   AND (p.variant <> ? OR p.updated_at > ?))
		ORDER BY tried
		LIMIT 1000`

// pruneVersionHistorySQL drops archived versions outside the retention window. The newest version
// is read through a derived table: MySQL refuses a DELETE whose subquery names its own target
// table (error 1093) and materialises a derived table first.
const pruneVersionHistorySQL = `
		DELETE FROM secret_versions
		WHERE secret_id = ?
		  AND version <= (SELECT newest FROM (SELECT MAX(version) AS newest FROM secret_versions WHERE secret_id = ?) AS mx) - ?`

// unprintedVersions lists retained versions with no print, plus those marked unopenable longer ago
// than unopenableRetryAfter. Versions never tried come first, so permanently unopenable ones can
// never crowd new work out of the batch.
func (s *Service) unprintedVersions(ctx context.Context) ([]pendingVersion, error) {
	retry := time.Now().UTC().Add(-unopenableRetryAfter).Format(time.RFC3339)
	rows, err := s.db.QueryContext(ctx, unprintedVersionsSQL, LeakVariantUnopenable, retry, LeakVariantUnopenable, retry)
	if err != nil {
		return nil, fmt.Errorf("listing unprinted secret versions: %w", err)
	}
	defer closeRows(rows)
	var todo []pendingVersion
	for rows.Next() {
		var p pendingVersion
		var tried int
		if err := rows.Scan(&p.id, &p.version, &p.ciphertext, &tried); err != nil {
			return nil, fmt.Errorf("scanning an unprinted version: %w", err)
		}
		todo = append(todo, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating unprinted versions: %w", err)
	}
	return todo, nil
}

// BackfillLeakPrints fingerprints every retained version that has no print yet: each current value
// and each archived one is opened once, through decryptValue. It is idempotent (a printed or weak
// version is skipped); a version that does not open is marked unopenable and tried again on the
// next run, so a ring that failed to load once never silently drops secrets from the scan.
func (s *Service) BackfillLeakPrints(ctx context.Context) (LeakBackfill, error) {
	var out LeakBackfill
	h := newLeakHasher(s.enc)
	if h == nil || !s.leakPrintsReady(ctx, s.db) {
		return out, nil
	}
	todo, err := s.unprintedVersions(ctx)
	if err != nil {
		return out, err
	}
	for _, p := range todo {
		value, err := s.decryptValue(p.ciphertext, p.id)
		if err != nil {
			if serr := storeLeakPrints(ctx, s.db, []LeakPrint{{SecretID: p.id, Version: p.version, Variant: LeakVariantUnopenable}}); serr != nil {
				return out, serr
			}
			out.Unopenable++
			continue
		}
		if err := storeLeakPrints(ctx, s.db, h.fingerprint(p.id, p.version, value)); err != nil {
			return out, err
		}
		out.Printed++
	}
	return out, nil
}

// LeakHit is one exact occurrence of a printed value in scanned text: which secret, version and
// encoding, and where. It never carries the matched bytes.
type LeakHit struct {
	SecretID string
	Version  int
	Variant  string
	Offset   int
	Length   int
	// SourceID and Ref are set, and SecretID empty, for a hit on an external source's copy.
	SourceID string
	Ref      string
}

// LeakIndex is the anchor set a scan looks windows up in. It holds no value, only prints.
type LeakIndex struct {
	h        *leakHasher
	byAnchor map[uint32][]LeakPrint
	// Current is each printed secret's current version, so a hit on an older one is old_value.
	Current map[string]int
	// Prints counts the non-weak prints loaded.
	Prints int
}

// ErrLeakIndexUnavailable is a scan with no encryption key to derive the hasher from.
var ErrLeakIndexUnavailable = errors.New("leak index unavailable: no encryption key")

// newLeakIndex builds an index over prints with the given hasher.
func newLeakIndex(h *leakHasher, prints []LeakPrint, current map[string]int) *LeakIndex {
	idx := &LeakIndex{h: h, byAnchor: map[uint32][]LeakPrint{}, Current: current}
	for _, p := range prints {
		if p.Variant == LeakVariantWeak || p.Length < LeakAnchorWidth {
			continue
		}
		idx.byAnchor[p.Anchor] = append(idx.byAnchor[p.Anchor], p)
		idx.Prints++
	}
	return idx
}

// LeakIndex loads every print into an index for one scan run.
func (s *Service) LeakIndex(ctx context.Context) (*LeakIndex, error) {
	h := newLeakHasher(s.enc)
	if h == nil {
		return nil, ErrLeakIndexUnavailable
	}
	current := map[string]int{}
	if !s.leakPrintsReady(ctx, s.db) {
		return newLeakIndex(h, nil, current), nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.secret_id, p.version, p.variant, p.length, p.anchor, p.digest, s.version
		FROM secret_leak_prints p JOIN secrets s ON s.id = p.secret_id
		WHERE p.variant NOT IN (?, ?)`, LeakVariantWeak, LeakVariantUnopenable) // No LIMIT: a print left out is a leak never found
	if err != nil {
		return nil, fmt.Errorf("loading leak prints: %w", err)
	}
	defer closeRows(rows)
	var prints []LeakPrint
	for rows.Next() {
		var p LeakPrint
		var anchor int64
		var cur int
		if err := rows.Scan(&p.SecretID, &p.Version, &p.Variant, &p.Length, &anchor, &p.Digest, &cur); err != nil {
			return nil, fmt.Errorf("scanning a leak print: %w", err)
		}
		p.Anchor = uint32(anchor) //nolint:gosec // G115: an anchor is stored from a uint32
		current[p.SecretID] = cur
		prints = append(prints, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating leak prints: %w", err)
	}
	copies, err := s.externalCopyPrints(ctx)
	if err != nil {
		return nil, err
	}
	return newLeakIndex(h, append(prints, copies...), current), nil
}

// Empty reports whether the index holds no print, so a scan can skip reading anything.
func (x *LeakIndex) Empty() bool { return x == nil || x.Prints == 0 }

// Scan reports every exact occurrence of a printed value in text. Each 8-byte window's rolling
// hash is looked up in the anchor set, and only an anchor hit pays for the keyed digest of the
// candidate span, so the cost stays linear in the text.
func (x *LeakIndex) Scan(text []byte, emit func(LeakHit)) {
	if x.Empty() || len(text) < LeakAnchorWidth {
		return
	}
	acc := x.h.roll(text[:LeakAnchorWidth])
	for i := 0; ; i++ {
		if cands, ok := x.byAnchor[x.h.anchorOf(acc)]; ok {
			for _, p := range cands {
				if i+p.Length > len(text) {
					continue
				}
				if x.h.digest(string(text[i:i+p.Length])) == p.Digest {
					emit(LeakHit{SecretID: p.SecretID, Version: p.Version, Variant: p.Variant, Offset: i, Length: p.Length, SourceID: p.SourceID, Ref: p.Ref})
				}
			}
		}
		if i+LeakAnchorWidth >= len(text) {
			return
		}
		acc = x.h.next(acc, text[i], text[i+LeakAnchorWidth])
	}
}

// LeakCoverage is how much of the vault a scan can see: weak secrets (too short or plain to print)
// are listed so the page can name them instead of silently skipping them.
type LeakCoverage struct {
	Weak []LeakSecret
}

// LeakSecret names a secret for the leak scanner: never its value.
type LeakSecret struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Scope         string `json:"scope"`
	EnvironmentID string `json:"environmentId,omitempty"`
	Version       int    `json:"version"`
	// Restricted marks a secret in a folder that carries grants, which a broadcast must not name.
	Restricted bool `json:"-"`
	group      string
}

// WeakLeakSecrets lists the secrets whose current value was judged too weak to print.
func (s *Service) WeakLeakSecrets(ctx context.Context) ([]LeakSecret, error) {
	return s.markedLeakSecrets(ctx, LeakVariantWeak)
}

// UnopenableLeakSecrets lists the secrets whose current value did not open during the last
// backfill; they are not scanned until a later backfill opens them.
func (s *Service) UnopenableLeakSecrets(ctx context.Context) ([]LeakSecret, error) {
	return s.markedLeakSecrets(ctx, LeakVariantUnopenable)
}

func (s *Service) markedLeakSecretIDs(ctx context.Context, variant string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id FROM secrets s JOIN secret_leak_prints p
		ON p.secret_id = s.id AND p.version = s.version AND p.variant = ?
		WHERE s.system = 0 ORDER BY s.name LIMIT 1000`, variant)
	if err != nil {
		return nil, fmt.Errorf("listing %s secrets: %w", variant, err)
	}
	defer closeRows(rows)
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning a %s secret: %w", variant, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating %s secrets: %w", variant, err)
	}
	return ids, nil
}

// markedLeakSecrets names the secrets whose current version carries the given marker.
func (s *Service) markedLeakSecrets(ctx context.Context, variant string) ([]LeakSecret, error) {
	if !s.leakPrintsReady(ctx, s.db) {
		return nil, nil
	}
	ids, err := s.markedLeakSecretIDs(ctx, variant)
	if err != nil {
		return nil, err
	}
	byID, err := s.LeakSecrets(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]LeakSecret, 0, len(ids))
	for _, id := range ids {
		if sec, ok := byID[id]; ok {
			out = append(out, sec)
		}
	}
	return out, nil
}

// LeakSecrets names the given secrets for findings and alerts, with Restricted set from the folder
// grants. A deleted secret is simply absent.
func (s *Service) LeakSecrets(ctx context.Context, ids []string) (map[string]LeakSecret, error) {
	out := map[string]LeakSecret{}
	if len(ids) == 0 {
		return out, nil
	}
	foldered := false
	for start := 0; start < len(ids); start += 500 {
		end := min(start+500, len(ids))
		chunk := ids[start:end]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		query := "SELECT id, name, scope, COALESCE(environment_id, ''), COALESCE(group_name, ''), version FROM secrets WHERE id IN (" + placeholderList(len(chunk)) + ") LIMIT 1000" // SQL identifier: only "?" placeholders, counted from the chunk
		rows, err := s.db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("naming leaked secrets: %w", err)
		}
		for rows.Next() {
			var sec LeakSecret
			if err := rows.Scan(&sec.ID, &sec.Name, &sec.Scope, &sec.EnvironmentID, &sec.group, &sec.Version); err != nil {
				closeRows(rows)
				return nil, fmt.Errorf("scanning a leaked secret: %w", err)
			}
			if sec.group != "" {
				foldered = true
			}
			out[sec.ID] = sec
		}
		err = rows.Err()
		closeRows(rows)
		if err != nil {
			return nil, fmt.Errorf("iterating leaked secrets: %w", err)
		}
	}
	if !foldered {
		return out, nil
	}
	gate, err := s.folderGate(ctx, "")
	if err != nil {
		return nil, err
	}
	for id, sec := range out {
		sec.Restricted = gate.restricts(sec.group)
		out[id] = sec
	}
	return out, nil
}

// ViewableLeakSecrets keeps the ids userID may view: secrets.view at the secret's environment and,
// for a foldered secret, every folder grant on its path. A finding names a secret, so the findings
// list and every surface that shows one asks this first.
func (s *Service) ViewableLeakSecrets(ctx context.Context, userID string, ids []string) (map[string]LeakSecret, error) {
	all, err := s.LeakSecrets(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := map[string]LeakSecret{}
	if len(all) == 0 {
		return out, nil
	}
	gate, err := s.folderGate(ctx, userID)
	if err != nil {
		return nil, err
	}
	roleAt := map[string]bool{}
	for id, sec := range all {
		allowed, seen := roleAt[sec.EnvironmentID]
		if !seen {
			perr := s.requirePermission(ctx, userID, sec.EnvironmentID, rbac.PermSecretsView)
			if perr != nil && !errors.Is(perr, ErrAccessDenied) {
				return nil, perr
			}
			allowed = perr == nil
			roleAt[sec.EnvironmentID] = allowed
		}
		if !allowed {
			continue
		}
		ok, err := gate.allows(ctx, sec.EnvironmentID, sec.group, ActionView)
		if err != nil {
			return nil, err
		}
		if ok {
			out[id] = sec
		}
	}
	return out, nil
}

// DeliveredTo reports whether McHarbor itself delivers secretID to a workload: a recorded reference
// from the container's stack (by name, in envID) or from the container itself. The variable name
// is deliberately not compared: compose maps a stack variable to any container key
// (`POSTGRES_PASSWORD: ${DB_PASSWORD}`), and the reference is what says McHarbor put it there.
func (s *Service) DeliveredTo(ctx context.Context, secretID, envID, stack, container string) (bool, error) {
	query := `SELECT COUNT(*) FROM secret_references
		WHERE secret_id = ?
		  AND ((resource_type = 'stack' AND COALESCE(resource_name, '') = ? AND ? <> '' AND (environment_id IS NULL OR environment_id = ?))
		    OR (resource_type = 'container' AND ? <> '' AND (resource_id = ? OR COALESCE(resource_name, '') = ?)))`
	args := []any{secretID, stack, stack, envID, container, container, container}
	var n int
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("checking delivered references: %w", err)
	}
	return n > 0, nil
}

// placeholderList returns "?, ?, …" for n values.
func placeholderList(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}
