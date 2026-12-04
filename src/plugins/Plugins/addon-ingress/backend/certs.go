// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"path"
	"strings"
	"time"
)

const (
	maxCertFiles = 500
	maxCertBytes = 1 << 20
)

// ParseCertArchive reads a tar of Caddy's certificate storage and returns the
// newest-expiring certificate per hostname. Only `<host>/<host>.crt` files are
// read; keys and everything else are skipped without being buffered.
func ParseCertArchive(r io.Reader, now time.Time) (map[string]CertInfo, error) {
	out := map[string]CertInfo{}
	tr := tar.NewReader(r)
	files := 0
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		if hdr.Typeflag != tar.TypeReg || !strings.HasSuffix(hdr.Name, ".crt") {
			continue
		}
		if files++; files > maxCertFiles {
			return out, nil
		}
		host := strings.TrimSuffix(path.Base(hdr.Name), ".crt")
		raw, err := io.ReadAll(io.LimitReader(tr, maxCertBytes))
		if err != nil {
			return out, err
		}
		block, _ := pem.Decode(raw)
		if block == nil || block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			continue
		}
		info := CertInfo{
			Host:      host,
			NotAfter:  cert.NotAfter.UTC().Format(time.RFC3339),
			NotBefore: cert.NotBefore.UTC().Format(time.RFC3339),
			Issuer:    cert.Issuer.CommonName,
			DaysLeft:  int(cert.NotAfter.Sub(now).Hours() / 24),
		}
		if prev, ok := out[host]; !ok || info.NotAfter > prev.NotAfter {
			out[host] = info
		}
	}
}
