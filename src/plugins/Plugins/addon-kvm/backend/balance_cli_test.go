// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

func balanceGroupCommand(t *testing.T, verb string) plugin.CLICommand {
	t.Helper()
	for _, cmd := range declaredCLI(t).commands {
		if strings.Join(cmd.Path, " ") == "balance group "+verb {
			return cmd
		}
	}
	t.Fatalf("no balance group %s command", verb)
	return plugin.CLICommand{}
}

func TestBalanceGroupCommandsReachTheGroupRoutes(t *testing.T) {
	routes := readManifestRoutes(t)
	for verb, key := range map[string]string{
		"create": "POST /api/vm-balancing/groups",
		"update": "PUT /api/vm-balancing/groups/{id}",
		"delete": "DELETE /api/vm-balancing/groups/{id}",
	} {
		cmd := balanceGroupCommand(t, verb)
		if got := strings.ToUpper(cmd.Method) + " " + cmd.Route; got != key {
			t.Errorf("balance group %s calls %s, want %s", verb, got, key)
		}
		if route, found := routes[key]; !found {
			t.Errorf("plugin.yaml does not declare %s", key)
		} else if route.requires != "compute.balance.manage" {
			t.Errorf("plugin.yaml gates %s with %q", key, route.requires)
		}
		if cmd.Needs != "compute.balance.manage" {
			t.Errorf("balance group %s needs %q", verb, cmd.Needs)
		}
	}
}

func TestBalanceGroupDeleteAsksForConfirmation(t *testing.T) {
	if got := balanceGroupCommand(t, "delete").Risk; got != plugin.RiskIrreversible {
		t.Fatalf("delete risk = %q, want irreversible so the CLI confirms", got)
	}
}

// Every body flag must name a field the input type really decodes, or the CLI would send a key
// the server silently drops.
func TestBalanceGroupFlagsNameRealInputFields(t *testing.T) {
	fields := map[string]bool{}
	rt := reflect.TypeOf(BalanceGroupInput{})
	for i := 0; i < rt.NumField(); i++ {
		fields[strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]] = true
	}
	for _, verb := range []string{"create", "update"} {
		seen := map[string]bool{}
		for _, flag := range balanceGroupCommand(t, verb).Flags {
			if !fields[flag.Field] {
				t.Errorf("%s: flag --%s sends %q, which BalanceGroupInput does not decode", verb, flag.Name, flag.Field)
			}
			seen[flag.Name] = true
		}
		for _, want := range []string{"mode", "host", "window", "default-pool", "pool", "bridge-map"} {
			if !seen[want] {
				t.Errorf("%s has no --%s", verb, want)
			}
		}
	}
}

func TestParseGroupSpecs(t *testing.T) {
	in := BalanceGroupInput{
		DefaultPoolSpec: "p0|dir|/srv/vms",
		PoolSpecs:       []string{"envA=p1", "envB=p2|zfs|tank/vms"},
		BridgeMapSpecs:  []string{"br0=vmbr0", "envB:br1=vmbr1"},
	}
	if err := parseGroupSpecs(&in); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(struct {
		D  *BalancePool
		H  map[string]BalancePool
		B  map[string]string
		HB map[string]map[string]string
	}{in.DefaultPool, in.HostPools, in.BridgeMap, in.HostBridgeMaps})
	want := `{"D":{"id":"p0","backend":"dir","target":"/srv/vms"},"H":{"envA":{"id":"p1","backend":"","target":""},` +
		`"envB":{"id":"p2","backend":"zfs","target":"tank/vms"}},"B":{"br0":"vmbr0"},"HB":{"envB":{"br1":"vmbr1"}}}`
	if string(body) != want {
		t.Fatalf("parsed %s\nwant   %s", body, want)
	}
	for _, bad := range []BalanceGroupInput{
		{PoolSpecs: []string{"no-equals"}},
		{PoolSpecs: []string{"env=a|b"}},
		{BridgeMapSpecs: []string{"br0"}},
		{DefaultPoolSpec: "a|b"},
	} {
		if err := parseGroupSpecs(&bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
