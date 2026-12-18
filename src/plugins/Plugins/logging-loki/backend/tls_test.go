// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// tlsServer serves https with a certificate newGatewayCert made for 127.0.0.1.
func tlsServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	certPEM, keyPEM, err := newGatewayCert("https://127.0.0.1:3100")
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		t.Fatalf("the generated certificate and key do not pair: %v", err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := io.WriteString(w, "ok"); err != nil {
			return
		}
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv, certPEM
}

func get(t *testing.T, url string, cfg *tls.Config) error {
	t.Helper()
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}}
	res, err := client.Get(url)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// TestPinnedCertificateHandshake is the gateway trust path end to end: a client trusting only the
// store's pinned certificate completes a real TLS handshake with a server presenting it, and
// refuses a server presenting any other certificate, including another store's.
func TestPinnedCertificateHandshake(t *testing.T) {
	srv, certPEM := tlsServer(t)
	pinned, err := pinnedTLS(certPEM)
	if err != nil {
		t.Fatal(err)
	}
	if err := get(t, srv.URL, pinned); err != nil {
		t.Fatalf("a client pinning the gateway certificate must connect: %v", err)
	}
	other, _ := tlsServer(t)
	if err := get(t, other.URL, pinned); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("a client pinning one store's certificate must refuse another's, got %v", err)
	}
	if err := get(t, srv.URL, &tls.Config{MinVersion: tls.VersionTLS12}); err == nil {
		t.Fatal("the system roots must not trust the self-signed gateway certificate")
	}
	if _, err := pinnedTLS("not a certificate"); err == nil {
		t.Fatal("an unreadable pinned certificate must be refused, not ignored")
	}
}
