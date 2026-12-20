// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package redact

import (
	"strings"
	"testing"
)

// TestKeyRingCiphertextIsRedacted: since the key ring, stored values are enc:v2:<kid>: and
// enc:v2a:<kid>: blobs, and they are credentials exactly like the older enc:v1: form. The blobs
// are short so the entropy mask cannot be what catches them.
func TestKeyRingCiphertextIsRedacted(t *testing.T) {
	for _, blob := range []string{
		"enc:v1:QUJDRA==",
		"enc:v2:d0k1q2s3t4u5v6w7x8y9:QUJDRA==",
		"enc:v2a:d0k1q2s3t4u5v6w7x8y9:QUJDRA==",
	} {
		in := "token was " + blob + " here"
		for name, got := range map[string]string{
			"permissive":   Value(in, Permissive).(string),
			"standard":     Value(in, Standard).(string),
			"error detail": ErrorDetail(in),
		} {
			if strings.Contains(got, "QUJDRA") || strings.Contains(got, "d0k1q2") || !strings.Contains(got, Placeholder) {
				t.Errorf("%s: %q -> %q; the ciphertext must be replaced whole", name, in, got)
			}
		}
	}
}
