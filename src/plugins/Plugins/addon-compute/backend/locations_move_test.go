// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"reflect"
	"testing"
)

func TestLocationMovesListsOnlyChangedRoots(t *testing.T) {
	current := RootsConfig{VMRoot: "/var/lib/mcharbor/compute/vm", CTRoot: "/var/lib/mcharbor/compute/ct", ImageRoot: "/var/lib/mcharbor/compute/images"}

	cases := []struct {
		name   string
		in     Locations
		global Locations
		want   []LocationMove
	}{
		{
			name: "one field set on the host moves that root only",
			in:   Locations{VMPath: "/mnt/big/vm"},
			want: []LocationMove{{Kind: "vm", From: current.VMRoot, To: "/mnt/big/vm"}},
		},
		{
			name:   "an empty field inherits the global row",
			in:     Locations{},
			global: Locations{ImagePath: "/srv/images"},
			want:   []LocationMove{{Kind: "image", From: current.ImageRoot, To: "/srv/images"}},
		},
		{
			name:   "the host override wins over the global row",
			in:     Locations{DiskPath: "/mnt/ct"},
			global: Locations{DiskPath: "/srv/ct"},
			want:   []LocationMove{{Kind: "ct", From: current.CTRoot, To: "/mnt/ct"}},
		},
		{
			name: "an empty field with no global row keeps what is in force",
			in:   Locations{},
			want: []LocationMove{},
		},
		{
			name: "the same path is not a move",
			in:   Locations{VMPath: current.VMRoot},
			want: []LocationMove{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := locationMoves(current, targetRoots(tc.in, tc.global, current))
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestLocationMovesSkipsARootTheHostDoesNotReport(t *testing.T) {
	got := locationMoves(RootsConfig{VMRoot: ""}, RootsConfig{VMRoot: "/mnt/vm"})
	if len(got) != 0 {
		t.Errorf("a root with no current path has nothing to move from, got %+v", got)
	}
}
