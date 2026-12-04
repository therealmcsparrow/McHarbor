// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

func certPEM(t *testing.T, notAfter time.Time) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "app.example.com"},
		Issuer: pkix.Name{CommonName: "Test CA"}, NotBefore: notAfter.Add(-90 * 24 * time.Hour), NotAfter: notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestParseCertArchive(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	add := func(name string, body []byte) {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	add("certificates/acme-v02/app.example.com/app.example.com.crt", certPEM(t, now.Add(10*24*time.Hour)))
	add("certificates/acme-v02/app.example.com/app.example.com.key", []byte("PRIVATE"))
	add("certificates/other/app.example.com/app.example.com.crt", certPEM(t, now.Add(60*24*time.Hour)))
	add("certificates/acme-v02/bad.example.com/bad.example.com.crt", []byte("not pem"))
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := ParseCertArchive(&buf, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 host, got %v", got)
	}
	c := got["app.example.com"]
	if c.DaysLeft != 60 {
		t.Fatalf("newest certificate must win: %+v", c)
	}
}
