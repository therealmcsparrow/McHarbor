// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

var stored = struct {
	bytes   int64
	targets []lokiTarget
	sels    []string
}{}

func (f *fakeLoki) volume(_ context.Context, t lokiTarget, selector string, _, _ time.Time) (int64, error) {
	stored.targets, stored.sels = append(stored.targets, t), append(stored.sels, selector)
	return stored.bytes, nil
}

func facetRig(t *testing.T) (*rig, *reportProvider) {
	t.Helper()
	g := newRig(t)
	g.deployStore(t)
	stored.bytes, stored.targets, stored.sels = 3<<30, nil, nil
	p := &LokiPlugin{manifest: manifest, handler: &Handler{}}
	p.handler.attach(g.svc, nil, g.audit)
	return g, &reportProvider{plugin: p}
}

func capacityReq(user string) plugin.ReportFacetRequest {
	return plugin.ReportFacetRequest{Facet: plugin.ReportFacetCapacity, EnvironmentID: "enva", Environment: "lab", UserID: user}
}

func TestCapacityFacetReportsStoredBytesAndRetentionForAPermittedCaller(t *testing.T) {
	g, rp := facetRig(t)
	if code, out := g.call(t, http.MethodPut, "/api/loki/tenants/enva?env=enva", Tenant{RetentionDays: 14, IngestRateMB: 8}); code != http.StatusOK {
		t.Fatalf("retention: %d %v", code, out)
	}
	res, err := rp.ContributeFacet(t.Context(), capacityReq("u1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Capacity) != 1 || len(res.Sources) != 1 || !res.Sources[0].OK {
		t.Fatalf("result: %+v", res)
	}
	row := res.Capacity[0]
	if row.Platform != "loki" || row.Used != 3 || !row.HasUsed || row.Unit != "GiB" || !strings.Contains(row.Resource, "14 day") || row.Environment != "lab" {
		t.Fatalf("row: %+v", row)
	}
	if len(stored.targets) != 1 || stored.targets[0].Tenant != "enva" || !strings.Contains(stored.sels[0], "enva") {
		t.Fatalf("the read was not pinned to the environment: %v %v", stored.targets, stored.sels)
	}
}

func TestCapacityFacetGivesADeniedCallerNothingAndNeverReadsTheStore(t *testing.T) {
	g, rp := facetRig(t)
	g.perms.deny["enva/loki.view"] = true
	res, err := rp.ContributeFacet(t.Context(), capacityReq("u1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Capacity) != 0 || res.Sources[0].OK || res.Sources[0].Note != "not permitted" || len(stored.targets) != 0 {
		t.Fatalf("result: %+v, reads %d", res, len(stored.targets))
	}
}

func TestCapacityFacetSaysWhenNoStoreIsConfigured(t *testing.T) {
	g := newRig(t)
	p := &LokiPlugin{manifest: manifest, handler: &Handler{}}
	p.handler.attach(g.svc, nil, g.audit)
	res, err := (&reportProvider{plugin: p}).ContributeFacet(t.Context(), capacityReq("u1"))
	if err != nil || len(res.Capacity) != 0 || res.Sources[0].OK {
		t.Fatalf("result: %+v err %v", res, err)
	}
}

func TestVolumeSumsTheIndexAnswerAndRefusesAGarbledSample(t *testing.T) {
	var ok volumeAnswer
	if err := json.Unmarshal([]byte(`{"data":{"result":[{"value":[1,"100"]},{"value":[1,"23"]}]}}`), &ok); err != nil {
		t.Fatal(err)
	}
	if n, err := ok.total(); err != nil || n != 123 {
		t.Fatalf("total = %d, %v", n, err)
	}
	var bad volumeAnswer
	if err := json.Unmarshal([]byte(`{"data":{"result":[{"value":[1,"100"]},{"value":[1,"x"]}]}}`), &bad); err != nil {
		t.Fatal(err)
	}
	if _, err := bad.total(); err == nil {
		t.Fatal("a garbled sample produced a partial total")
	}
}
