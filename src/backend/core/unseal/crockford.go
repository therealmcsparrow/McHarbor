// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import "errors"

const crockfordAlphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// errCrockford is the internal decode failure; callers map it to their own format error.
var errCrockford = errors.New("unseal: invalid base32 text")

// crockfordValue maps one character to its 5-bit value: case-insensitive, I and L read as 1 and O
// as 0, U and every other character refused.
func crockfordValue(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'z':
		c -= 'a' - 'A'
	}
	switch c {
	case 'I', 'L':
		return 1, true
	case 'O':
		return 0, true
	}
	for i := 10; i < len(crockfordAlphabet); i++ {
		if crockfordAlphabet[i] == c {
			return byte(i), true
		}
	}
	return 0, false
}

// crockfordEncode writes data MSB first, 5 bits per character, the last character zero-padded.
func crockfordEncode(data []byte) string {
	out := make([]byte, 0, (len(data)*8+4)/5)
	var acc uint32
	bits := 0
	for _, b := range data {
		acc = acc<<8 | uint32(b)
		bits += 8
		for bits >= 5 {
			bits -= 5
			out = append(out, crockfordAlphabet[(acc>>bits)&31])
		}
	}
	if bits > 0 {
		out = append(out, crockfordAlphabet[(acc<<(5-bits))&31])
	}
	return string(out)
}

// crockfordDecode reads exactly n bytes from s; it refuses a wrong length and non-zero padding bits,
// so every character carries meaning and a typo in the padding is caught rather than ignored.
func crockfordDecode(s string, n int) ([]byte, error) {
	if len(s) != (n*8+4)/5 {
		return nil, errCrockford
	}
	out := make([]byte, 0, n)
	var acc uint32
	bits := 0
	for i := range len(s) {
		v, ok := crockfordValue(s[i])
		if !ok {
			return nil, errCrockford
		}
		acc = acc<<5 | uint32(v)
		bits += 5
		if bits >= 8 {
			bits -= 8
			out = append(out, byte(acc>>bits))
		}
	}
	if acc&(1<<bits-1) != 0 {
		return nil, errCrockford
	}
	return out, nil
}

// crcPoly is x^20 + x^3 + 1 (the x^20 term implicit). Any degree-20 generator with a constant term
// detects every burst error of up to 20 bits, so every single mistyped character (5 bits) and
// every swap of two adjacent characters (10 bits) is caught, not merely made unlikely.
const (
	crcPoly  = 0x00009
	crcWidth = 20
	crcMask  = 1<<crcWidth - 1
)

// crc20 is a bitwise MSB-first CRC over msg with an all-ones start value.
func crc20(msg []byte) uint32 {
	reg := uint32(crcMask)
	for _, b := range msg {
		for i := 7; i >= 0; i-- {
			top := (reg>>(crcWidth-1))&1 ^ uint32(b>>i)&1
			reg = (reg << 1) & crcMask
			if top == 1 {
				reg ^= crcPoly
			}
		}
	}
	return reg
}

// checkChars renders a 20-bit CRC as four Crockford characters.
func checkChars(crc uint32) string {
	return crockfordEncode([]byte{byte(crc >> 12), byte(crc >> 4), byte(crc << 4)})[:4]
}
