// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

type jiraIssue struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Fields struct {
		Labels []string `json:"labels"`
		Status struct {
			StatusCategory struct {
				Key string `json:"key"`
			} `json:"statusCategory"`
		} `json:"status"`
		Resolution *struct {
			Name string `json:"name"`
		} `json:"resolution"`
		Assignee *struct {
			DisplayName string `json:"displayName"`
			Name        string `json:"name"`
		} `json:"assignee"`
	} `json:"fields"`
}

const issueFields = "status,labels,assignee,resolution"

func (c *Client) searchIssues(ctx context.Context, cfg jsmConfig, jql string, max int) ([]jiraIssue, error) {
	q := url.Values{"jql": {jql}, "fields": {issueFields}, "maxResults": {fmt.Sprint(max)}}
	var out struct {
		Issues []jiraIssue `json:"issues"`
	}
	if err := c.do(ctx, cfg, http.MethodGet, cfg.Site+searchPath(cfg)+"?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	return out.Issues, nil
}

// openRequest finds the live request for the event's token, by label or by summary so a failed
// label step cannot cause a duplicate, and creates one only when none exists.
func (c *Client) openRequest(ctx context.Context, cfg jsmConfig, ev incident.Event) (incident.Ref, error) {
	tok := token(ev.DedupKey)
	jql := fmt.Sprintf(`project = %s AND (labels = %s OR summary ~ %s) AND statusCategory != Done ORDER BY created DESC`,
		jqlQuote(cfg.ProjectKey), jqlQuote(tok), jqlQuote(`"`+tok+`"`))
	hits, err := c.searchIssues(ctx, cfg, jql, 1)
	if err != nil {
		return incident.Ref{}, err
	}
	if len(hits) == 1 {
		if !contains(hits[0].Fields.Labels, tok) {
			if err := c.addLabels(ctx, cfg, hits[0].Key, tok); err != nil {
				return incident.Ref{}, err
			}
		}
		return issueRef(cfg, hits[0].ID, hits[0].Key), nil
	}
	fields := map[string]any{
		"summary":     truncate(ev.Title, 230) + " [" + tok + "]",
		"description": describe(ev),
	}
	if cfg.SendPriority {
		fields["priority"] = map[string]string{"name": cfg.Severity[ev.Severity].Priority}
	}
	body := map[string]any{"serviceDeskId": cfg.ServiceDeskID, "requestTypeId": cfg.RequestTypeID, "requestFieldValues": fields}
	if cfg.OnBehalf != "" {
		body["raiseOnBehalfOf"] = cfg.OnBehalf
	}
	var out struct {
		IssueID  string `json:"issueId"`
		IssueKey string `json:"issueKey"`
	}
	if err := c.do(ctx, cfg, http.MethodPost, cfg.Site+"/rest/servicedeskapi/request", body, &out); err != nil {
		return incident.Ref{}, err
	}
	ref := issueRef(cfg, out.IssueID, out.IssueKey)
	if err := c.addLabels(ctx, cfg, out.IssueKey, tok); err != nil {
		return ref, fmt.Errorf("comm-jira-service-management: created %s but labelling failed: %w", out.IssueKey, err)
	}
	return ref, nil
}

func (c *Client) addLabels(ctx context.Context, cfg jsmConfig, key, tok string) error {
	body := map[string]any{"update": map[string]any{"labels": []map[string]string{{"add": "mcharbor"}, {"add": tok}}}}
	return c.do(ctx, cfg, http.MethodPut, cfg.Site+"/rest/api/2/issue/"+url.PathEscape(key), body, nil)
}

func (c *Client) commentRequest(ctx context.Context, cfg jsmConfig, key, text string) error {
	return c.do(ctx, cfg, http.MethodPost, cfg.Site+"/rest/servicedeskapi/request/"+url.PathEscape(key)+"/comment",
		map[string]any{"body": text, "public": false}, nil)
}

// resolveRequest applies the agent transition through the Jira platform API, because the
// servicedeskapi transitions are customer transitions; it retries once without the resolution
// when the transition screen does not carry that field.
func (c *Client) resolveRequest(ctx context.Context, cfg jsmConfig, key string) error {
	transitions, err := c.transitions(ctx, cfg, key)
	if err != nil {
		return err
	}
	path := transitionsPath(cfg, key)
	id, names := "", make([]string, 0, len(transitions))
	for _, t := range transitions {
		names = append(names, t.Name)
		if strings.EqualFold(t.Name, cfg.ResolveTransition) {
			id = t.ID
		}
	}
	if id == "" {
		return fmt.Errorf("%w: Jira has no transition %q from the current status of %s. Available: %s", incident.ErrOperatorMessage,
			sanitize(cfg.ResolveTransition), sanitize(key), sanitize(strings.Join(names, ", ")))
	}
	body := map[string]any{
		"transition": map[string]string{"id": id},
		"update":     map[string]any{"comment": []map[string]any{{"add": map[string]string{"body": recoveryNote}}}},
	}
	if cfg.ResolutionName != "" {
		body["fields"] = map[string]any{"resolution": map[string]string{"name": cfg.ResolutionName}}
	}
	err = c.do(ctx, cfg, http.MethodPost, path, body, nil)
	if err != nil && cfg.ResolutionName != "" && errors.Is(err, incident.ErrOperatorMessage) && strings.Contains(err.Error(), "resolution") {
		delete(body, "fields")
		return c.do(ctx, cfg, http.MethodPost, path, body, nil)
	}
	return err
}

// jiraTransition is one agent transition available from an issue's current status.
type jiraTransition struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	To   struct {
		Name string `json:"name"`
	} `json:"to"`
}

func transitionsPath(cfg jsmConfig, key string) string {
	return cfg.Site + "/rest/api/2/issue/" + url.PathEscape(key) + "/transitions"
}

// transitions lists the agent transitions of key through the Jira platform API.
func (c *Client) transitions(ctx context.Context, cfg jsmConfig, key string) ([]jiraTransition, error) {
	var tr struct {
		Transitions []jiraTransition `json:"transitions"`
	}
	if err := c.do(ctx, cfg, http.MethodGet, transitionsPath(cfg, key), nil, &tr); err != nil {
		return nil, err
	}
	return tr.Transitions, nil
}

func issueRef(cfg jsmConfig, id, key string) incident.Ref {
	return incident.Ref{ExternalID: id, Number: key, URL: cfg.Site + "/browse/" + key}
}
