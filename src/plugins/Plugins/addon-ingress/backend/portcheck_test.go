// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import "testing"

func TestFindPortConflicts(t *testing.T) {
	got := FindPortConflicts([]publishedPort{
		{Container: "nginx", Port: 80},
		{Container: "traefik", Port: 443},
		{Container: "db", Port: 5432},
		{Container: "nginx", Port: 443},
		{Container: controllerContainer, Port: 80},
	})
	want := []PortHolder{{"nginx", 80}, {"nginx", 443}, {"traefik", 443}}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if len(FindPortConflicts([]publishedPort{{Container: "db", Port: 5432}})) != 0 {
		t.Fatal("unrelated port reported")
	}
}

func TestPortConflictErrorNamesTheHolder(t *testing.T) {
	err := &PortConflictError{Holders: []PortHolder{{"nginx", 80}}}
	if got := err.Error(); got != "ports 80/443 are already published by: nginx (port 80)" {
		t.Fatal(got)
	}
}
