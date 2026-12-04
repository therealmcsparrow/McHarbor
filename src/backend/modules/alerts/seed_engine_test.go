// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/inapp"
)

// TestSeededCriticalRuleFiresThroughTheEngineOnAFullDisk runs the rules the boot seed wrote through the real
// host source and the engine: a 97% root must raise the critical rule in-app and leave the 5-minute warning
// rule still waiting out its window.
func TestSeededCriticalRuleFiresThroughTheEngineOnAFullDisk(t *testing.T) {
	db := openSeedDB(t)
	// No default channel, so delivery is the in-app path only and no dispatcher is needed.
	if _, err := db.Exec(`UPDATE communication_channels SET is_default = 0`); err != nil {
		t.Fatal(err)
	}
	svc := NewService(db)
	if err := svc.SeedDefaultRules(context.Background()); err != nil {
		t.Fatal(err)
	}
	rules, err := svc.ListEnabled(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	var sent []inapp.Record
	var tries atomic.Int32
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	e := &Engine{
		db: db, logger: logger, service: svc,
		notifier: &notifier{logger: logger, sendInApp: func(r inapp.Record) error {
			tries.Add(1)
			sent = append(sent, r)
			return nil
		}},
		states: newStateStore(db), history: newHistoryStore(db),
		cache: newStateCache(), lastRun: map[string]time.Time{},
		clock: func() time.Time { return now },
	}
	source := newHostSource(EngineDeps{
		DB:     db,
		HostFS: fakeHostFS{usage: HostFSUsage{Path: "/", Total: 100 << 30, Used: 97 << 30}},
	})

	for _, rule := range rules {
		if rule.ConditionKey != conditionHostFSPercent {
			continue
		}
		e.evaluateRule(context.Background(), rule, hostFSPercentDecl(), source, []environmentRef{{ID: "env1", Name: "Production"}})
	}
	if tries.Load() != 1 {
		t.Fatalf("in-app notifications = %d, want exactly the critical rule's one", tries.Load())
	}
	if n := countRows(t, db, `SELECT COUNT(*) FROM alert_states WHERE active = 1`); n != 2 {
		t.Fatalf("active states = %d, want 2 (critical firing, warning pending its window)", n)
	}
}
