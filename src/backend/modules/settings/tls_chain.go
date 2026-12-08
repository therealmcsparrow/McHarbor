// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package settings

import (
	"bytes"
	"context"
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	pkcs12 "software.sslmate.com/src/go-pkcs12"

	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/egress"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// Chain status values reported for an uploaded certificate.
const (
	// ChainComplete means the served chain verifies against the system roots.
	ChainComplete = "complete"
	// ChainIncomplete means the top of the served chain is not a root and no root
	// it chains to is trusted, which is what a missing intermediate looks like.
	ChainIncomplete = "incomplete"
	// ChainUntrusted means the chain ends in a self-signed certificate no system
	// store trusts: a private CA, or a self-signed upload.
	ChainUntrusted = "untrusted"
)

// maxChainLength bounds the served chain; public chains are two or three long.
const maxChainLength = 8

// maxIssuerDownload bounds one AIA download; an issuer certificate is a few KB.
const maxIssuerDownload = 64 << 10

// issuerFetchTimeout bounds one AIA download.
const issuerFetchTimeout = 10 * time.Second

// TLSConvertRequest is one certificate file to convert to PEM. File is the raw
// file, base64-encoded; Password opens a PFX/P12 and is ignored otherwise.
type TLSConvertRequest struct {
	File     string `json:"file"`
	Password string `json:"password,omitempty"`
}

// TLSConvertResult is a converted file split into the three PEM fields of the
// upload form; a part the file did not carry is empty.
type TLSConvertResult struct {
	Cert  string `json:"cert"`
	Chain string `json:"chain"`
	Key   string `json:"key"`
}

// issuerFetcher downloads the certificate an AIA caIssuers URL names.
type issuerFetcher func(ctx context.Context, rawURL string) (*x509.Certificate, error)

// codedErr returns a validation error carrying code, for the handler to translate.
func codedErr(code i18n.MsgCode, msg string) error {
	return &ErrValidation{Message: msg, Code: code}
}

// convertCertFile reads PEM text, DER certificates, a DER private key or a
// PFX/P12 bundle and splits it into leaf, intermediates and key.
func convertCertFile(data []byte, password string) (TLSConvertResult, error) {
	var certs []*x509.Certificate
	var key crypto.Signer

	switch {
	case bytes.Contains(data, []byte("-----BEGIN")):
		var err error
		certs, key, err = parsePEMBundle(data)
		if err != nil {
			return TLSConvertResult{}, err
		}
	default:
		if parsed, err := x509.ParseCertificates(data); err == nil && len(parsed) > 0 {
			certs = parsed
			break
		}
		if parsed, err := parsePrivateKeyDER(data); err == nil {
			key = parsed
			break
		}
		priv, leaf, cas, err := pkcs12.DecodeChain(data, password)
		if errors.Is(err, pkcs12.ErrIncorrectPassword) {
			return TLSConvertResult{}, codedErr(ErrSettingsTLSPFXPassword, "pfx password incorrect")
		}
		if err != nil {
			return TLSConvertResult{}, codedErr(ErrSettingsTLSFileUnknown, "unrecognized certificate file")
		}
		signer, ok := priv.(crypto.Signer)
		if !ok {
			return TLSConvertResult{}, codedErr(ErrSettingsTLSFileUnknown, "pfx key is not a signing key")
		}
		key = signer
		certs = append([]*x509.Certificate{leaf}, cas...)
	}

	if len(certs) == 0 && key == nil {
		return TLSConvertResult{}, codedErr(ErrSettingsTLSFileUnknown, "no certificate or key in file")
	}

	var out TLSConvertResult
	if len(certs) > 0 {
		leaf := pickLeaf(certs, key)
		out.Cert = encodeCerts([]*x509.Certificate{leaf})
		var rest []*x509.Certificate
		for _, c := range certs {
			if c != leaf {
				rest = append(rest, c)
			}
		}
		out.Chain = encodeCerts(rest)
	}
	if key != nil {
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return TLSConvertResult{}, fmt.Errorf("encoding private key: %w", err)
		}
		out.Key = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	}
	return out, nil
}

// parsePEMBundle collects every certificate and the first private key in PEM text.
func parsePEMBundle(data []byte) ([]*x509.Certificate, crypto.Signer, error) {
	var certs []*x509.Certificate
	var key crypto.Signer
	rest := data
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		switch {
		case block.Type == "CERTIFICATE":
			cert, err := x509.ParseCertificate(block.Bytes)
			if err != nil {
				return nil, nil, codedErr(ErrSettingsTLSInvalid, "unparseable certificate block")
			}
			certs = append(certs, cert)
		case block.Type == "ENCRYPTED PRIVATE KEY" || block.Headers["Proc-Type"] != "":
			return nil, nil, codedErr(ErrSettingsTLSKeyEncrypted, "encrypted private key")
		case strings.HasSuffix(block.Type, "PRIVATE KEY") && key == nil:
			parsed, err := parsePrivateKeyDER(block.Bytes)
			if err != nil {
				return nil, nil, codedErr(ErrSettingsTLSInvalid, "unparseable private key block")
			}
			key = parsed
		}
	}
	return certs, key, nil
}

// parsePrivateKeyDER accepts the three DER key encodings OpenSSL writes.
func parsePrivateKeyDER(der []byte) (crypto.Signer, error) {
	if k, err := x509.ParsePKCS8PrivateKey(der); err == nil {
		if s, ok := k.(crypto.Signer); ok {
			return s, nil
		}
		return nil, errors.New("pkcs8 key is not a signing key")
	}
	if k, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return k, nil
	}
	if k, err := x509.ParseECPrivateKey(der); err == nil {
		return k, nil
	}
	return nil, errors.New("not a DER private key")
}

// pickLeaf returns the certificate key belongs to, else the first non-CA one,
// else the first: a bundle's order is not to be trusted.
func pickLeaf(certs []*x509.Certificate, key crypto.Signer) *x509.Certificate {
	if key != nil {
		if c := certForKey(certs, key); c != nil {
			return c
		}
	}
	for _, c := range certs {
		if !c.IsCA {
			return c
		}
	}
	return certs[0]
}

// certForKey returns the certificate whose public key is key's, or nil.
func certForKey(certs []*x509.Certificate, key crypto.Signer) *x509.Certificate {
	pub, ok := key.Public().(interface{ Equal(crypto.PublicKey) bool })
	if !ok {
		return nil
	}
	for _, c := range certs {
		if pub.Equal(c.PublicKey) {
			return c
		}
	}
	return nil
}

// isSelfSigned reports whether c is a root: issued by itself and signed by its own key.
func isSelfSigned(c *x509.Certificate) bool {
	return bytes.Equal(c.RawIssuer, c.RawSubject) && c.CheckSignatureFrom(c) == nil
}

// encodeCerts PEM-encodes certs in order.
func encodeCerts(certs []*x509.Certificate) string {
	var b strings.Builder
	for _, c := range certs {
		b.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Raw}))
	}
	return b.String()
}

// assembleChain stitches the leaf that matches keyPEM and the intermediates in
// certPEM and chainPEM into the order a TLS server must send: leaf first, each
// next certificate the issuer of the one before. Roots are dropped, because a
// client has to trust them already. A missing intermediate is downloaded from
// the AIA URL when fetch is non-nil; a failed download leaves the chain short,
// which TLSStatus then reports as incomplete.
func assembleChain(ctx context.Context, certPEM, chainPEM, keyPEM string, fetch issuerFetcher) (string, error) {
	certs, _, err := parsePEMBundle([]byte(certPEM + "\n" + chainPEM))
	if err != nil {
		return "", err
	}
	if len(certs) == 0 {
		return "", codedErr(ErrSettingsTLSInvalid, "no certificate")
	}
	_, key, err := parsePEMBundle([]byte(keyPEM))
	if err != nil {
		return "", err
	}
	if key == nil {
		return "", codedErr(ErrSettingsTLSInvalid, "no private key")
	}
	leaf := certForKey(certs, key)
	if leaf == nil {
		return "", codedErr(ErrSettingsTLSKeyMismatch, "no certificate matches the private key")
	}

	pool := make([]*x509.Certificate, 0, len(certs))
	for _, c := range certs {
		if c != leaf {
			pool = append(pool, c)
		}
	}

	ordered := []*x509.Certificate{leaf}
	for len(ordered) < maxChainLength {
		cur := ordered[len(ordered)-1]
		if isSelfSigned(cur) {
			break
		}
		next := -1
		for i, c := range pool {
			if cur.CheckSignatureFrom(c) == nil {
				next = i
				break
			}
		}
		var issuer *x509.Certificate
		if next >= 0 {
			issuer = pool[next]
			pool = append(pool[:next], pool[next+1:]...)
		} else {
			issuer = downloadIssuer(ctx, cur, fetch)
			if issuer == nil {
				break
			}
		}
		if isSelfSigned(issuer) {
			break
		}
		ordered = append(ordered, issuer)
	}

	for _, c := range pool {
		if !isSelfSigned(c) {
			return "", codedErr(ErrSettingsTLSChainMismatch, "intermediate does not belong to this certificate")
		}
	}
	return encodeCerts(ordered), nil
}

// downloadIssuer tries each AIA caIssuers URL of cert and returns the first
// download that really signed it, or nil.
func downloadIssuer(ctx context.Context, cert *x509.Certificate, fetch issuerFetcher) *x509.Certificate {
	if fetch == nil {
		return nil
	}
	for _, u := range cert.IssuingCertificateURL {
		issuer, err := fetch(ctx, u)
		if err != nil {
			continue
		}
		if cert.CheckSignatureFrom(issuer) == nil {
			return issuer
		}
	}
	return nil
}

// fetchIssuerHTTP downloads an AIA issuer through the egress guard, so a
// crafted certificate cannot point the host at itself or a metadata service.
func fetchIssuerHTTP(ctx context.Context, rawURL string) (*x509.Certificate, error) {
	if coredemo.Active() {
		return nil, errors.New("the demo has no network")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("unsupported AIA url %q", rawURL)
	}
	ctx, cancel := context.WithTimeout(ctx, issuerFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("building AIA request: %w", err)
	}
	client := egress.NewClient(egress.Options{Timeout: issuerFetchTimeout})
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading issuer: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.Debug("settings: closing AIA response body failed", "error", cerr)
		}
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading issuer: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxIssuerDownload))
	if err != nil {
		return nil, fmt.Errorf("reading issuer: %w", err)
	}
	if block, _ := pem.Decode(body); block != nil && block.Type == "CERTIFICATE" {
		body = block.Bytes
	}
	cert, err := x509.ParseCertificate(body)
	if err != nil {
		return nil, fmt.Errorf("parsing issuer: %w", err)
	}
	return cert, nil
}

// chainStatus classifies a served PEM chain against roots (nil: the system
// store); "" when it holds no certificate.
// Verification runs at the leaf's start of validity, so an expired leaf, which
// the details panel already flags, is not misreported as a broken chain.
func chainStatus(fullPEM string, roots *x509.CertPool) string {
	certs, _, err := parsePEMBundle([]byte(fullPEM))
	if err != nil || len(certs) == 0 {
		return ""
	}
	leaf := certs[0]
	inter := x509.NewCertPool()
	for _, c := range certs[1:] {
		inter.AddCert(c)
	}
	opts := x509.VerifyOptions{Roots: roots, Intermediates: inter, CurrentTime: leaf.NotBefore.Add(time.Minute)}
	if _, err := leaf.Verify(opts); err == nil {
		return ChainComplete
	}
	if isSelfSigned(certs[len(certs)-1]) {
		return ChainUntrusted
	}
	return ChainIncomplete
}
