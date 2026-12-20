// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/spf13/cobra"
)

// runStackDeploy runs a deploy action. A stack with a before-deploy hook answers 202 with the
// deploy's history id and runs it in the background, so by default the command follows that
// deploy until it ends and exits non-zero when it fails or is refused; --no-wait returns at once
// with the id. A stack without a hook answers 200 and nothing is followed.
func (g *globals) runStackDeploy(cmd *cobra.Command, op string, risk Risk, action, name string, noWait bool, call apiCall) error {
	p, err := g.printer()
	if err != nil {
		return err
	}
	if err := g.confirm(risk, action, name); err != nil {
		return err
	}
	v, err := g.fetch(cmd, op, call)
	if err != nil {
		return err
	}
	id := lookupString(v, "deployId")
	if id == "" || noWait {
		if p.format == "table" {
			if id != "" {
				p.Message("%s: %s started in the background (deploy %s); follow it with `stack hooks get` and the deploy history", name, action, id)
				return nil
			}
			p.Message("%s: %s", name, pastTense(action))
			return nil
		}
		if v == nil {
			v = map[string]any{"target": name, "action": action, "ok": true}
		}
		return p.Object(v, nil)
	}

	rec, err := g.followDeploy(cmd, name, id)
	if err != nil {
		return err
	}
	if p.format != "table" {
		if err := p.Object(rec, nil); err != nil {
			return err
		}
	} else {
		p.Message("%s: %s", name, pastTense(action))
	}
	return deployOutcome(name, rec)
}

// followDeploy polls the stack's deploy history until the deploy with id has ended.
func (g *globals) followDeploy(cmd *cobra.Command, name, id string) (map[string]any, error) {
	for {
		v, err := g.fetch(cmd, "stacksDeployHistory", func(ctx context.Context, a *API) (*http.Response, error) {
			return a.rawGet(ctx, "/api/stacks/"+url.PathEscape(name)+"/deploys", a.stackQuery(), map[string]string{"Accept": jsonContent})
		})
		if err != nil {
			return nil, err
		}
		for _, rec := range listItems(v) {
			if lookupString(rec, "id") != id {
				continue
			}
			switch lookupString(rec, "status") {
			case "succeeded", "failed", "refused", "cancelled":
				return rec, nil
			}
		}
		select {
		case <-cmd.Context().Done():
			return nil, &Error{Code: ExitTimeout, Message: fmt.Sprintf("stopped waiting for deploy %s; it keeps running on the server", id)}
		case <-time.After(pollInterval):
		}
	}
}

// deployOutcome turns an ended deploy into the command's result: nil for a deploy that
// succeeded, otherwise an error naming the hook workflow and run when a hook refused it.
func deployOutcome(name string, rec map[string]any) error {
	switch lookupString(rec, "status") {
	case "succeeded":
		return nil
	case "cancelled":
		return &Error{Code: ExitConflict, ServerCode: lookupString(rec, "errorCode"), Message: fmt.Sprintf(
			"the deploy of %s was cancelled: %s", name, firstNonEmpty(lookupString(rec, "errorDetail"), lookupString(rec, "errorCode")))}
	case "refused":
		return &Error{Code: ExitConflict, ServerCode: lookupString(rec, "errorCode"), Message: fmt.Sprintf(
			"the deploy of %s was refused: %s (workflow %q, run %s)", name, firstNonEmpty(lookupString(rec, "errorDetail"), lookupString(rec, "errorCode")),
			firstNonEmpty(lookupString(rec, "beforeWorkflowName"), lookupString(rec, "beforeWorkflowId")), lookupString(rec, "beforeRunId"))}
	default:
		return &Error{Code: ExitRemote, ServerCode: lookupString(rec, "errorCode"), Message: fmt.Sprintf(
			"the deploy of %s failed: %s", name, firstNonEmpty(lookupString(rec, "errorDetail"), lookupString(rec, "errorCode")))}
	}
}
