// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

type keysRBAC map[string]bool

func (k keysRBAC) HasPermission(_, _, perm string) (bool, error) { return k[perm], nil }
func (k keysRBAC) RegisterLabel(string, string, string)          {}
func (k keysRBAC) UnregisterLabel(string)                        {}

func TestExposureRowsCarryTheWAFModeAndBlockedCountsOnlyWithTheViewKey(t *testing.T) {
	g, _, _, id := wafRig(t)
	if code, _, raw := g.call("PUT", "/routes/"+id+"/waf?env=e1", map[string]any{"mode": "block", "confirm": true}, true); code != http.StatusOK {
		t.Fatalf("enable: %d %s", code, raw)
	}
	at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	for i, action := range []string{"blocked", "blocked", "detected"} {
		ev := WAFEvent{EnvironmentID: "e1", RouteID: id, RuleID: 949110, Action: action,
			At: at.Add(time.Duration(i) * time.Minute).Format(wafEventTimeLayout), key: action + string(rune('a'+i))}
		if err := g.h.svc.st.insertWAFEvent(context.Background(), ev); err != nil {
			t.Fatal(err)
		}
	}
	req := plugin.ReportFacetRequest{Facet: plugin.ReportFacetExposure, EnvironmentID: "e1", UserID: "u1",
		PeriodStart: at.Add(-time.Hour), PeriodEnd: at.Add(time.Hour)}
	via := func(keys keysRBAC) string {
		p := &IngressPlugin{svc: g.h.svc}
		p.host.RBAC = keys
		res, err := (&reportProvider{plugin: p}).ContributeFacet(context.Background(), req)
		if err != nil || len(res.Exposure) != 1 {
			t.Fatalf("facet: %+v %v", res, err)
		}
		return res.Exposure[0].Via
	}
	if got := via(keysRBAC{"ingress.view": true, "ingress.waf.view": true}); !strings.Contains(got, "WAF block, 2 blocked") {
		t.Fatalf("with ingress.waf.view: %q", got)
	}
	if got := via(keysRBAC{"ingress.view": true}); !strings.Contains(got, "WAF block") || strings.Contains(got, "blocked") {
		t.Fatalf("without ingress.waf.view the count must not show: %q", got)
	}
}
