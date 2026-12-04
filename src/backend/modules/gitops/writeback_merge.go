// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
)

// Sentinels the merge handler maps to i18n codes.
var (
	ErrMergeNoPullRequest = errors.New("gitops: this stack has no open pull request recorded")
	ErrMergeForgeDenied   = errors.New("gitops: the forge refused the repository credential")
	ErrMergeRefused       = errors.New("gitops: the forge refused to merge the pull request")
)

// MergeResult reports a pull request merged from McHarbor.
type MergeResult struct {
	PullRequestURL string `json:"pullRequestUrl"`
	Provider       string `json:"provider"`
	Number         string `json:"number"`
}

// pullRequestNumber reads the number off the forge URL openPullRequest recorded
// (…/pull/12, …/pulls/12 or …/merge_requests/12) and refuses anything else.
func pullRequestNumber(prURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(prURL))
	if err != nil || u.Path == "" {
		return "", ErrMergeNoPullRequest
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	last := parts[len(parts)-1]
	if !prNumberPattern.MatchString(last) {
		return "", ErrMergeNoPullRequest
	}
	return last, nil
}

// MergePullRequest merges the pull request the last PR-mode writeback opened,
// using the repository's own credential, and clears the recorded URL so a second
// merge is refused. The forge decides mergeability; its refusal is returned.
func (s *Service) MergePullRequest(ctx context.Context, name string) (*MergeResult, error) {
	deps, err := s.writebackDeps()
	if err != nil {
		return nil, err
	}
	if err := forgeReachable(); err != nil {
		return nil, err
	}
	id, err := s.stackID(ctx, deps, name)
	if err != nil {
		return nil, err
	}
	unlock := s.lockStack("writeback:" + id)
	defer unlock()

	src, err := s.loadStackSource(ctx, id, name)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(src.LastPullRequestURL) == "" {
		return nil, ErrMergeNoPullRequest
	}
	number, err := pullRequestNumber(src.LastPullRequestURL)
	if err != nil {
		return nil, err
	}
	repoURL, auth, token, err := deps.RemoteAccess(ctx, src.RepoID)
	if err != nil {
		return nil, fmt.Errorf("gitops: reading repository %s: %w", src.RepoID, err)
	}
	if token == "" {
		return nil, fmt.Errorf("%w: the repository has no token to merge with", ErrMergeForgeDenied)
	}
	api, err := s.writebackForge(repoURL)
	if err != nil {
		return nil, err
	}
	if err := s.mergeOnForge(ctx, api, token, number); err != nil {
		msg := scrubCredentials(err.Error(), repoURL, auth)
		return nil, wrapMergeError(err, strings.ReplaceAll(msg, token, "[redacted]"))
	}
	now := s.writebackNow().UTC().Format("2006-01-02T15:04:05Z07:00")
	if _, err := s.db.ExecContext(ctx,
		`UPDATE gitops_stack_sources SET last_pull_request_url = '', updated_at = ? WHERE stack_id = ?`,
		now, src.StackID); err != nil {
		return nil, fmt.Errorf("gitops: recording the merge of %s: %w", name, err)
	}
	return &MergeResult{PullRequestURL: src.LastPullRequestURL, Provider: string(api.kind), Number: number}, nil
}

// mergeError carries the forge's status so the caller can tell a refusal to merge
// from a refused credential without parsing text.
type mergeError struct {
	status int
	body   string
	kind   forgeKind
}

func (e *mergeError) Error() string {
	return fmt.Sprintf("%s answered %d: %s", e.kind, e.status, e.body)
}

// wrapMergeError maps a forge status onto a sentinel and keeps the scrubbed text.
func wrapMergeError(err error, scrubbed string) error {
	var me *mergeError
	if !errors.As(err, &me) {
		return errors.New(scrubbed)
	}
	switch me.status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Errorf("%w: %s", ErrMergeForgeDenied, scrubbed)
	case http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusNotAcceptable,
		http.StatusConflict, http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: %s", ErrMergeRefused, scrubbed)
	default:
		return errors.New(scrubbed)
	}
}

// mergeOnForge issues the forge's merge call: GitHub PUT /pulls/{n}/merge, GitLab
// PUT /merge_requests/{iid}/merge, Gitea and Forgejo POST /pulls/{n}/merge. The
// token travels only in the authorization header.
func (s *Service) mergeOnForge(ctx context.Context, api forgeAPI, token, number string) error {
	method, body := http.MethodPut, `{"merge_method":"merge"}`
	switch api.kind {
	case forgeGitLab:
		body = `{}`
	case forgeGitHub:
	default:
		method, body = http.MethodPost, `{"Do":"merge"}`
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout*3)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, api.pullEndpoint(number)+"/merge", bytes.NewReader([]byte(body)))
	if err != nil {
		return fmt.Errorf("building the merge call: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	api.authorize(req, token)
	resp, err := s.forgeHTTP().Do(req)
	if err != nil {
		return fmt.Errorf("calling %s: %w", api.kind, err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil {
			slog.Debug("gitops: closing forge response body failed", "error", cerr)
		}
	}()
	data, err := io.ReadAll(io.LimitReader(resp.Body, probeMaxBody))
	if err != nil {
		return fmt.Errorf("reading the %s response: %w", api.kind, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg := strings.TrimSpace(string(data))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return &mergeError{status: resp.StatusCode, body: msg, kind: api.kind}
	}
	return nil
}
