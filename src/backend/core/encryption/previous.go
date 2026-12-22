// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryption

import (
	"crypto/cipher"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
)

// ErrNoPreviousMaster means a re-wrap was asked for while no previous master key is configured.
var ErrNoPreviousMaster = errors.New("encryption: no previous master key configured")

// previousMaster is the master key an operator changed away from (ENCRYPTION_KEY_PREVIOUS): it only
// opens, never seals, so old v1 values and an old-master ring stay readable until they are moved.
type previousMaster struct {
	gcm cipher.AEAD
	kek cipher.AEAD
	key []byte
}

// SetPreviousMaster configures the master key this instance ran with before a master change. A key
// equal to the current master configures nothing, since every value it opens the current one opens.
// It needs an installed master: a sealed Service refuses with ErrVaultSealed.
func (s *Service) SetPreviousMaster(key []byte) error {
	if len(key) != keyLength {
		return fmt.Errorf("previous master key must be %d bytes, got %d", keyLength, len(key))
	}
	st := s.state()
	if st == nil {
		return ErrVaultSealed
	}
	if subtle.ConstantTimeCompare(key, st.m.hashKey) == 1 {
		return nil
	}
	gcm, err := newAEAD(key)
	if err != nil {
		return err
	}
	kek, err := deriveKEK(key)
	if err != nil {
		return err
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
	next.previous = &previousMaster{gcm: gcm, kek: kek, key: append([]byte(nil), key...)}
	s.st.Store(&next)
	return nil
}

// HasPreviousMaster reports whether a previous master key differing from the current one is configured.
func (s *Service) HasPreviousMaster() bool {
	return s.prev() != nil
}

// prev returns the previous master, or nil when none is set or the vault is sealed.
func (s *Service) prev() *previousMaster {
	st := s.state()
	if st == nil {
		return nil
	}
	return st.previous
}

// NeedsPreviousMaster reports whether v is a v1 value that opens with the previous master only, so
// the status page can say when ENCRYPTION_KEY_PREVIOUS may be removed. It never returns the value.
func (s *Service) NeedsPreviousMaster(v string) bool {
	st := s.state()
	if st == nil || st.previous == nil || !strings.HasPrefix(v, prefix) {
		return false
	}
	p := st.previous
	body := strings.TrimPrefix(v, prefix)
	if plain, err := open(st.m.gcm, body, nil); err == nil {
		clear(plain)
		return false
	}
	plain, err := open(p.gcm, body, nil)
	if err != nil {
		return false
	}
	clear(plain)
	return true
}

// V1OpensWithCurrentMaster reports whether v is a v1 value the current raw master opens; the status
// check treats every other v1 value, unreadable ones included, as still needing the previous master.
func (s *Service) V1OpensWithCurrentMaster(v string) bool {
	st := s.state()
	if st == nil || !strings.HasPrefix(v, prefix) {
		return false
	}
	plain, err := open(st.m.gcm, strings.TrimPrefix(v, prefix), nil)
	if err != nil {
		return false
	}
	clear(plain)
	return true
}

// KeysNotOnCurrentMaster counts ring rows the current master's KEK cannot unwrap, so the status
// page keeps the previous master needed while any row is still wrapped by another master. While
// sealed there is no current master, so every row counts.
func (s *Service) KeysNotOnCurrentMaster(keys []WrappedKey) int {
	st := s.state()
	if st == nil {
		return len(keys)
	}
	n := 0
	for _, k := range keys {
		raw, err := unwrapKey(st.m.kek, k.Kind, k.Kid, k.Wrapped)
		if err != nil {
			n++
			continue
		}
		clear(raw)
	}
	return n
}

// LegacyStableHashPrevious is LegacyStableHash under the previous master, or "" when none is set,
// so a fingerprint stored before both the ring and a master change can still be found and moved.
func (s *Service) LegacyStableHashPrevious(value string) string {
	p := s.prev()
	if p == nil {
		return ""
	}
	return hmacHex(p.key, value)
}

// RewrapFromPrevious returns the rows the current KEK cannot open, re-wrapped from the previous
// master's KEK; rows already on the current master are left out, so a part-moved ring is fine.
func (s *Service) RewrapFromPrevious(keys []WrappedKey) ([]WrappedKey, error) {
	st := s.state()
	if st == nil {
		return nil, ErrVaultSealed
	}
	p := st.previous
	if p == nil {
		return nil, ErrNoPreviousMaster
	}
	var out []WrappedKey
	for _, k := range keys {
		if raw, err := unwrapKey(st.m.kek, k.Kind, k.Kid, k.Wrapped); err == nil {
			clear(raw)
			continue
		}
		raw, err := unwrapKey(p.kek, k.Kind, k.Kid, k.Wrapped)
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

// openV1Previous opens a v1 body with st's previous master, for values sealed before a master change.
func openV1Previous(st *masterState, body string) ([]byte, bool) {
	if st.previous == nil {
		return nil, false
	}
	plain, err := open(st.previous.gcm, body, nil)
	if err != nil {
		return nil, false
	}
	return plain, true
}
