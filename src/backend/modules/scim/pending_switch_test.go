// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scim

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestPendingNodeFindsBearerIssuedAfterAnotherNodeSwitched: node A switched to the ring and issued a
// bearer under the ring HMAC key; node B (same master, still pending_switch) loads the stored ring on
// the miss instead of refusing the bearer until its 30 s reload. A wrong bearer stays refused.
func TestPendingNodeFindsBearerIssuedAfterAnotherNodeSwitched(t *testing.T) {
	_, database, _ := newRingedSCIM(t, false)
	master := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{5}, 32))
	encA, err := encryption.New(t.TempDir(), master)
	if err != nil {
		t.Fatal(err)
	}
	var keys []encryption.WrappedKey
	for _, kind := range []encryption.KeyKind{encryption.KindData, encryption.KindHMAC} {
		kid, wrapped, raw, err := encA.WrapNewKey(kind)
		if err != nil {
			t.Fatal(err)
		}
		clear(raw)
		keys = append(keys, encryption.WrappedKey{Kid: kid, Kind: kind, Wrapped: wrapped, State: encryption.StateActive})
	}
	if err := encA.LoadRing(keys); err != nil {
		t.Fatal(err)
	}
	token := "scim_" + string(bytes.Repeat([]byte("b"), 40))
	ep, _, err := NewService(database, encA).CreateEndpoint(t.Context(), EndpointInput{Name: "idp", BaseURL: "http://127.0.0.1:1", AuthType: "bearer", BearerToken: token, Enabled: true}, "u-admin")
	if err != nil {
		t.Fatal(err)
	}

	encB, err := encryption.New(t.TempDir(), master)
	if err != nil {
		t.Fatal(err)
	}
	reloads := 0
	encB.SetReloader(func(context.Context) error {
		reloads++
		return encB.LoadRing(keys)
	})
	svcB := NewService(database, encB)
	if _, err := svcB.LookupByBearerToken(t.Context(), "scim_wrong"); !errors.Is(err, ErrEndpointNotFound) {
		t.Fatalf("a wrong bearer = %v; want ErrEndpointNotFound", err)
	}
	got, err := svcB.LookupByBearerToken(t.Context(), token)
	if err != nil || got == nil || got.ID != ep.ID {
		t.Fatalf("pending node lookup = %+v, %v; want the endpoint", got, err)
	}
	if reloads != 1 {
		t.Fatalf("ring reads %d, want 1", reloads)
	}
}
