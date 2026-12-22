// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package shamir splits a secret into shares so that any threshold of them rebuilds it and fewer
// reveal nothing about it: Shamir's scheme over GF(2^8), byte by byte, with constant-time field
// arithmetic. It has no format, ids or checksums; core/unseal adds those around a Share.
//
// Layer: prims.
package shamir

import (
	"crypto/rand"
	"errors"
	"fmt"
)

// MaxParts is the most shares one split can produce: share indexes are the non-zero bytes.
const MaxParts = 255

// ErrBadThreshold refuses a split whose threshold or part count is outside 2 <= t <= n <= 255.
var ErrBadThreshold = errors.New("shamir: need 2 <= threshold <= parts <= 255")

// ErrEmptySecret refuses a split of nothing, which would produce shares that look valid.
var ErrEmptySecret = errors.New("shamir: secret is empty")

// ErrTooFewShares refuses a combine of fewer than two shares; one share is never a quorum.
var ErrTooFewShares = errors.New("shamir: at least two shares are needed")

// ErrZeroIndex refuses a share at x = 0, which would be the secret itself.
var ErrZeroIndex = errors.New("shamir: share index 0 is not valid")

// ErrDuplicateIndex refuses two shares at the same x, which would divide by zero in interpolation.
var ErrDuplicateIndex = errors.New("shamir: duplicate share index")

// ErrShareLength refuses shares of different or zero length, which cannot belong to one split.
var ErrShareLength = errors.New("shamir: shares differ in length")

// Share is one point of every byte's polynomial: Index is x (1..255) and Value holds y per byte.
type Share struct {
	Index byte
	Value []byte
}

// Split returns parts shares of secret, any threshold of which rebuild it; indexes are 1..parts and
// coefficients come from crypto/rand.
func Split(secret []byte, threshold, parts int) ([]Share, error) {
	if threshold < 2 || threshold > parts || parts > MaxParts {
		return nil, ErrBadThreshold
	}
	if len(secret) == 0 {
		return nil, ErrEmptySecret
	}
	deg := threshold - 1
	coeffs := make([]byte, len(secret)*deg)
	defer clear(coeffs)
	if _, err := rand.Read(coeffs); err != nil {
		return nil, fmt.Errorf("shamir: reading random coefficients: %w", err)
	}
	shares := make([]Share, parts)
	for p := range parts {
		x := byte(p + 1)
		value := make([]byte, len(secret))
		for i, s := range secret {
			c := coeffs[i*deg : (i+1)*deg]
			// Horner: ((c[deg-1]·x + c[deg-2])·x + … + c[0])·x + secret.
			var y byte
			for k := deg - 1; k >= 0; k-- {
				y = mul(y, x) ^ c[k]
			}
			value[i] = mul(y, x) ^ s
		}
		shares[p] = Share{Index: x, Value: value}
	}
	return shares, nil
}

// Combine rebuilds the secret from shares by Lagrange interpolation at x = 0. It cannot tell a
// quorum from fewer shares: below the threshold the result is an unrelated value, so the caller
// checks it (core/unseal opens an envelope with it).
func Combine(shares []Share) ([]byte, error) {
	if len(shares) < 2 {
		return nil, ErrTooFewShares
	}
	size := len(shares[0].Value)
	seen := map[byte]struct{}{}
	for _, s := range shares {
		if s.Index == 0 {
			return nil, ErrZeroIndex
		}
		if _, dup := seen[s.Index]; dup {
			return nil, ErrDuplicateIndex
		}
		seen[s.Index] = struct{}{}
		if len(s.Value) != size || size == 0 {
			return nil, ErrShareLength
		}
	}
	out := make([]byte, size)
	for i, si := range shares {
		// basis = Π_{j≠i} x_j / (x_j − x_i); subtraction is XOR in GF(2^8).
		basis := byte(1)
		for j, sj := range shares {
			if i == j {
				continue
			}
			basis = mul(basis, mul(sj.Index, inv(sj.Index^si.Index)))
		}
		for k, y := range si.Value {
			out[k] ^= mul(basis, y)
		}
	}
	return out, nil
}
