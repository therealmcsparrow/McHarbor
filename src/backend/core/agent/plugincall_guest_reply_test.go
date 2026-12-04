// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"errors"
	"strings"
	"testing"
)

// TestGuestReplyKeepsTheRefusalBesideTheError: a plugin branches on the reply's errorCode
// (pool_unknown), so a refused guest command must not lose its reply to the error.
func TestGuestReplyKeepsTheRefusalBesideTheError(t *testing.T) {
	refused := errors.New("agent failed vm_define: no registered pool")
	data, err := guestReply(&VMPayload{Error: "no registered pool", ErrorCode: "pool_unknown"}, refused)
	if !errors.Is(err, refused) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(string(data), `"errorCode":"pool_unknown"`) {
		t.Fatalf("the refusal's reply was dropped: %s", data)
	}

	transport := errors.New("agent offline")
	data, err = guestReply[CTPayload](nil, transport)
	if data != nil || !errors.Is(err, transport) {
		t.Fatalf("a failure with no reply = %s, %v", data, err)
	}
}
