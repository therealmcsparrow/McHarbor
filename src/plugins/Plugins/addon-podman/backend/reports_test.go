// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"net/http/httptest"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

type fakeRBAC struct {
	allow bool
	asked []string
}

func (f *fakeRBAC) HasPermission(user, env, perm string) (bool, error) {
	f.asked = append(f.asked, user+"|"+env+"|"+perm)
	return f.allow, nil
}

func facetRig(t *testing.T, lib *fakeLibpod, allow bool) (*reportProvider, *fakeRBAC) {
	t.Helper()
	srv := httptest.NewServer(lib)
	t.Cleanup(srv.Close)
	p := &PodmanPlugin{manifest: manifest, handler: &Handler{}, svc: &Service{eng: fixedResolver{srv: srv}}}
	rb := &fakeRBAC{allow: allow}
	return &reportProvider{plugin: p, rbac: rb}, rb
}

func TestInventoryFacetListsPodsForAPermittedCaller(t *testing.T) {
	rp, rb := facetRig(t, &fakeLibpod{}, true)
	res, err := rp.ContributeFacet(t.Context(), plugin.ReportFacetRequest{
		Facet: plugin.ReportFacetInventory, EnvironmentID: "e1", Environment: "lab", UserID: "u1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rb.asked) != 1 || rb.asked[0] != "u1|e1|podman.pods.view" {
		t.Fatalf("the caller's own grant was not checked: %v", rb.asked)
	}
	if len(res.Inventory) != 1 || res.Inventory[0].Kind != "pod" || res.Inventory[0].Platform != "podman" ||
		res.Inventory[0].Name != "web" || res.Inventory[0].Detail != "1/2 containers running" {
		t.Fatalf("rows: %+v", res.Inventory)
	}
	if len(res.Sources) != 1 || !res.Sources[0].OK {
		t.Fatalf("sources: %+v", res.Sources)
	}
}

func TestInventoryFacetGivesADeniedCallerNothing(t *testing.T) {
	lib := &fakeLibpod{}
	rp, _ := facetRig(t, lib, false)
	res, err := rp.ContributeFacet(t.Context(), plugin.ReportFacetRequest{
		Facet: plugin.ReportFacetInventory, EnvironmentID: "e1", UserID: "u1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Inventory) != 0 || res.Sources[0].OK {
		t.Fatalf("a denied caller saw %+v", res)
	}
	if len(lib.seen()) != 0 {
		t.Fatal("libpod was read for a denied caller")
	}
}

func TestInventoryFacetOnDockerIsANotOKSource(t *testing.T) {
	rp, _ := facetRig(t, &fakeLibpod{docker: true}, true)
	res, err := rp.ContributeFacet(t.Context(), plugin.ReportFacetRequest{
		Facet: plugin.ReportFacetInventory, EnvironmentID: "e1", UserID: "u1",
	})
	if err != nil || len(res.Inventory) != 0 || res.Sources[0].OK || res.Sources[0].Note != "not a Podman environment" {
		t.Fatalf("got %+v, %v", res, err)
	}
}
