// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/unseal/shamir"
)

func TestCrockfordRoundTrip(t *testing.T) {
	for n := 1; n <= 40; n++ {
		data := mustKey(t)[:min(n, keyLength)]
		if n > keyLength {
			data = append(data, mustKey(t)[:n-keyLength]...)
		}
		enc := crockfordEncode(data)
		got, err := crockfordDecode(enc, n)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("n=%d: round trip = %x, %v", n, got, err)
		}
		if got, err := crockfordDecode(strings.ToLower(enc), n); err != nil || !bytes.Equal(got, data) {
			t.Fatalf("n=%d: lower case = %v", n, err)
		}
	}
	if got, err := crockfordDecode("ILO0", 2); err != nil || !bytes.Equal(got, mustDecode(t, "1100", 2)) {
		t.Fatalf("look-alikes I, L, O = %x, %v", got, err)
	}
	if _, err := crockfordDecode("U000", 2); err == nil {
		t.Fatal("U is not in the alphabet")
	}
	// 2 bytes = 16 bits in 4 characters (20 bits): the last 4 bits must be zero.
	if _, err := crockfordDecode("0001", 2); err == nil {
		t.Fatal("non-zero padding bits must be refused")
	}
}

func mustDecode(t *testing.T, s string, n int) []byte {
	t.Helper()
	b, err := crockfordDecode(s, n)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// substitutions returns every text that differs from s in exactly one alphanumeric position by a
// character that reads as a different value.
func substitutions(s string) []string {
	var out []string
	for i := range len(s) {
		orig, ok := crockfordValue(s[i])
		if !ok {
			continue
		}
		for _, c := range []byte(crockfordAlphabet + "U") {
			if v, ok := crockfordValue(c); ok && v == orig {
				continue
			}
			out = append(out, s[:i]+string(c)+s[i+1:])
		}
	}
	return out
}

// transpositions returns every text with two adjacent, different alphanumeric characters swapped.
func transpositions(s string) []string {
	var out []string
	for i := 0; i+1 < len(s); i++ {
		a, okA := crockfordValue(s[i])
		b, okB := crockfordValue(s[i+1])
		if !okA || !okB || a == b {
			continue
		}
		out = append(out, s[:i]+string(s[i+1])+string(s[i])+s[i+2:])
	}
	return out
}

// TestRecoveryKeyCatchesEveryTypo is the checksum's promise: every single-character substitution
// and every adjacent transposition of a recovery key is refused before the key is tried.
func TestRecoveryKeyCatchesEveryTypo(t *testing.T) {
	for range 20 {
		raw, text, err := NewRecoveryKey()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(text, "MHR1-") || len(text) != len("MHR1-")+13*5+4 {
			t.Fatalf("recovery key %q has the wrong shape", text)
		}
		got, err := ParseRecoveryKey(text)
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("round trip = %v", err)
		}
		loose := " " + strings.ToLower(strings.ReplaceAll(text, "-", " ")) + "\n"
		loose = "mhr1-" + loose[len("mhr1 ")+1:]
		if got, err := ParseRecoveryKey(loose); err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("lower case with spaces = %v", err)
		}
		body := text[len("MHR1-"):]
		for _, typo := range append(substitutions(body), transpositions(body)...) {
			if got, err := ParseRecoveryKey("MHR1-" + typo); err == nil {
				t.Fatalf("typo %q parsed as %x", typo, got)
			}
		}
	}
	for _, bad := range []string{"", "MHR1-", "MHR2-" + strings.Repeat("0", 56), "MHR1-" + strings.Repeat("0", 55), strings.Repeat("x", 300)} {
		if _, err := ParseRecoveryKey(bad); !errors.Is(err, ErrMalformedRecoveryKey) {
			t.Errorf("ParseRecoveryKey(%q) = %v, want ErrMalformedRecoveryKey", bad, err)
		}
	}
}

func TestShareFormatRoundTripAndTypos(t *testing.T) {
	const sealID = "d0abcdefghijklmnopqr"
	key := mustKey(t)
	shares, err := SplitKey(key, 3, 5)
	if err != nil {
		t.Fatal(err)
	}
	var parsed []shamir.Share
	for _, s := range shares {
		text, err := FormatShare(sealID, s)
		if err != nil {
			t.Fatal(err)
		}
		gotSeal, got, err := ParseShare(text)
		if err != nil || gotSeal != sealID || got.Index != s.Index || !bytes.Equal(got.Value, s.Value) {
			t.Fatalf("share %d round trip = %q, %v", s.Index, gotSeal, err)
		}
		if _, _, err := ParseShare(strings.ToUpper(text)); err != nil {
			t.Fatalf("upper-case share = %v", err)
		}
		parsed = append(parsed, got)
		for _, typo := range append(substitutions(text[len("MHS1-"):]), transpositions(text[len("MHS1-"):])...) {
			if _, got, err := ParseShare("MHS1-" + typo); err == nil {
				t.Fatalf("typo %q parsed as share %d", typo, got.Index)
			}
		}
	}
	combined, err := CombineKey(parsed[1:4])
	if err != nil || !bytes.Equal(combined, key) {
		t.Fatalf("CombineKey of three parsed shares = %v", err)
	}
	for _, bad := range []string{"", "MHS1", "MHX1-a-1-b-c", "MHS1-a-1-b", strings.Repeat("y", 300)} {
		if _, _, err := ParseShare(bad); !errors.Is(err, ErrMalformedShare) {
			t.Errorf("ParseShare(%q) = %v, want ErrMalformedShare", bad, err)
		}
	}
}

func TestSplitKeyLimits(t *testing.T) {
	key := mustKey(t)
	for _, c := range []struct{ n, m int }{{1, 3}, {3, 2}, {2, 11}, {11, 11}} {
		if _, err := SplitKey(key, c.n, c.m); !errors.Is(err, ErrShareLimits) {
			t.Errorf("SplitKey(%d of %d) = %v, want ErrShareLimits", c.n, c.m, err)
		}
	}
	if _, err := SplitKey(key, 10, 10); err != nil {
		t.Errorf("10 of 10 = %v, want accepted", err)
	}
	if _, err := SplitKey(key[:16], 2, 3); !errors.Is(err, ErrMalformedShare) {
		t.Error("SplitKey must refuse a key that is not 32 bytes")
	}
}

func TestShareVerifiers(t *testing.T) {
	shares, err := SplitKey(mustKey(t), 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	v := ShareVerifier("seal1", shares[0])
	if !VerifyShare("seal1", shares[0], v) {
		t.Fatal("a share must match its own verifier")
	}
	flipped := shamir.Share{Index: shares[0].Index, Value: bytes.Clone(shares[0].Value)}
	flipped.Value[0] ^= 1
	if VerifyShare("seal1", flipped, v) || VerifyShare("seal2", shares[0], v) || VerifyShare("seal1", shares[1], v) {
		t.Fatal("a changed share, another seal id or another share must not verify")
	}
	relabelled := shamir.Share{Index: shares[1].Index, Value: shares[0].Value}
	if VerifyShare("seal1", relabelled, v) {
		t.Fatal("the same value under another index must not verify")
	}
	if VerifyShare("seal1", shares[0], "nothex") || VerifyShare("seal1", shares[0], v[:10]) {
		t.Fatal("a malformed verifier must not verify")
	}
}

func TestAutoUnsealFileFormat(t *testing.T) {
	key := mustKey(t)
	text, err := FormatAutoUnsealFile("seal1", "env1", key)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(text, "mcharbor-unseal:v1:seal1:env1:") || !strings.HasSuffix(text, "\n") {
		t.Fatalf("file = %q", strings.Split(text, ":")[0])
	}
	for name, content := range map[string]string{
		"lf":    text,
		"crlf":  strings.TrimSuffix(text, "\n") + "\r\n",
		"no nl": strings.TrimSuffix(text, "\n"),
	} {
		f, err := ParseAutoUnsealFile([]byte(content))
		if err != nil || f.SealID != "seal1" || f.EnvelopeID != "env1" || !bytes.Equal(f.Key, key) {
			t.Fatalf("%s: parse = %v", name, err)
		}
	}
	line := strings.TrimSuffix(text, "\n")
	for name, content := range map[string]string{
		"empty":        "",
		"two lines":    text + text,
		"blank line":   text + "\n",
		"lone cr":      strings.TrimSuffix(text, "\n") + "\r",
		"padded":       " " + text,
		"wrong prefix": strings.Replace(text, "mcharbor-unseal", "mcharbor-seal", 1),
		"wrong ver":    strings.Replace(text, ":v1:", ":v2:", 1),
		"extra field":  line + ":x\n",
		"short key":    line[:len(line)-4] + "\n",
		"std base64":   line[:len(line)-1] + "=\n",
		"bad id":       strings.Replace(text, "seal1", "Seal-1", 1),
		"oversized":    strings.Repeat("a", 600),
	} {
		f, err := ParseAutoUnsealFile([]byte(content))
		if !errors.Is(err, ErrMalformedAutoUnsealFile) {
			t.Errorf("%s: err = %v, want ErrMalformedAutoUnsealFile", name, err)
		}
		if f.Key != nil {
			t.Errorf("%s: a refused file returned key bytes", name)
		}
		if err != nil && strings.Contains(err.Error(), line[len(line)-10:]) {
			t.Errorf("%s: the error repeats the key", name)
		}
	}
	if _, err := FormatAutoUnsealFile("seal1", "env1", key[:31]); err == nil {
		t.Fatal("FormatAutoUnsealFile must refuse a short key")
	}
}
