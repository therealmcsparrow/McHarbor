// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package settings

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pkcs12 "software.sslmate.com/src/go-pkcs12"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

const testAIA = "http://ca.example.test/intermediate.crt"

type testPKI struct {
	root, inter, leaf *x509.Certificate
	leafKey           *ecdsa.PrivateKey
}

func mintCert(t *testing.T, tmpl, parent *x509.Certificate, pub any, signer *ecdsa.PrivateKey) *x509.Certificate {
	t.Helper()
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, signer)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// newTestPKI builds root -> intermediate -> leaf, the leaf naming its issuer's AIA URL.
func newTestPKI(t *testing.T) testPKI {
	t.Helper()
	now := time.Now()
	rootKey, interKey, leafKey := newKey(t), newKey(t), newKey(t)
	rootTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test Root"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(48 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	root := mintCert(t, rootTmpl, rootTmpl, &rootKey.PublicKey, rootKey)
	interTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "Test Intermediate"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(48 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	inter := mintCert(t, interTmpl, root, &interKey.PublicKey, rootKey)
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(3), Subject: pkix.Name{CommonName: "homelab.example.test"},
		DNSNames:  []string{"homelab.example.test"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IssuingCertificateURL: []string{testAIA},
	}
	leaf := mintCert(t, leafTmpl, inter, &leafKey.PublicKey, interKey)
	return testPKI{root: root, inter: inter, leaf: leaf, leafKey: leafKey}
}

func keyPEM(t *testing.T, k *ecdsa.PrivateKey) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func certsOf(t *testing.T, s string) []*x509.Certificate {
	t.Helper()
	certs, _, err := parsePEMBundle([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return certs
}

func wantCode(t *testing.T, err error, code i18n.MsgCode) {
	t.Helper()
	var v *ErrValidation
	if !errors.As(err, &v) || v.Code != code {
		t.Fatalf("want validation code %q, got %v", code, err)
	}
}

func TestAssembleChainOrdersLeafFirstAndDropsTheRoot(t *testing.T) {
	p := newTestPKI(t)
	// Everything pasted into the certificate box, root first: the order is the server's job.
	pasted := encodeCerts([]*x509.Certificate{p.root, p.inter, p.leaf})
	full, err := assembleChain(context.Background(), pasted, "", keyPEM(t, p.leafKey), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := certsOf(t, full)
	if len(got) != 2 || !got[0].Equal(p.leaf) || !got[1].Equal(p.inter) {
		t.Fatalf("want [leaf, intermediate], got %d certs", len(got))
	}
}

func TestAssembleChainDownloadsAMissingIntermediate(t *testing.T) {
	p := newTestPKI(t)
	var asked []string
	fetch := func(_ context.Context, u string) (*x509.Certificate, error) {
		asked = append(asked, u)
		if u == testAIA {
			return p.inter, nil
		}
		return p.root, nil
	}
	full, err := assembleChain(context.Background(), encodeCerts([]*x509.Certificate{p.leaf}), "", keyPEM(t, p.leafKey), fetch)
	if err != nil {
		t.Fatal(err)
	}
	got := certsOf(t, full)
	if len(got) != 2 || !got[1].Equal(p.inter) {
		t.Fatalf("want the downloaded intermediate behind the leaf, got %d certs", len(got))
	}
	if len(asked) == 0 || asked[0] != testAIA {
		t.Fatalf("want a fetch of the leaf's AIA URL, got %v", asked)
	}
}

func TestAssembleChainKeepsTheLeafWhenTheDownloadFails(t *testing.T) {
	p := newTestPKI(t)
	fetch := func(context.Context, string) (*x509.Certificate, error) { return nil, errors.New("offline") }
	full, err := assembleChain(context.Background(), encodeCerts([]*x509.Certificate{p.leaf}), "", keyPEM(t, p.leafKey), fetch)
	if err != nil {
		t.Fatal(err)
	}
	if got := certsOf(t, full); len(got) != 1 {
		t.Fatalf("want the leaf alone, got %d certs", len(got))
	}
	if s := chainStatus(full, nil); s != ChainIncomplete {
		t.Fatalf("want %q, got %q", ChainIncomplete, s)
	}
}

func TestAssembleChainRefusesAForeignKeyOrIntermediate(t *testing.T) {
	p := newTestPKI(t)
	leaf := encodeCerts([]*x509.Certificate{p.leaf})
	_, err := assembleChain(context.Background(), leaf, "", keyPEM(t, newKey(t)), nil)
	wantCode(t, err, ErrSettingsTLSKeyMismatch)

	other := newTestPKI(t)
	_, err = assembleChain(context.Background(), leaf, encodeCerts([]*x509.Certificate{other.inter}), keyPEM(t, p.leafKey), nil)
	wantCode(t, err, ErrSettingsTLSChainMismatch)
}

func TestChainStatusClassifiesTheServedChain(t *testing.T) {
	p := newTestPKI(t)
	roots := x509.NewCertPool()
	roots.AddCert(p.root)
	full := encodeCerts([]*x509.Certificate{p.leaf, p.inter})
	if s := chainStatus(full, roots); s != ChainComplete {
		t.Fatalf("want %q, got %q", ChainComplete, s)
	}
	if s := chainStatus(encodeCerts([]*x509.Certificate{p.leaf}), roots); s != ChainIncomplete {
		t.Fatalf("leaf alone: want %q, got %q", ChainIncomplete, s)
	}
	if s := chainStatus(encodeCerts([]*x509.Certificate{p.root}), nil); s != ChainUntrusted {
		t.Fatalf("self-signed: want %q, got %q", ChainUntrusted, s)
	}
}

func TestConvertCertFileReadsEachFormat(t *testing.T) {
	p := newTestPKI(t)

	der, err := convertCertFile(p.leaf.Raw, "")
	if err != nil || len(certsOf(t, der.Cert)) != 1 || der.Chain != "" || der.Key != "" {
		t.Fatalf("DER certificate: %+v, %v", der, err)
	}

	bundle := encodeCerts([]*x509.Certificate{p.inter, p.leaf}) + keyPEM(t, p.leafKey)
	fromPEM, err := convertCertFile([]byte(bundle), "")
	if err != nil {
		t.Fatal(err)
	}
	if !certsOf(t, fromPEM.Cert)[0].Equal(p.leaf) || !certsOf(t, fromPEM.Chain)[0].Equal(p.inter) || fromPEM.Key == "" {
		t.Fatalf("PEM bundle split wrongly: %+v", fromPEM)
	}

	pfx, err := pkcs12.Modern.Encode(p.leafKey, p.leaf, []*x509.Certificate{p.inter}, "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	fromPFX, err := convertCertFile(pfx, "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if !certsOf(t, fromPFX.Cert)[0].Equal(p.leaf) || !certsOf(t, fromPFX.Chain)[0].Equal(p.inter) || fromPFX.Key == "" {
		t.Fatalf("PFX split wrongly: %+v", fromPFX)
	}
	_, err = convertCertFile(pfx, "wrong")
	wantCode(t, err, ErrSettingsTLSPFXPassword)
}

func TestConvertCertFileRefusesWhatItCannotUse(t *testing.T) {
	_, err := convertCertFile([]byte("not a certificate at all"), "")
	wantCode(t, err, ErrSettingsTLSFileUnknown)

	enc := "-----BEGIN ENCRYPTED PRIVATE KEY-----\nAAAA\n-----END ENCRYPTED PRIVATE KEY-----\n"
	_, err = convertCertFile([]byte(enc), "")
	wantCode(t, err, ErrSettingsTLSKeyEncrypted)
}

func newTLSService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	database, err := coredb.OpenSQLite(filepath.Join(dir, "settings.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeutil.Report(database.Close(), "database") })
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	return NewService(database, enc, dir, nil, nil, nil, 0)
}

// TestUpdateTLSServesTheStitchedChainAndReloads pins the two halves of the fix:
// cert.pem carries leaf and intermediate in order, and the listener reloads even
// though the leaf's fingerprint, which the watcher compares, did not change.
func TestUpdateTLSServesTheStitchedChainAndReloads(t *testing.T) {
	p := newTestPKI(t)
	svc := newTLSService(t)
	reloader := &fakeReloader{}
	svc.reloader = reloader
	svc.fetchIssuer = func(context.Context, string) (*x509.Certificate, error) { return p.inter, nil }

	leaf := encodeCerts([]*x509.Certificate{p.leaf})
	key := keyPEM(t, p.leafKey)
	if _, err := svc.UpdateTLS(context.Background(), TLSUpdateRequest{Cert: &leaf, Key: &key}); err != nil {
		t.Fatal(err)
	}
	served, err := os.ReadFile(filepath.Join(svc.dataDir, "tls", "cert.pem"))
	if err != nil {
		t.Fatal(err)
	}
	got := certsOf(t, string(served))
	if len(got) != 2 || !got[0].Equal(p.leaf) || !got[1].Equal(p.inter) {
		t.Fatalf("cert.pem holds %d certs; want leaf then intermediate", len(got))
	}
	if reloader.calls != 1 {
		t.Fatalf("want one reload after the upload, got %d", reloader.calls)
	}

	chainOnly := encodeCerts([]*x509.Certificate{p.inter})
	if _, err := svc.UpdateTLS(context.Background(), TLSUpdateRequest{Chain: &chainOnly}); err == nil || !strings.Contains(err.Error(), "together") {
		t.Fatalf("a chain without its certificate must be refused, got %v", err)
	}
}

func TestCompleteTLSChainNeedsAnUploadedCertificate(t *testing.T) {
	_, err := newTLSService(t).CompleteTLSChain(context.Background())
	wantCode(t, err, ErrSettingsTLSNoUploadedCert)
}
