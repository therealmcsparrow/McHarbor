// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package shamir

// mul multiplies in GF(2^8) modulo x^8+x^4+x^3+x+1 (0x11b) without branches or table lookups,
// so the time it takes does not depend on the secret bytes it is given.
func mul(a, b byte) byte {
	var p byte
	for range 8 {
		p ^= a & -(b & 1)
		carry := -(a >> 7)
		a = (a << 1) ^ (0x1b & carry)
		b >>= 1
	}
	return p
}

// inv returns the multiplicative inverse a^254 by a fixed square-and-multiply chain; inv(0) is 0,
// which callers never use because share indexes are non-zero and distinct.
func inv(a byte) byte {
	b := mul(a, a)
	c := mul(a, b)
	b = mul(c, c)
	b = mul(b, b)
	c = mul(b, c)
	b = mul(b, b)
	b = mul(b, b)
	b = mul(b, c)
	b = mul(b, b)
	b = mul(a, b)
	return mul(b, b)
}
