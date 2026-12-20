// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package docker

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// ErrTLSMaterial means a TLS environment's CA, certificate or key is missing, unreadable or
// not valid PEM, so no client is built rather than one that skips verification.
var ErrTLSMaterial = errors.New("tls environment material is missing or invalid")

// CredentialReader opens one credential column of an environment row: the linked vault
// secret when pointer is set, otherwise the stored (possibly at-rest encrypted) value. The
// composition root implements it with the vault, which this package does not import.
type CredentialReader func(ctx context.Context, envID, envName, column string, pointer sql.NullString, stored string) (string, error)

// tlsColumns is a TLS environment's stored material and its vault links, as read from the row.
type tlsColumns struct {
	ca, cert, key             sql.NullString
	caLink, certLink, keyLink sql.NullString
}

// openTLS fills conn with the PEM material of a TLS environment, following vault links.
func (p *ClientPool) openTLS(ctx context.Context, envID, envName string, cols tlsColumns, conn *Connection) error {
	open := func(column string, stored, link sql.NullString) (string, error) {
		if p.credentials != nil {
			v, err := p.credentials(ctx, envID, envName, column, link, stored.String)
			if err != nil {
				return "", fmt.Errorf("%w: reading %s of environment %s: %w", ErrTLSMaterial, column, envID, err)
			}
			return v, nil
		}
		if link.String != "" || strings.HasPrefix(stored.String, "enc:") {
			return "", fmt.Errorf("%w: %s of environment %s needs the vault, which this pool was built without", ErrTLSMaterial, column, envID)
		}
		return stored.String, nil
	}
	var err error
	if conn.TLSCa, err = open("tls_ca", cols.ca, cols.caLink); err != nil {
		return err
	}
	if conn.TLSCert, err = open("tls_cert", cols.cert, cols.certLink); err != nil {
		return err
	}
	conn.TLSKey, err = open("tls_key", cols.key, cols.keyLink)
	return err
}

// tlsConfig builds the client TLS configuration: the environment's CA is the only root
// trusted, and the client certificate is presented. A connection missing any of the three is
// refused, since a TLS environment without them would either fail or fall back to plain trust.
func (c *Connection) tlsConfig() (*tls.Config, error) {
	if strings.TrimSpace(c.TLSCa) == "" || strings.TrimSpace(c.TLSCert) == "" || strings.TrimSpace(c.TLSKey) == "" {
		return nil, fmt.Errorf("%w: a TLS environment needs a CA certificate, a client certificate and a client key", ErrTLSMaterial)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(c.TLSCa)) {
		return nil, fmt.Errorf("%w: the CA certificate is not PEM", ErrTLSMaterial)
	}
	pair, err := tls.X509KeyPair([]byte(c.TLSCert), []byte(c.TLSKey))
	if err != nil {
		return nil, fmt.Errorf("%w: client certificate and key: %w", ErrTLSMaterial, err)
	}
	return &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}, nil
}

// tlsHTTPClient is the HTTP client a TLS environment's Docker client talks through.
func (c *Connection) tlsHTTPClient() (*http.Client, error) {
	cfg, err := c.tlsConfig()
	if err != nil {
		return nil, err
	}
	return &http.Client{Transport: &http.Transport{
		TLSClientConfig:     cfg,
		TLSHandshakeTimeout: 10 * time.Second,
		IdleConnTimeout:     90 * time.Second,
	}}, nil
}
