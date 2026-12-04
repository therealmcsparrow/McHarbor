// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"math"
	"testing"
)

func fp(v float64) *float64 { return &v }

func TestValidateLocation(t *testing.T) {
	cases := []struct {
		name    string
		req     LocationRequest
		wantNil bool
		wantErr bool
	}{
		{"clear", LocationRequest{}, true, false},
		{"valid", LocationRequest{Latitude: fp(52.37), Longitude: fp(4.9), Label: " Amsterdam "}, false, false},
		{"edges", LocationRequest{Latitude: fp(-90), Longitude: fp(180)}, false, false},
		{"lat high", LocationRequest{Latitude: fp(90.01), Longitude: fp(0)}, false, true},
		{"lat low", LocationRequest{Latitude: fp(-91), Longitude: fp(0)}, false, true},
		{"lng high", LocationRequest{Latitude: fp(0), Longitude: fp(180.5)}, false, true},
		{"lng low", LocationRequest{Latitude: fp(0), Longitude: fp(-181)}, false, true},
		{"lat only", LocationRequest{Latitude: fp(10)}, false, true},
		{"lng only", LocationRequest{Longitude: fp(10)}, false, true},
		{"nan", LocationRequest{Latitude: fp(math.NaN()), Longitude: fp(0)}, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			loc, err := ValidateLocation(c.req)
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if !c.wantErr && (loc == nil) != c.wantNil {
				t.Fatalf("loc = %v, wantNil %v", loc, c.wantNil)
			}
		})
	}
	loc, err := ValidateLocation(LocationRequest{Latitude: fp(1), Longitude: fp(2), Label: "  X "})
	if err != nil {
		t.Fatal(err)
	}
	if loc.Label != "X" {
		t.Fatalf("label not trimmed: %q", loc.Label)
	}
}
