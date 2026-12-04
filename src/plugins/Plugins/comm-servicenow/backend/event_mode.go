// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
)

// eventRefPrefix marks a Ref that points at an Event Management message_key, because the jsonv2
// endpoint is asynchronous and returns no alert for Open to hand back.
const eventRefPrefix = "em:"

// sendEvent posts one Event Management record. Re-sending the same message_key binds to the
// existing alert, and severity 0 clears it, so event mode needs no dedup lookup.
func (c *Client) sendEvent(ctx context.Context, cfg snConfig, ev incident.Event, severity string) (incident.Ref, error) {
	info, err := json.Marshal(map[string]string{"environment": ev.EnvironmentName, "alert": ev.AlertName, "link": ev.Link})
	if err != nil {
		return incident.Ref{}, fmt.Errorf("encode additional_info: %w", err)
	}
	key := correlationKey(ev.DedupKey, eventKeyMax)
	rec := map[string]string{
		"source": cfg.EventSource, "node": ev.SubjectName, "type": ev.AlertName, "resource": ev.EnvironmentName,
		"metric_name": ev.AlertName, "severity": severity, "message_key": key,
		"description": ev.Title + "\n" + ev.Message, "additional_info": string(info),
	}
	body := map[string][]map[string]string{"records": {rec}}
	if err := c.doJSON(ctx, cfg, http.MethodPost, "/api/global/em/jsonv2", body, nil); err != nil {
		return incident.Ref{}, err
	}
	return incident.Ref{ExternalID: eventRefPrefix + key, URL: cfg.BaseURL + "/now/sow/alert-list"}, nil
}
