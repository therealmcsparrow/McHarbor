// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"
)

// maxDataRootGraceHours mirrors the server's bound so a bad value fails before any request.
const maxDataRootGraceHours = 720

var dataRootColumns = []Column{
	{Header: "Environment", Path: "environmentId"}, {Header: "Data root", Path: "dataRoot"},
	{Header: "Grace hours", Path: "graceHours"}, {Header: "Suggested", Path: "suggestedRoot"},
	{Header: "Applied", Path: "appliedRoot"}, {Header: "Supported", Path: "supported"},
	{Header: "Reason", Path: "reason"}, {Header: "Move running", Path: "moveRunning"},
	{Header: "Last error", Path: "lastErrorCode"},
}

var dataRootValidationColumns = []Column{
	{Header: "Resolved", Path: "resolved"}, {Header: "OK", Path: "ok"},
	{Header: "Filesystem", Path: "fsType"}, {Header: "Free bytes", Path: "freeBytes"},
	{Header: "Install kind", Path: "installKind"},
}

// dataRootChecks reads the errors or warnings list of a validation result as "code: detail" lines.
func dataRootChecks(v any, key string) []string {
	m, _ := v.(map[string]any)
	list, _ := m[key].([]any)
	lines := make([]string, 0, len(list))
	for _, item := range list {
		c, _ := item.(map[string]any)
		code, _ := c["code"].(string)
		detail, _ := c["detail"].(string)
		if detail != "" {
			code += ": " + detail
		}
		lines = append(lines, code)
	}
	return lines
}

// envDataRootCommand is `mcharbor env data-root`: read, check and set where an environment's
// host keeps its workload data. Reading needs environments.view; checking and setting need
// environments.manage granted globally.
func envDataRootCommand(g *globals) *cobra.Command {
	d := &cobra.Command{
		Use:   "data-root",
		Short: "Data root: the host folder new stacks, apps and containers keep their data under",
	}
	validate := func(cmd *cobra.Command, id, path string) (any, error) {
		payload, err := json.Marshal(map[string]any{"dataRoot": path})
		if err != nil {
			return nil, err
		}
		return g.fetch(cmd, "datarootValidate", func(ctx context.Context, a *API) (*http.Response, error) {
			return a.rawRequest(ctx, http.MethodPost, "/api/data-root/"+id+"/validate", nil, payload)
		})
	}

	get := &cobra.Command{
		Use: "get <env-id>", Short: "Show an environment's data root", Args: cobra.ExactArgs(1),
		Example: "  mcharbor env data-root get k3x9 -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			return g.runGet(cmd, "datarootGet", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/data-root/"+id, nil, map[string]string{"Accept": jsonContent})
			}, dataRootColumns)
		},
	}

	check := &cobra.Command{
		Use: "validate <env-id> <path>", Short: "Check a candidate data root on the environment's host without storing it", Args: cobra.ExactArgs(2),
		Example: "  mcharbor env data-root validate k3x9 /srv/mcharbor",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := validate(cmd, id, args[1])
			if err != nil {
				return err
			}
			if err := p.Object(v, dataRootValidationColumns); err != nil {
				return err
			}
			if p.format == "table" {
				for _, line := range dataRootChecks(v, "errors") {
					emitf(g.stdout, "error: %s\n", line)
				}
				for _, line := range dataRootChecks(v, "warnings") {
					emitf(g.stdout, "warning: %s\n", line)
				}
			}
			if len(dataRootChecks(v, "errors")) > 0 {
				return &Error{Code: ExitFailure, Message: "the path failed validation"}
			}
			return nil
		},
	}

	set := &cobra.Command{
		Use: "set <env-id> <path>", Short: "Set an environment's data root (an empty path clears it)", Args: cobra.ExactArgs(2),
		Long: "The path is validated on the host first. Failed checks stop the command; warnings are\n" +
			"printed and stop it too, until --acknowledge-warnings says you accept them. Existing\n" +
			"workloads keep their data where it is; --grace-hours bounds how long an old copy is kept.",
		Example: "  mcharbor env data-root set k3x9 /srv/mcharbor --grace-hours 48 --yes\n  mcharbor env data-root set k3x9 /srv/mcharbor --acknowledge-warnings --yes",
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := maintenanceEnvArg(args[0])
			if err != nil {
				return err
			}
			body := map[string]any{"dataRoot": args[1]}
			if cmd.Flags().Changed("grace-hours") {
				hours, err := cmd.Flags().GetInt("grace-hours")
				if err != nil {
					return err
				}
				if hours < 0 || hours > maxDataRootGraceHours {
					return usageError("--grace-hours must be between 0 and %d", maxDataRootGraceHours)
				}
				body["graceHours"] = hours
			}
			ack, err := cmd.Flags().GetBool("acknowledge-warnings")
			if err != nil {
				return err
			}
			if err := g.confirm(Disruptive, "set the data root of", id); err != nil {
				return err
			}
			var warnings []string
			if args[1] != "" {
				v, err := validate(cmd, id, args[1])
				if err != nil {
					return err
				}
				if errs := dataRootChecks(v, "errors"); len(errs) > 0 {
					return &Error{Code: ExitFailure, Message: "the path failed validation: " + strings.Join(errs, "; ")}
				}
				warnings = dataRootChecks(v, "warnings")
			}
			for _, w := range warnings {
				emitf(g.stderr, "warning: %s\n", w)
			}
			if len(warnings) > 0 {
				if !ack {
					return usageError("%d warning(s) above; pass --acknowledge-warnings to set the data root anyway", len(warnings))
				}
				body["acknowledgeWarnings"] = true
			}
			payload, err := json.Marshal(body)
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			saved, err := g.fetch(cmd, "datarootPut", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPut, "/api/data-root/"+id, nil, payload)
			})
			if err != nil {
				return err
			}
			if p.format == "table" {
				p.Message("%s: data root set", id)
			}
			return p.Object(saved, dataRootColumns)
		},
	}
	set.Flags().Int("grace-hours", 0, fmt.Sprintf("hours to keep an old copy after a move, 0 to %d (the stored value is kept when omitted)", maxDataRootGraceHours))
	set.Flags().Bool("acknowledge-warnings", false, "accept the validation's warnings and set the root anyway")

	d.AddCommand(get, check, set, envDataRootMoveCommand(g))
	return d
}
