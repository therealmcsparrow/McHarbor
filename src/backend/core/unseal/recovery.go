// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"crypto/subtle"
	"errors"
	"strings"
)

const (
	recoveryPrefix = "MHR1-"
	recoveryDomain = "mcharbor/recovery/v1|"
	recoveryGroup  = 4
	checkLength    = 4
)

// ErrMalformedRecoveryKey refuses text that is not an MHR1 recovery key at all.
var ErrMalformedRecoveryKey = errors.New("unseal: not a recovery key")

// ErrRecoveryKeyChecksum refuses a recovery key whose checksum does not match: a typo, caught
// before the key is tried, so it never counts as a guess.
var ErrRecoveryKeyChecksum = errors.New("unseal: recovery key checksum does not match; check for a typo")

// parseCheck reads four Crockford characters as a 20-bit value.
func parseCheck(s string) (uint32, bool) {
	if len(s) != checkLength {
		return 0, false
	}
	var v uint32
	for i := range len(s) {
		c, ok := crockfordValue(s[i])
		if !ok {
			return 0, false
		}
		v = v<<5 | uint32(c)
	}
	return v, true
}

func checksumMatches(msg []byte, got uint32) bool {
	return subtle.ConstantTimeEq(int32(crc20(msg)), int32(got)) == 1
}

// FormatRecoveryKey renders raw (32 bytes) as "MHR1-" + 13 groups of four Crockford characters +
// "-" + a four-character CRC-20 check.
func FormatRecoveryKey(raw []byte) (string, error) {
	if len(raw) != keyLength {
		return "", ErrMalformedRecoveryKey
	}
	body := crockfordEncode(raw)
	var b strings.Builder
	b.WriteString(recoveryPrefix)
	for i := 0; i < len(body); i += recoveryGroup {
		b.WriteString(body[i:min(i+recoveryGroup, len(body))])
		b.WriteByte('-')
	}
	b.WriteString(checkChars(crc20(append([]byte(recoveryDomain), raw...))))
	return b.String(), nil
}

// NewRecoveryKey returns a fresh random recovery key and its printed form.
func NewRecoveryKey() ([]byte, string, error) {
	raw, err := RandomKey()
	if err != nil {
		return nil, "", err
	}
	text, err := FormatRecoveryKey(raw)
	if err != nil {
		clear(raw)
		return nil, "", err
	}
	return raw, text, nil
}

// compact drops the separators a person may type or paste: dashes, spaces and line breaks.
func compact(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '-', ' ', '\t', '\r', '\n':
			return -1
		}
		return r
	}, s)
}

// ParseRecoveryKey reads a printed recovery key back to its 32 bytes, tolerating case, Crockford
// look-alikes and separators; a typo is ErrRecoveryKeyChecksum.
func ParseRecoveryKey(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if len(s) > 256 || len(s) < len(recoveryPrefix) || !strings.EqualFold(s[:len(recoveryPrefix)], recoveryPrefix) {
		return nil, ErrMalformedRecoveryKey
	}
	rest := compact(s[len(recoveryPrefix):])
	bodyLen := (keyLength*8 + 4) / 5
	if len(rest) != bodyLen+checkLength {
		return nil, ErrMalformedRecoveryKey
	}
	raw, err := crockfordDecode(rest[:bodyLen], keyLength)
	if err != nil {
		return nil, ErrRecoveryKeyChecksum
	}
	check, ok := parseCheck(rest[bodyLen:])
	if !ok || !checksumMatches(append([]byte(recoveryDomain), raw...), check) {
		clear(raw)
		return nil, ErrRecoveryKeyChecksum
	}
	return raw, nil
}
