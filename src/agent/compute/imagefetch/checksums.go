// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package imagefetch

import (
	"encoding/hex"
	"errors"
	"fmt"
	"path"
	"strings"
)

// findChecksum picks the digest of filename out of a published checksum file.
//
// Distributions write three shapes: "<hex>  <filename>" (Ubuntu, Debian), the BSD
// "SHA256 (<filename>) = <hex>" (Fedora, Rocky, CentOS), and a file that belongs to one
// image and holds a single digest, with no name (Alpine) or the name behind a "latest"
// link (NixOS, Tumbleweed). dedicated says the file belongs to this image alone, which is
// the only case where a digest under another name may be taken.
func findChecksum(body, filename, algo string, dedicated bool) (string, error) {
	if filename == "" {
		return "", errors.New("imagefetch: cannot match a checksum without a filename")
	}
	var digests []string
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, digest := checksumLine(line)
		if !isDigest(digest, algo) {
			continue
		}
		if name == filename || path.Base(name) == filename {
			return digest, nil
		}
		digests = append(digests, digest)
	}
	if dedicated && len(digests) == 1 {
		return digests[0], nil
	}
	return "", fmt.Errorf("imagefetch: no checksum for %q in the published checksum file", filename)
}

// checksumLine splits one line into the file it names, if any, and its digest.
func checksumLine(line string) (name, digest string) {
	if head, tail, ok := strings.Cut(line, ") = "); ok {
		if _, file, ok := strings.Cut(head, " ("); ok {
			return file, strings.TrimSpace(tail)
		}
	}
	fields := strings.Fields(line)
	if len(fields) == 1 {
		return "", fields[0]
	}
	return strings.TrimPrefix(fields[len(fields)-1], "*"), fields[0]
}

// isDigest reports whether s is a hex digest of algo's length, so a signature block or an
// HTML error page is never read as a checksum.
func isDigest(s, algo string) bool {
	want := 64
	if strings.EqualFold(algo, "sha512") {
		want = 128
	}
	if len(s) != want {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// belongsToImage reports whether a checksum file sits beside one image under its name,
// such as disk.qcow2.sha512 next to disk.qcow2.
func belongsToImage(checksumURL, sourceURL string) bool {
	return strings.HasPrefix(checksumURL, sourceURL+".")
}
