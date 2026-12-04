// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/alertnotice"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
)

// TestDispatchPublishesEveryStateChange checks each dispatch publishes alert.state_changed
// on the engine's bus (it used to call a notifier set with SetAlertNotifier), and that an
// engine without a bus publishes nothing and does not fail.
func TestDispatchPublishesEveryStateChange(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	bus := hooks.NewBus()
	e := &Engine{
		logger:   logger,
		notifier: &notifier{logger: logger},
		history:  newHistoryStore(openAlertsTestDB(t)),
		bus:      bus,
	}
	var got []AlertNotice
	if _, err := hooks.Subscribe(bus, alertnotice.Event, func(_ context.Context, n AlertNotice) { got = append(got, n) }); err != nil {
		t.Fatal(err)
	}

	rule := Alert{ID: "a1", Name: "web down", Severity: "critical", SourceType: SourceContainer}
	obs := alerting.AlertObservation{SubjectID: "abc123", SubjectName: "web"}
	e.dispatch(context.Background(), rule, alerting.AlertConditionDecl{}, environmentRef{ID: "env-1", Name: "prod"},
		obs, alertState{}, EventStateFiring, time.Now())
	if err := bus.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 {
		t.Fatalf("the notifier saw %d notices, want 1", len(got))
	}
	n := got[0]
	if n.AlertID != "a1" || n.EnvironmentID != "env-1" || n.SubjectID != "abc123" || n.SourceType != SourceContainer || n.State != EventStateFiring {
		t.Fatalf("notice lost its routing fields: %+v", n)
	}
	if n.Title == "" || n.Severity != "critical" {
		t.Fatalf("notice title/severity = %q/%q", n.Title, n.Severity)
	}

	e.bus = nil
	e.dispatch(context.Background(), rule, alerting.AlertConditionDecl{}, environmentRef{ID: "env-1"}, obs, alertState{}, EventStateResolved, time.Now())
	if len(got) != 1 {
		t.Fatal("an engine without a bus delivered a notice")
	}
}
