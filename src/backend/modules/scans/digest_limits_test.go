// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"fmt"
	"testing"
	"time"
	"unicode/utf8"
)

func bigDigestContent() DigestContent {
	d := Digest{Name: "Big", SeverityFloor: "high", TopN: 100, IncludeNew: true, IncludeTotals: true, IncludeTopImages: true}
	c := DigestContent{
		Digest: d, Since: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Totals: map[string]int{"critical": 300, "high": 700},
		TotalCount: 1000, NewCount: 500, includeNew: true, includeTotal: true, includeTop: true,
	}
	for i := 0; i < digestNewListMax; i++ {
		c.New = append(c.New, DigestFinding{VulnID: fmt.Sprintf("CVE-2026-%04d", i), Package: "a-rather-long-package-name", Severity: "critical",
			FixedVersion: "1.2.3", Image: "registry.example.test/team/service-name", Environment: "production"})
	}
	for i := 0; i < 100; i++ {
		c.TopImages = append(c.TopImages, DigestImage{Image: fmt.Sprintf("registry.example.test/team/service-%03d", i), Environment: "production", Critical: 3, High: 4, Total: 7})
	}
	return c
}

func TestDigestBodyLimitFollowsTheChannelType(t *testing.T) {
	for typ, want := range map[string]int{"discord": 1900, "telegram": 3900, "smtp": 20000, "no-such-channel-type": digestMaxBody, "": digestMaxBody} {
		if got := digestBodyLimit(typ); got != want {
			t.Errorf("limit for %q = %d, want %d", typ, got, want)
		}
	}
	for typ, limit := range digestChannelLimits {
		if limit < digestMaxBody {
			t.Errorf("%s allows %d characters, below the default %d every chat channel already takes", typ, limit, digestMaxBody)
		}
	}
}

func TestDigestEachChannelGetsABodyCutToItsOwnType(t *testing.T) {
	f := newDigestFixture(t)
	for id, typ := range map[string]string{"dc": "discord", "tg": "telegram", "mail": "smtp", "odd": "something-new"} {
		if _, err := f.db.Exec(`INSERT INTO communication_channels (id, name, channel_type, created_at, updated_at) VALUES (?, ?, ?, 'x', 'x')`, id, id, typ); err != nil {
			t.Fatal(err)
		}
	}
	sender := &fakeSender{}
	r := f.runner(sender, nil)
	d := Digest{ID: "d1", Name: "Big", Channels: []string{"dc", "tg", "mail", "odd"}}
	if res := r.deliver(context.Background(), d, bigDigestContent()); res.Sent != 4 || len(res.Failed) != 0 {
		t.Fatalf("delivery = %+v", res)
	}
	lengths := map[string]int{}
	for _, req := range sender.sent {
		lengths[req.ChannelID] = utf8.RuneCountInString(req.Message)
	}
	for id, limit := range map[string]int{"dc": 1900, "tg": 3900, "mail": 20000, "odd": digestMaxBody} {
		if lengths[id] > limit {
			t.Errorf("%s got %d characters, over its %d cap", id, lengths[id], limit)
		}
	}
	if lengths["tg"] <= lengths["dc"] {
		t.Errorf("telegram takes more than discord and must get more of the digest: telegram %d, discord %d", lengths["tg"], lengths["dc"])
	}
	if lengths["mail"] <= lengths["tg"] {
		t.Errorf("e-mail takes more than telegram and must get more of the digest: mail %d, telegram %d", lengths["mail"], lengths["tg"])
	}
	if lengths["odd"] != lengths["dc"] {
		t.Errorf("an unknown type must take the default cap: got %d, want %d", lengths["odd"], lengths["dc"])
	}
}
