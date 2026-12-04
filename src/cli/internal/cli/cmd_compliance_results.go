// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// compliancePollInterval is how often `run --wait` re-reads a run; a variable so
// the tests do not sleep.
var compliancePollInterval = 2 * time.Second

func complianceRunPath(id string) string {
	return "/api/compliance/packs/runs/" + url.PathEscape(id)
}

// complianceResultsCommand prints a run header and one row per control. The
// reasons and facts are rendered whole: a failed control's message is the thing an
// operator came for, so it is never cut to fit a column.
func complianceResultsCommand(g *globals) *cobra.Command {
	return &cobra.Command{
		Use: "results <run-id>", Aliases: []string{"get"}, Args: cobra.ExactArgs(1),
		Short: "The control verdicts one run recorded",
		Long: "One row per control, including the controls McHarbor cannot check — those carry\n" +
			"the reason code notCoveredByMcHarbor rather than being left out. Reasons and facts\n" +
			"are printed whole.\n\nRequires the compliance.view permission.",
		Example: "  mcharbor compliance results d1tvq4mj8k9s\n  mcharbor compliance results d1tvq4mj8k9s -o json",
		RunE: func(cmd *cobra.Command, args []string) error {
			v, err := g.fetch(cmd, "compliancepacksRunDetail", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, complianceRunPath(args[0]), nil, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			return g.printComplianceRun(v)
		},
	}
}

func (g *globals) printComplianceRun(v any) error {
	p, err := g.printer()
	if err != nil {
		return err
	}
	if p.format == "json" || p.format == "yaml" {
		return p.Object(v, nil)
	}
	header := []Column{
		{Header: "RUN", Path: "run.id"},
		{Header: "FRAMEWORK", Path: "run.framework"},
		{Header: "STARTED", Path: "run.startedAt"},
		{Header: "STATE", Path: "run.status"},
		{Header: "FAIL", Path: "run.summary.fail"},
		{Header: "ATTENTION", Path: "run.summary.warn"},
		{Header: "NOT ASSESSED", Path: "run.summary.unknown"},
		{Header: "ERROR", Path: "run.lastError"},
	}
	if err := p.Object(v, header); err != nil {
		return err
	}
	var rows []map[string]any
	if m, ok := v.(map[string]any); ok {
		rows = listItems(m["results"])
	}
	if p.format == "table" && len(rows) > 0 {
		if _, err := fmt.Fprintln(g.stdout); err != nil {
			return err
		}
	}
	return p.List(rows, []Column{
		{Header: "CONTROL", Path: "id"},
		{Header: "STATUS", Path: "status"},
		{Header: "REASONS", Path: "reasons"},
		{Header: "FACTS", Path: "facts", Format: complianceFacts},
	})
}

// complianceFacts renders a control's non-sensitive facts as key=value pairs.
func complianceFacts(v any) string {
	items, _ := v.([]any)
	parts := make([]string, 0, len(items))
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok || m["sensitive"] == true {
			continue
		}
		parts = append(parts, render(m["key"])+"="+render(m["value"]))
	}
	return strings.Join(parts, "; ")
}

// complianceRunCommand starts a run and, with --wait, follows it to the end.
func complianceRunCommand(g *globals) *cobra.Command {
	var wait bool
	cmd := &cobra.Command{
		Use: "run <framework>", Args: cobra.ExactArgs(1),
		Short: "Start a check run against a live host",
		Long: "Reads the Docker daemon and every container on the environment and records a new\n" +
			"run. It changes nothing on the host, so it is Reversible rather than Disruptive —\n" +
			"but it is many API calls against a live daemon, so it prompts on nothing and is\n" +
			"safe in a cron entry.\n\n" +
			"Without --wait the command returns as soon as the run is recorded; the sweep continues\n" +
			"server-side and the verdicts are read with `mcharbor compliance results <run-id>`.\n" +
			"With --wait it polls until the run finishes, prints the control results, and exits\n" +
			"non-zero when the run itself failed (a failed control is a verdict, not a failed run).\n\n" +
			"Requires the compliance.manage permission.",
		Example: "  mcharbor compliance run cis-docker-benchmark\n" +
			"  mcharbor compliance run cis-docker-benchmark --env prod --wait",
		RunE: func(cmd *cobra.Command, args []string) error {
			start := func(ctx context.Context, a *API) (*http.Response, error) {
				q := url.Values{}
				if env := a.env(); env != nil {
					q.Set("env", *env)
				}
				return a.rawRequest(ctx, http.MethodPost,
					"/api/compliance/packs/"+url.PathEscape(args[0])+"/run", q, nil)
			}
			if !wait {
				return g.runAction(cmd, "compliancepacksStartRun", Reversible, "start a check run for", args[0], start)
			}
			if err := g.confirm(Reversible, "start a check run for", args[0]); err != nil {
				return err
			}
			started, err := g.fetch(cmd, "compliancepacksStartRun", start)
			if err != nil {
				return err
			}
			id := render(lookup(started, "runId"))
			if id == "" {
				return fmt.Errorf("the server accepted the run but returned no run id")
			}
			for {
				v, err := g.fetch(cmd, "compliancepacksRunDetail", func(ctx context.Context, a *API) (*http.Response, error) {
					return a.rawGet(ctx, complianceRunPath(id), nil, map[string]string{"Accept": jsonContent})
				})
				if err != nil {
					return err
				}
				if render(lookup(v, "run.status")) != "running" {
					if err := g.printComplianceRun(v); err != nil {
						return err
					}
					if render(lookup(v, "run.status")) == "failed" {
						return fmt.Errorf("run %s failed: %s", id, render(lookup(v, "run.lastError")))
					}
					return nil
				}
				select {
				case <-cmd.Context().Done():
					return cmd.Context().Err()
				case <-time.After(compliancePollInterval):
				}
			}
		},
	}
	cmd.Flags().BoolVar(&wait, "wait", false, "poll until the run finishes and print its control results")
	return cmd
}
