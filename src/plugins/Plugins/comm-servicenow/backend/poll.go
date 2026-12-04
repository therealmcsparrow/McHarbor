// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

const (
	pollChunk   = 50
	alertFields = "sys_id,number,state,acknowledged,message_key,incident.number,sys_updated_on"
)

type snAlert struct {
	SysID          string `json:"sys_id"`
	Number         string `json:"number"`
	State          string `json:"state"`
	Acknowledged   string `json:"acknowledged"`
	MessageKey     string `json:"message_key"`
	IncidentNumber string `json:"incident.number"`
	UpdatedOn      string `json:"sys_updated_on"`
}

// Poll reads the refs in chunks of 50. An incident sys_id missing from the answer is reported as
// cancelled rather than failing the batch; an Event Management key with no alert yet is skipped,
// because the jsonv2 call is asynchronous and the alert may simply not exist yet.
func (c *Client) Poll(ctx context.Context, raw map[string]string, refs []incident.Ref) ([]incident.RemoteStatus, error) {
	cfg, err := parseConfig(raw)
	if err != nil {
		return nil, err
	}
	var ids, keys []string
	for _, r := range refs {
		if key, ok := strings.CutPrefix(r.ExternalID, eventRefPrefix); ok {
			if safeKey.MatchString(key) {
				keys = append(keys, key)
			}
		} else if safeID.MatchString(r.ExternalID) {
			ids = append(ids, r.ExternalID)
		}
	}
	var out []incident.RemoteStatus
	for len(ids) > 0 {
		n := min(pollChunk, len(ids))
		got, err := c.pollIncidents(ctx, cfg, ids[:n])
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
		ids = ids[n:]
	}
	for len(keys) > 0 {
		n := min(pollChunk, len(keys))
		got, err := c.pollAlerts(ctx, cfg, keys[:n])
		if err != nil {
			return nil, err
		}
		out = append(out, got...)
		keys = keys[n:]
	}
	return out, nil
}

func (c *Client) pollIncidents(ctx context.Context, cfg snConfig, ids []string) ([]incident.RemoteStatus, error) {
	v := url.Values{
		"sysparm_query": {"sys_idIN" + strings.Join(ids, ",")}, "sysparm_fields": {incidentFields},
		"sysparm_exclude_reference_link": {"true"}, "sysparm_limit": {"50"},
	}
	var res struct {
		Result []snIncident `json:"result"`
	}
	if err := c.doJSON(ctx, cfg, http.MethodGet, "/api/now/table/incident?"+v.Encode(), nil, &res); err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(res.Result))
	out := make([]incident.RemoteStatus, 0, len(ids))
	for _, i := range res.Result {
		seen[i.SysID] = true
		out = append(out, incident.RemoteStatus{
			Ref: c.ref(cfg, i), DedupKey: i.CorrelationID, State: mapState(i.State), Assignee: i.AssignedTo,
			Note: sanitize(i.CloseNotes), UpdatedAt: c.updatedAt(i.UpdatedOn),
		})
	}
	for _, id := range ids {
		if !seen[id] {
			out = append(out, incident.RemoteStatus{
				Ref: c.ref(cfg, snIncident{SysID: id}), State: incident.RemoteCancelled, Note: "deleted in ServiceNow", UpdatedAt: c.now().UTC(),
			})
		}
	}
	return out, nil
}

func (c *Client) pollAlerts(ctx context.Context, cfg snConfig, keys []string) ([]incident.RemoteStatus, error) {
	v := url.Values{
		"sysparm_query": {"message_keyIN" + strings.Join(keys, ",") + "^ORDERBYDESCsys_updated_on"}, "sysparm_fields": {alertFields},
		"sysparm_exclude_reference_link": {"true"}, "sysparm_limit": {"50"},
	}
	var res struct {
		Result []snAlert `json:"result"`
	}
	if err := c.doJSON(ctx, cfg, http.MethodGet, "/api/now/table/em_alert?"+v.Encode(), nil, &res); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []incident.RemoteStatus
	for _, a := range res.Result {
		if seen[a.MessageKey] {
			continue
		}
		seen[a.MessageKey] = true
		number := a.IncidentNumber
		if number == "" {
			number = a.Number
		}
		out = append(out, incident.RemoteStatus{
			Ref:      incident.Ref{ExternalID: eventRefPrefix + a.MessageKey, Number: number, URL: cfg.BaseURL + "/now/sow/alert-list"},
			DedupKey: a.MessageKey, State: mapAlertState(a.State, a.Acknowledged), UpdatedAt: c.updatedAt(a.UpdatedOn),
		})
	}
	return out, nil
}
