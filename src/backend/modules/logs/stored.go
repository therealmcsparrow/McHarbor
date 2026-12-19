// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package logs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// The bounds of one stored-log search. The host enforces them before the store sees the
// request, so a store that forgets one still cannot be asked for more.
const (
	storedMaxLimit     = 1000
	storedDefaultLimit = 500
	storedMaxRange     = 30 * 24 * time.Hour
	storedTimeout      = 15 * time.Second
	storedMaxText      = 1024
	storedMaxRegex     = 256
	storedMaxLabel     = 256
	storedMaxCursor    = 128
	storedMaxLine      = 16 << 10
	storedLabelPrefix  = "label."
)

// storedModes are the text-match modes the filter bar offers, the same three as live logs.
var storedModes = []string{"contains", "exact", "regex"}

// errStoredQuery is a stored-log search the host refuses before calling the store.
var errStoredQuery = errors.New("invalid stored-log search")

// errStoredRange is a time range that is inverted or longer than storedMaxRange.
var errStoredRange = errors.New("invalid stored-log time range")

// StoredQuery is the search the host hands a log store's query route. The environment is not
// in it: the host passes it as ?env=, which it checked against the requester's logs.view.
type StoredQuery struct {
	Start  time.Time         `json:"start"`
	End    time.Time         `json:"end"`
	Labels map[string]string `json:"labels,omitempty"`
	Text   string            `json:"text,omitempty"`
	Mode   string            `json:"mode"`
	Limit  int               `json:"limit"`
	Cursor string            `json:"cursor,omitempty"`
}

// StoredLine is one stored log line as the host returns it, whatever the store's own shape.
type StoredLine struct {
	Time   time.Time         `json:"ts"`
	Line   string            `json:"line"`
	Labels map[string]string `json:"labels,omitempty"`
}

// StoredPage is one page of stored lines, newest first, and the cursor of the next older page.
type StoredPage struct {
	Lines      []StoredLine `json:"lines"`
	NextCursor string       `json:"nextCursor,omitempty"`
	// Shared says the store keeps environments in one shared tenant: entries may come from any
	// environment shipping to it, so the Logs page marks them.
	Shared bool `json:"shared,omitempty"`
}

// StoredLabels holds, per filter key the store declares, the values seen in the range.
type StoredLabels struct {
	Labels map[string][]string `json:"labels"`
}

// parseStoredQuery reads and bounds a stored-log search from the host route's query string. A
// label filter must be one the store declared; anything else is refused, not passed through.
func parseStoredQuery(q url.Values, filters []plugincaps.LogStoreFilter, now time.Time) (StoredQuery, error) {
	out := StoredQuery{Mode: "contains", Limit: storedDefaultLimit, End: now}
	out.Start = now.Add(-time.Hour)
	if v := q.Get("start"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			return out, fmt.Errorf("%w: start: %w", errStoredRange, err)
		}
		out.Start = t
	}
	if v := q.Get("end"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			return out, fmt.Errorf("%w: end: %w", errStoredRange, err)
		}
		out.End = t
	}
	if !out.End.After(out.Start) || out.End.Sub(out.Start) > storedMaxRange {
		return out, fmt.Errorf("%w: %s to %s", errStoredRange, out.Start.Format(time.RFC3339), out.End.Format(time.RFC3339))
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > storedMaxLimit {
			return out, fmt.Errorf("%w: limit must be 1 to %d", errStoredQuery, storedMaxLimit)
		}
		out.Limit = n
	}
	if v := q.Get("mode"); v != "" {
		if !slices.Contains(storedModes, v) {
			return out, fmt.Errorf("%w: mode %q", errStoredQuery, v)
		}
		out.Mode = v
	}
	out.Text = q.Get("text")
	if len(out.Text) > storedMaxText || !utf8.ValidString(out.Text) || strings.ContainsAny(out.Text, "\r\n\x00") {
		return out, fmt.Errorf("%w: text", errStoredQuery)
	}
	if out.Mode == "regex" && out.Text != "" {
		if len(out.Text) > storedMaxRegex {
			return out, fmt.Errorf("%w: a regex is at most %d characters", errStoredQuery, storedMaxRegex)
		}
		if _, err := regexp.Compile(out.Text); err != nil {
			return out, fmt.Errorf("%w: regex: %w", errStoredQuery, err)
		}
	}
	out.Cursor = q.Get("cursor")
	if len(out.Cursor) > storedMaxCursor {
		return out, fmt.Errorf("%w: cursor", errStoredQuery)
	}
	allowed := make([]string, 0, len(filters))
	for _, f := range filters {
		allowed = append(allowed, f.Key)
	}
	for name, values := range q {
		key, ok := strings.CutPrefix(name, storedLabelPrefix)
		if !ok {
			continue
		}
		if !slices.Contains(allowed, key) || len(values) != 1 {
			return out, fmt.Errorf("%w: label %q", errStoredQuery, key)
		}
		v := values[0]
		if v == "" {
			continue
		}
		if len(v) > storedMaxLabel || !utf8.ValidString(v) || strings.ContainsAny(v, "\r\n\x00") {
			return out, fmt.Errorf("%w: label %q value", errStoredQuery, key)
		}
		if out.Labels == nil {
			out.Labels = map[string]string{}
		}
		out.Labels[key] = v
	}
	return out, nil
}

// normalizeStoredPage holds a store's answer to the host's shape: newest first, at most limit
// lines, each line capped, and only the labels the store declared as filters.
func normalizeStoredPage(in StoredPage, limit int, filters []plugincaps.LogStoreFilter) StoredPage {
	keys := make([]string, 0, len(filters))
	for _, f := range filters {
		keys = append(keys, f.Key)
	}
	out := StoredPage{Lines: make([]StoredLine, 0, min(len(in.Lines), limit)), NextCursor: in.NextCursor, Shared: in.Shared}
	if len(out.NextCursor) > storedMaxCursor {
		out.NextCursor = ""
	}
	for _, l := range in.Lines {
		line := l.Line
		if len(line) > storedMaxLine {
			line = strings.ToValidUTF8(line[:storedMaxLine], "")
		}
		labels := map[string]string{}
		for k, v := range l.Labels {
			if slices.Contains(keys, k) {
				labels[k] = v
			}
		}
		out.Lines = append(out.Lines, StoredLine{Time: l.Time, Line: line, Labels: labels})
	}
	sort.SliceStable(out.Lines, func(i, j int) bool { return out.Lines[i].Time.After(out.Lines[j].Time) })
	if len(out.Lines) > limit {
		out.Lines = out.Lines[:limit]
	}
	return out
}

// storedService runs stored-log calls against whichever plugin declares a log store.
type storedService struct {
	plugins pluginRouteServer
	store   func() (plugincaps.Capability, bool)
	applier func() (plugincaps.Capability, bool)
	perms   permissionChecker
}

// permissionChecker is the slice of the RBAC service the key gate needs.
type permissionChecker interface {
	HasPermission(ctx context.Context, userID, envID string, perm rbac.Permission) (bool, error)
}

// errKeyDenied is a requester without the key a capability route requires.
var errKeyDenied = errors.New("the requester lacks the capability route's key")

// requireRouteKeys checks, before any plugin is called, that the requester holds the key each
// named route of c requires in the environment: the host gates its own route on the plugin's
// real key, not only on logs.view. A route whose key Parse could not resolve is refused.
func (s *storedService) requireRouteKeys(ctx context.Context, req storedRequest, c plugincaps.Capability, routes ...string) error {
	if s.perms == nil {
		return errKeyDenied
	}
	for _, r := range routes {
		key := c.RoutePermissions[r]
		if key == "" {
			return fmt.Errorf("%w: %s has no resolved key", errKeyDenied, r)
		}
		ok, err := s.perms.HasPermission(ctx, req.user.ID, req.envID, rbac.Permission(key))
		if err != nil {
			return fmt.Errorf("checking %s: %w", key, err)
		}
		if !ok {
			return fmt.Errorf("%w: %s", errKeyDenied, key)
		}
	}
	return nil
}

// errNoLogStore is a stored-log call with no log store loaded.
var errNoLogStore = errors.New("no log store is loaded")

// errNoApplier is an apply with no Kubernetes applier loaded, or a store without a manifest route.
var errNoApplier = errors.New("no Kubernetes applier is loaded")

// query searches one environment's stored logs as the requester, bounded by storedTimeout.
func (s *storedService) query(ctx context.Context, req storedRequest, q StoredQuery) (StoredPage, error) {
	store, ok := s.store()
	if !ok {
		return StoredPage{}, errNoLogStore
	}
	if err := s.requireRouteKeys(ctx, req, store, "query"); err != nil {
		return StoredPage{}, err
	}
	body, err := json.Marshal(q)
	if err != nil {
		return StoredPage{}, fmt.Errorf("encoding the stored-log search: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, storedTimeout)
	defer cancel()
	var page StoredPage
	if err := callPlugin(ctx, s.plugins, store.Plugin, req.user, http.MethodPost, store.Routes["query"], req.envID, nil, body, &page); err != nil {
		return StoredPage{}, err
	}
	return normalizeStoredPage(page, q.Limit, store.Filters), nil
}

// labels lists the values of each declared filter label in one environment's stored logs.
func (s *storedService) labels(ctx context.Context, req storedRequest, q StoredQuery) (StoredLabels, error) {
	store, ok := s.store()
	if !ok {
		return StoredLabels{}, errNoLogStore
	}
	if err := s.requireRouteKeys(ctx, req, store, "labels"); err != nil {
		return StoredLabels{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, storedTimeout)
	defer cancel()
	query := url.Values{"start": {q.Start.Format(time.RFC3339Nano)}, "end": {q.End.Format(time.RFC3339Nano)}}
	var got StoredLabels
	if err := callPlugin(ctx, s.plugins, store.Plugin, req.user, http.MethodGet, store.Routes["labels"], req.envID, query, nil, &got); err != nil {
		return StoredLabels{}, err
	}
	out := StoredLabels{Labels: map[string][]string{}}
	for _, f := range store.Filters {
		values := got.Labels[f.Key]
		if len(values) > storedMaxLimit {
			values = values[:storedMaxLimit]
		}
		out.Labels[f.Key] = append([]string{}, values...)
	}
	return out, nil
}

// ShipperTarget is one cluster the applier offers for a pod-log shipper.
type ShipperTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// targets lists the clusters the requester may apply a shipper to, through the applier's own gate.
func (s *storedService) targets(ctx context.Context, req storedRequest) ([]ShipperTarget, error) {
	applier, ok := s.applier()
	if !ok {
		return nil, errNoApplier
	}
	if err := s.requireRouteKeys(ctx, req, applier, "targets"); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, storedTimeout)
	defer cancel()
	var raw []ShipperTarget
	if err := callPlugin(ctx, s.plugins, applier.Plugin, req.user, http.MethodGet, applier.Routes["targets"], req.envID, nil, nil, &raw); err != nil {
		return nil, err
	}
	out := make([]ShipperTarget, 0, len(raw))
	for _, t := range raw {
		if t.ID != "" {
			out = append(out, ShipperTarget{ID: t.ID, Name: t.Name})
		}
	}
	return out, nil
}

// shipperManifest is what a log store's manifest route answers: the manifest and the cluster
// the store recorded for this environment's shipper.
type shipperManifest struct {
	Manifest string `json:"manifest"`
	Target   string `json:"target"`
}

// apply fetches the store's pod-log shipper manifest and hands it to the applier, both as the
// requester. The manifest carries a push token, so it passes through the host and never the browser.
func (s *storedService) apply(ctx context.Context, req storedRequest) (string, error) {
	store, ok := s.store()
	if !ok {
		return "", errNoLogStore
	}
	applier, ok := s.applier()
	if !ok || store.Routes["manifest"] == "" {
		return "", errNoApplier
	}
	if err := s.requireRouteKeys(ctx, req, store, "manifest"); err != nil {
		return "", err
	}
	if err := s.requireRouteKeys(ctx, req, applier, "apply"); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*storedTimeout)
	defer cancel()
	var m shipperManifest
	if err := callPlugin(ctx, s.plugins, store.Plugin, req.user, http.MethodGet, store.Routes["manifest"], req.envID, nil, nil, &m); err != nil {
		return "", err
	}
	if strings.TrimSpace(m.Manifest) == "" || m.Target == "" {
		return "", fmt.Errorf("%s answered its manifest route without a manifest or a target", store.Plugin)
	}
	body, err := json.Marshal(map[string]string{"manifest": m.Manifest, "target": m.Target})
	if err != nil {
		return "", fmt.Errorf("encoding the apply request: %w", err)
	}
	if err := callPlugin(ctx, s.plugins, applier.Plugin, req.user, http.MethodPost, applier.Routes["apply"], req.envID, nil, body, nil); err != nil {
		return "", err
	}
	return m.Target, nil
}
