// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// dataRootNoSpaceCode is the server code of a plan whose ticked set does not fit the target.
const dataRootNoSpaceCode = "err.data_root.no_space"

var dataRootPlanColumns = []Column{
	{Header: "Name", Path: "name"}, {Header: "Kind", Path: "kind"},
	{Header: "Size", Path: "bytes", Format: byteSize}, {Header: "Downtime", Path: "downtimeSeconds", Format: seconds},
	{Header: "Mode", Path: "mode"}, {Header: "Label", Path: "labelText"},
	{Header: "Movable", Path: "movable"}, {Header: "Reason", Path: "notMovable"}, {Header: "Warnings", Path: "warningText"},
}

var dataRootMoveColumns = []Column{
	{Header: "Move", Path: "id"}, {Header: "State", Path: "state"}, {Header: "From", Path: "fromRoot"},
	{Header: "To", Path: "toRoot"}, {Header: "Items", Path: "itemCount"}, {Header: "Created", Path: "createdAt"},
}

var dataRootMoveItemColumns = []Column{
	{Header: "Item", Path: "id"}, {Header: "Name", Path: "name"}, {Header: "Kind", Path: "kind"},
	{Header: "Phase", Path: "phase"}, {Header: "Countdown", Path: "countdown"},
	{Header: "Delegate", Path: "delegateText"}, {Header: "Error", Path: "errorCode"}, {Header: "Message", Path: "errorMessage"},
}

func numberOf(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	}
	return 0, false
}

func byteSize(v any) string {
	f, ok := numberOf(v)
	if !ok {
		return render(v)
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d B", int64(f))
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}

func seconds(v any) string {
	f, ok := numberOf(v)
	if !ok || f == 0 {
		return render(v)
	}
	return (time.Duration(f) * time.Second).String()
}

// parseMoveItems reads repeated kind:ref selections; the ref may itself contain colons.
func parseMoveItems(raw []string) ([]map[string]string, error) {
	items := make([]map[string]string, 0, len(raw))
	for _, s := range raw {
		kind, ref, found := strings.Cut(s, ":")
		if !found || kind == "" || ref == "" {
			return nil, usageError("--item %q must be kind:ref, for example stack:web", s)
		}
		items = append(items, map[string]string{"kind": kind, "ref": ref})
	}
	return items, nil
}

// annotatePlan flattens each workload's warnings into one cell.
func annotatePlan(plan any) []map[string]any {
	m, _ := plan.(map[string]any)
	rows := listItems(m["items"])
	for _, row := range rows {
		parts := []string{}
		list, _ := row["warnings"].([]any)
		for _, w := range list {
			c, _ := w.(map[string]any)
			code, _ := c["code"].(string)
			if detail, _ := c["detail"].(string); detail != "" {
				code = detail
			}
			parts = append(parts, code)
		}
		row["warningText"] = strings.Join(parts, "; ")
		if d, _ := row["delegate"].(bool); d {
			row["mode"] = "delegate"
		}
		row["labelText"] = labelOf(row)
	}
	for _, u := range listItems(m["unavailable"]) {
		kind, _ := u["kind"].(string)
		u["name"], u["mode"], u["movable"], u["notMovable"] = strings.TrimPrefix(kind, "plugin:"), "unavailable", false, u["reason"]
		u["labelText"] = labelOf(u)
		rows = append(rows, u)
	}
	return rows
}

// labelOf names a plugin workload's kind the way its plugin declares it, as namespace:key; the CLI
// does not translate, so the plugin slug in the kind plus this key is what an operator can search for.
func labelOf(row map[string]any) string {
	ns, _ := row["labelNs"].(string)
	key, _ := row["labelKey"].(string)
	if ns == "" || key == "" {
		return ""
	}
	return ns + ":" + key
}

// delegateText flattens a delegate plugin's last reported status into one cell.
func delegateText(item map[string]any) string {
	d, _ := item["delegate"].(map[string]any)
	if d == nil {
		return ""
	}
	state, _ := d["state"].(string)
	text := state
	if n, ok := numberOf(d["progress"]); ok && n > 0 {
		text += fmt.Sprintf(" %d%%", int(n))
	}
	if msg, _ := d["message"].(string); msg != "" {
		text += ": " + msg
	}
	return text
}

// countdown reads the nearest future deadline of an item as a remaining duration.
func countdown(item map[string]any, now time.Time) string {
	for _, key := range []string{"healthUntil", "deleteAfter"} {
		s, _ := item[key].(string)
		if s == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, s)
		if err != nil {
			continue
		}
		left := t.Sub(now).Round(time.Minute)
		if left <= 0 {
			return key + " due"
		}
		return strings.TrimSuffix(strings.TrimSuffix(left.String(), "0s"), "m") + "m left"
	}
	return ""
}

// sudoRequiredCode is the server code of a route that needs a step-up window the caller does not hold.
const sudoRequiredCode = "err.auth.sudo_required"

// explainStepUp rewrites the server's bare step-up refusal into what the operator can do about it. A
// current server parks an API key's call for approval instead, so the refusal means a server that
// predates that, or one without the approvals module.
func explainStepUp(err error, what string) error {
	var e *Error
	if !errors.As(err, &e) || e.ServerCode != sudoRequiredCode {
		return err
	}
	e.Message = what + " needs a step-up window (a fresh password or one-time code) for data_root.move, which an API key cannot " +
		"hold, and this server did not park the request for approval (it predates that, or approvals are not available); do it " +
		"in the web interface under Environments, Data root, then follow it here with `env data-root move status`"
	return e
}

// addApprovalWaitFlags adds --no-wait and --wait-for to a command whose call the server may park for approval.
func addApprovalWaitFlags(c *cobra.Command, noWait *bool, wait *time.Duration) {
	c.Flags().BoolVar(noWait, "no-wait", false, "when the server parks the request for approval, print the approval id and exit instead of waiting")
	c.Flags().DurationVar(wait, "wait-for", 0, "how long to wait for an approval before giving up (default: until the request expires; the request stays open)")
}

// envDataRootMoveCommand is `mcharbor env data-root move`: plan a move, start it, follow it, keep an old
// copy or delete one early. Starting and deleting early need a step-up window; the commands send the
// request and explain the server's refusal when the caller holds none.
func envDataRootMoveCommand(g *globals) *cobra.Command {
	mv := &cobra.Command{
		Use:   "move",
		Short: "Plan, start and follow moving an environment's workload data to another data root",
		Long: "Planning, starting and reading need data_root.move and environments.manage granted globally; keeping a\n" +
			"copy or deleting one early needs data_root.move. Starting a move and deleting a copy early also need a\n" +
			"live step-up window, which an API key cannot hold: the server parks such a call for approval instead. An\n" +
			"operator holding data_root.move approves it in the web interface after stepping up, and the command then\n" +
			"runs it once (the key needs approvals.run for that). --no-wait prints the approval id and exits.",
	}

	var items []string
	plan := &cobra.Command{
		Use: "plan <env-id> <to-root>", Short: "Show what moving to <to-root> would do, without changing anything", Args: cobra.ExactArgs(2),
		Long:    "Exits 1 when the ticked workloads do not fit the target (the plan is still printed). Without --item every movable workload is planned.",
		Example: "  mcharbor env data-root move plan k3x9 /srv/mcharbor --item stack:web --item container:db",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			sel, err := parseMoveItems(items)
			if err != nil {
				return err
			}
			body := map[string]any{"toRoot": args[1]}
			if len(sel) > 0 {
				body["items"] = sel
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			a, err := g.api()
			if err != nil {
				return err
			}
			ctx, cancel := g.ctx(cmd)
			defer cancel()
			resp, rerr := a.rawRequest(ctx, http.MethodPost, "/api/data-root/"+id+"/move-plan", nil, payload)
			var raw []byte
			if rerr == nil {
				raw, rerr = io.ReadAll(resp.Body)
				warnErr(resp.Body.Close())
				resp.Body = io.NopCloser(bytes.NewReader(raw))
			}
			var env envelope
			noSpace := rerr == nil && resp.StatusCode == http.StatusConflict && json.Unmarshal(raw, &env) == nil && env.Code == dataRootNoSpaceCode
			data, err := a.do("datarootMovePlan", resp, rerr)
			if noSpace {
				data = env.Data
			} else if err != nil {
				return err
			}
			v, err := decodeAny(data)
			if err != nil {
				return err
			}
			if p.format == "json" || p.format == "yaml" {
				if err := p.Object(v, nil); err != nil {
					return err
				}
			} else if err := p.List(annotatePlan(v), dataRootPlanColumns); err != nil {
				return err
			}
			if noSpace {
				return &Error{Code: ExitFailure, Operation: "datarootMovePlan", Status: resp.StatusCode, ServerCode: env.Code, Message: firstNonEmpty(env.Error, "not enough free space on the target")}
			}
			return nil
		},
	}
	plan.Flags().StringArrayVar(&items, "item", nil, "limit the plan to one workload, as kind:ref (repeatable)")

	status := &cobra.Command{
		Use: "status <env-id> [move-id]", Short: "List an environment's moves, or show one with each item's phase and countdown", Args: cobra.RangeArgs(1, 2),
		Example: "  mcharbor env data-root move status k3x9\n  mcharbor env data-root move status k3x9 c1a2b3",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			if len(args) == 2 {
				v, err := g.fetch(cmd, "datarootGetMove", func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawGet(ctx, "/api/data-root/"+id+"/moves/"+url.PathEscape(args[1]), nil, map[string]string{"Accept": jsonContent})
				})
				if err != nil {
					return err
				}
				if p.format == "json" || p.format == "yaml" {
					return p.Object(v, nil)
				}
				if err := p.Object(v, dataRootMoveColumns[:4]); err != nil {
					return err
				}
				m, _ := v.(map[string]any)
				rows := listItems(m["items"])
				for _, row := range rows {
					row["countdown"] = countdown(row, time.Now())
					row["delegateText"] = delegateText(row)
				}
				return p.List(rows, dataRootMoveItemColumns)
			}
			page, perPage := "", ""
			if cmd.Flags().Changed("page") {
				page = strconv.Itoa(mustInt(cmd, "page"))
			}
			if cmd.Flags().Changed("per-page") {
				perPage = strconv.Itoa(mustInt(cmd, "per-page"))
			}
			q := url.Values{}
			if page != "" {
				q.Set("page", page)
			}
			if perPage != "" {
				q.Set("per_page", perPage)
			}
			a, err := g.api()
			if err != nil {
				return err
			}
			ctx, cancel := g.ctx(cmd)
			defer cancel()
			resp, rerr := a.rawGet(ctx, "/api/data-root/"+id+"/moves", q, map[string]string{"Accept": jsonContent})
			total := ""
			if rerr == nil {
				total = resp.Header.Get("X-Total-Count")
			}
			data, err := a.do("datarootListMoves", resp, rerr)
			if err != nil {
				return err
			}
			v, err := decodeAny(data)
			if err != nil {
				return err
			}
			rows := listItems(v)
			for _, row := range rows {
				row["itemCount"] = len(listItems(row["items"]))
			}
			if err := p.List(rows, dataRootMoveColumns); err != nil {
				return err
			}
			if total != "" && p.format == "table" {
				emitf(g.stderr, "%d of %s moves\n", len(rows), total)
			}
			return nil
		},
	}
	status.Flags().Int("page", 1, "page of the move list")
	status.Flags().Int("per-page", 25, "moves per page, at most 1000")

	keep := &cobra.Command{
		Use: "keep <env-id> <move-id> <item-id>", Short: "Keep an old copy instead of letting it be deleted after the grace period", Args: cobra.ExactArgs(3),
		Long: "Only cancels a scheduled delete: the copy stays on disk and in Storage cleanup, so it is a reversible change and asks nothing.",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			return g.runAction(cmd, "datarootKeepItem", Reversible, "keep", args[2], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/data-root/"+id+"/moves/"+url.PathEscape(args[1])+"/items/"+url.PathEscape(args[2])+"/keep", nil, nil)
			})
		},
	}

	mv.AddCommand(plan, status, keep, moveStartCommand(g), moveDeleteNowCommand(g))
	return mv
}

// moveStartCommand is `move start`: re-plans the ticked items and starts the move. Disruptive because
// every ticked workload is stopped while its data copies.
func moveStartCommand(g *globals) *cobra.Command {
	var items []string
	var grace int
	var noWait bool
	var wait time.Duration
	c := &cobra.Command{
		Use: "start <env-id> <to-root>", Short: "Start moving the environment's workload data to <to-root>", Args: cobra.ExactArgs(2),
		Long: "Re-plans the ticked workloads exactly as plan does, commits <to-root> as the data root at once, then moves\n" +
			"each workload in turn: stop, copy, verify, repoint, start and a 30-minute health window. A failing workload\n" +
			"is rolled back and the move continues. Without --item every movable workload moves. --grace-hours (0 to 720)\n" +
			"overrides the environment's grace period for this move. Disruptive: asks on a terminal, --yes skips the prompt.\n" +
			"From an API key the server parks the start for approval: the command prints the approval id, waits for an\n" +
			"operator to approve it after stepping up, then runs it once. --no-wait exits after printing the id; continue\n" +
			"later with `mcharbor approvals execute <id> --wait`. Read the result with move status.",
		Example: "  mcharbor env data-root move start k3x9 /srv/mcharbor --item stack:web --grace-hours 48 --yes\n" +
			"  mcharbor env data-root move start k3x9 /srv/mcharbor --yes --no-wait",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			sel, err := parseMoveItems(items)
			if err != nil {
				return err
			}
			body := map[string]any{"toRoot": args[1]}
			if len(sel) > 0 {
				body["items"] = sel
			}
			if cmd.Flags().Changed("grace-hours") {
				if grace < 0 || grace > 720 {
					return usageError("--grace-hours must be 0 to 720, not %d", grace)
				}
				body["graceHours"] = grace
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			if err := g.confirm(Disruptive, "move the workload data of "+id+" to", args[1]); err != nil {
				return err
			}
			v, err := g.fetch(cmd, "datarootStartMove", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/data-root/"+id+"/moves", nil, payload)
			})
			if err != nil {
				return explainStepUp(err, "starting a move")
			}
			if parkedApprovalID(v) != "" {
				if v, err = g.followParked(cmd, p, v, noWait, wait); err != nil || v == nil {
					return err
				}
			}
			if p.format == "table" {
				moveID := render(lookup(v, "id"))
				p.Message("move %s started; follow it with: mcharbor env data-root move status %s %s", moveID, id, moveID)
				return nil
			}
			return p.Object(v, nil)
		},
	}
	c.Flags().StringArrayVar(&items, "item", nil, "limit the move to one workload, as kind:ref (repeatable)")
	c.Flags().IntVar(&grace, "grace-hours", 0, "hours the old copy is kept before it is deleted, 0 to 720 (default: the environment's)")
	addApprovalWaitFlags(c, &noWait, &wait)
	return c
}

// moveDeleteNowCommand is `move delete-now`: deletes an old copy before its grace period ends.
func moveDeleteNowCommand(g *globals) *cobra.Command {
	var noWait bool
	var wait time.Duration
	c := &cobra.Command{
		Use: "delete-now <env-id> <move-id> <item-id>", Short: "Delete an old copy now instead of after the grace period", Args: cobra.ExactArgs(3),
		Long: "Skips the rest of the grace period, or deletes a kept copy or one a failed item still holds. The delete gates\n" +
			"(manifest, committed paths, nothing binding the old copy, a fresh backup when the workload has a plan) run in the\n" +
			"background and a failing gate keeps the copy: read the item's phase with move status. Irreversible: the files go.\n" +
			"Pass --confirm <item-id> when not at a terminal. From an API key the server parks the delete for approval, as\n" +
			"move start does: the command waits for the approval and then runs it once, or exits at once with --no-wait.",
		Example: "  mcharbor env data-root move delete-now k3x9 c1a2b3 i7d8e9 --confirm i7d8e9",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			if err := g.confirm(Irreversible, "delete the old copy", args[2]); err != nil {
				return err
			}
			v, err := g.fetch(cmd, "datarootDeleteItemNow", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/data-root/"+id+"/moves/"+url.PathEscape(args[1])+"/items/"+url.PathEscape(args[2])+"/delete-now", nil, nil)
			})
			if err != nil {
				return explainStepUp(err, "deleting an old copy")
			}
			if parkedApprovalID(v) != "" {
				if v, err = g.followParked(cmd, p, v, noWait, wait); err != nil || v == nil {
					return err
				}
			}
			if p.format == "table" {
				p.Message("%s: delete started; follow it with: mcharbor env data-root move status %s %s", args[2], id, args[1])
				return nil
			}
			return p.Object(v, nil)
		},
	}
	addApprovalWaitFlags(c, &noWait, &wait)
	return c
}

func mustInt(cmd *cobra.Command, name string) int {
	n, err := cmd.Flags().GetInt(name)
	if err != nil {
		return 0
	}
	return n
}
