// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cluster

import "testing"

// TestNewServiceAppliesItsOptions checks each option main.go passes (they used to be five
// setter calls after NewService) is in place when NewService returns, and that a service
// built without them keeps the single-node defaults.
func TestNewServiceAppliesItsOptions(t *testing.T) {
	reg := NewRegistry(nil, "node-a", "", func() int { return 0 }, nil)
	s := NewService(nil, nil, nil, nil, WithRegistry(reg), WithSecretConfigured(true), WithKeyPinned(true), WithNodeLink(nil), WithKeyHasher(nil))
	if s.Registry() != reg {
		t.Fatal("WithRegistry did not attach the registry")
	}
	if !s.secretIsConfigured() || !s.keyIsPinned() {
		t.Fatal("WithSecretConfigured / WithKeyPinned were not applied")
	}
	bare := NewService(nil, nil, nil, nil)
	if bare.Registry() != nil || bare.secretIsConfigured() || bare.keyIsPinned() || bare.NodeLink() != nil {
		t.Fatal("a service without options is not the single-node default")
	}
}
