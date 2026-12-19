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

// addLeakscanCommands registers the leakscan subtree. Register it from NewRoot in root.go.
func addLeakscanCommands(root *cobra.Command, g *globals) {
	root.AddCommand(leakscanCommand(g))
}

// leakscanFindingStatuses are the status filters the host accepts.
var leakscanFindingStatuses = map[string]bool{"": true, "open": true, "acknowledged": true, "resolved": true}

// leakscanCommand covers what a runbook or a CI job asks of the leak scanner: start a scan, list
// what it found, and accept a finding with a reason. No command ever prints a secret's value: the
// host never stores or returns one.
func leakscanCommand(g *globals) *cobra.Command {
	root := &cobra.Command{
		Use:   "leakscan",
		Short: "Find vault secret values pasted into compose files, env vars, logs and builds",
		Long: "The leak scanner matches keyed fingerprints of every vault secret against stack\n" +
			"variables, compose files, container environments, container and build logs, and\n" +
			"(opt-in) stored logs. A finding names the secret and where it was seen; it never\n" +
			"carries the text around it.\n\n" +
			"Reading findings and runs requires leakscan.view in the environment and view on the\n" +
			"secret; starting a run and acknowledging a finding require leakscan.manage.",
	}

	run := &cobra.Command{
		Use: "run", Short: "Start a scan now; it runs in the background", Args: cobra.NoArgs,
		Example: "  mcharbor leakscan run\n  mcharbor leakscan runs",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runAction(cmd, "leakscanRun", Reversible, "start", "leak scan", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/leakscan/run", nil, []byte("{}"))
			})
		},
	}

	runs := &cobra.Command{
		Use: "runs", Short: "Recent scans: when, how much they read, what they found", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return g.runList(cmd, "leakscanRuns", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/leakscan/runs", nil, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "ID", Path: "id"},
				{Header: "TRIGGER", Path: "trigger"},
				{Header: "STARTED", Path: "startedAt"},
				{Header: "STATUS", Path: "status"},
				{Header: "BYTES", Path: "bytesScanned"},
				{Header: "NEW", Path: "findingsNew"},
				{Header: "PARTIAL", Path: "partial"},
			})
		},
	}

	var status, secret string
	findings := &cobra.Command{
		Use: "findings", Short: "Findings you may see, newest sighting first", Args: cobra.NoArgs,
		Example: "  mcharbor leakscan findings --status open\n" +
			"  mcharbor leakscan findings --env prod --secret <secret-id> -o json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !leakscanFindingStatuses[status] {
				return usageError("--status must be open, acknowledged or resolved")
			}
			return g.runList(cmd, "leakscanFindings", func(ctx context.Context, a *API) (*http.Response, error) {
				q := url.Values{}
				if env := a.env(); env != nil {
					q.Set("env", *env)
				}
				if status != "" {
					q.Set("status", status)
				}
				if secret != "" {
					q.Set("secretId", secret)
				}
				q.Set("per_page", "1000")
				return a.rawGet(ctx, "/api/leakscan/findings", q, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "ID", Path: "id"},
				{Header: "SECRET", Path: "secretName"},
				{Header: "CLASS", Path: "class"},
				{Header: "KIND", Path: "kind"},
				{Header: "WHERE", Path: "resourceName"},
				{Header: "LOCATION", Path: "location.path"},
				{Header: "STATUS", Path: "status"},
				{Header: "LAST SEEN", Path: "lastSeen"},
			})
		},
	}
	findings.Flags().StringVar(&status, "status", "", "open, acknowledged or resolved")
	findings.Flags().StringVar(&secret, "secret", "", "only findings naming this secret id")

	var reason string
	ack := &cobra.Command{
		Use: "ack <finding-id>", Aliases: []string{"acknowledge"}, Short: "Accept a finding, with the reason recorded in the audit log", Args: cobra.ExactArgs(1),
		Example: "  mcharbor leakscan ack d1x2y3 --reason \"rotated at the provider on 19 Dec\"",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len([]rune(strings.TrimSpace(reason))) < 10 {
				return usageError("--reason needs at least 10 characters")
			}
			raw, err := json.Marshal(map[string]string{"reason": reason})
			if err != nil {
				return fmt.Errorf("encoding the reason: %w", err)
			}
			return g.runAction(cmd, "leakscanAcknowledge", Reversible, "acknowledge", args[0], func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, "/api/leakscan/findings/"+url.PathEscape(args[0])+"/acknowledge", nil, raw)
			})
		},
	}
	ack.Flags().StringVar(&reason, "reason", "", "why the finding is accepted (at least 10 characters)")

	root.AddCommand(run, runs, findings, ack)
	return root
}
