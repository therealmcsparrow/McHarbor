// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package registrytags lists an image repository's tags over the registry v2 API,
// which the Docker Engine API does not expose, so a policy can move between tags.
package registrytags

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Credentials authenticate against one registry; empty means anonymous.
type Credentials struct {
	Username string
	Password string
}

// Repository is an image reference split the way the registry API addresses it.
type Repository struct {
	// Host is the registry host the API is served from, e.g. registry-1.docker.io.
	Host string
	// Path is the repository path, e.g. library/nginx.
	Path string
}

const (
	dockerHubHost = "registry-1.docker.io"
	maxPages      = 10
	pageSize      = 1000
	maxBodyBytes  = 4 << 20
)

// ErrUnauthorized is a registry refusing the credentials, or asking for some it was not given.
var ErrUnauthorized = errors.New("the registry refused the request; check its credentials under Registries")

// ParseRepository normalises repo (no tag, no digest) the way Docker does: a first
// component without a dot, a colon or "localhost" is a Docker Hub path.
func ParseRepository(repo string) (Repository, error) {
	repo = strings.TrimSpace(repo)
	if repo == "" || strings.ContainsAny(repo, "@ ") {
		return Repository{}, fmt.Errorf("invalid repository %q", repo)
	}
	first, rest, found := strings.Cut(repo, "/")
	if found && (strings.ContainsAny(first, ".:") || first == "localhost") {
		if first == "docker.io" || first == "index.docker.io" {
			return hubRepository(rest), nil
		}
		return Repository{Host: first, Path: rest}, nil
	}
	return hubRepository(repo), nil
}

func hubRepository(path string) Repository {
	if !strings.Contains(path, "/") {
		path = "library/" + path
	}
	return Repository{Host: dockerHubHost, Path: path}
}

// HostKey is the host a stored registry's URL names, for matching credentials.
func HostKey(registryURL string) string {
	u := strings.TrimSpace(registryURL)
	if !strings.Contains(u, "://") {
		u = "https://" + u
	}
	parsed, err := url.Parse(u)
	if err != nil {
		return ""
	}
	host := strings.ToLower(parsed.Host)
	if host == "docker.io" || host == "index.docker.io" {
		return dockerHubHost
	}
	return host
}

// Client lists tags; the zero value uses a 30-second HTTP client.
type Client struct {
	HTTP *http.Client
}

func (c Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// ListTags returns every tag of r, following the registry's pagination up to
// maxPages pages.
func (c Client) ListTags(ctx context.Context, r Repository, creds Credentials) ([]string, error) {
	next := fmt.Sprintf("https://%s/v2/%s/tags/list?n=%d", r.Host, r.Path, pageSize)
	var tags []string
	var bearer string
	for page := 0; page < maxPages && next != ""; page++ {
		resp, err := c.get(ctx, next, bearer, Credentials{})
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized && bearer == "" {
			challenge := resp.Header.Get("WWW-Authenticate")
			drain(resp)
			bearer, err = c.authorize(ctx, challenge, r, creds)
			if err != nil {
				return nil, err
			}
			if bearer == "" {
				resp, err = c.get(ctx, next, "", creds) //nolint:bodyclose // readPage below closes it
			} else {
				resp, err = c.get(ctx, next, bearer, Credentials{}) //nolint:bodyclose // readPage below closes it
			}
			if err != nil {
				return nil, err
			}
		}
		pageTags, link, err := readPage(resp)
		if err != nil {
			return nil, err
		}
		tags = append(tags, pageTags...)
		next = resolveLink(next, link)
	}
	return tags, nil
}

func (c Client) get(ctx context.Context, target, bearer string, basic Credentials) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("building registry request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	switch {
	case bearer != "":
		req.Header.Set("Authorization", "Bearer "+bearer)
	case basic.Username != "" || basic.Password != "":
		req.SetBasicAuth(basic.Username, basic.Password)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling the registry: %w", err)
	}
	return resp, nil
}

func readPage(resp *http.Response) ([]string, string, error) {
	defer drain(resp)
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, "", ErrUnauthorized
	case resp.StatusCode != http.StatusOK:
		return nil, "", fmt.Errorf("the registry answered %s", resp.Status)
	}
	var body struct {
		Tags []string `json:"tags"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).Decode(&body); err != nil {
		return nil, "", fmt.Errorf("reading the tag list: %w", err)
	}
	return body.Tags, resp.Header.Get("Link"), nil
}

// authorize answers a WWW-Authenticate challenge: a Bearer challenge buys a token
// from its realm, a Basic one is answered by sending creds on the retry ("").
func (c Client) authorize(ctx context.Context, challenge string, r Repository, creds Credentials) (string, error) {
	scheme, params := parseChallenge(challenge)
	switch scheme {
	case "basic":
		if creds.Username == "" && creds.Password == "" {
			return "", ErrUnauthorized
		}
		return "", nil
	case "bearer":
	default:
		return "", ErrUnauthorized
	}
	realm, err := url.Parse(params["realm"])
	if err != nil || realm.Scheme != "https" || realm.Host == "" {
		// Credentials are sent to the realm, so only an https realm is trusted with them.
		return "", fmt.Errorf("the registry named an unusable token realm %q", params["realm"])
	}
	q := realm.Query()
	if s := params["service"]; s != "" {
		q.Set("service", s)
	}
	scope := params["scope"]
	if scope == "" {
		scope = "repository:" + r.Path + ":pull"
	}
	q.Set("scope", scope)
	realm.RawQuery = q.Encode()
	resp, err := c.get(ctx, realm.String(), "", creds)
	if err != nil {
		return "", err
	}
	defer drain(resp)
	if resp.StatusCode != http.StatusOK {
		return "", ErrUnauthorized
	}
	var tok struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBodyBytes)).Decode(&tok); err != nil {
		return "", fmt.Errorf("reading the registry token: %w", err)
	}
	if tok.Token != "" {
		return tok.Token, nil
	}
	if tok.AccessToken != "" {
		return tok.AccessToken, nil
	}
	return "", ErrUnauthorized
}

var challengeParam = regexp.MustCompile(`([a-zA-Z_]+)="([^"]*)"`)

// parseChallenge reads `Bearer realm="…",service="…",scope="…"`.
func parseChallenge(h string) (string, map[string]string) {
	scheme, rest, _ := strings.Cut(strings.TrimSpace(h), " ")
	params := map[string]string{}
	for _, m := range challengeParam.FindAllStringSubmatch(rest, -1) {
		params[strings.ToLower(m[1])] = m[2]
	}
	return strings.ToLower(scheme), params
}

var linkNext = regexp.MustCompile(`<([^>]+)>\s*;\s*rel="?next"?`)

// resolveLink turns a Link: <…>; rel="next" header into an absolute URL on the
// same host as current, or "" when there is no next page.
func resolveLink(current, link string) string {
	m := linkNext.FindStringSubmatch(link)
	if m == nil {
		return ""
	}
	base, err := url.Parse(current)
	if err != nil {
		return ""
	}
	ref, err := url.Parse(m[1])
	if err != nil {
		return ""
	}
	next := base.ResolveReference(ref)
	if next.Host != base.Host {
		return ""
	}
	return next.String()
}

func drain(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}
	if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, maxBodyBytes)); err != nil {
		slog.Debug("registrytags: draining the response failed", "error", err)
	}
	if err := resp.Body.Close(); err != nil {
		slog.Debug("registrytags: closing the response failed", "error", err)
	}
}
