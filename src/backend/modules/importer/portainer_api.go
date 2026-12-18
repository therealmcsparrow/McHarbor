// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/egress"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// portainerAPISource reads stacks, endpoints and registries from a running Portainer with an
// access token that lives only as long as the scan.
type portainerAPISource struct {
	policy egress.Policy
}

// portainerClient is one scan's connection; the token is never logged or put in an error.
type portainerClient struct {
	base  *url.URL
	token string
	http  *http.Client
}

// parsePortainerURL accepts an http(s) URL with a host and no embedded credential.
func parsePortainerURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, ErrPortainerDestination
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u, nil
}

// newPortainerClient builds the guarded client: egress refuses metadata, link-local and loopback,
// TLS is verified (against the operator's CA when given), and at most two redirects are followed,
// never to another host or scheme, because the token header would go with them.
func (s portainerAPISource) newPortainerClient(in ScanInput) (*portainerClient, error) {
	base, err := parsePortainerURL(in.URL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Token) == "" {
		return nil, ErrPortainerAuth
	}
	var tlsCfg *tls.Config
	if strings.TrimSpace(in.CAPEM) != "" {
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(in.CAPEM)) {
			return nil, ErrBadCA
		}
		tlsCfg = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	c := egress.NewClient(egress.Options{Timeout: portainerCallLimit, Policy: s.policy, TLS: tlsCfg})
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > portainerRedirects {
			return fmt.Errorf("%w: too many redirects", ErrPortainerResponse)
		}
		if req.URL.Host != base.Host {
			return fmt.Errorf("%w: redirect to another host", ErrPortainerDestination)
		}
		if req.URL.Scheme != base.Scheme {
			return fmt.Errorf("%w: redirect changes the scheme", ErrPortainerDestination)
		}
		return egress.CheckRedirect(req, via)
	}
	return &portainerClient{base: base, token: strings.TrimSpace(in.Token), http: c}, nil
}

// get fetches one API path into out, bounded by 30 s and 64 MiB. It returns the status code
// so a caller can treat 404 or 409 as an answer.
func (c *portainerClient) get(ctx context.Context, p string, out any) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, portainerCallLimit)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base.String()+p, nil)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrPortainerDestination, err)
	}
	req.Header.Set("X-API-Key", c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		switch {
		case errors.Is(err, egress.ErrDestinationRefused) || errors.Is(err, ErrPortainerDestination):
			return 0, ErrPortainerDestination
		case errors.Is(err, ErrPortainerResponse):
			return 0, ErrPortainerResponse
		case errors.Is(err, context.DeadlineExceeded):
			return 0, fmt.Errorf("%w: timed out", ErrPortainerUnreachable)
		}
		return 0, fmt.Errorf("%w: %s", ErrPortainerUnreachable, redactURLError(err))
	}
	defer func() { closeutil.Report(resp.Body.Close(), "portainer response body") }()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return resp.StatusCode, ErrPortainerAuth
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return resp.StatusCode, fmt.Errorf("%w: status %d on %s", ErrPortainerResponse, resp.StatusCode, p)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, portainerBodyLimit+1))
	if err != nil {
		return resp.StatusCode, fmt.Errorf("%w: %w", ErrPortainerUnreachable, err)
	}
	if len(body) > portainerBodyLimit {
		return resp.StatusCode, fmt.Errorf("%w: response larger than 64 MiB", ErrPortainerResponse)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return resp.StatusCode, fmt.Errorf("%w: %s is not JSON the import reads", ErrPortainerResponse, p)
	}
	return resp.StatusCode, nil
}

// redactURLError keeps a transport error's cause without the URL, which can carry a path the
// operator typed.
func redactURLError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err.Error()
	}
	return err.Error()
}

// portainerVersion asks /api/system/version, then the older /api/status, for the version.
func (c *portainerClient) portainerVersion(ctx context.Context) (string, error) {
	var sv struct {
		ServerVersion string `json:"ServerVersion"`
	}
	_, err := c.get(ctx, "/api/system/version", &sv)
	if err == nil && sv.ServerVersion != "" {
		return sv.ServerVersion, nil
	}
	// An older Portainer answers 404 here; anything but an unreadable answer is final.
	if err != nil && !errors.Is(err, ErrPortainerResponse) {
		return "", err
	}
	var st struct {
		Version string `json:"Version"`
	}
	if _, err := c.get(ctx, "/api/status", &st); err != nil {
		return "", err
	}
	return st.Version, nil
}

// checkPortainerVersion accepts Portainer 2.x only.
func checkPortainerVersion(v string) error {
	if majorOf(v) != 2 {
		if v == "" {
			v = "unknown"
		}
		return fmt.Errorf("%w: Portainer %s", ErrUnsupportedVersion, v)
	}
	return nil
}

// Scan reads the version, the endpoints, every stack with its file, and the registries.
func (s portainerAPISource) Scan(ctx context.Context, in ScanInput) (*Staged, error) {
	c, err := s.newPortainerClient(in)
	if err != nil {
		return nil, err
	}
	version, err := c.portainerVersion(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkPortainerVersion(version); err != nil {
		return nil, err
	}
	var endpoints []portainerEndpoint
	if _, err := c.get(ctx, "/api/endpoints", &endpoints); err != nil {
		return nil, err
	}
	var stacks []portainerStack
	if _, err := c.get(ctx, "/api/stacks", &stacks); err != nil {
		return nil, err
	}
	if len(stacks) > maxStacks {
		return nil, ErrTooManyStacks
	}
	files, fileErr := map[int]string{}, map[int]string{}
	budget := int64(maxSourceBytes)
	epType := map[int]int{}
	for _, e := range endpoints {
		epType[e.ID] = e.Type
	}
	for _, st := range stacks {
		if stackTypeOf(st, epType[st.EndpointID]) != StackCompose {
			continue
		}
		var f struct {
			StackFileContent string `json:"StackFileContent"`
		}
		code, err := c.get(ctx, "/api/stacks/"+strconv.Itoa(st.ID)+"/file", &f)
		switch {
		case code == http.StatusConflict:
			fileErr[st.ID] = "git_unsaved_changes"
			continue
		case errors.Is(err, ErrPortainerResponse):
			fileErr[st.ID] = "file_missing"
			continue
		case err != nil:
			return nil, err
		}
		if len(f.StackFileContent) > maxStackFileBytes {
			fileErr[st.ID] = "file_too_large"
			continue
		}
		budget -= int64(len(f.StackFileContent))
		if budget < 0 {
			return nil, ErrSourceTooLarge
		}
		files[st.ID] = f.StackFileContent
	}
	var registries []portainerRegistry
	if _, err := c.get(ctx, "/api/registries", &registries); err != nil {
		return nil, err
	}
	out := &Staged{Kind: SourcePortainer, Label: c.base.Host, Version: version, Endpoints: endpointNames(endpoints),
		Items: stagePortainer(stacks, files, fileErr, registries, endpoints, false)}
	out.Warnings = append(out.Warnings, Finding{Code: "registry_passwords_api", Severity: SeverityInfo})
	return out, nil
}
