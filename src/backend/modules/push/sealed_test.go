// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package push

import (
	"context"
	"testing"
	"time"
)

// TestPushWaitsForTheUnseal guards a notification raised while sealed: it is delivered after the unseal
// instead of being consumed by a worker that cannot read any subscription.
func TestPushWaitsForTheUnseal(t *testing.T) {
	old := sealedPoll
	sealedPoll = 5 * time.Millisecond
	t.Cleanup(func() { sealedPoll = old })
	svc, _, fake := newTestService(t)
	if _, err := svc.Subscribe(context.Background(), "alice", validRequest("https://fcm.googleapis.com/fcm/send/alice-1")); err != nil {
		t.Fatal(err)
	}
	master := svc.enc.KeyMaterial()
	svc.enc.Seal()
	svc.Start(context.Background())
	t.Cleanup(svc.Stop)
	svc.Notify(Notification{Title: "disk full"}, Audience{})
	sent := func() int { fake.mu.Lock(); defer fake.mu.Unlock(); return len(fake.sent) }
	time.Sleep(50 * time.Millisecond)
	if sent() != 0 {
		t.Fatal("a sealed node sent a push")
	}
	if err := svc.enc.InstallMaster(master); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(5 * time.Second); sent() == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the push raised while sealed was lost")
		}
	}
}
