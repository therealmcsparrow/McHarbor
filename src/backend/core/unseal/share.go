// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/unseal/shamir"
)

const (
	sharePrefix   = "MHS1"
	shareDomain   = "mcharbor/share/v1|"
	verifierLabel = "mcharbor/seal-share/v1|"
)

// MinShares and MaxShares bound N and M for a Shamir seal: 2 <= N <= M <= 10.
const (
	MinShares = 2
	MaxShares = 10
)

// ErrShareLimits refuses a split outside 2 <= N <= M <= 10.
var ErrShareLimits = errors.New("unseal: shares need 2 <= threshold <= count <= 10")

// ErrMalformedShare refuses text that is not an MHS1 share at all.
var ErrMalformedShare = errors.New("unseal: not a share")

// ErrShareChecksum refuses a share whose checksum does not match: a typo, caught before the share
// reaches a session, so it never spoils a quorum or counts as a guess.
var ErrShareChecksum = errors.New("unseal: share checksum does not match; check for a typo")

// SplitKey splits a 32-byte quorum key into count shares, threshold of which rebuild it.
func SplitKey(key []byte, threshold, count int) ([]shamir.Share, error) {
	if threshold < MinShares || threshold > count || count > MaxShares {
		return nil, ErrShareLimits
	}
	if len(key) != keyLength {
		return nil, ErrMalformedShare
	}
	return shamir.Split(key, threshold, count)
}

// CombineKey rebuilds the quorum key from shares. Below the threshold it returns an unrelated key,
// which then fails to open the shamir envelope; the share verifiers catch bad shares before that.
func CombineKey(shares []shamir.Share) ([]byte, error) {
	for _, s := range shares {
		if len(s.Value) != keyLength {
			return nil, ErrMalformedShare
		}
	}
	return shamir.Combine(shares)
}

func shareMessage(sealID string, index byte, value []byte) []byte {
	msg := []byte(shareDomain + sealID + "|" + strconv.Itoa(int(index)) + "|")
	return append(msg, value...)
}

// FormatShare renders one share as "MHS1-<sealId>-<index>-<base32 32 B>-<check>"; the sealId lets a
// share from an older set be refused with its own code, and the check catches typos.
func FormatShare(sealID string, s shamir.Share) (string, error) {
	if !validID(sealID) || s.Index == 0 || len(s.Value) != keyLength {
		return "", ErrMalformedShare
	}
	return strings.Join([]string{
		sharePrefix, sealID, strconv.Itoa(int(s.Index)), crockfordEncode(s.Value),
		checkChars(crc20(shareMessage(sealID, s.Index, s.Value))),
	}, "-"), nil
}

// ParseShare reads a printed share back. The caller compares the returned sealID with the current
// one before using the share.
func ParseShare(text string) (string, shamir.Share, error) {
	text = strings.TrimSpace(text)
	if len(text) > 256 {
		return "", shamir.Share{}, ErrMalformedShare
	}
	parts := strings.Split(text, "-")
	if len(parts) != 5 || !strings.EqualFold(parts[0], sharePrefix) {
		return "", shamir.Share{}, ErrMalformedShare
	}
	sealID := strings.ToLower(parts[1])
	index, err := strconv.Atoi(parts[2])
	if !validID(sealID) || err != nil || index < 1 || index > shamir.MaxParts || strconv.Itoa(index) != parts[2] {
		return "", shamir.Share{}, ErrShareChecksum
	}
	value, err := crockfordDecode(parts[3], keyLength)
	if err != nil {
		return "", shamir.Share{}, ErrShareChecksum
	}
	check, ok := parseCheck(parts[4])
	if !ok || !checksumMatches(shareMessage(sealID, byte(index), value), check) {
		clear(value)
		return "", shamir.Share{}, ErrShareChecksum
	}
	return sealID, shamir.Share{Index: byte(index), Value: value}, nil
}

func shareVerifier(sealID string, index byte, value []byte) []byte {
	h := sha256.New()
	h.Write([]byte(verifierLabel + sealID + "|" + strconv.Itoa(int(index)) + "|"))
	h.Write(value)
	return h.Sum(nil)
}

// ShareVerifier returns hex(SHA-256("mcharbor/seal-share/v1|sealId|index|share")), stored per share
// so any node can refuse a garbage share before it spoils a quorum. A single share of a random key
// is uniformly random, so its hash reveals nothing about the key.
func ShareVerifier(sealID string, s shamir.Share) string {
	return hex.EncodeToString(shareVerifier(sealID, s.Index, s.Value))
}

// VerifyShare reports, in constant time, whether s matches the stored verifier for sealID.
func VerifyShare(sealID string, s shamir.Share, verifier string) bool {
	want, err := hex.DecodeString(verifier)
	if err != nil || len(want) != sha256.Size {
		return false
	}
	return subtle.ConstantTimeCompare(shareVerifier(sealID, s.Index, s.Value), want) == 1
}
