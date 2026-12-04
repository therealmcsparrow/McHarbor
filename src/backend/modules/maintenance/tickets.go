// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package maintenance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	maintc "github.com/therealmcsparrow/mcharbor/core/contracts/maintenance"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/incident"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// TicketEmitter is the slice of the itsm service a change ticket needs.
type TicketEmitter interface {
	ChannelType(ctx context.Context, channelID string) (string, error)
	Supports(channelType string) bool
	Emit(ctx context.Context, channelID string, ev incident.Event) error
}

// Wire connects the flag to what it governs: the drain authorizer, change tickets on
// every ITSM channel that opens them through emitter, and each gate setter (alerts,
// auto-heal and updates install theirs), so none of those modules imports this one.
func Wire(svc *Service, database *sql.DB, emitter TicketEmitter, rbacSvc *rbac.Service, gates ...func(maintc.Gate)) {
	svc.SetDrainAuthorizer(NewRBACDrainAuthorizer(rbacSvc))
	for _, set := range gates {
		set(svc)
	}
	svc.SetTickets(NewITSMTickets(database, emitter))
}

// itsmTickets opens a change ticket on every enabled channel whose plugin can open
// tickets, and does nothing when there is none.
type itsmTickets struct {
	db      *sql.DB
	emitter TicketEmitter
}

// NewITSMTickets returns the change tickets a maintenance window opens and closes through emitter.
func NewITSMTickets(db *sql.DB, emitter TicketEmitter) ChangeTickets {
	return itsmTickets{db: db, emitter: emitter}
}

func (m itsmTickets) channels(ctx context.Context) ([]string, error) {
	rows, err := m.db.QueryContext(ctx, `SELECT id FROM notification_channels WHERE enabled = 1 LIMIT 200`)
	if err != nil {
		return nil, fmt.Errorf("listing channels: %w", err)
	}
	defer rows.Close() //nolint:errcheck // a close failure after a full read changes nothing
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning channel: %w", err)
		}
		t, err := m.emitter.ChannelType(ctx, id)
		if err == nil && m.emitter.Supports(t) {
			out = append(out, id)
		}
	}
	return out, rows.Err()
}

func (m itsmTickets) send(ctx context.Context, t Ticket, state incident.State) error {
	if m.emitter == nil {
		return nil
	}
	ids, err := m.channels(ctx)
	if err != nil {
		return err
	}
	title := "Maintenance: " + t.EnvironmentName
	message := t.Reason
	if message == "" {
		message = "Environment " + t.EnvironmentName + " is in maintenance."
	}
	ev := incident.Event{
		DedupKey: t.Key, State: state, Severity: incident.SeverityInfo, Title: title, Message: message,
		Source: "maintenance", AlertID: "maintenance", AlertName: "Maintenance mode",
		EnvironmentID: t.EnvironmentID, EnvironmentName: t.EnvironmentName,
		SubjectID: t.EnvironmentID, SubjectName: t.EnvironmentName,
		Labels: map[string]string{"actor": t.Actor}, OccurredAt: time.Now().UTC(),
	}
	var errs []error
	for _, id := range ids {
		if err := m.emitter.Emit(ctx, id, ev); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Open emits a firing change event to each ITSM channel.
func (m itsmTickets) Open(ctx context.Context, t Ticket) error {
	return m.send(ctx, t, incident.StateFiring)
}

// Close resolves the change event on each ITSM channel.
func (m itsmTickets) Close(ctx context.Context, t Ticket) error {
	return m.send(ctx, t, incident.StateResolved)
}
