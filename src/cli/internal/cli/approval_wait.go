// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"
)

// approvalPollInterval is how often a parked call's approval is read while waiting; a variable so
// tests do not sleep.
var approvalPollInterval = 5 * time.Second

// fallbackApprovalWait bounds a wait whose request names no readable expiry.
const fallbackApprovalWait = time.Hour

// approvalRequiredReason is the data.reason of a call the server held or parked for approval.
const approvalRequiredReason = "approval_required"

// parkedApprovalID returns the approval id of a 202 that held or parked the call, or "".
func parkedApprovalID(v any) string {
	m, _ := v.(map[string]any)
	if m == nil {
		return ""
	}
	if reason, _ := m["reason"].(string); reason != approvalRequiredReason {
		return ""
	}
	id, _ := m["approvalId"].(string)
	return id
}

// waitForApproval reads approval id until someone decides it, then runs it once (executeApproval).
// A denial, expiry or withdrawal ends with exit 1 and nothing run; so does wait running out, which
// leaves the request open for `approvals execute --wait`. A zero wait lasts until the request expires,
// which an administrator sets (Approval settings), so the CLI never gives up before the server does.
func (g *globals) waitForApproval(cmd *cobra.Command, id string, wait time.Duration) (any, error) {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	var deadline time.Time
	if wait > 0 {
		deadline = time.Now().Add(wait)
	}
	for {
		v, err := g.fetch(cmd, "approvalsGet", func(ctx context.Context, a *API) (*http.Response, error) {
			return a.c.ApprovalsGet(ctx, id)
		})
		if err != nil {
			return nil, err
		}
		if deadline.IsZero() {
			deadline = time.Now().Add(fallbackApprovalWait)
			if exp, perr := time.Parse(time.RFC3339, lookupString(v, "expiresAt")); perr == nil {
				deadline = exp
			}
			wait = time.Until(deadline).Round(time.Second)
		}
		switch status := lookupString(v, "status"); status {
		case "approved":
			return g.executeApproval(cmd, id)
		case "pending":
		case "denied", "expired", "cancelled":
			return nil, &Error{Code: ExitFailure, Operation: "approvalsGet",
				Message: fmt.Sprintf("approval %s was %s; nothing ran", id, status)}
		default:
			return nil, &Error{Code: ExitFailure, Operation: "approvalsGet",
				Message: fmt.Sprintf("approval %s is %s: it already ran; read it with `mcharbor approvals get %s`", id, status, id)}
		}
		if !time.Now().Before(deadline) {
			return nil, &Error{Code: ExitFailure, Operation: "approvalsGet",
				Message: fmt.Sprintf("approval %s is still pending after %s; once it is approved, run it with `mcharbor approvals execute %s`", id, wait, id)}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(approvalPollInterval):
		}
	}
}

// executeApproval runs an approved request once and returns the data its replayed route answered
// with; a replay the route refused (a permission removed since, an expired replay) is an error
// carrying the route's own status and code.
func (g *globals) executeApproval(cmd *cobra.Command, id string) (any, error) {
	v, err := g.fetch(cmd, "approvalsExecute", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.c.ApprovalsExecute(ctx, id)
	})
	if err != nil {
		return nil, err
	}
	status, _ := numberOf(lookup(v, "resultStatus"))
	resp := lookup(v, "response")
	if int(status) >= 400 {
		return nil, &Error{Code: codeForStatus(int(status)), Operation: "approvalsExecute", Status: int(status),
			ServerCode: lookupString(resp, "code"),
			Message:    firstNonEmpty(lookupString(resp, "error"), fmt.Sprintf("the approved request ran and the server answered %d", int(status)))}
	}
	return lookup(resp, "data"), nil
}

// followParked handles a call the server parked for approval: it says why on stderr, then either
// stops there (noWait) with the approval as the command's output, or waits for the decision and
// returns what the one replay answered. A nil result with a nil error means the command is done.
func (g *globals) followParked(cmd *cobra.Command, p *Printer, parked any, noWait bool, wait time.Duration) (any, error) {
	id := parkedApprovalID(parked)
	scope := firstNonEmpty(lookupString(parked, "stepUpScope"), "this action")
	emitf(g.stderr, "held for approval %s: an API key cannot step up for %s, so an operator holding it must approve the request in the web interface (Security, Approvals) after stepping up\n", id, scope)
	if noWait {
		if p.format == "table" {
			p.Message("approval %s is pending; once approved, run it with: mcharbor approvals execute %s", id, id)
			return nil, nil
		}
		return nil, p.Object(parked, nil)
	}
	if wait > 0 {
		emitf(g.stderr, "waiting up to %s for the decision; Ctrl+C stops waiting and leaves the request open\n", wait)
	} else {
		emitf(g.stderr, "waiting until the request expires (%s); Ctrl+C stops waiting and leaves the request open\n", firstNonEmpty(lookupString(parked, "expiresAt"), "unknown"))
	}
	return g.waitForApproval(cmd, id, wait)
}
