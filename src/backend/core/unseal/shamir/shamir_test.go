// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package shamir

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"
)

// refMul is a plain shift-and-reduce multiply, written independently of mul, to check it against.
func refMul(a, b byte) byte {
	var p uint16
	for i := range 8 {
		if b&(1<<i) != 0 {
			p ^= uint16(a) << i
		}
	}
	for i := 15; i >= 8; i-- {
		if p&(1<<i) != 0 {
			p ^= 0x11b << (i - 8)
		}
	}
	return byte(p)
}

func TestFieldArithmetic(t *testing.T) {
	for a := range 256 {
		for b := range 256 {
			if got, want := mul(byte(a), byte(b)), refMul(byte(a), byte(b)); got != want {
				t.Fatalf("mul(%d, %d) = %d, want %d", a, b, got, want)
			}
		}
		if a != 0 {
			if got := mul(byte(a), inv(byte(a))); got != 1 {
				t.Fatalf("a · inv(a) for a = %d is %d, want 1", a, got)
			}
		}
	}
	if mul(0x57, 0x83) != 0xc1 {
		t.Fatal("mul(0x57, 0x83) must be 0xc1 (FIPS-197 example)")
	}
}

func randomSecret(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

// subsets calls fn with every k-subset of 0..n-1.
func subsets(n, k int, fn func([]int)) {
	idx := make([]int, k)
	var rec func(start, depth int)
	rec = func(start, depth int) {
		if depth == k {
			fn(idx)
			return
		}
		for i := start; i < n; i++ {
			idx[depth] = i
			rec(i+1, depth+1)
		}
	}
	rec(0, 0)
}

func pick(shares []Share, idx []int) []Share {
	out := make([]Share, len(idx))
	for i, j := range idx {
		out[i] = shares[j]
	}
	return out
}

// TestAnyThresholdReconstructs is the core property: every subset of at least threshold shares
// rebuilds the secret, and every subset of threshold−1 shares does not.
func TestAnyThresholdReconstructs(t *testing.T) {
	for parts := 2; parts <= 7; parts++ {
		for threshold := 2; threshold <= parts; threshold++ {
			secret := randomSecret(t, 32)
			shares, err := Split(secret, threshold, parts)
			if err != nil {
				t.Fatal(err)
			}
			for k := threshold; k <= parts; k++ {
				subsets(parts, k, func(idx []int) {
					got, err := Combine(pick(shares, idx))
					if err != nil || !bytes.Equal(got, secret) {
						t.Fatalf("t=%d n=%d subset %v: Combine = %x, %v", threshold, parts, idx, got, err)
					}
				})
			}
			if threshold-1 >= 2 {
				subsets(parts, threshold-1, func(idx []int) {
					got, err := Combine(pick(shares, idx))
					if err != nil {
						t.Fatal(err)
					}
					if bytes.Equal(got, secret) {
						t.Fatalf("t=%d n=%d: %d shares %v rebuilt the secret", threshold, parts, threshold-1, idx)
					}
				})
			}
		}
	}
}

// TestRandomSubsetsUpToTen covers the 2 <= N <= M <= 10 range core/unseal allows, with shares in
// shuffled order and secrets of several lengths.
func TestRandomSubsetsUpToTen(t *testing.T) {
	for range 200 {
		r := randomSecret(t, 3)
		parts := 2 + int(r[0])%9
		threshold := 2 + int(r[1])%(parts-1)
		secret := randomSecret(t, 1+int(r[2])%64)
		shares, err := Split(secret, threshold, parts)
		if err != nil {
			t.Fatal(err)
		}
		perm := randomSecret(t, parts)
		for i := parts - 1; i > 0; i-- {
			j := int(perm[i]) % (i + 1)
			shares[i], shares[j] = shares[j], shares[i]
		}
		got, err := Combine(shares[:threshold])
		if err != nil || !bytes.Equal(got, secret) {
			t.Fatalf("t=%d n=%d len=%d: Combine = %x, %v", threshold, parts, len(secret), got, err)
		}
	}
}

// TestInterpolationThroughAnyCandidate checks Combine against an independent Lagrange evaluator:
// for threshold−1 real shares plus any candidate secret, the completed share set combines back to the
// candidate. It checks interpolation, not secrecy; TestAnyThresholdReconstructs (t−1 subsets) and
// TestSingleShareIsUniform are the tests that guard secrecy.
func TestInterpolationThroughAnyCandidate(t *testing.T) {
	for threshold := 2; threshold <= 5; threshold++ {
		shares, err := Split(randomSecret(t, 1), threshold, threshold+2)
		if err != nil {
			t.Fatal(err)
		}
		known := shares[:threshold-1]
		for candidate := range 256 {
			// The polynomial through (0, candidate) and the known points; evaluate it at a fresh x.
			points := append([]Share{{Index: 0, Value: []byte{byte(candidate)}}}, known...)
			x := byte(200)
			y := lagrangeAt(points, x)
			full := append(append([]Share{}, known...), Share{Index: x, Value: []byte{y}})
			got, err := Combine(full)
			if err != nil {
				t.Fatal(err)
			}
			if got[0] != byte(candidate) {
				t.Fatalf("t=%d: secret %d is not consistent with %d shares", threshold, candidate, threshold-1)
			}
		}
	}
}

// lagrangeAt evaluates the polynomial through points (single-byte values) at x.
func lagrangeAt(points []Share, x byte) byte {
	var out byte
	for i, pi := range points {
		basis := byte(1)
		for j, pj := range points {
			if i != j {
				basis = mul(basis, mul(pj.Index^x, inv(pj.Index^pi.Index)))
			}
		}
		out ^= mul(basis, pi.Value[0])
	}
	return out
}

// TestSingleShareIsUniform checks that one share byte of a fixed secret is spread over all 256
// values (a chi-square bound far above the 99.99th percentile for 255 degrees of freedom).
func TestSingleShareIsUniform(t *testing.T) {
	const rounds = 256 * 64
	var counts [256]int
	secret := []byte{0x42}
	for range rounds {
		shares, err := Split(secret, 3, 3)
		if err != nil {
			t.Fatal(err)
		}
		counts[shares[0].Value[0]]++
	}
	expected := float64(rounds) / 256
	var chi float64
	for _, c := range counts {
		d := float64(c) - expected
		chi += d * d / expected
	}
	if chi > 400 {
		t.Fatalf("share byte distribution chi-square = %.1f, want < 400", chi)
	}
}

func TestSplitAndCombineRefuseBadInput(t *testing.T) {
	for _, c := range []struct{ t, n int }{{1, 3}, {4, 3}, {2, 256}, {0, 0}} {
		if _, err := Split([]byte{1}, c.t, c.n); !errors.Is(err, ErrBadThreshold) {
			t.Errorf("Split t=%d n=%d = %v, want ErrBadThreshold", c.t, c.n, err)
		}
	}
	if _, err := Split(nil, 2, 3); !errors.Is(err, ErrEmptySecret) {
		t.Errorf("Split of nothing = %v", err)
	}
	shares, err := Split([]byte{1, 2, 3}, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		in   []Share
		want error
	}{
		"one share":  {shares[:1], ErrTooFewShares},
		"zero index": {[]Share{shares[0], {Index: 0, Value: []byte{1, 2, 3}}}, ErrZeroIndex},
		"duplicate":  {[]Share{shares[0], shares[0]}, ErrDuplicateIndex},
		"length":     {[]Share{shares[0], {Index: 9, Value: []byte{1}}}, ErrShareLength},
		"empty":      {[]Share{{Index: 1}, {Index: 2}}, ErrShareLength},
	}
	for name, c := range cases {
		if _, err := Combine(c.in); !errors.Is(err, c.want) {
			t.Errorf("%s: Combine = %v, want %v", name, err, c.want)
		}
	}
	for i, s := range shares {
		if s.Index != byte(i+1) {
			t.Errorf("share %d has index %d, want %d", i, s.Index, i+1)
		}
	}
}
