// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

// addPushDeliveryCommands registers `gitops push-deliveries`. It joins the existing gitops
// group, so it must be called after addGitopsCommands.
func addPushDeliveryCommands(root *cobra.Command, g *globals) {
	gx := findCommand(root, "gitops")
	if gx == nil {
		gx = &cobra.Command{Use: "gitops", Short: "GitOps pipelines and promotions"}
		root.AddCommand(gx)
	}
	gx.AddCommand(&cobra.Command{
		Use: "push-deliveries <repo-id>", Aliases: []string{"push-deploys"}, Args: cobra.ExactArgs(1),
		Short: "List the last 50 push webhook deliveries of a repository and what each redeployed",
		Long: "Each row is one push the repository's webhook received: when, branch and commit, how the\n" +
			"changed paths were found (payload, diff or every opted-in stack) and the outcome per stack.\n" +
			"A failed stack's message is in the FAILURES column. Needs gitops.view.",
		Example: "  mcharbor gitops push-deliveries d4kq2",
		RunE: func(cmd *cobra.Command, args []string) error {
			return g.runList(cmd, "gitopsListPushDeliveries", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, "/api/gitops/repos/"+url.PathEscape(args[0])+"/push-deliveries", nil, map[string]string{"Accept": jsonContent})
			}, []Column{
				{Header: "RECEIVED", Path: "receivedAt", Format: age},
				{Header: "BRANCH", Path: "branch"},
				{Header: "COMMIT", Path: "after", Format: shortCommit},
				{Header: "STATUS", Path: "status"},
				{Header: "MODE", Path: "mode"},
				{Header: "STACKS", Path: "results", Format: func(v any) string { return pushResults(v, false) }},
				{Header: "FAILURES", Path: "results", Format: func(v any) string { return pushResults(v, true) }},
			})
		},
	})
}

func shortCommit(v any) string {
	s, _ := v.(string)
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// pushResults renders a delivery's per-stack outcomes: "web=succeeded, db=failed", or with
// failuresOnly the failed stacks' own messages.
func pushResults(v any, failuresOnly bool) string {
	items, _ := v.([]any)
	var parts []string
	for _, item := range items {
		name := lookupString(item, "stackName")
		status := lookupString(item, "status")
		switch {
		case failuresOnly && status == "failed":
			parts = append(parts, name+": "+lookupString(item, "message"))
		case !failuresOnly:
			parts = append(parts, name+"="+status)
		}
	}
	return strings.Join(parts, ", ")
}
