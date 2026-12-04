// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package approvals

import (
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/pushmsg"
)

type recordingPush struct{ sent []pushmsg.Audience }

func (p *recordingPush) Notify(_ pushmsg.Notification, aud pushmsg.Audience) {
	p.sent = append(p.sent, aud)
}

// TestNotifyApproversWithoutPushSendsNothing guards the optional push contract:
// an install without push wired holds a request without panicking.
func TestNotifyApproversWithoutPushSendsNothing(t *testing.T) {
	(&Handler{}).notifyApprovers(&Request{ID: "r1"})
}

// TestNotifyApproversUsesTheWiredPush shows a held request reaches the push
// contract main passed in, addressed to the holders of approvals.decide.
func TestNotifyApproversUsesTheWiredPush(t *testing.T) {
	p := &recordingPush{}
	(&Handler{push: p}).notifyApprovers(&Request{ID: "r1"})
	if len(p.sent) != 1 || p.sent[0].Permission != PermApprovalsDecide {
		t.Fatalf("push calls = %+v, want one to approvals.decide", p.sent)
	}
}
