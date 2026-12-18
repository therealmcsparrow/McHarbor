// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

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
)

const maxResponse = 2 << 20

// opUUIDRe is the shape of a 1Password vault or item ID; a reference may use one instead of a name.
var opUUIDRe = regexp.MustCompile(`^[a-z0-9]{26}$`)

// upstreamError is a Connect answer outside the mapped statuses; only its status is kept.
type upstreamError struct{ status int }

func (e *upstreamError) Error() string { return fmt.Sprintf("1password connect answered %d", e.status) }

// connectResolver reads items through a self-hosted 1Password Connect server's REST API.
type connectResolver struct {
	http         *http.Client
	httpLoopback *http.Client
}

// newConnectResolver builds a strict client and one for sources with allow_loopback.
func newConnectResolver() *connectResolver {
	build := func(allowLoopback bool) *http.Client {
		return &http.Client{
			Transport:     guardedTransport(allowLoopback),
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &connectResolver{http: build(false), httpLoopback: build(true)}
}

func (c *connectResolver) client(cfg opConfig) *http.Client {
	if cfg.allowLoopback {
		return c.httpLoopback
	}
	return c.http
}

type connectField struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Value   string `json:"value"`
	Section *struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"section"`
}

func (c *connectResolver) resolve(ctx context.Context, cfg opConfig, token string, ref opRef) (string, error) {
	vaultID, err := c.find(ctx, cfg, token, "/v1/vaults", ref.vault)
	if err != nil {
		return "", err
	}
	itemID, err := c.find(ctx, cfg, token, "/v1/vaults/"+url.PathEscape(vaultID)+"/items", ref.item)
	if err != nil {
		return "", err
	}
	var item struct {
		Fields   []connectField `json:"fields"`
		Sections []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
		} `json:"sections"`
	}
	if err := c.get(ctx, cfg, token, "/v1/vaults/"+url.PathEscape(vaultID)+"/items/"+url.PathEscape(itemID), &item); err != nil {
		return "", err
	}
	for _, f := range item.Fields {
		if !strings.EqualFold(f.Label, ref.field) && f.ID != ref.field {
			continue
		}
		if ref.section != "" && (f.Section == nil || (!strings.EqualFold(f.Section.Label, ref.section) && f.Section.ID != ref.section)) {
			continue
		}
		return f.Value, nil
	}
	return "", errNotFound
}

// test lists vaults, which proves the address and the token without reading an item.
func (c *connectResolver) test(ctx context.Context, cfg opConfig, token string) error {
	var vaults []map[string]any
	return c.get(ctx, cfg, token, "/v1/vaults", &vaults)
}

// find returns the ID of the one vault or item titled name, or name itself when it is an ID.
func (c *connectResolver) find(ctx context.Context, cfg opConfig, token, path, name string) (string, error) {
	if opUUIDRe.MatchString(name) {
		return name, nil
	}
	q := url.Values{"filter": {`title eq "` + strings.ReplaceAll(name, `"`, `\"`) + `"`}}
	var found []struct {
		ID string `json:"id"`
	}
	if err := c.get(ctx, cfg, token, path+"?"+q.Encode(), &found); err != nil {
		return "", err
	}
	if len(found) != 1 {
		return "", errNotFound
	}
	return found[0].ID, nil
}

func (c *connectResolver) get(ctx context.Context, cfg opConfig, token, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.connectURL+path, nil)
	if err != nil {
		return fmt.Errorf("building the connect request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.client(cfg).Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("calling connect: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.Debug("secrets-1password: closing a response body", "error", cerr)
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if err != nil {
		return fmt.Errorf("reading the connect answer: %w", err)
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return errNotFound
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return errDenied
	case resp.StatusCode >= 300:
		return &upstreamError{status: resp.StatusCode}
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return &upstreamError{status: resp.StatusCode}
	}
	return nil
}

var (
	errNotFound = errors.New("item or field not found")
	errDenied   = errors.New("access denied")
)
