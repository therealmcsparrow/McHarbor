// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package notify

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestSealedNotificationsWaitAndGoOutLate guards alerts raised while sealed: a background one waits for
// the flush, a person's own send is refused, and the queue stays bounded by dropping the oldest.
func TestSealedNotificationsWaitAndGoOutLate(t *testing.T) {
	db, enc := openDispatcherTestDB(t)
	insertCommunicationChannelWithConfig(t, db, enc, "mail-1", "Ops mail", "mailer", true, true, map[string]string{"host": "mail.invalid"})
	rec := &sendRecorder{}
	d := NewDispatcher(db, enc, nil, recorderSource{client: rec})
	master := enc.KeyMaterial()
	enc.Seal()
	ctx := context.Background()
	if _, err := d.SendChannel(ctx, ChannelRequest{ChannelID: "mail-1", Message: "by hand"}); !errors.Is(err, encryption.ErrVaultSealed) {
		t.Fatalf("a person's send while sealed = %v, want the sealed refusal", err)
	}
	for i := range maxDelayed + 3 {
		if _, err := d.SendChannel(ctx, ChannelRequest{ChannelID: "mail-1", Message: fmt.Sprint("alert ", i), DelayWhileSealed: true}); err != nil {
			t.Fatal(err)
		}
	}
	if waiting, dropped := Delayed.Len(); waiting != maxDelayed || dropped != 3 || len(rec.sent) != 0 {
		t.Fatalf("waiting %d, dropped %d, sent %d", waiting, dropped, len(rec.sent))
	}
	Delayed.Flush(ctx)
	if waiting, _ := Delayed.Len(); waiting != maxDelayed {
		t.Fatalf("a flush while still sealed kept %d of %d", waiting, maxDelayed)
	}
	if err := enc.InstallMaster(master); err != nil {
		t.Fatal(err)
	}
	Delayed.Flush(ctx)
	if waiting, _ := Delayed.Len(); waiting != 0 || len(rec.sent) != maxDelayed {
		t.Fatalf("after the unseal: waiting %d, sent %d", waiting, len(rec.sent))
	}
}
