// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import (
	"context"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/rs/xid"
)

// kekInfo is the HKDF context for the key-wrapping key; bumping it would orphan every wrapped key.
const kekInfo = "mcharbor/kek/v1"

// KeyKind says what a ring key is for; a data key never doubles as an HMAC key and vice versa.
type KeyKind string

// KindData marks a data-encryption key (DEK) that seals v2 and v2a values.
const KindData KeyKind = "data"

// KindHMAC marks the key StableHash uses, kept random and wrapped so a master change never moves
// fingerprints.
const KindHMAC KeyKind = "hmac"

// StateActive marks the one key per kind that new writes use.
const StateActive = "active"

// StateRetiring marks a key still holding values that the re-encryption sweep has not moved yet.
const StateRetiring = "retiring"

// StateRetired marks a key no live value uses; it stays loaded so older backups still decrypt.
const StateRetired = "retired"

// ErrUnknownKid means a value names a key the loaded ring does not hold; callers reload the ring
// once, because another node may have rotated.
var ErrUnknownKid = errors.New("encryption: unknown key id")

// ErrAADRequired means a v2a (vault) value was opened, or sealed, without its associated data;
// AAD use is decided by the format alone, never by retrying without it.
var ErrAADRequired = errors.New("encryption: associated data required")

// ErrNoRing is returned by EncryptWithAAD before LoadRing: v2a vault values have no v1 fallback, so
// a caller must not seal vault data until the ring is booted.
var ErrNoRing = errors.New("encryption: key ring not loaded")

// WrappedKey is one stored ring row: the raw key sealed by the KEK with "kind:kid" as AAD, so a
// row can be neither swapped between kids nor relabelled as the other kind.
type WrappedKey struct {
	Kid     string
	Kind    KeyKind
	Wrapped string
	State   string
}

// keyRing is immutable once built; LoadRing swaps the whole pointer under the write lock.
type keyRing struct {
	data       map[string]cipher.AEAD
	activeData string
	hmacKey    []byte
	hmacKids   map[string]struct{}
}

func deriveKEK(master []byte) (cipher.AEAD, error) {
	kekBytes, err := hkdf.Key(sha256.New, master, nil, kekInfo, keyLength)
	if err != nil {
		return nil, fmt.Errorf("deriving key-wrapping key: %w", err)
	}
	return newAEAD(kekBytes)
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := newAESCipher(key)
	if err != nil {
		return nil, fmt.Errorf("creating AES cipher: %w", err)
	}
	aead, err := newGCM(block)
	if err != nil {
		return nil, fmt.Errorf("creating GCM: %w", err)
	}
	return aead, nil
}

func validKind(kind KeyKind) bool {
	return kind == KindData || kind == KindHMAC
}

func validState(state string) bool {
	return state == StateActive || state == StateRetiring || state == StateRetired
}

// maxKidRunes caps a kid echoed into an error, since a kid parsed from a stored value is untrusted.
const maxKidRunes = 64

// quoteKid renders kid for an error message: quoted, so control characters cannot forge log lines,
// and capped so a corrupt value cannot flood the log.
func quoteKid(kid string) string {
	if r := []rune(kid); len(r) > maxKidRunes {
		kid = string(r[:maxKidRunes])
	}
	return fmt.Sprintf("%q", kid)
}

// wrapAAD binds a wrapped key to both its kind and its kid, so a row can be neither moved to
// another kid nor relabelled as the other kind.
func wrapAAD(kind KeyKind, kid string) []byte {
	return []byte(string(kind) + ":" + kid)
}

func wrapKey(kek cipher.AEAD, kind KeyKind, kid string, raw []byte) (string, error) {
	return seal(kek, raw, wrapAAD(kind, kid))
}

// ErrUnwrap means a stored ring key does not open with the master key's KEK, which is how a master
// change (or a wrong master) shows; the boot path re-wraps from the previous master on it.
var ErrUnwrap = errors.New("encryption: key does not unwrap with this master key")

func unwrapKey(kek cipher.AEAD, kind KeyKind, kid, wrapped string) ([]byte, error) {
	raw, err := open(kek, wrapped, wrapAAD(kind, kid))
	if err != nil {
		return nil, fmt.Errorf("unwrapping key %s: %w: %w", quoteKid(kid), ErrUnwrap, err)
	}
	if len(raw) != keyLength {
		clear(raw)
		return nil, fmt.Errorf("unwrapping key %s: want %d bytes, got %d", quoteKid(kid), keyLength, len(raw))
	}
	return raw, nil
}

// WrapNewKey makes a random key of kind with a fresh xid kid and returns it wrapped by the KEK;
// the ring is not changed, so the caller stores the row and reloads.
func (s *Service) WrapNewKey(kind KeyKind) (kid string, wrapped string, raw []byte, err error) {
	if !validKind(kind) {
		return "", "", nil, fmt.Errorf("encryption: unknown key kind %q", kind)
	}
	st := s.state()
	if st == nil {
		return "", "", nil, ErrVaultSealed
	}
	raw = make([]byte, keyLength)
	if _, err := randRead(raw); err != nil {
		return "", "", nil, fmt.Errorf("generating key: %w", err)
	}
	kid = xid.New().String()
	wrapped, err = wrapKey(st.m.kek, kind, kid, raw)
	if err != nil {
		clear(raw)
		return "", "", nil, err
	}
	return kid, wrapped, raw, nil
}

// unwrapRingKey is LoadRing's unwrap; a seam so a test can see the raw keys it hands out.
var unwrapRingKey = unwrapKey

// LoadRing unwraps every key and installs the ring atomically; it refuses a ring without exactly one
// active key per kind and leaves the previous ring in place on any error, sealed included.
func (s *Service) LoadRing(keys []WrappedKey) (err error) {
	st := s.state()
	if st == nil {
		return ErrVaultSealed
	}
	ring := &keyRing{data: map[string]cipher.AEAD{}, hmacKids: map[string]struct{}{}}
	defer func() {
		if err != nil {
			clear(ring.hmacKey)
		}
	}()
	seen := map[string]struct{}{}
	activeHMAC := 0
	for _, k := range keys {
		if !validKind(k.Kind) {
			return fmt.Errorf("encryption: key %s has unknown kind %q", quoteKid(k.Kid), k.Kind)
		}
		if !validState(k.State) {
			return fmt.Errorf("encryption: key %s has unknown state %q", quoteKid(k.Kid), k.State)
		}
		if k.Kid == "" || strings.Contains(k.Kid, ":") {
			return fmt.Errorf("encryption: invalid key id %s", quoteKid(k.Kid))
		}
		if _, dup := seen[k.Kid]; dup {
			return fmt.Errorf("encryption: duplicate key id %s", quoteKid(k.Kid))
		}
		seen[k.Kid] = struct{}{}

		raw, err := unwrapRingKey(st.m.kek, k.Kind, k.Kid, k.Wrapped)
		if err != nil {
			return err
		}
		if k.Kind == KindHMAC {
			ring.hmacKids[k.Kid] = struct{}{}
			if k.State == StateActive {
				activeHMAC++
				ring.hmacKey = raw
			} else {
				clear(raw)
			}
			continue
		}
		// aes.NewCipher expands the key into its own schedule, so raw can be wiped right away.
		aead, err := newAEAD(raw)
		clear(raw)
		if err != nil {
			return err
		}
		ring.data[k.Kid] = aead
		if k.State == StateActive {
			if ring.activeData != "" {
				return fmt.Errorf("encryption: more than one active data key (%s, %s)", quoteKid(ring.activeData), quoteKid(k.Kid))
			}
			ring.activeData = k.Kid
		}
	}
	if ring.activeData == "" {
		return errors.New("encryption: ring has no active data key")
	}
	if activeHMAC != 1 {
		return fmt.Errorf("encryption: ring needs exactly one active hmac key, has %d", activeHMAC)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.st.Load()
	if cur == nil {
		return ErrVaultSealed
	}
	if cur.m != st.m {
		return ErrMasterChanged
	}
	next := *cur
	next.ring = ring
	s.st.Store(&next)
	return nil
}

// ActiveKid returns the kid new values are sealed under, or "" while no ring is loaded or sealed.
func (s *Service) ActiveKid() string {
	st := s.state()
	if st == nil || st.ring == nil {
		return ""
	}
	return st.ring.activeData
}

// KnowsKid reports whether the loaded ring can open values sealed under kid; only data keys count,
// since values are never sealed with an HMAC key.
func (s *Service) KnowsKid(kid string) bool {
	st := s.state()
	if st == nil || st.ring == nil {
		return false
	}
	_, ok := st.ring.data[kid]
	return ok
}

// EncryptWithAAD seals plain as v2a bound to aad (the vault uses `secret:<id>`), so the value only
// opens for that same aad; it needs a loaded ring and a non-empty aad. Sealed-looking input is sealed
// like any text (the vault refuses it earlier with secrets.ErrValueSealed).
func (s *Service) EncryptWithAAD(plain, aad string) (string, error) {
	if aad == "" {
		return "", ErrAADRequired
	}
	st := s.state()
	if st == nil {
		return "", ErrVaultSealed
	}
	if st.ring == nil {
		return "", ErrNoRing
	}
	sealed, err := seal(st.ring.data[st.ring.activeData], []byte(plain), []byte(aad))
	if err != nil {
		return "", err
	}
	return prefixV2A + st.ring.activeData + ":" + sealed, nil
}

// DecryptWithAAD opens vault data: v2a with aad, v1 (legacy vault values) without, and refuses v2 with
// ErrAADRequired so another column's ciphertext pasted into a vault row never opens as vault data.
func (s *Service) DecryptWithAAD(v, aad string) (string, error) {
	switch {
	case strings.HasPrefix(v, prefixV2A):
		if aad == "" {
			return "", ErrAADRequired
		}
		return s.openV2(strings.TrimPrefix(v, prefixV2A), []byte(aad))
	case strings.HasPrefix(v, prefixV2):
		return "", ErrAADRequired
	default:
		return s.Decrypt(v)
	}
}

// openV2 opens "<kid>:<b64>" with the ring key named by kid, using exactly the given aad.
func (s *Service) openV2(rest string, aad []byte) (string, error) {
	kid, body, ok := strings.Cut(rest, ":")
	if !ok || kid == "" {
		return "", errors.New("encryption: malformed v2 value")
	}
	aead, reload, sealed := s.dataKey(kid)
	if sealed {
		return "", ErrVaultSealed
	}
	if aead == nil && reload != nil && reload() == nil {
		aead, _, sealed = s.dataKey(kid)
		if sealed {
			return "", ErrVaultSealed
		}
	}
	if aead == nil {
		return "", fmt.Errorf("%w: %s", ErrUnknownKid, quoteKid(kid))
	}
	plaintext, err := open(aead, body, aad)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// dataKey returns the ring key for kid (nil when unknown), the installed reloader (read under the
// lock; the caller runs it without the lock, since LoadRing takes the write lock) and whether the
// vault is sealed.
func (s *Service) dataKey(kid string) (cipher.AEAD, func() error, bool) {
	s.mu.RLock()
	reload := s.reloadNow
	s.mu.RUnlock()
	st := s.state()
	if st == nil {
		return nil, nil, true
	}
	var aead cipher.AEAD
	if st.ring != nil {
		aead = st.ring.data[kid]
	}
	return aead, reload, false
}

// SetReloader installs fn, which Decrypt runs once (then retries once) when a value names a kid
// the ring lacks, because another node may have rotated; fn owns its timeout and rate limit.
func (s *Service) SetReloader(fn func(ctx context.Context) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reloader, s.reloadNow = fn, nil
	if fn != nil {
		s.reloadNow = func() error { return fn(context.Background()) }
	}
}

// missReloadGap is the least time between two LoadRingAfterMiss reads, so a flood of unknown tokens
// costs at most one ring read per gap.
const missReloadGap = time.Second

// LoadRingAfterMiss is for a node without a ring (still pending_switch) whose fingerprint lookup
// missed: another node may have switched and fingerprinted under the ring's HMAC key. It runs the
// installed reloader at most once per gap, never waits, and reports whether a ring is now loaded.
func (s *Service) LoadRingAfterMiss(ctx context.Context) bool {
	st := s.state()
	if st == nil {
		return false
	}
	s.mu.RLock()
	hasRing, reload := st.ring != nil, s.reloader
	s.mu.RUnlock()
	if hasRing || reload == nil {
		return false
	}
	now := time.Now()
	if s.missClock != nil {
		now = s.missClock()
	}
	s.missMu.Lock()
	if !s.missLast.IsZero() && now.Sub(s.missLast) < missReloadGap {
		s.missMu.Unlock()
		return false
	}
	s.missLast = now
	s.missMu.Unlock()
	if err := reload(ctx); err != nil {
		// The error names a kid at most, never key material; the lookup that missed still fails closed.
		slog.Warn("loading the encryption key ring after a fingerprint miss failed", "error", err)
		return false
	}
	return s.ActiveKid() != ""
}

// KidOf returns the kid and format ("v1", "v2", "v2a") of a sealed value without opening it, so a
// sweep can find values under a retiring key; a v1 value has no kid and anything else is "", "".
func KidOf(v string) (kid string, format string) {
	var rest string
	switch {
	case strings.HasPrefix(v, prefixV2A):
		rest, format = strings.TrimPrefix(v, prefixV2A), "v2a"
	case strings.HasPrefix(v, prefixV2):
		rest, format = strings.TrimPrefix(v, prefixV2), "v2"
	case strings.HasPrefix(v, prefix):
		return "", "v1"
	default:
		return "", ""
	}
	kid, _, ok := strings.Cut(rest, ":")
	if !ok || kid == "" {
		return "", ""
	}
	return kid, format
}

// RewrapAll re-seals every key, unwrapped with the KEK of previousMaster, under this Service's KEK
// after a master key change; kids, kinds and states are kept and the input slice is not touched.
func (s *Service) RewrapAll(keys []WrappedKey, previousMaster []byte) ([]WrappedKey, error) {
	st := s.state()
	if st == nil {
		return nil, ErrVaultSealed
	}
	if len(previousMaster) != keyLength {
		return nil, fmt.Errorf("previous master key must be %d bytes, got %d", keyLength, len(previousMaster))
	}
	prevKEK, err := deriveKEK(previousMaster)
	if err != nil {
		return nil, err
	}
	out := make([]WrappedKey, 0, len(keys))
	for _, k := range keys {
		raw, err := unwrapKey(prevKEK, k.Kind, k.Kid, k.Wrapped)
		if err != nil {
			return nil, err
		}
		wrapped, err := wrapKey(st.m.kek, k.Kind, k.Kid, raw)
		clear(raw)
		if err != nil {
			return nil, err
		}
		k.Wrapped = wrapped
		out = append(out, k)
	}
	return out, nil
}
