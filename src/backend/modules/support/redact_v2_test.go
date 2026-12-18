// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package support

import (
	"strings"
	"testing"
)

// TestScrubberRemovesRingCiphertext: v2 and v2a blobs carry a kid between the prefix and the
// base64 body, and the whole blob must go, not just the prefix.
func TestScrubberRemovesRingCiphertext(t *testing.T) {
	s := NewScrubber()
	for in, body := range map[string]string{
		"cipher enc:v2:dchqb3ptccrcc60d8bvg:TFtpGAkakcc6RpZw0sarPz7C= done": "TFtpGAkakcc6RpZw0sarPz7C=",
		"cipher enc:v2a:dchqb3ptccrcc60d8bvg:QUJDREVGR0hJSktMTU5PUA== done": "QUJDREVGR0hJSktMTU5PUA==",
	} {
		out := s.Scrub(in)
		if strings.Contains(out, body) || strings.Contains(out, "enc:v2") || !strings.Contains(out, "done") {
			t.Errorf("Scrub(%q) = %q, want the ciphertext replaced and the rest kept", in, out)
		}
	}
}
