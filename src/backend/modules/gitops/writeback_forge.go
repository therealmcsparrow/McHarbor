// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-git/go-git/v5/utils/diff"
)

// openPullRequest asks the forge to open a pull (or merge) request from head
// into base and returns its web URL. The token travels only in the header the
// forge reads it from; it is never part of the URL or the returned error.
func (s *Service) openPullRequest(ctx context.Context, api forgeAPI, token, head, base, title, body string) (string, error) {
	if token == "" {
		return "", errors.New("the repository has no token to open a pull request with")
	}
	endpoint := api.repoEndpoint() + "/pulls"
	payload := map[string]string{"title": title, "head": head, "base": base, "body": body}
	if api.kind == forgeGitLab {
		endpoint = api.repoEndpoint() + "/merge_requests"
		payload = map[string]string{"title": title, "source_branch": head, "target_branch": base, "description": body}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encoding the pull request: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout*3)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return "", fmt.Errorf("building the pull request call: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	api.authorize(req, token)
	resp, err := s.forgeHTTP().Do(req)
	if err != nil {
		return "", fmt.Errorf("calling %s: %w", api.kind, err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.Debug("gitops: closing forge response body failed", "error", cerr)
		}
	}()
	data, err := io.ReadAll(io.LimitReader(resp.Body, probeMaxBody))
	if err != nil {
		return "", fmt.Errorf("reading the %s response: %w", api.kind, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return "", fmt.Errorf("%s answered %d: %s", api.kind, resp.StatusCode, msg)
	}
	var out struct {
		HTMLURL string `json:"html_url"`
		WebURL  string `json:"web_url"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("decoding the %s response: %w", api.kind, err)
	}
	if out.HTMLURL != "" {
		return out.HTMLURL, nil
	}
	return out.WebURL, nil
}

// unifiedDiff renders a line diff from remote to local with "-", "+" and " "
// prefixes, which is what the conflict dialog shows the operator.
func unifiedDiff(remote, local string) string {
	var b strings.Builder
	for _, d := range diff.Do(remote, local) {
		// diffmatchpatch orders its operations delete < equal < insert; comparing
		// the sign keeps go-diff an indirect dependency.
		prefix := " "
		switch {
		case d.Type < 0:
			prefix = "-"
		case d.Type > 0:
			prefix = "+"
		}
		text := strings.TrimSuffix(d.Text, "\n")
		if text == "" && d.Text == "" {
			continue
		}
		for _, line := range strings.Split(text, "\n") {
			b.WriteString(prefix)
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return b.String()
}
