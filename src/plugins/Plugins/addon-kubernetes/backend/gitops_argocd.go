// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// Argo CD API client: field-level diffs and the "through Argo CD" sync path.
//
// The only destination is the server URL the operator stored for the cluster. The
// transport is the plugin's own egress guard (guardedDial refuses link-local and
// cloud-metadata addresses after resolution, noProxy keeps the dial direct), TLS is
// always verified (against the stored CA when there is one), redirects are refused, and
// the token travels only in the Authorization header: it is in no URL, log line or error.

// Limits on what is read back.
const (
	argoTimeout          = 30 * time.Second
	maxArgoResponseBytes = 16 << 20
	maxArgoErrorBytes    = 64 << 10
	maxArgoMessageRunes  = 512
)

// Argo CD API refusals the handler maps to their own codes.
var (
	errArgoNotConfigured = errors.New("argo CD API is not configured for this cluster")
	errArgoUnauthorized  = errors.New("argo CD did not accept the stored token")
	errArgoDenied        = errors.New("argo CD's RBAC refused the stored token")
	errArgoNotFound      = errors.New("argo CD does not know this application")
	errArgoUnreachable   = errors.New("argo CD could not be reached")
)

// argoRefusedError is Argo CD refusing a request it understood: another operation in
// progress, a sync window, a source check. Message is Argo CD's own, capped and stripped.
type argoRefusedError struct {
	Status  int
	Message string
}

// operationInProgress recognises Argo CD's "another operation is already in progress",
// which has its own code rather than the remote text.
func (e *argoRefusedError) operationInProgress() bool {
	return strings.Contains(strings.ToLower(e.Message), "another operation is already in progress")
}

func (e *argoRefusedError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("argo CD refused the request (HTTP %d)", e.Status)
	}
	return "argo CD refused the request: " + e.Message
}

// argoAPI is one cluster's Argo CD API endpoint for the length of one call.
type argoAPI struct {
	base   *url.URL
	token  string
	client *http.Client
}

// argoHTTPClient builds the TLS-verified, guarded client. An unparsable CA is an error
// rather than a silent fall back to the system roots.
func argoHTTPClient(caPEM string) (*http.Client, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if caPEM != "" {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(caPEM)) {
			return nil, fmt.Errorf("%w: the stored CA certificate does not parse", errArgoSettingsInvalid)
		}
		tlsCfg.RootCAs = pool
	}
	transport := &http.Transport{
		DialContext:            guardedDial,
		Proxy:                  noProxy,
		TLSClientConfig:        tlsCfg,
		TLSHandshakeTimeout:    10 * time.Second,
		ResponseHeaderTimeout:  argoTimeout,
		MaxResponseHeaderBytes: 1 << 20,
		// One client per call, so idle connections would only leak.
		DisableKeepAlives: true,
		ForceAttemptHTTP2: true,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   argoTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

func newArgoAPI(conn argoConnection) (*argoAPI, error) {
	normalized, err := normalizeArgoURL(conn.serverURL)
	if err != nil || normalized == "" || conn.token == "" {
		return nil, errArgoNotConfigured
	}
	base, err := url.Parse(normalized)
	if err != nil {
		return nil, errArgoNotConfigured
	}
	client, err := argoHTTPClient(conn.caCert)
	if err != nil {
		return nil, err
	}
	return &argoAPI{base: base, token: conn.token, client: client}, nil
}

// endpoint joins an API path under the base URL, escaping each name segment.
func (a *argoAPI) endpoint(segments []string, query url.Values) string {
	u := *a.base
	escaped := make([]string, len(segments))
	for i, s := range segments {
		escaped[i] = url.PathEscape(s)
	}
	u.Path = strings.TrimRight(a.base.Path, "/") + "/" + strings.Join(escaped, "/")
	u.RawPath = ""
	u.RawQuery = query.Encode()
	return u.String()
}

func (a *argoAPI) do(ctx context.Context, method string, segments []string, query url.Values, body any, out any) error {
	ctx, cancel := context.WithTimeout(ctx, argoTimeout)
	defer cancel()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encoding argo CD request: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.endpoint(segments, query), reader)
	if err != nil {
		return fmt.Errorf("building argo CD request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client.Do(req)
	if err != nil {
		// The URL in a transport error is the operator's own server URL; the token is
		// only ever in a header, so nothing secret is in this text.
		return fmt.Errorf("%w: %w", errArgoUnreachable, err)
	}
	defer func() { _ = resp.Body.Close() }()

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		if out == nil {
			return nil
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxArgoResponseBytes)).Decode(out); err != nil {
			return fmt.Errorf("%w: unreadable response: %w", errArgoUnreachable, err)
		}
		return nil
	case resp.StatusCode == http.StatusUnauthorized:
		return errArgoUnauthorized
	case resp.StatusCode == http.StatusForbidden:
		return errArgoDenied
	case resp.StatusCode == http.StatusNotFound:
		return errArgoNotFound
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return fmt.Errorf("%w: the server answered with a redirect (HTTP %d), which is not followed", errArgoUnreachable, resp.StatusCode)
	default:
		return &argoRefusedError{Status: resp.StatusCode, Message: argoMessage(resp.Body)}
	}
}

// argoMessage reads Argo CD's `{error, message}` body, capped and stripped of control
// characters. It is Argo CD's diagnosis (a sync window, another operation), which the
// operator needs.
func argoMessage(body io.Reader) string {
	raw, err := io.ReadAll(io.LimitReader(body, maxArgoErrorBytes))
	if err != nil {
		return ""
	}
	var payload struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &payload) != nil {
		return ""
	}
	msg := payload.Message
	if msg == "" {
		msg = payload.Error
	}
	msg = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, msg)
	runes := []rune(strings.TrimSpace(msg))
	if len(runes) > maxArgoMessageRunes {
		runes = runes[:maxArgoMessageRunes]
	}
	return string(runes)
}

// argoManagedResource is one ResourceDiff from managed-resources (F5). `diff`,
// `normalizedLiveState` and `predictedLiveState` are not relied on (F6): only liveState
// and targetState are read, and the field diff is computed here.
type argoManagedResource struct {
	Group       string `json:"group"`
	Kind        string `json:"kind"`
	Namespace   string `json:"namespace"`
	Name        string `json:"name"`
	TargetState string `json:"targetState"`
	LiveState   string `json:"liveState"`
	Hook        bool   `json:"hook"`
	Modified    bool   `json:"modified"`
}

// managedResources reads one application's live and target manifests.
func (a *argoAPI) managedResources(ctx context.Context, namespace, name string) ([]argoManagedResource, error) {
	var out struct {
		Items []argoManagedResource `json:"items"`
	}
	query := url.Values{"appNamespace": {namespace}}
	if err := a.do(ctx, http.MethodGet, []string{"api", "v1", "applications", name, "managed-resources"}, query, nil, &out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

// argoSyncRequest is the ApplicationSyncRequest subset McHarbor sends. A multi-source
// application takes `revisions` with the 1-based `sourcePositions` they apply to.
type argoSyncRequest struct {
	Name            string   `json:"name"`
	AppNamespace    string   `json:"appNamespace"`
	Revision        string   `json:"revision,omitempty"`
	Revisions       []string `json:"revisions,omitempty"`
	SourcePositions []int64  `json:"sourcePositions,omitempty"`
	Prune           bool     `json:"prune"`
}

// sync asks Argo CD's API server to sync: its RBAC, sync windows and source checks apply.
func (a *argoAPI) sync(ctx context.Context, namespace, name, revision string, revisions []string, prune bool) error {
	body := argoSyncRequest{Name: name, AppNamespace: namespace, Revision: revision, Revisions: revisions, Prune: prune}
	for i := range revisions {
		body.SourcePositions = append(body.SourcePositions, int64(i+1))
	}
	return a.do(ctx, http.MethodPost, []string{"api", "v1", "applications", name, "sync"}, nil, body, nil)
}
