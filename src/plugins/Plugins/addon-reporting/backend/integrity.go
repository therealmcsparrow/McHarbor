// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// integrityPrefix names the digest algorithm inside every embedded marker, so a
// reader never has to guess what the hex string is.
const integrityPrefix = "sha256:"

// integrityShortLen is how many hex digits the visible footer shows; the full
// digest travels in the file's metadata.
const integrityShortLen = 16

// contentDigest is the SHA-256 of the document's own JSON encoding (meta,
// scorecard, sections and sources), as "sha256:<hex>". It is a plain digest, not
// an HMAC, because a recipient with no McHarbor key must be able to recompute
// it from the stored report and compare it with the one in the exported file.
func contentDigest(d *Document) (string, error) {
	raw, err := json.Marshal(d)
	if err != nil {
		return "", fmt.Errorf("reporting: encoding the document for its integrity digest: %w", err)
	}
	sum := sha256.Sum256(raw)
	return integrityPrefix + hex.EncodeToString(sum[:]), nil
}

// shortDigest is the footer form of a digest from contentDigest.
func shortDigest(digest string) string {
	if len(digest) > len(integrityPrefix)+integrityShortLen {
		return digest[:len(integrityPrefix)+integrityShortLen]
	}
	return digest
}
