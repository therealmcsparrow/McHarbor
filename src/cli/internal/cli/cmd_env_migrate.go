// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

var migrateStackColumns = []Column{
	{Header: "Stack", Path: "name"}, {Header: "Group", Path: "group"}, {Header: "Services", Path: "services"},
	{Header: "Size", Path: "bytes", Format: byteSize}, {Header: "Downtime", Path: "downtimeSeconds", Format: seconds},
	{Header: "Blocked", Path: "blocked"},
}

var migrateFindingColumns = []Column{
	{Header: "Finding", Path: "code"}, {Header: "Severity", Path: "severity"}, {Header: "Subject", Path: "subject"}, {Header: "Detail", Path: "detail"},
}

var migrateListColumns = []Column{
	{Header: "Migration", Path: "id"}, {Header: "Status", Path: "status"}, {Header: "From", Path: "plan.sourceName"},
	{Header: "To", Path: "plan.targetName"}, {Header: "Mode", Path: "mode"}, {Header: "Created", Path: "createdAt"},
}

var migrateItemColumns = []Column{
	{Header: "Item", Path: "id"}, {Header: "Kind", Path: "kind"}, {Header: "Ref", Path: "ref"}, {Header: "Status", Path: "status"},
	{Header: "Copied", Path: "bytesDone", Format: byteSize}, {Header: "Files", Path: "dstFiles"}, {Header: "Error", Path: "error"},
}

// migrateTerminal are the run statuses --wait stops at.
var migrateTerminal = map[string]bool{"done": true, "failed": true, "rolled_back": true, "cancelled": true, "paused": true}

// envMigrateCommand is `mcharbor env migrate`: plan, run, follow, roll back, cancel and commit a move
// of an environment's stacks, containers and data to another host in this McHarbor.
func envMigrateCommand(g *globals) *cobra.Command {
	mg := &cobra.Command{
		Use:   "migrate",
		Short: "Move an environment's stacks, containers and data to another host",
		Long: "plan is a dry run that changes nothing; start runs it stack by stack with verification and\n" +
			"automatic rollback; the source is untouched until commit. Every command needs\n" +
			"environments.migrate at both environments, and each item its own key (stacks.manage,\n" +
			"containers.manage, or secrets.manage and secrets.use at the target for a secret copy).\n" +
			"Retire the old environment afterwards with the environment merge in the web UI.",
	}
	mg.AddCommand(envMigratePlanCommand(g), envMigrateStartCommand(g), envMigrateStatusCommand(g),
		envMigrateSimpleCommand(g, "pause", "Pause a running migration after the stack group in flight", Reversible),
		envMigrateSimpleCommand(g, "resume", "Resume a paused migration", Reversible),
		envMigrateSimpleCommand(g, "cancel", "Cancel a migration and roll back everything it moved", Disruptive),
		envMigrateRollbackCommand(g), envMigrateCommitCommand(g))
	return mg
}

func envMigratePlanCommand(g *globals) *cobra.Command {
	var (
		to, mode                        string
		folders                         []string
		deep, noAutoRollback, skipProbe bool
	)
	c := &cobra.Command{
		Use: "plan <source-env-id> --to <target-env-id>", Short: "Plan a migration without changing anything", Args: cobra.ExactArgs(1),
		Long: "Prints the stacks with their measured size and estimated downtime, and every finding. Exits 1 when a\n" +
			"finding blocks the start. A host folder outside the data root is copied only when named with --folder.",
		Example: "  mcharbor env migrate plan k3x9 --to p7q2 --mode per-stack --folder /opt/app/config",
		RunE: func(cmd *cobra.Command, args []string) error {
			src, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			dst, err := maintenanceEnvArg(to)
			if err != nil {
				return usageError("--to must be the target environment's id")
			}
			body := map[string]any{"sourceEnv": src, "targetEnv": dst, "mode": strings.ReplaceAll(mode, "-", "_"),
				"folders": folders, "deepVerify": deep, "skipProbe": skipProbe}
			if mode != "per-stack" && mode != "window" {
				return usageError("--mode must be per-stack or window")
			}
			if noAutoRollback {
				body["autoRollback"] = false
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "envmigratePlan", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/envmigrate/plan", nil, payload)
			})
			if err != nil {
				return err
			}
			if p.format == "json" || p.format == "yaml" {
				return p.Object(v, nil)
			}
			m, _ := v.(map[string]any)
			plan, _ := m["plan"].(map[string]any)
			p.Message("migration %v: %v -> %v (%v)", m["id"], plan["sourceName"], plan["targetName"], m["mode"])
			if err := p.List(listItems(plan["stacks"]), migrateStackColumns); err != nil {
				return err
			}
			findings := listItems(plan["findings"])
			if len(findings) > 0 {
				if err := p.List(findings, migrateFindingColumns); err != nil {
					return err
				}
			}
			for _, f := range findings {
				if f["severity"] == "blocking" {
					return &Error{Code: ExitFailure, Operation: "envmigratePlan", Message: "the plan has blocking findings; fix them and plan again"}
				}
			}
			return nil
		},
	}
	c.Flags().StringVar(&to, "to", "", "target environment id (required)")
	c.Flags().StringVar(&mode, "mode", "per-stack", "per-stack (each stack down only for its own copy) or window (everything at once)")
	c.Flags().StringArrayVar(&folders, "folder", nil, "copy this host folder outside the data root (repeatable)")
	c.Flags().BoolVar(&deep, "deep-verify", false, "also compare a sha256 of every file (slow)")
	c.Flags().BoolVar(&noAutoRollback, "no-auto-rollback", false, "leave a failed stack stopped for inspection instead of rolling it back")
	c.Flags().BoolVar(&skipProbe, "skip-probe", false, "skip the 64 MiB throughput probe (no downtime estimate)")
	warnErr(c.MarkFlagRequired("to"))
	return c
}

func migrationPath(id string, rest ...string) string {
	p := "/api/envmigrate/" + url.PathEscape(id)
	for _, r := range rest {
		p += "/" + r
	}
	return p
}

func envMigrateStartCommand(g *globals) *cobra.Command {
	var wait bool
	c := &cobra.Command{
		Use: "start <migration-id>", Short: "Start a planned migration (stops each stack for its copy)", Args: cobra.ExactArgs(1),
		Long: "Each stack is stopped only for its own copy (per-stack mode) and rolled back by itself when a\n" +
			"check fails. --wait follows the progress stream until the run ends or pauses.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := g.runAction(cmd, "envmigrateStart", Disruptive, "start", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, migrationPath(args[0], "start"), nil, []byte("{}"))
			}); err != nil {
				return err
			}
			if !wait {
				return nil
			}
			return g.followMigration(cmd, args[0])
		},
	}
	c.Flags().BoolVar(&wait, "wait", false, "follow the progress stream until the run ends")
	return c
}

// followMigration prints the migration's progress events until its run status is terminal, then
// prints each item's final state.
func (g *globals) followMigration(cmd *cobra.Command, id string) error {
	a, err := g.api()
	if err != nil {
		return err
	}
	resp, err := a.rawGet(cmd.Context(), migrationPath(id, "events"), nil, map[string]string{"Accept": "text/event-stream"})
	if err != nil {
		return transportError("envmigrateEvents", err)
	}
	if resp.StatusCode >= 400 {
		body := make([]byte, 64*1024)
		n := valueOr(resp.Body.Read(body))
		warnErr(resp.Body.Close())
		return apiError("envmigrateEvents", resp, body[:n])
	}
	final := ""
	err = readSSE(resp.Body, func(ev sseEvent) bool {
		var e struct {
			ItemID           string `json:"itemId"`
			Phase            string `json:"phase"`
			Status           string `json:"status"`
			Message          string `json:"message"`
			BytesTransferred int64  `json:"bytesTransferred"`
		}
		if json.Unmarshal([]byte(ev.Data), &e) != nil {
			return true
		}
		if e.Phase == "run" {
			emitf(g.stderr, "run: %s %s\n", e.Status, e.Message)
			if migrateTerminal[e.Status] {
				final = e.Status
				return false
			}
			return true
		}
		line := fmt.Sprintf("%s: %s", e.ItemID, e.Phase)
		if e.BytesTransferred > 0 {
			line += " " + byteSize(float64(e.BytesTransferred))
		}
		if e.Message != "" {
			line += " " + e.Message
		}
		emitln(g.stderr, line)
		return true
	})
	warnErr(resp.Body.Close())
	if err != nil {
		return transportError("envmigrateEvents", err)
	}
	if err := g.showMigration(cmd, id); err != nil {
		return err
	}
	if final == "failed" || final == "rolled_back" {
		return &Error{Code: ExitFailure, Operation: "envmigrateStart", Message: "the migration ended " + final}
	}
	return nil
}

func (g *globals) showMigration(cmd *cobra.Command, id string) error {
	p, err := g.printer()
	if err != nil {
		return err
	}
	v, err := g.fetch(cmd, "envmigrateGet", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawGet(ctx, migrationPath(id), nil, map[string]string{"Accept": jsonContent})
	})
	if err != nil {
		return err
	}
	if p.format == "json" || p.format == "yaml" {
		return p.Object(v, nil)
	}
	if err := p.Object(v, migrateListColumns); err != nil {
		return err
	}
	m, _ := v.(map[string]any)
	return p.List(listItems(m["items"]), migrateItemColumns)
}

func envMigrateStatusCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "status [migration-id]", Short: "List migrations, or show one with each item's progress and verification", Args: cobra.RangeArgs(0, 1),
		Long: "Without an id, lists migrations; --env narrows the list to those touching one environment.",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				return g.showMigration(cmd, args[0])
			}
			return g.runList(cmd, "envmigrateList", func(ctx context.Context, a *API) (*http.Response, error) {
				q := url.Values{}
				if a.target.Env != "" {
					q.Set("env", a.target.Env)
				}
				return a.rawGet(ctx, "/api/envmigrate", q, map[string]string{"Accept": jsonContent})
			}, migrateListColumns)
		},
	}
}

func envMigrateSimpleCommand(g *globals, action, short string, risk Risk) *cobra.Command {
	op := "envmigrate" + strings.ToUpper(action[:1]) + action[1:]
	return &cobra.Command{
		Use: action + " <migration-id>", Short: short, Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, op, risk, action, args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, migrationPath(args[0], action), nil, []byte(`{"confirm":true}`))
			})
		},
	}
}

func envMigrateRollbackCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "rollback <migration-id> <item-id>", Short: "Roll one moved stack or container back to the source", Args: cobra.ExactArgs(2),
		Long: "Stops it on the target, points its record back at the source and starts it there. Refused once\n" +
			"the source containers were committed.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runAction(cmd, "envmigrateRollbackItem", Disruptive, "roll back", args[1], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, migrationPath(args[0], "items", url.PathEscape(args[1]), "rollback"), nil, []byte(`{"confirm":true}`))
			})
		},
	}
}

func envMigrateCommitCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "commit <migration-id> <containers|volumes>", Short: "Remove the source containers, then the source volumes", Args: cobra.ExactArgs(2),
		Long: "containers removes the stopped source containers of everything that moved (no rollback afterwards);\n" +
			"confirm with --confirm <migration-id>. volumes removes the source volumes and needs the source\n" +
			"environment's name, with --confirm <name> or typed at the prompt.",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, step := args[0], args[1]
			switch step {
			case "containers":
				return g.runAction(cmd, "envmigrateCommitContainers", Irreversible, "remove the source containers of", id, func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawRequest(ctx, http.MethodPost, migrationPath(id, "commit", "containers"), nil, []byte(`{"confirm":true}`))
				})
			case "volumes":
				v, err := g.fetch(cmd, "envmigrateGet", func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawGet(ctx, migrationPath(id), nil, map[string]string{"Accept": jsonContent})
				})
				if err != nil {
					return err
				}
				m, _ := v.(map[string]any)
				plan, _ := m["plan"].(map[string]any)
				name, _ := plan["sourceName"].(string)
				payload, err := json.Marshal(map[string]string{"confirmName": name})
				if err != nil {
					return err
				}
				return g.runAction(cmd, "envmigrateCommitVolumes", Irreversible, "remove the source volumes of", name, func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawRequest(ctx, http.MethodPost, migrationPath(id, "commit", "volumes"), nil, payload)
				})
			}
			return usageError("the step must be containers or volumes")
		},
	}
}
