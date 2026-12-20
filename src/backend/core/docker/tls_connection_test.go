// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package docker

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/client"
)

type testPKI struct {
	caPEM      string
	ca         *x509.Certificate
	caKey      *ecdsa.PrivateKey
	serverCert tls.Certificate
	clientCert string
	clientKey  string
}

func issue(t *testing.T, tmpl *x509.Certificate, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (*x509.Certificate, *ecdsa.PrivateKey, string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if parent == nil {
		parent, parentKey = tmpl, key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, parentKey)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return cert, key,
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
}

func newTestPKI(t *testing.T) testPKI {
	t.Helper()
	now := time.Now()
	ca, caKey, caPEM, _ := issue(t, &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test ca"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}, nil, nil)
	_, _, srvPEM, srvKey := issue(t, &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "daemon"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}, ca, caKey)
	_, _, cliPEM, cliKey := issue(t, &x509.Certificate{SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: "mcharbor"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, KeyUsage: x509.KeyUsageDigitalSignature}, ca, caKey)
	pair, err := tls.X509KeyPair([]byte(srvPEM), []byte(srvKey))
	if err != nil {
		t.Fatal(err)
	}
	return testPKI{caPEM: caPEM, ca: ca, caKey: caKey, serverCert: pair, clientCert: cliPEM, clientKey: cliKey}
}

// mutualTLSDaemon answers /_ping only for a client presenting a certificate the CA signed.
func mutualTLSDaemon(t *testing.T, pki testPKI) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/_ping") {
			w.Header().Set("Api-Version", "1.47")
			if _, err := w.Write([]byte("OK")); err != nil {
				t.Error(err)
			}
			return
		}
		http.NotFound(w, r)
	}))
	roots := x509.NewCertPool()
	roots.AddCert(pki.ca)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{pki.serverCert}, ClientCAs: roots,
		ClientAuth: tls.RequireAndVerifyClientCert, MinVersion: tls.VersionTLS12}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return "tcp://" + strings.TrimPrefix(srv.URL, "https://")
}

// TestTLSEnvironmentPresentsItsCertificateAndTrustsOnlyItsCA: a TLS environment's client talks
// HTTPS, presents the stored client certificate and verifies the daemon against the stored CA.
func TestTLSEnvironmentPresentsItsCertificateAndTrustsOnlyItsCA(t *testing.T) {
	pki := newTestPKI(t)
	host := mutualTLSDaemon(t, pki)
	conn := &Connection{Type: "tls", Host: host, TLSCa: pki.caPEM, TLSCert: pki.clientCert, TLSKey: pki.clientKey}
	cli, err := conn.createClient()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := cli.Ping(ctx, client.PingOptions{}); err != nil {
		t.Fatalf("ping over mutual TLS: %v", err)
	}

	other := newTestPKI(t)
	wrongCA := &Connection{Type: "tls", Host: host, TLSCa: other.caPEM, TLSCert: pki.clientCert, TLSKey: pki.clientKey}
	cli, err = wrongCA.createClient()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cli.Ping(ctx, client.PingOptions{}); err == nil {
		t.Fatal("a daemon the stored CA did not sign was trusted")
	}
}

// TestTLSEnvironmentWithoutMaterialIsRefused: a TLS environment missing or garbling a piece is
// refused before a client exists, never downgraded to an unauthenticated connection.
func TestTLSEnvironmentWithoutMaterialIsRefused(t *testing.T) {
	pki := newTestPKI(t)
	for name, c := range map[string]Connection{
		"no key":   {TLSCa: pki.caPEM, TLSCert: pki.clientCert},
		"no ca":    {TLSCert: pki.clientCert, TLSKey: pki.clientKey},
		"bad ca":   {TLSCa: "not pem", TLSCert: pki.clientCert, TLSKey: pki.clientKey},
		"mismatch": {TLSCa: pki.caPEM, TLSCert: pki.clientCert, TLSKey: newTestPKI(t).clientKey},
	} {
		c.Type, c.Host = "tls", "tcp://127.0.0.1:2376"
		if _, err := c.createClient(); !errors.Is(err, ErrTLSMaterial) {
			t.Errorf("%s: err = %v, want ErrTLSMaterial", name, err)
		}
	}
}

// TestTLSMaterialIsOpenedThroughTheVault: each column goes through the reader with its link,
// and a pool without one refuses a linked or encrypted value instead of using the ciphertext.
func TestTLSMaterialIsOpenedThroughTheVault(t *testing.T) {
	cols := tlsColumns{
		ca: sql.NullString{String: "enc:v1:abc", Valid: true}, cert: sql.NullString{String: "plain-cert", Valid: true},
		keyLink: sql.NullString{String: "sec-1", Valid: true},
	}
	var seen []string
	p := &ClientPool{credentials: func(_ context.Context, envID, envName, column string, pointer sql.NullString, stored string) (string, error) {
		seen = append(seen, envID+"/"+envName+"/"+column+"/"+pointer.String+"/"+stored)
		return "opened-" + column, nil
	}}
	conn := &Connection{}
	if err := p.openTLS(context.Background(), "env1", "Prod", cols, conn); err != nil {
		t.Fatal(err)
	}
	if conn.TLSCa != "opened-tls_ca" || conn.TLSCert != "opened-tls_cert" || conn.TLSKey != "opened-tls_key" {
		t.Fatalf("conn = %+v", conn)
	}
	want := "env1/Prod/tls_ca//enc:v1:abc,env1/Prod/tls_cert//plain-cert,env1/Prod/tls_key/sec-1/"
	if got := strings.Join(seen, ","); got != want {
		t.Fatalf("reader calls = %s, want %s", got, want)
	}

	bare := &ClientPool{}
	if err := bare.openTLS(context.Background(), "env1", "Prod", cols, &Connection{}); !errors.Is(err, ErrTLSMaterial) {
		t.Fatalf("a pool without the vault used an encrypted or linked value: %v", err)
	}
	plain := tlsColumns{ca: sql.NullString{String: "ca", Valid: true}, cert: sql.NullString{String: "c", Valid: true}, key: sql.NullString{String: "k", Valid: true}}
	conn = &Connection{}
	if err := bare.openTLS(context.Background(), "env1", "Prod", plain, conn); err != nil || conn.TLSKey != "k" {
		t.Fatalf("plain PEM without a vault: %v %+v", err, conn)
	}
}
